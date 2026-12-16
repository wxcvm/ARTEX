// Package arsenal 的 runbook 层：把能力链模板展开成可执行的操作手册。
//
// 目录解决「有哪些资源、要什么授权」，编译解决「按什么顺序」；这里补最后一层——
// 「这一步到底敲什么命令」。每条资源的 usage 是带 {{占位符}} 的命令模板，渲染时
// 用调用方给的变量替换；没给的占位符原样保留并记入 Missing，操作员一眼能看出
// 还缺哪个值（绝不猜测 IP、域名或口令）。
//
// 渲染是纯函数：同一目录 + 同一变量必得同一输出（不含时间戳、不依赖 map 遍历顺序），
// 便于把 runbook 落盘做交接与复核。
package arsenal

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// placeholderRE 匹配 {{name}}。名字限定小写字母开头，避免模板里出现奇怪的表达式。
var placeholderRE = regexp.MustCompile(`{{([a-z][a-z0-9_]*)}}`)

// Step 是渲染后的一个执行步。Commands 为空时看 Integration/Note。
type Step struct {
	Phase       string      `json:"phase"`
	Gate        string      `json:"gate"`
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Tier        Tier        `json:"tier"`
	Noise       int         `json:"noise"`
	Covers      []string    `json:"covers,omitempty"`
	Requires    []string    `json:"requires,omitempty"`
	Observables []string    `json:"observables,omitempty"`
	Falsifiers  []string    `json:"falsifiers,omitempty"`
	Commands    []string    `json:"commands,omitempty"`
	Missing     []string    `json:"missing,omitempty"`
	Integration Integration `json:"integration"`
	Note        string      `json:"note,omitempty"`
}

// PhaseRun 是渲染后的一个阶段。
type PhaseRun struct {
	Key    string   `json:"key"`
	Title  string   `json:"title"`
	Gate   string   `json:"gate"`
	Intent string   `json:"intent"`
	Exit   []string `json:"exit,omitempty"`
	Steps  []Step   `json:"steps"`
}

// Runbook 是一条能力链的完整操作手册。
type Runbook struct {
	PlanID    string            `json:"plan_id"`
	Title     string            `json:"title"`
	Trigger   string            `json:"trigger"`
	Tier      Tier              `json:"tier"`
	Catalog   string            `json:"catalog_version"`
	Target    string            `json:"target,omitempty"`
	Vars      map[string]string `json:"vars"`
	Preflight []string          `json:"preflight"`
	Phases    []PhaseRun        `json:"phases"`
	Missing   []string          `json:"missing,omitempty"`
}

// Render 按 id 编译能力链并渲染成 runbook。vars 的键按小写处理；target 是 vars["target"]
// 的快捷方式，方便调用方只传目标。未知的 vars 键保留在 Vars 里（模板可能用到私有变量）。
func (c *Catalog) Render(planID string, vars map[string]string) (*Runbook, error) {
	plan, err := c.CompilePlan(planID)
	if err != nil {
		return nil, err
	}
	normalized := make(map[string]string, len(vars)+1)
	for k, v := range vars {
		normalized[strings.ToLower(strings.TrimSpace(k))] = v
	}
	delete(normalized, "")
	rb := &Runbook{
		PlanID:  plan.ID,
		Title:   plan.Title,
		Trigger: plan.Trigger,
		Tier:    plan.Tier,
		Catalog: c.Version,
		Target:  normalized["target"],
		Vars:    normalized,
	}
	missing := map[string]bool{}
	peakNoise := 0
	for _, ph := range plan.Phases {
		pr := PhaseRun{Key: ph.Key, Title: ph.Title, Gate: ph.Gate, Intent: ph.Intent, Exit: ph.Exit}
		for _, it := range ph.Items {
			if it.Noise > peakNoise {
				peakNoise = it.Noise
			}
			step := Step{
				Phase: ph.Key, Gate: ph.Gate, ID: it.ID, Name: it.Name,
				Tier: it.Tier, Noise: it.Noise,
				Covers: it.Covers, Requires: it.Requires,
				Observables: it.Observables, Falsifiers: it.Falsifiers,
				Integration: it.Integration,
			}
			if len(it.Usage) == 0 {
				step.Note = noCommandNote(it)
			}
			stepMissing := map[string]bool{}
			for _, tmpl := range it.Usage {
				cmd, miss := renderTemplate(tmpl, normalized)
				step.Commands = append(step.Commands, cmd)
				for _, m := range miss {
					missing[m] = true
					stepMissing[m] = true
				}
			}
			for m := range stepMissing {
				step.Missing = append(step.Missing, m)
			}
			sort.Strings(step.Missing)
			pr.Steps = append(pr.Steps, step)
		}
		rb.Phases = append(rb.Phases, pr)
	}
	for m := range missing {
		rb.Missing = append(rb.Missing, m)
	}
	sort.Strings(rb.Missing)
	rb.Preflight = preflightLines(plan, rb, peakNoise)
	return rb, nil
}

// renderTemplate 用 vars 替换 {{name}}；缺值时保留占位符本身并返回缺的键（去重后）。
func renderTemplate(tmpl string, vars map[string]string) (string, []string) {
	seen := map[string]bool{}
	var miss []string
	out := placeholderRE.ReplaceAllStringFunc(tmpl, func(m string) string {
		name := placeholderRE.FindStringSubmatch(m)[1]
		if v, ok := vars[name]; ok && strings.TrimSpace(v) != "" {
			return v
		}
		if !seen[name] {
			seen[name] = true
			miss = append(miss, name)
		}
		return m
	})
	sort.Strings(miss)
	return out, miss
}

// noCommandNote 说明没有命令模板的资源该怎么执行：按集成方式给最小交代，不留空白。
func noCommandNote(r Resource) string {
	switch r.Integration.Kind {
	case "skill":
		return fmt.Sprintf("按技能 %s 执行（无内置命令模板，参数按该技能的方法论生成）", r.Integration.Ref)
	case "binary":
		return fmt.Sprintf("操作机上执行 %s（无内置模板，按 --help 组装参数）", r.Integration.Ref)
	case "builtin":
		return fmt.Sprintf("调用平台内置模块 %s（无独立命令行）", r.Integration.Ref)
	case "manual":
		return fmt.Sprintf("按手工锚点 %s 操作（命令随目标环境在任务里生成）", r.Integration.Ref)
	}
	return fmt.Sprintf("宿主自行安装 %s 后执行", r.Integration.Ref)
}

// preflightLines 是执行前必须确认的硬条件：档位、gate、噪声峰值、缺值。
func preflightLines(plan *Plan, rb *Runbook, peakNoise int) []string {
	var out []string
	if rb.Target == "" {
		out = append(out, "未指定目标：命令中的 {{target}} 需在执行前替换（--target 或 --set target=…）")
	} else {
		out = append(out, fmt.Sprintf("目标：%s", rb.Target))
	}
	switch plan.Tier {
	case TierRoE:
		out = append(out, "档位 roe：执行前确认目标在任务作用域内；gate=approval 的阶段需审批放行（guard + intercept 才是强制点）")
	case TierLab:
		out = append(out, "档位 lab：只在一次性快照的隔离环境执行，执行后销毁")
	default:
		out = append(out, "档位 open：只读/分析类动作，仍受任务作用域约束")
	}
	if peakNoise >= 3 {
		out = append(out, fmt.Sprintf("噪声峰值 %d：预期被 WAF/IDS 记录，先在低噪声路径验证再升级", peakNoise))
	}
	if len(rb.Missing) > 0 {
		out = append(out, fmt.Sprintf("未解析占位符 %d 个：%s", len(rb.Missing), strings.Join(rb.Missing, ", ")))
	}
	return out
}

// Steps 返回渲染后的步骤总数（CLI 汇总用）。
func (rb *Runbook) Steps() int {
	n := 0
	for _, ph := range rb.Phases {
		n += len(ph.Steps)
	}
	return n
}

// Markdown 把 runbook 渲染成可粘贴进交接单的文本。
func (rb *Runbook) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Runbook：%s（%s）\n\n", rb.Title, rb.PlanID)
	if rb.Trigger != "" {
		fmt.Fprintf(&b, "触发条件：%s\n\n", rb.Trigger)
	}
	fmt.Fprintf(&b, "目录版本：%s · 整体档位：%s · 阶段 %d\n\n", rb.Catalog, rb.Tier, len(rb.Phases))
	b.WriteString("## 执行前\n\n")
	for _, p := range rb.Preflight {
		fmt.Fprintf(&b, "- %s\n", p)
	}
	for i, ph := range rb.Phases {
		fmt.Fprintf(&b, "\n## %d. %s（%s） gate=%s\n\n", i+1, ph.Title, ph.Key, ph.Gate)
		if ph.Intent != "" {
			fmt.Fprintf(&b, "%s\n\n", ph.Intent)
		}
		for _, st := range ph.Steps {
			fmt.Fprintf(&b, "- [ ] **%s**（noise %d，%s，%s）\n", st.Name, st.Noise, st.Integration.Kind, st.Tier)
			if len(st.Covers) > 0 {
				fmt.Fprintf(&b, "  覆盖：%s\n", strings.Join(st.Covers, "；"))
			}
			if len(st.Requires) > 0 {
				fmt.Fprintf(&b, "  前提：%s\n", strings.Join(st.Requires, "；"))
			}
			if len(st.Observables) > 0 {
				fmt.Fprintf(&b, "  可观测信号：%s\n", strings.Join(st.Observables, "；"))
			}
			if len(st.Falsifiers) > 0 {
				fmt.Fprintf(&b, "  证伪条件：%s\n", strings.Join(st.Falsifiers, "；"))
			}
			if len(st.Commands) > 0 {
				b.WriteString("\n  ```bash\n")
				for _, cmd := range st.Commands {
					fmt.Fprintf(&b, "  %s\n", cmd)
				}
				b.WriteString("  ```\n")
			}
			if st.Note != "" {
				fmt.Fprintf(&b, "  %s\n", st.Note)
			}
			if len(st.Missing) > 0 {
				fmt.Fprintf(&b, "  待填：%s\n", strings.Join(st.Missing, ", "))
			}
		}
		if len(ph.Exit) > 0 {
			fmt.Fprintf(&b, "\n退出条件：%s\n", strings.Join(ph.Exit, "；"))
		}
	}
	return b.String()
}
