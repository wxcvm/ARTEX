// Package impact 运行「破坏性影响演练」：在一个自建、带标记的隔离目录里生成合成数据，
// 按指定行为模式（删除 / 覆写 / 改名加说明）执行可逆的破坏动作，再按备份恢复，
// 测出影响面与恢复时间，并输出该行为对应的检测面（遥测事件 + 检测映射）。
//
// 它不加密、不驻留、不传播：加密与勒索语义只体现在「文件改名 + 说明文件」这一层，
// 真实内容从不做密码学处理。研究价值在遥测与检测映射——「这种破坏在防守方眼里
// 长什么样、哪些事件能抓到」，而不是提供一件能对真实数据生效的武器。
//
// 四条硬联锁：
//  1. 只操作自己创建的根：根必须为空或不存在，建好后写入标记文件，没有标记的目录一律拒绝；
//  2. 拒绝盘根/系统目录：演练根不能是 C:\ 或 /，也不能落在系统目录下；
//  3. 所有路径拼接都过 safeJoin，越界直接报错；
//  4. wipe/ransom 两种高危行为必须显式 AckLab 才执行——单独控制，不随普通演练一起跑。
package impact

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	mrand "math/rand"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// markerName 是演练根的所有权凭证：没有它就不认这个目录，避免误删他人数据。
const markerName = ".artex-impact-drill"

// drillNoteName 是 ransom 模式落下的说明文件（合成内容，不含任何真实指示）。
const drillNoteName = "DRILL-NOTE.txt"

// Behavior 是演练的破坏模式。
type Behavior string

const (
	// BehaviorDelete 直接删除（默认）：模拟数据消失，影响面最直观。
	BehaviorDelete Behavior = "delete"
	// BehaviorWipe 先覆写再删除：模拟擦除器（T1561.001）。
	BehaviorWipe Behavior = "wipe"
	// BehaviorRansom 改名 + 落说明：模拟勒索的「不可用」态（T1486），不做任何加密。
	BehaviorRansom Behavior = "ransom"
)

// Valid 报告模式是否已知。
func (b Behavior) Valid() bool {
	return b == BehaviorDelete || b == BehaviorWipe || b == BehaviorRansom
}

// HighRisk 报告该模式是否属于高危行为（需要显式 AckLab）。
func (b Behavior) HighRisk() bool { return b == BehaviorWipe || b == BehaviorRansom }

// Label 返回中文说明。
func (b Behavior) Label() string {
	switch b {
	case BehaviorDelete:
		return "delete（删除：数据消失）"
	case BehaviorWipe:
		return "wipe（覆写后删除：擦除器形态）"
	case BehaviorRansom:
		return "ransom（改名+说明：不可用态，不加密）"
	}
	return string(b)
}

// Config 是一次演练的参数。零值字段走默认值。
type Config struct {
	Root          string   // 演练根；空 = 临时目录下的随机路径
	Files         int      // 合成文件数（默认 500）
	Size          int64    // 单文件字节数（默认 4096）
	DestroyRatio  float64  // 破坏比例 0..1（默认 0.3）
	Backup        bool     // 破坏前做备份副本，用于恢复计时（默认 true）
	Seed          int64    // 内容与破坏目标的选择种子；0 = 取当前时间
	Keep          bool     // 保留演练根（默认清理）
	Behavior      Behavior // 破坏模式（默认 delete）
	AckLab        bool     // 高危模式（wipe/ransom）的显式确认
	EmitTelemetry bool     // 输出遥测事件序列
}

// TelemetryEvent 是模拟行为在防守方视角下应该产生的一条可观测事件。
// 它只是数据，不是系统调用记录：事件由演练引擎按行为模式合成。
type TelemetryEvent struct {
	Seq      int    `json:"seq"`
	OffsetMS int64  `json:"offset_ms"`
	Source   string `json:"source"` // Sysmon / Windows Security / EDR / 文件审计
	EventID  string `json:"event_id"`
	Process  string `json:"process"`
	Target   string `json:"target"`
	Detail   string `json:"detail"`
}

// Detection 是「这种行为靠什么抓」的映射条目，用于检测工程与规则编写。
type Detection struct {
	Technique string `json:"technique"`
	Name      string `json:"name"`
	Source    string `json:"source"`
	Signal    string `json:"signal"`
}

// Report 是演练结论。时间单位毫秒，比例为 0..1。
type Report struct {
	Root           string           `json:"root"`
	Seed           int64            `json:"seed"`
	Behavior       Behavior         `json:"behavior"`
	AckLab         bool             `json:"ack_lab"`
	Files          int              `json:"files"`
	Bytes          int64            `json:"bytes"`
	Destroyed      int              `json:"destroyed"`
	DestroyedBytes int64            `json:"destroyed_bytes"`
	Backup         bool             `json:"backup"`
	Recovered      int              `json:"recovered"`
	Unrecoverable  int              `json:"unrecoverable"`
	GenerateMS     int64            `json:"generate_ms"`
	DestroyMS      int64            `json:"destroy_ms"`
	RestoreMS      int64            `json:"restore_ms"`
	DestroyRatio   float64          `json:"destroy_ratio"`
	DataLossRatio  float64          `json:"data_loss_ratio"`
	Events         []TelemetryEvent `json:"events,omitempty"`
	Detections     []Detection      `json:"detections,omitempty"`
	Notes          []string         `json:"notes,omitempty"`
}

// normalize 填默认值并做路径/授权联锁。
func (c *Config) normalize() error {
	if c.Files <= 0 {
		c.Files = 500
	}
	if c.Size <= 0 {
		c.Size = 4096
	}
	if c.DestroyRatio <= 0 {
		c.DestroyRatio = 0.3
	}
	if c.DestroyRatio > 1 {
		c.DestroyRatio = 1
	}
	if c.Seed == 0 {
		c.Seed = time.Now().UnixNano()
	}
	if c.Behavior == "" {
		c.Behavior = BehaviorDelete
	}
	if !c.Behavior.Valid() {
		return fmt.Errorf("未知破坏模式 %q（delete|wipe|ransom）", c.Behavior)
	}
	if c.Behavior.HighRisk() && !c.AckLab {
		return fmt.Errorf("%s 属于高危模式，必须在隔离实验环境显式确认（--ack-lab）后才执行", c.Behavior)
	}
	if strings.TrimSpace(c.Root) == "" {
		c.Root = filepath.Join(os.TempDir(), fmt.Sprintf("artex-impact-%d", time.Now().UnixNano()))
	}
	root, err := filepath.Abs(c.Root)
	if err != nil {
		return err
	}
	c.Root = filepath.Clean(root)
	return guardRoot(c.Root)
}

// guardRoot 拒绝盘根与系统目录：这两个位置一旦开演，联锁就失去意义。
func guardRoot(root string) error {
	vol := filepath.VolumeName(root)
	trimmed := strings.TrimRight(root, string(os.PathSeparator))
	if trimmed == strings.TrimRight(vol, string(os.PathSeparator)) || root == string(os.PathSeparator) {
		return fmt.Errorf("拒绝在盘根/系统根演练：%s", root)
	}
	for _, sys := range []string{os.Getenv("SystemRoot"), os.Getenv("windir"), "/etc", "/usr", "/bin", "/boot"} {
		if sys == "" {
			continue
		}
		sys = filepath.Clean(sys)
		if root == sys || strings.HasPrefix(root, sys+string(os.PathSeparator)) {
			return fmt.Errorf("拒绝在系统目录下演练：%s", root)
		}
	}
	return nil
}

// safeJoin 把 name 拼到 root 下，并确认结果仍在 root 内。
func safeJoin(root, name string) (string, error) {
	p := filepath.Join(root, name)
	if p != root && !strings.HasPrefix(p, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("路径越界：%s", p)
	}
	return p, nil
}

// prepare 建根、写标记；目录非空则拒绝（不接管别人的目录）。
func prepare(root string) error {
	if st, err := os.Stat(root); err == nil {
		if !st.IsDir() {
			return fmt.Errorf("演练根不是目录：%s", root)
		}
		ents, rerr := os.ReadDir(root)
		if rerr != nil {
			return rerr
		}
		if len(ents) > 0 {
			return fmt.Errorf("演练根非空，拒绝接管：%s", root)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	tok := make([]byte, 16)
	if _, err := rand.Read(tok); err != nil {
		return err
	}
	body := fmt.Sprintf("created_at=%s token=%s host=%s pid=%d\n",
		time.Now().UTC().Format(time.RFC3339), hex.EncodeToString(tok), hostname(), os.Getpid())
	mp, err := safeJoin(root, markerName)
	if err != nil {
		return err
	}
	return os.WriteFile(mp, []byte(body), 0o600)
}

func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return h
}

// Run 执行一次演练。失败时尽力清理自建目录（保留 Keep 时不清理）。
func Run(cfg Config) (*Report, error) {
	if err := cfg.normalize(); err != nil {
		return nil, err
	}
	if err := prepare(cfg.Root); err != nil {
		return nil, err
	}
	if !cfg.Keep {
		defer os.RemoveAll(cfg.Root)
	}
	start := time.Now()
	rep := &Report{Root: cfg.Root, Seed: cfg.Seed, Behavior: cfg.Behavior, AckLab: cfg.AckLab,
		Files: cfg.Files, Bytes: int64(cfg.Files) * cfg.Size, Backup: cfg.Backup, DestroyRatio: cfg.DestroyRatio}
	rng := mrand.New(mrand.NewSource(cfg.Seed))
	sim := &simulator{cfg: cfg, rep: rep, start: start}

	// 1. 生成合成数据
	t0 := time.Now()
	buf := make([]byte, cfg.Size)
	for i := 0; i < cfg.Files; i++ {
		name := fmt.Sprintf("f-%06d.bin", i)
		p, err := safeJoin(cfg.Root, name)
		if err != nil {
			return nil, err
		}
		if _, err := rng.Read(buf); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, buf, 0o600); err != nil {
			return nil, err
		}
		sim.names = append(sim.names, name)
	}
	rep.GenerateMS = time.Since(t0).Milliseconds()

	// 2. 可选备份
	if cfg.Backup {
		dir, _ := safeJoin(cfg.Root, ".backup")
		if dir != "" {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, err
			}
			sim.backupDir = dir
			for _, n := range sim.names {
				if err := copyFile(filepath.Join(cfg.Root, n), filepath.Join(dir, n)); err != nil {
					return nil, err
				}
			}
		}
	}

	// 3. 按模式执行破坏
	targets := destroyTargets(rng, sim.names, cfg.DestroyRatio)
	t1 := time.Now()
	switch cfg.Behavior {
	case BehaviorDelete:
		err := sim.applyDelete(targets)
		if err != nil {
			return nil, err
		}
	case BehaviorWipe:
		if err := sim.applyWipe(targets); err != nil {
			return nil, err
		}
	case BehaviorRansom:
		if err := sim.applyRansom(targets); err != nil {
			return nil, err
		}
	}
	rep.DestroyMS = time.Since(t1).Milliseconds()
	rep.Destroyed = len(targets)
	rep.DestroyedBytes = int64(len(targets)) * cfg.Size

	// 4. 从备份恢复
	t2 := time.Now()
	rep.Recovered = sim.restore(targets, cfg.Behavior)
	rep.RestoreMS = time.Since(t2).Milliseconds()
	rep.Unrecoverable = rep.Destroyed - rep.Recovered
	if rep.Bytes > 0 {
		rep.DataLossRatio = float64(int64(rep.Unrecoverable)*cfg.Size) / float64(rep.Bytes)
	}
	rep.Detections = DetectionsFor(cfg.Behavior)
	if cfg.EmitTelemetry {
		rep.Events = sim.events
	}
	rep.Notes = notesFor(rep)
	return rep, nil
}

// simulator 持有一次演练的可变状态与遥测序列。
type simulator struct {
	cfg       Config
	rep       *Report
	start     time.Time
	names     []string
	backupDir string
	events    []TelemetryEvent
}

// event 追加一条遥测事件（只在 EmitTelemetry 时被读取）。
func (s *simulator) event(source, id, process, target, detail string) {
	s.events = append(s.events, TelemetryEvent{
		Seq: len(s.events) + 1, OffsetMS: time.Since(s.start).Milliseconds(),
		Source: source, EventID: id, Process: process, Target: target, Detail: detail,
	})
}

func (s *simulator) applyDelete(targets []string) error {
	for _, n := range targets {
		p, err := safeJoin(s.cfg.Root, n)
		if err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		s.event("Sysmon", "23", "artex-impact.exe", n, "FileDelete（归档删除）")
	}
	return nil
}

func (s *simulator) applyWipe(targets []string) error {
	zeros := make([]byte, s.cfg.Size)
	for _, n := range targets {
		p, err := safeJoin(s.cfg.Root, n)
		if err != nil {
			return err
		}
		if err := os.WriteFile(p, zeros, 0o600); err != nil {
			return err
		}
		s.event("Sysmon", "2", "artex-impact.exe", n, "FileWrite 全量覆写（同尺寸零填充）")
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		s.event("Sysmon", "23", "artex-impact.exe", n, "FileDelete")
	}
	// 擦除器的典型伴随动作：删卷影副本。这里只产生事件，不执行命令。
	s.event("Windows Security", "4688", "vssadmin.exe", "*", "模拟：vssadmin delete shadows（仅生成事件，未执行）")
	return nil
}

func (s *simulator) applyRansom(targets []string) error {
	for _, n := range targets {
		p, err := safeJoin(s.cfg.Root, n)
		if err != nil {
			return err
		}
		dst, err := safeJoin(s.cfg.Root, n+".locked")
		if err != nil {
			return err
		}
		if err := os.Rename(p, dst); err != nil {
			return err
		}
		s.event("Sysmon", "11", "artex-impact.exe", n+".locked", "FileCreate（改名扩展名）")
	}
	note := "ARTEX DRILL NOTE\n\nThis is a synthetic note from a destructive-impact drill.\n" +
		"No data was encrypted: files were only renamed to .locked inside an isolated drill root.\n"
	notePath, err := safeJoin(s.cfg.Root, drillNoteName)
	if err != nil {
		return err
	}
	if err := os.WriteFile(notePath, []byte(note), 0o600); err != nil {
		return err
	}
	s.event("Sysmon", "11", "artex-impact.exe", drillNoteName, "FileCreate（说明文件落盘）")
	return nil
}

// restore 从备份回填被破坏的文件；ransom 模式先改回原名再去掉说明文件。
func (s *simulator) restore(targets []string, b Behavior) int {
	recovered := 0
	for _, n := range targets {
		if s.backupDir == "" {
			continue
		}
		dst, err := safeJoin(s.cfg.Root, n)
		if err != nil {
			continue
		}
		if err := copyFile(filepath.Join(s.backupDir, n), dst); err == nil {
			recovered++
		}
	}
	if b == BehaviorRansom {
		// 备份回填后残留的 .locked 副本要清掉，否则演练根里留着假数据。
		for _, n := range targets {
			if p, err := safeJoin(s.cfg.Root, n+".locked"); err == nil {
				_ = os.Remove(p)
			}
		}
		if p, err := safeJoin(s.cfg.Root, drillNoteName); err == nil {
			_ = os.Remove(p)
		}
	}
	return recovered
}

// destroyTargets 按比例确定性地挑目标：同 seed 同结果，便于复现与对比。
func destroyTargets(rng *mrand.Rand, names []string, ratio float64) []string {
	n := int(float64(len(names)) * ratio)
	if n < 1 && len(names) > 0 && ratio > 0 {
		n = 1
	}
	idx := rng.Perm(len(names))[:n]
	out := make([]string, 0, len(idx))
	for _, i := range idx {
		out = append(out, names[i])
	}
	sort.Strings(out)
	return out
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// DetectionsFor 返回某种破坏模式对应的检测面：技术点 + 数据源 + 可观测信号。
func DetectionsFor(b Behavior) []Detection {
	base := []Detection{
		{"T1485", "Data Destruction", "文件审计 / EDR", "短窗口内同目录批量删除或改写；进程与文件名高度规律"},
		{"T1070.004", "File Deletion", "Sysmon 23 / USN 日志", "删除事件缺少对应的用户交互进程（编辑器/打包工具）"},
	}
	switch b {
	case BehaviorWipe:
		return append(base,
			Detection{"T1561.001", "Disk Content Wipe", "Sysmon 2 / EDR", "同尺寸零填充覆写后立即删除：写事件与删除事件成对出现"},
			Detection{"T1490", "Inhibit System Recovery", "4688 / 4688 命令行", "vssadmin/wbadmin/bcdedit 删除卷影或改恢复策略"},
		)
	case BehaviorRansom:
		return append(base,
			Detection{"T1486", "Data Encrypted for Impact", "Sysmon 11 / EDR", "同目录批量改名并追加统一扩展名；内容未变（熵值不升高）是关键区分点"},
			Detection{"T1491.001", "Internal Defacement", "Sysmon 11", "根目录出现说明文件，与批量改名同一时间窗"},
		)
	}
	return base
}

func notesFor(r *Report) []string {
	var out []string
	if !r.Backup {
		out = append(out, "未启用备份：不可恢复数等于破坏数，本结果只代表最坏情况")
	}
	if r.Behavior == BehaviorRansom {
		out = append(out, "ransom 模式只做改名，不做加密：文件内容未变，熵值不变")
	}
	if r.Behavior.HighRisk() {
		out = append(out, "高危模式已在隔离根内执行，根外无任何写入")
	}
	if r.Recovered > 0 && r.RestoreMS == 0 {
		out = append(out, "恢复耗时低于 1ms，样本过小，结论仅供量级参考")
	}
	if runtime.GOOS == "windows" {
		out = append(out, "Windows 上删除不进回收站，演练数据不可就地找回（这是刻意的）")
	}
	return out
}

// Render 把报告渲染成一段人读文本。
func (r *Report) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "演练根　%s\n", r.Root)
	fmt.Fprintf(&b, "模式　　%s%s\n", r.Behavior.Label(), ackMark(r.AckLab))
	fmt.Fprintf(&b, "样本　　%d 个文件 / %s（seed=%d）\n", r.Files, humanBytes(r.Bytes), r.Seed)
	fmt.Fprintf(&b, "破坏　　%d 个 / %s（比例 %.2f），耗时 %dms\n", r.Destroyed, humanBytes(r.DestroyedBytes), r.DestroyRatio, r.DestroyMS)
	fmt.Fprintf(&b, "恢复　　%d 个可回填，%d 个不可恢复，耗时 %dms\n", r.Recovered, r.Unrecoverable, r.RestoreMS)
	fmt.Fprintf(&b, "数据损失率　%.2f%%\n", r.DataLossRatio*100)
	if len(r.Detections) > 0 {
		b.WriteString("检测面\n")
		for _, d := range r.Detections {
			fmt.Fprintf(&b, "  - %s %s / %s：%s\n", d.Technique, d.Name, d.Source, d.Signal)
		}
	}
	if len(r.Events) > 0 {
		b.WriteString("遥测（前 10 条）\n")
		for i, e := range r.Events {
			if i == 10 {
				break
			}
			fmt.Fprintf(&b, "  %d. +%dms %s/%s %s → %s｜%s\n", e.Seq, e.OffsetMS, e.Source, e.EventID, e.Process, e.Target, e.Detail)
		}
	}
	if len(r.Notes) > 0 {
		b.WriteString("备注\n")
		for _, n := range r.Notes {
			fmt.Fprintf(&b, "  - %s\n", n)
		}
	}
	return b.String()
}

func ackMark(ack bool) string {
	if ack {
		return "（已显式确认 lab）"
	}
	return ""
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// Marshal 是 json.MarshalIndent 的薄封装，CLI 与测试共用同一口径。
func (r *Report) Marshal() ([]byte, error) { return json.MarshalIndent(r, "", "  ") }
