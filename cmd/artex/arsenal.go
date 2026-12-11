// arsenal.go —— `artex arsenal` 军火库子命令。
//
// 只读：读内嵌目录（arsenal/catalog.json），不连 DB、不启动服务。用途是让操作员在
// 命令行里查「这类能力我们有哪些资源」「这条链要什么授权」「部署和目录是否自洽」。
// 退出码：0 正常；1 check 发现 error 级问题；2 用法错误。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/Autumn-27/artex/arsenal"
	"github.com/Autumn-27/artex/config"
	"github.com/Autumn-27/artex/tools"
)

// runArsenal 是 `artex arsenal` 的入口，返回进程退出码。
func runArsenal(args []string) int {
	cat, err := arsenal.Default()
	if err != nil {
		fmt.Fprintf(os.Stderr, "军火库目录不可用：%v\n", err)
		return 1
	}
	if len(args) == 0 {
		printArsenalOverview(cat)
		return 0
	}
	switch args[0] {
	case "list", "ls":
		return arsenalList(cat, args[1:])
	case "search", "find":
		return arsenalSearch(cat, args[1:])
	case "show", "get":
		return arsenalShow(cat, args[1:])
	case "plan":
		return arsenalPlan(cat, args[1:])
	case "runbook", "rb":
		return arsenalRunbook(cat, args[1:])
	case "check":
		return arsenalCheck(cat, args[1:])
	case "exclusions", "excluded":
		return arsenalExclusions(cat, args[1:])
	case "help", "-h", "--help":
		printArsenalUsage()
		return 0
	}
	fmt.Fprintf(os.Stderr, "未知子命令 %q\n\n", args[0])
	printArsenalUsage()
	return 2
}

func printArsenalUsage() {
	fmt.Print(`artex arsenal —— 军火库：能力资源目录与能力链

用法：
  artex arsenal                       概览（分类分布、档位、集成方式）
  artex arsenal list [选项]           列出资源
  artex arsenal search <关键词> [选项] 检索资源
  artex arsenal show <id>             查看单条资源详情
  artex arsenal plan [id]             列出能力链 / 展开某条链的阶段
  artex arsenal runbook <id> [选项]   渲染可执行手册（命令模板 + 缺值清单）
  artex arsenal check                 核对目录与部署（钉版清单 + 技能目录）
  artex arsenal exclusions            不收录清单及替代路径

通用选项：
  -c, --category <key>   按分类过滤
  -t, --tier <档>        open | lab | roe
  -k, --kind <方式>      binary | skill | builtin | external | manual
      --side <侧>        operator | target | both
      --platform <平台>  linux | windows | macos | cross | any
      --max-noise <n>    噪声上限 0..5
      --limit <n>        返回条数上限（0=不限）
      --json             输出 JSON（脚本消费）

`)
}

// arsenalFilter 是 list/search 共用的过滤选项。
type arsenalFilter struct {
	category string
	tier     string
	kind     string
	side     string
	platform string
	maxNoise int
	limit    int
	jsonOut  bool
}

func (f *arsenalFilter) bind(fs *flag.FlagSet) {
	fs.StringVar(&f.category, "category", "", "按分类过滤")
	fs.StringVar(&f.category, "c", "", "按分类过滤（简写）")
	fs.StringVar(&f.tier, "tier", "", "按档位过滤")
	fs.StringVar(&f.tier, "t", "", "按档位过滤（简写）")
	fs.StringVar(&f.kind, "kind", "", "按集成方式过滤")
	fs.StringVar(&f.kind, "k", "", "按集成方式过滤（简写）")
	fs.StringVar(&f.side, "side", "", "按 operator/target/both 过滤")
	fs.StringVar(&f.platform, "platform", "", "按平台过滤")
	fs.IntVar(&f.maxNoise, "max-noise", 0, "噪声上限 0..5（0=不限）")
	fs.IntVar(&f.limit, "limit", 0, "返回条数上限（0=不限）")
	fs.BoolVar(&f.jsonOut, "json", false, "输出 JSON")
}

func (f *arsenalFilter) query(text string) arsenal.Query {
	return arsenal.Query{
		Text: text, Category: f.category, Tier: f.tier, Kind: f.kind,
		Side: f.side, Platform: f.platform, MaxNoise: f.maxNoise, Limit: f.limit,
	}
}

func printArsenalOverview(c *arsenal.Catalog) {
	s := c.Stats()
	fmt.Printf("ARTEX 军火库 —— 能力资源目录 v%s\n\n", c.Version)
	fmt.Printf("%-12s %5s  %s\n", "分类", "资源", "说明")
	fmt.Println(strings.Repeat("-", 72))
	for _, cat := range c.Categories {
		fmt.Printf("%-12s %5d  %s\n", cat.Key, s.ByCategory[cat.Key], cat.Title)
	}
	fmt.Println(strings.Repeat("-", 72))
	fmt.Printf("合计 %d 条资源 / %d 条能力链 / %d 条显式不收录\n\n", s.Resources, s.Plans, s.Excluded)
	fmt.Printf("档位　%s\n", tierLine(s.ByTier))
	fmt.Printf("集成　%s\n\n", kindLine(s.ByKind))
	fmt.Println("能力链（artex arsenal plan <id> 展开）：")
	for _, p := range c.PlanSummaries() {
		fmt.Printf("  %-22s %-8s 阶段 %d / 资源 %d  %s\n", p.ID, p.Tier, p.Phases, p.Resources, p.Title)
	}
	fmt.Println()
	fmt.Printf("档位含义：open=%s\n", c.Policy.Tiers["open"])
	fmt.Printf("          lab =%s\n", c.Policy.Tiers["lab"])
	fmt.Printf("          roe =%s\n", c.Policy.Tiers["roe"])
}

func tierLine(m map[string]int) string {
	keys := []string{"open", "lab", "roe"}
	var parts []string
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(parts, " / ")
}

func kindLine(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(parts, " / ")
}

func arsenalList(c *arsenal.Catalog, args []string) int {
	var f arsenalFilter
	fs := flag.NewFlagSet("arsenal list", flag.ContinueOnError)
	f.bind(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return renderResources(c.Search(f.query("")), f.jsonOut)
}

func arsenalSearch(c *arsenal.Catalog, args []string) int {
	var f arsenalFilter
	fs := flag.NewFlagSet("arsenal search", flag.ContinueOnError)
	f.bind(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	text := strings.Join(fs.Args(), " ")
	if strings.TrimSpace(text) == "" {
		fmt.Fprintln(os.Stderr, "用法：artex arsenal search <关键词>")
		return 2
	}
	res := c.Search(f.query(text))
	if len(res) == 0 {
		fmt.Printf("没有匹配 %q 的资源。试试 artex arsenal list -c <分类>\n", text)
		return 0
	}
	return renderResources(res, f.jsonOut)
}

func renderResources(res []arsenal.Resource, jsonOut bool) int {
	if jsonOut {
		return printJSON(res)
	}
	fmt.Printf("%-18s %-4s %-8s %-5s %-8s %s\n", "ID", "档位", "风险", "噪声", "集成", "名称")
	fmt.Println(strings.Repeat("-", 96))
	for _, r := range res {
		fmt.Printf("%-18s %-4s %-8s %-5d %-8s %s\n", r.ID, r.Tier, riskOrDash(r.Risk), r.Noise, r.Integration.Kind, r.Name)
	}
	fmt.Printf("\n共 %d 条。artex arsenal show <id> 看详情。\n", len(res))
	return 0
}

func arsenalShow(c *arsenal.Catalog, args []string) int {
	fs := flag.NewFlagSet("arsenal show", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "输出 JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法：artex arsenal show <id>")
		return 2
	}
	id := fs.Arg(0)
	r, ok := c.Resource(id)
	if !ok {
		fmt.Fprintf(os.Stderr, "没有 id 为 %q 的资源（artex arsenal list 查看）\n", id)
		return 2
	}
	if *jsonOut {
		return printJSON(r)
	}
	cat, _ := c.Category(r.Category)
	fmt.Printf("%s —— %s\n\n", r.Name, r.ID)
	fmt.Printf("分类　　%s（%s） / %s\n", cat.Title, cat.Key, r.Subcategory)
	fmt.Printf("档位　　%s\n", r.Tier.Label())
	fmt.Printf("风险　　%s\n", riskLabel(r.Risk))
	fmt.Printf("噪声　　%d（%s）\n", r.Noise, noiseLabel(r.Noise))
	fmt.Printf("侧　　　%s　平台　%s\n", r.Side, r.Platform)
	fmt.Printf("许可　　%s\n", r.License)
	if r.Upstream != "" {
		fmt.Printf("上游　　%s\n", r.Upstream)
	}
	fmt.Printf("集成　　%s → %s\n", r.Integration.Kind, r.Integration.Ref)
	if len(r.Usage) > 0 {
		fmt.Println("命令模板")
		for _, u := range r.Usage {
			fmt.Printf("        %s\n", u)
		}
	}
	if len(r.ATT) > 0 {
		fmt.Printf("ATT&CK　%s\n", strings.Join(r.ATT, ", "))
	}
	if len(r.Prereqs) > 0 {
		fmt.Printf("前置　　%s\n", strings.Join(r.Prereqs, "；"))
	}
	fmt.Printf("\n%s\n", r.Summary)
	if r.Notes != "" {
		fmt.Printf("\n备注：%s\n", r.Notes)
	}
	// 反查：哪些能力链用到它。
	var usedBy []string
	for _, p := range c.Plans {
		for _, ph := range p.Phases {
			for _, rid := range ph.Resources {
				if rid == r.ID {
					usedBy = append(usedBy, p.ID+"/"+ph.Key)
				}
			}
		}
	}
	if len(usedBy) > 0 {
		fmt.Printf("\n出现在能力链：%s\n", strings.Join(usedBy, ", "))
	}
	return 0
}

func noiseLabel(n int) string {
	switch n {
	case 0:
		return "无目标侧动作"
	case 1:
		return "近乎无感"
	case 2:
		return "低"
	case 3:
		return "中（会被 WAF/IDS 记录）"
	case 4:
		return "高（易触发告警）"
	case 5:
		return "极高"
	}
	return "未知"
}

func arsenalPlan(c *arsenal.Catalog, args []string) int {
	fs := flag.NewFlagSet("arsenal plan", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "输出 JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		if *jsonOut {
			return printJSON(c.PlanSummaries())
		}
		fmt.Printf("%-24s %-4s %-6s %-6s %s\n", "能力链", "档位", "阶段", "资源", "说明")
		fmt.Println(strings.Repeat("-", 88))
		for _, p := range c.PlanSummaries() {
			fmt.Printf("%-24s %-4s %-6d %-6d %s\n", p.ID, p.Tier, p.Phases, p.Resources, p.Title)
		}
		fmt.Println("\nartex arsenal plan <id> 展开阶段与 gate。")
		return 0
	}
	plan, err := c.CompilePlan(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if *jsonOut {
		return printJSON(plan)
	}
	fmt.Printf("%s —— %s\n", plan.Title, plan.ID)
	fmt.Printf("触发　　%s\n", plan.Trigger)
	fmt.Printf("整体档位　%s\n", plan.Tier.Label())
	fmt.Printf("阶段　　%d / 资源引用 %d / gate：%s\n\n", len(plan.Phases), plan.Steps(), strings.Join(plan.Gates, ", "))
	for i, ph := range plan.Phases {
		fmt.Printf("%d. %s（%s） gate=%s —— %s\n", i+1, ph.Title, ph.Key, ph.Gate, ph.Intent)
		for _, it := range ph.Items {
			fmt.Printf("     - %-18s %-4s 噪声%d  %s\n", it.ID, it.Tier, it.Noise, it.Name)
		}
		if len(ph.Exit) > 0 {
			fmt.Printf("     退出条件：%s\n", strings.Join(ph.Exit, "；"))
		}
	}
	return 0
}

func arsenalCheck(c *arsenal.Catalog, args []string) int {
	fs := flag.NewFlagSet("arsenal check", flag.ContinueOnError)
	manifestPath := fs.String("manifest", "", "钉版清单路径（默认 tools.ManifestPath()）")
	skillDir := fs.String("skills", "", "技能目录（默认 config.SkillDir()）")
	jsonOut := fs.Bool("json", false, "输出 JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	mp := *manifestPath
	if mp == "" {
		mp = tools.ManifestPath()
	}
	sd := *skillDir
	if sd == "" {
		if d, err := config.SkillDir(); err == nil {
			sd = d
		}
	}
	var problems []arsenal.Problem
	manifest, err := tools.Load(mp)
	switch {
	case err != nil && os.IsNotExist(err):
		problems = append(problems, arsenal.Problem{Severity: "warn", Scope: "manifest", Ref: mp, Message: "钉版清单不存在，跳过二进制校验"})
		manifest = nil
	case err != nil:
		problems = append(problems, arsenal.Problem{Severity: "error", Scope: "manifest", Ref: mp, Message: err.Error()})
		manifest = nil
	}
	problems = append(problems, c.ValidateAgainst(manifest, sd)...)
	if *jsonOut {
		rc := 0
		for _, p := range problems {
			if p.Severity == "error" {
				rc = 1
			}
		}
		printJSON(problems)
		return rc
	}
	errCount, warnCount := 0, 0
	for _, p := range problems {
		label := "WARN"
		if p.Severity == "error" {
			label = "FAIL"
			errCount++
		} else {
			warnCount++
		}
		fmt.Printf("[%s] %-16s %s: %s\n", label, p.Ref, p.Scope, p.Message)
	}
	if len(problems) == 0 {
		fmt.Println("[OK  ] 目录与部署自洽：二进制与技能全部有对应项")
	}
	fmt.Printf("\n汇总：%d error / %d warn（清单 %s；技能目录 %s）\n", errCount, warnCount, mp, sd)
	if errCount > 0 {
		return 1
	}
	return 0
}

func arsenalExclusions(c *arsenal.Catalog, args []string) int {
	fs := flag.NewFlagSet("arsenal exclusions", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "输出 JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *jsonOut {
		return printJSON(c.Excluded)
	}
	fmt.Println("不收录清单（逐条给出原因与替代路径）：")
	for i, ex := range c.Excluded {
		fmt.Printf("\n%d. %s\n   原因：%s\n   替代：%s\n", i+1, ex.Item, ex.Reason, ex.Substitute)
	}
	return 0
}

func printJSON(v any) int {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "序列化失败：%v\n", err)
		return 1
	}
	fmt.Println(string(b))
	return 0
}
func riskOrDash(r string) string {
	if r == "" {
		return "-"
	}
	return r
}

func riskLabel(r string) string {
	switch r {
	case "critical":
		return "critical（高危：破坏性/载荷构造，需独立确认）"
	case "high":
		return "high（高：目标侧强影响）"
	case "medium":
		return "medium（中）"
	case "low":
		return "low（低）"
	}
	return "未标"
}

// setFlag 收集 --set k=v（可重复），给 runbook 补模板变量。
type setFlag []string

func (s *setFlag) String() string { return strings.Join(*s, ",") }

func (s *setFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// arsenalRunbook 把能力链渲染成可执行手册：命令按目录里的 usage 模板生成，
// 没给的值原样保留并列入缺值清单（--strict 时非零退出）。
func arsenalRunbook(c *arsenal.Catalog, args []string) int {
	fs := flag.NewFlagSet("arsenal runbook", flag.ContinueOnError)
	target := fs.String("target", "", "目标（等同 --set target=…）")
	lhost := fs.String("lhost", "", "操作机地址（等同 --set lhost=…）")
	outPath := fs.String("out", "", "写入 Markdown 文件（默认打印到 stdout）")
	strict := fs.Bool("strict", false, "有未解析占位符时退出码 1")
	jsonOut := fs.Bool("json", false, "输出 JSON")
	var sets setFlag
	fs.Var(&sets, "set", "补充变量 k=v（可重复）")
	// plan id 写在最前面（flag 包不重排参数），其余选项跟在后面。
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(os.Stderr, "用法：artex arsenal runbook <plan-id> [--target T] [--lhost IP] [--set k=v] [--json] [--out FILE] [--strict]")
		return 2
	}
	planID := args[0]
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "多余的参数：%s\n", strings.Join(fs.Args(), " "))
		return 2
	}
	vars := map[string]string{}
	for _, kv := range sets {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strings.TrimSpace(k) == "" {
			fmt.Fprintf(os.Stderr, "--set 需要 k=v 形式，收到 %q\n", kv)
			return 2
		}
		vars[k] = v
	}
	if *target != "" {
		vars["target"] = *target
	}
	if *lhost != "" {
		vars["lhost"] = *lhost
	}
	rb, err := c.Render(planID, vars)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	var body string
	if *jsonOut {
		b, err := json.MarshalIndent(rb, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "序列化失败：%v\n", err)
			return 1
		}
		body = string(b) + "\n"
	} else {
		body = rb.Markdown()
	}
	if *outPath != "" {
		if err := os.WriteFile(*outPath, []byte(body), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "写入 %s 失败：%v\n", *outPath, err)
			return 1
		}
		fmt.Printf("runbook 已写入 %s（阶段 %d / 步骤 %d / 缺值 %d）\n", *outPath, len(rb.Phases), rb.Steps(), len(rb.Missing))
	} else {
		fmt.Print(body)
	}
	if *strict && len(rb.Missing) > 0 {
		fmt.Fprintf(os.Stderr, "strict：仍有 %d 个未解析占位符：%s\n", len(rb.Missing), strings.Join(rb.Missing, ", "))
		return 1
	}
	return 0
}
