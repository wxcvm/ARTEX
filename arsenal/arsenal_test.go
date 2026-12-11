package arsenal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/tools"
)

// mustDefault 取内嵌目录，失败即终止：内嵌目录不可用属于构建期错误。
func mustDefault(t *testing.T) *Catalog {
	t.Helper()
	c, err := Default()
	if err != nil {
		t.Fatalf("Default(): %v", err)
	}
	return c
}

func TestDefaultCatalogValid(t *testing.T) {
	c := mustDefault(t)
	s := c.Stats()
	if s.Resources < 100 {
		t.Fatalf("资源数偏少：%d，目录应覆盖十类能力", s.Resources)
	}
	if s.Categories != 10 {
		t.Fatalf("分类数 = %d，期望 10", s.Categories)
	}
	if s.Plans < 8 {
		t.Fatalf("能力链数 = %d，期望至少 8", s.Plans)
	}
	if s.Excluded < 5 {
		t.Fatalf("不收录清单 = %d 条，应逐条写明原因与替代", s.Excluded)
	}
}

func TestEveryCategoryPopulated(t *testing.T) {
	c := mustDefault(t)
	for _, cat := range c.Categories {
		n := len(c.Search(Query{Category: cat.Key}))
		if n < 5 {
			t.Errorf("分类 %s 只有 %d 条资源，至少 5 条", cat.Key, n)
		}
	}
}

func TestEveryResourceHasTierAndGateSemantics(t *testing.T) {
	c := mustDefault(t)
	for _, r := range c.Resources {
		if r.Tier.Rank() == 0 {
			t.Errorf("%s 的 tier 非法：%q", r.ID, r.Tier)
		}
		if r.Tier == TierRoE && r.Side == "operator" && r.Noise <= 1 {
			// 只读情报类不该被标成目标侧进攻动作——档位与 side 自洽性检查。
			t.Errorf("%s: operator 侧低噪声资源不应标 roe", r.ID)
		}
	}
}

func TestValidateRejectsUnknownCategory(t *testing.T) {
	bad := `{
	  "version": "t",
	  "categories": [{"key":"exploit","title":"x","default_tier":"roe"}],
	  "resources": [{"id":"x","name":"x","category":"nope","tier":"roe","side":"both","platform":"cross","noise":1,"license":"MIT","integration":{"kind":"manual","ref":"x"}}]
	}`
	if _, err := Load(strings.NewReader(bad)); err == nil {
		t.Fatal("未定义分类应被拒绝")
	} else if !strings.Contains(err.Error(), "未在 categories 中定义") {
		t.Fatalf("错误信息应指明分类未定义，实际：%v", err)
	}
}

func TestValidateRejectsDuplicateID(t *testing.T) {
	bad := `{
	  "version": "t",
	  "categories": [{"key":"exploit","title":"x","default_tier":"roe"}],
	  "resources": [
	    {"id":"dup","name":"a","category":"exploit","tier":"roe","side":"both","platform":"cross","noise":1,"license":"MIT","integration":{"kind":"manual","ref":"a"}},
	    {"id":"dup","name":"b","category":"exploit","tier":"roe","side":"both","platform":"cross","noise":1,"license":"MIT","integration":{"kind":"manual","ref":"b"}}
	  ]
	}`
	if _, err := Load(strings.NewReader(bad)); err == nil || !strings.Contains(err.Error(), "id 重复") {
		t.Fatalf("重复 id 应被拒绝，实际：%v", err)
	}
}

func TestValidateRejectsDanglingPlanResource(t *testing.T) {
	bad := `{
	  "version": "t",
	  "categories": [{"key":"exploit","title":"x","default_tier":"roe"}],
	  "resources": [],
	  "plans": [{"id":"p","title":"p","phases":[{"key":"a","title":"a","gate":"scope","resources":["ghost"]}]}]
	}`
	if _, err := Load(strings.NewReader(bad)); err == nil || !strings.Contains(err.Error(), "不存在的资源") {
		t.Fatalf("悬空引用应被拒绝，实际：%v", err)
	}
}

func TestValidateRejectsUnknownField(t *testing.T) {
	bad := `{"version":"t","categories":[],"typo_field":1}`
	if _, err := Load(strings.NewReader(bad)); err == nil {
		t.Fatal("未知字段应被拒绝（结构变更必须同步本包）")
	}
}

func TestSearchRanksExactIDFirst(t *testing.T) {
	c := mustDefault(t)
	got := c.Search(Query{Text: "mimikatz"})
	if len(got) == 0 || got[0].ID != "mimikatz" {
		t.Fatalf("精确 id 应排第一，实际首条：%+v", got)
	}
}

func TestSearchFilters(t *testing.T) {
	c := mustDefault(t)
	for _, r := range c.Search(Query{Category: "c2"}) {
		if r.Category != "c2" {
			t.Fatalf("category 过滤失效：%s", r.ID)
		}
	}
	for _, r := range c.Search(Query{Tier: "open", MaxNoise: 1}) {
		if r.Tier != TierOpen || r.Noise > 1 {
			t.Fatalf("tier/noise 过滤失效：%s", r.ID)
		}
	}
	if got := c.Search(Query{Kind: "binary"}); len(got) < 10 {
		t.Fatalf("binary 集成条目偏少：%d", len(got))
	}
	if got := c.Search(Query{Text: "mimikatz", Category: "c2"}); len(got) != 0 {
		t.Fatalf("组合过滤应无结果，实际 %d 条", len(got))
	}
}

func TestSearchDeterministic(t *testing.T) {
	c := mustDefault(t)
	a := c.Search(Query{Text: "隧道"})
	b := c.Search(Query{Text: "隧道"})
	if len(a) != len(b) {
		t.Fatalf("两次检索条数不同：%d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			t.Fatalf("第 %d 条不一致：%s vs %s", i, a[i].ID, b[i].ID)
		}
	}
}

func TestCompileAllPlans(t *testing.T) {
	c := mustDefault(t)
	for _, id := range c.PlanIDs() {
		p, err := c.CompilePlan(id)
		if err != nil {
			t.Fatalf("编译 %s: %v", id, err)
		}
		if len(p.Phases) == 0 || p.Steps() == 0 {
			t.Fatalf("%s 编译结果为空", id)
		}
		for _, ph := range p.Phases {
			if len(ph.Items) == 0 {
				t.Fatalf("%s/%s 没有资源", id, ph.Key)
			}
			if ph.Gate == "" {
				t.Fatalf("%s/%s 没有 gate", id, ph.Key)
			}
		}
		if p.Tier.Rank() == 0 {
			t.Fatalf("%s 的 tier 未计算", id)
		}
	}
}

func TestCompilePlanTierTakesHighest(t *testing.T) {
	c := mustDefault(t)
	web, err := c.CompilePlan("web-to-rce")
	if err != nil {
		t.Fatal(err)
	}
	if web.Tier != TierRoE {
		t.Fatalf("web-to-rce 应因 approval/scope 阶段升到 roe，实际 %s", web.Tier)
	}
	drill, err := c.CompilePlan("resilience-drill")
	if err != nil {
		t.Fatal(err)
	}
	if drill.Tier != TierLab {
		t.Fatalf("resilience-drill 的注入阶段是 lab，整体应为 lab，实际 %s", drill.Tier)
	}
}

func TestCompilePlanUnknownID(t *testing.T) {
	c := mustDefault(t)
	_, err := c.CompilePlan("nope")
	if err == nil || !strings.Contains(err.Error(), "没有能力链") {
		t.Fatalf("未知能力链应报错并列出可用项，实际：%v", err)
	}
}

func TestValidateAgainstManifest(t *testing.T) {
	c := mustDefault(t)
	probs := c.ValidateAgainst(nil, "")
	for _, p := range probs {
		if p.Severity == "error" {
			t.Fatalf("清单缺失时不应产生 error：%+v", p)
		}
	}
	// 只给一个工具：其余 binary 条目都应报 error。
	manifest := &tools.Manifest{Tools: []tools.Entry{{Name: "gogo"}}}
	probs = c.ValidateAgainst(manifest, "")
	errors := 0
	for _, p := range probs {
		if p.Severity == "error" {
			errors++
		}
	}
	if errors == 0 {
		t.Fatal("清单缺少多数工具时应报 error")
	}
	// 与清单自洽时不应有 error。
	full := &tools.Manifest{}
	for _, r := range c.Resources {
		if r.Integration.Kind == "binary" {
			full.Tools = append(full.Tools, tools.Entry{Name: r.Integration.Ref})
		}
	}
	for _, p := range c.ValidateAgainst(full, "") {
		if p.Severity == "error" {
			t.Fatalf("清单齐全时不应有 error：%+v", p)
		}
	}
}

func TestValidateAgainstSkills(t *testing.T) {
	c := mustDefault(t)
	dir := t.TempDir()
	var want []string
	for _, r := range c.Resources {
		if r.Integration.Kind == "skill" {
			want = append(want, r.Integration.Ref)
		}
	}
	if len(want) == 0 {
		t.Fatal("目录里应至少有一个 skill 集成条目")
	}
	probs := c.ValidateAgainst(&tools.Manifest{}, dir)
	warns := 0
	for _, p := range probs {
		if p.Scope == "skills" && p.Severity == "warn" {
			warns++
		}
	}
	if warns != len(want) {
		t.Fatalf("技能缺失告警数 = %d，期望 %d", warns, len(want))
	}
	for _, name := range want {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range c.ValidateAgainst(&tools.Manifest{}, dir) {
		if p.Scope == "skills" {
			t.Fatalf("技能齐全时不应再告警：%+v", p)
		}
	}
}

func TestExclusionsAreActionable(t *testing.T) {
	c := mustDefault(t)
	for _, ex := range c.Excluded {
		if strings.TrimSpace(ex.Substitute) == "" {
			t.Errorf("不收录条目 %q 缺少替代路径", ex.Item)
		}
		if strings.TrimSpace(ex.Reason) == "" {
			t.Errorf("不收录条目 %q 缺少原因", ex.Item)
		}
	}
}

func TestCatalogJSONRoundTrip(t *testing.T) {
	c := mustDefault(t)
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := Load(strings.NewReader(string(b)))
	if err != nil {
		t.Fatalf("回环解析失败：%v", err)
	}
	if len(c2.Resources) != len(c.Resources) {
		t.Fatalf("回环后资源数变化：%d vs %d", len(c2.Resources), len(c.Resources))
	}
}
