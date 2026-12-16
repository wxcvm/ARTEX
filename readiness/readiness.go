// Package readiness contains the read-only deployment diagnostics shared by
// `artex doctor` and the authenticated /api/system/readiness endpoint. It never
// contacts a target, never starts a model call, and never returns credentials.
package readiness

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/Autumn-27/artex/arsenal"
	"github.com/Autumn-27/artex/config"
	"github.com/Autumn-27/artex/tools"
)

const (
	StatusOK   = "ok"
	StatusWarn = "warn"
	StatusFail = "fail"
	StatusSkip = "skip"
)

// Check is one diagnostic result. Note values are safe for display: callers
// must not put DSNs, API keys, tokens or raw model configuration into them.
type Check struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

// Summary counts checks by status.
type Summary struct {
	OK   int `json:"ok"`
	Warn int `json:"warn"`
	Fail int `json:"fail"`
	Skip int `json:"skip"`
}

// Report is the stable JSON shape for both CLI --json and the HTTP endpoint.
// Ready is false only when a hard failure is present; warnings are degraded
// capabilities and skips are unavailable prerequisites.
type Report struct {
	Ready     bool    `json:"ready"`
	Status    string  `json:"status"`
	Summary   Summary `json:"summary"`
	Checks    []Check `json:"checks"`
	CheckedAt string  `json:"checked_at"`
}

// Options supplies the read-only probes. A nil DBPing is treated as a failed
// database check, so an uninitialized server never reports ready.
type Options struct {
	Addr         string
	DataDir      string
	ManifestPath string
	SkillDir     string
	DBPing       func(context.Context) (profiles int, err error)
	DBConfigErr  error
	DBSource     string
}

type item struct {
	Check
	bad bool // hard failure
}

// Collect runs the deployment checks. It only performs a local database probe,
// reads local files and uses a temporary file in DataDir to verify writability.
func Collect(ctx context.Context, opts Options) Report {
	if ctx == nil {
		ctx = context.Background()
	}
	rep := Report{CheckedAt: time.Now().UTC().Format(time.RFC3339), Checks: []Check{}}
	var items []item
	add := func(id, title, status, note string) {
		items = append(items, item{Check: Check{ID: id, Title: title, Status: status, Note: note}, bad: status == StatusFail})
	}

	// 1. PostgreSQL + configured model profiles.
	profiles, dbOK := -1, false
	switch {
	case opts.DBConfigErr != nil:
		add("postgresql", "PostgreSQL", StatusFail, safeErr("数据库配置无效", opts.DBConfigErr))
	case opts.DBPing == nil:
		add("postgresql", "PostgreSQL", StatusFail, "数据库探针不可用")
	default:
		n, err := opts.DBPing(ctx)
		if err != nil {
			add("postgresql", "PostgreSQL", StatusFail, safeErr("数据库连接或探针失败", err))
		} else {
			dbOK, profiles = true, n
			note := "可连接"
			if src := strings.TrimSpace(opts.DBSource); src != "" {
				note += "（配置来源: " + src + "）"
			}
			add("postgresql", "PostgreSQL", StatusOK, note)
		}
	}
	switch {
	case !dbOK:
		add("llm_profile", "LLM profile", StatusSkip, "数据库不可达，跳过模型配置检查")
	case profiles < 0:
		add("llm_profile", "LLM profile", StatusWarn, "数据库未初始化，启动后请在 UI 配置模型")
	case profiles == 0:
		add("llm_profile", "LLM profile", StatusWarn, "未配置任何 LLM profile，请先在 UI 配置")
	default:
		add("llm_profile", "LLM profile", StatusOK, fmt.Sprintf("已配置 %d 个", profiles))
	}

	// 2. Data directory writability (probe file is removed immediately).
	if strings.TrimSpace(opts.DataDir) == "" {
		add("data_dir", "data 目录", StatusFail, "data 目录未配置")
	} else if st, err := os.Stat(opts.DataDir); err != nil {
		add("data_dir", "data 目录", StatusWarn, opts.DataDir+" 不存在（启动时会自动创建）")
	} else if !st.IsDir() {
		add("data_dir", "data 目录", StatusFail, opts.DataDir+" 不是目录")
	} else if f, err := os.CreateTemp(opts.DataDir, ".readiness-*"); err != nil {
		add("data_dir", "data 目录", StatusFail, safeErr(opts.DataDir+" 不可写", err))
	} else {
		_ = f.Close()
		_ = os.Remove(f.Name())
		add("data_dir", "data 目录", StatusOK, opts.DataDir+" 可写")
	}

	// 3. Tool manifest and tunnel/arsenal availability.
	manifestPath := opts.ManifestPath
	if manifestPath == "" {
		manifestPath = tools.ManifestPath()
	}
	manifest, mErr := tools.Load(manifestPath)
	if mErr != nil && !os.IsNotExist(mErr) {
		add("tool_manifest", "工具清单", StatusWarn, "解析失败，跳过工具存在性检查: "+config.Redact(mErr.Error()))
	}
	var results []tools.CheckResult
	if manifest != nil {
		results = tools.Check(manifest, opts.DataDir)
	} else if os.IsNotExist(mErr) {
		for _, name := range []string{"suo5", "chisel"} {
			env := "ARTEX_" + strings.ToUpper(name) + "_PATH"
			results = append(results, tools.CheckEntry(tools.Entry{
				Name: name, Path: "tools/" + name, Env: env, Category: "tunnel",
			}, opts.DataDir))
		}
		results = append(results, tools.CheckEntry(tools.Entry{
			Name: "suo5-payloads", Path: "tools/suo5-payloads", Env: "ARTEX_SUO5_PAYLOADS_DIR", Category: "tunnel",
		}, opts.DataDir))
		add("tool_manifest", "工具清单", StatusWarn, "packaging/tools-manifest.json 缺失，隧道工具按默认路径检查")
	}
	{
		var parts []string
		worst := StatusOK
		for _, r := range results {
			if r.Entry.Category != "tunnel" {
				continue
			}
			parts = append(parts, toolNote(r))
			if r.Status == tools.StatusMissing || r.Status == tools.StatusMismatch {
				worst = StatusWarn
			}
		}
		if len(parts) == 0 {
			add("tunnel_tools", "隧道工具", StatusSkip, "工具清单未提供隧道工具")
		} else {
			add("tunnel_tools", "隧道工具", worst, strings.Join(parts, ";"))
		}
	}
	{
		var present, missing []string
		for _, r := range results {
			if r.Entry.Category != "arsenal" {
				continue
			}
			if r.Status == tools.StatusMissing {
				missing = append(missing, r.Entry.Name)
			} else {
				present = append(present, r.Entry.Name)
			}
		}
		total := len(present) + len(missing)
		switch {
		case total == 0:
			add("arsenal_tools", "军火库工具", StatusSkip, "清单缺失或未提供军火库工具")
		case len(missing) == 0:
			add("arsenal_tools", "军火库工具", StatusOK, fmt.Sprintf("存在 %d/%d", len(present), total))
		default:
			add("arsenal_tools", "军火库工具", StatusWarn, fmt.Sprintf("存在 %d/%d（缺失: %s）",
				len(present), total, strings.Join(missing, ", ")))
		}
	}

	// 4. Embedded arsenal catalog consistency.
	{
		cat, err := arsenal.Default()
		switch {
		case err != nil:
			add("arsenal_catalog", "军火库目录", StatusFail, "内嵌目录不可用: "+config.Redact(err.Error()))
		default:
			st := cat.Stats()
			note := fmt.Sprintf("%d 条资源 / %d 条能力链 / %d 分类", st.Resources, st.Plans, st.Categories)
			if manifest == nil {
				add("arsenal_catalog", "军火库目录", StatusWarn, note+"；钉版清单缺失，跳过集成校验")
				break
			}
			skillDir := opts.SkillDir
			if skillDir == "" {
				if d, e := config.SkillDir(); e == nil {
					skillDir = d
				}
			}
			errs, warns := 0, 0
			for _, p := range cat.ValidateAgainst(manifest, skillDir) {
				if p.Severity == "error" {
					errs++
				} else {
					warns++
				}
			}
			switch {
			case errs > 0:
				add("arsenal_catalog", "军火库目录", StatusFail, fmt.Sprintf("%s；%d 个集成项与钉版清单不符", note, errs))
			case warns > 0:
				add("arsenal_catalog", "军火库目录", StatusWarn, fmt.Sprintf("%s；%d 个技能目录缺失（技能可裁剪）", note, warns))
			default:
				add("arsenal_catalog", "军火库目录", StatusOK, note)
			}
		}
	}

	// 5. Gate posture is relevant only when an HTTP listen address is supplied
	// (CLI doctor). The authenticated server endpoint does not guess the bind.
	if strings.TrimSpace(opts.Addr) != "" {
		gateEnv := strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_GATE")))
		off := gateEnv == "off" || gateEnv == "0" || gateEnv == "false"
		on := gateEnv == "on" || gateEnv == "1" || gateEnv == "true"
		switch {
		case IsLoopbackAddr(opts.Addr):
			add("gate", "伪装门控", StatusOK, fmt.Sprintf("监听 %s 为 loopback，门控按需", opts.Addr))
		case off:
			add("gate", "伪装门控", StatusWarn, fmt.Sprintf("监听 %s 非 loopback 但 ARTEX_GATE=off，请确认前置防护", opts.Addr))
		case on:
			add("gate", "伪装门控", StatusOK, fmt.Sprintf("监听 %s 非 loopback，ARTEX_GATE 显式开启", opts.Addr))
		default:
			add("gate", "伪装门控", StatusOK, fmt.Sprintf("监听 %s 非 loopback，门控将默认开启", opts.Addr))
		}
	}

	// 6. Callback address for reverse shells and tunnels.
	cb := config.CallbackAddr()
	if cb == "" {
		if v, ok := readEnvFileValue("/etc/artex.env", "ARTEX_CALLBACK_ADDR"); ok {
			cb = v
		}
	}
	if cb != "" {
		add("callback_addr", "回连地址", StatusOK, "ARTEX_CALLBACK_ADDR 已设置")
	} else {
		add("callback_addr", "回连地址", StatusWarn, "ARTEX_CALLBACK_ADDR 未设置，反弹 shell/隧道回连不可用")
	}

	for _, it := range items {
		if it.bad {
			rep.Ready = false
		}
		rep.Checks = append(rep.Checks, it.Check)
		switch it.Status {
		case StatusOK:
			rep.Summary.OK++
		case StatusWarn:
			rep.Summary.Warn++
		case StatusFail:
			rep.Summary.Fail++
		case StatusSkip:
			rep.Summary.Skip++
		}
	}
	// Default true only when no hard failure was recorded.
	rep.Ready = rep.Summary.Fail == 0
	switch {
	case rep.Summary.Fail > 0:
		rep.Status = "not_ready"
	case rep.Summary.Warn > 0 || rep.Summary.Skip > 0:
		rep.Status = "degraded"
	default:
		rep.Status = "ready"
	}
	return rep
}

func safeErr(prefix string, err error) string {
	msg := ""
	if err != nil {
		msg = config.Redact(err.Error())
	}
	if msg == "" {
		return prefix
	}
	return prefix + ": " + msg
}

// toolNote is kept here so CLI and HTTP show the same non-secret summary.
func toolNote(r tools.CheckResult) string {
	switch r.Status {
	case tools.StatusOK:
		return fmt.Sprintf("%s OK(sha256 一致, %s)", r.Entry.Name, r.Path)
	case tools.StatusUnpinned:
		return fmt.Sprintf("%s 存在（未钉 sha256, %s)", r.Entry.Name, r.Path)
	case tools.StatusMismatch:
		return fmt.Sprintf("%s 哈希不匹配（期望 %s 实际 %s）", r.Entry.Name, r.Entry.SHA256, r.Actual)
	default:
		return fmt.Sprintf("%s 缺失（期望 %s）", r.Entry.Name, r.Path)
	}
}

// IsLoopbackAddr matches the server's listen-address classification.
func IsLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func readEnvFileValue(path, key string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		return v, v != ""
	}
	return "", false
}
