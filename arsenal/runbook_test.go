package arsenal

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestRenderAllPlans：每条能力链都能渲染成手册，且每个步骤要么有命令、要么有执行说明，
// 不允许出现「空步骤」——那等于把「怎么做」又推回给操作员。
func TestRenderAllPlans(t *testing.T) {
	c := mustDefault(t)
	for _, id := range c.PlanIDs() {
		rb, err := c.Render(id, nil)
		if err != nil {
			t.Fatalf("渲染 %s: %v", id, err)
		}
		if len(rb.Phases) == 0 || len(rb.Preflight) == 0 {
			t.Fatalf("%s 渲染结果缺阶段或执行前检查", id)
		}
		steps := 0
		for _, ph := range rb.Phases {
			if len(ph.Steps) == 0 {
				t.Fatalf("%s/%s 没有步骤", id, ph.Key)
			}
			for _, st := range ph.Steps {
				steps++
				if len(st.Commands) == 0 && st.Note == "" {
					t.Fatalf("%s/%s 步骤 %s 既无命令也无说明", id, ph.Key, st.ID)
				}
			}
		}
		if steps == 0 {
			t.Fatalf("%s 没有可执行步骤", id)
		}
	}
}

// TestRenderSubstitutesVars：给了变量就必须替换干净，不能留 {{target}} 这种半成品。
func TestRenderSubstitutesVars(t *testing.T) {
	c := mustDefault(t)
	vars := map[string]string{"target": "10.0.0.5", "lhost": "192.0.2.10", "url": "https://t.example"}
	for _, id := range c.PlanIDs() {
		rb, err := c.Render(id, vars)
		if err != nil {
			t.Fatalf("渲染 %s: %v", id, err)
		}
		for _, ph := range rb.Phases {
			for _, st := range ph.Steps {
				for _, cmd := range st.Commands {
					for _, ph2 := range []string{"{{target}}", "{{lhost}}", "{{url}}"} {
						if strings.Contains(cmd, ph2) {
							t.Fatalf("%s/%s 未替换 %s：%s", id, ph.Key, ph2, cmd)
						}
					}
				}
			}
		}
		for _, m := range rb.Missing {
			if m == "target" || m == "lhost" || m == "url" {
				t.Fatalf("%s 仍把已提供的变量列为缺失：%s", id, m)
			}
		}
	}
}

// TestRenderKeepsUnknownPlaceholders：没给的变量原样保留并记账，绝不猜。
func TestRenderKeepsUnknownPlaceholders(t *testing.T) {
	c := mustDefault(t)
	rb, err := c.Render("web-to-rce", nil)
	if err != nil {
		t.Fatal(err)
	}
	foundCmd := false
	for _, ph := range rb.Phases {
		for _, st := range ph.Steps {
			for _, cmd := range st.Commands {
				if strings.Contains(cmd, "{{") {
					foundCmd = true
				}
			}
		}
	}
	if !foundCmd {
		t.Fatal("未提供变量时命令应保留 {{占位符}}")
	}
	if len(rb.Missing) == 0 || !strings.Contains(strings.Join(rb.Missing, ","), "url") {
		t.Fatalf("缺失变量应被记录并包含 url，实际：%v", rb.Missing)
	}
	if rb.Target != "" {
		t.Fatalf("未提供 target 时不应有值：%q", rb.Target)
	}
}

// TestRenderDeterministic：同输入必同输出，可落盘做交接。
func TestRenderDeterministic(t *testing.T) {
	c := mustDefault(t)
	vars := map[string]string{"target": "t.example", "lhost": "1.2.3.4", "out": "/tmp/op"}
	a, err := c.Render("credential-access", vars)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Render("credential-access", vars)
	if err != nil {
		t.Fatal(err)
	}
	if a.Markdown() != b.Markdown() {
		t.Fatal("两次渲染的 Markdown 不一致")
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatal("两次渲染的 JSON 不一致")
	}
}

// TestMarkdownShape：手册要能直接贴进交接单：标题、执行前、阶段、命令块、退出条件。
func TestMarkdownShape(t *testing.T) {
	c := mustDefault(t)
	rb, err := c.Render("web-to-rce", map[string]string{"target": "10.0.0.5", "url": "https://t.example"})
	if err != nil {
		t.Fatal(err)
	}
	md := rb.Markdown()
	for _, want := range []string{"# Runbook", "## 执行前", "## 1.", "gate=", "```bash", "退出条件"} {
		if !strings.Contains(md, want) {
			t.Fatalf("Markdown 缺少 %q：\n%s", want, md[:min(len(md), 800)])
		}
	}
}

func TestRenderUnknownPlan(t *testing.T) {
	c := mustDefault(t)
	if _, err := c.Render("nope", nil); err == nil || !strings.Contains(err.Error(), "没有能力链") {
		t.Fatalf("未知能力链应报错，实际：%v", err)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
