package arsenal

import (
	"sort"
	"strings"
)

// Query 是目录检索条件。零值字段一律表示不过滤；Limit=0 表示不限条数。
type Query struct {
	Text       string // 匹配 id / 名称 / 子类 / 摘要 / 覆盖元数据 / 上游地址 / ATT&CK 编号
	Capability string // 匹配 covers（不区分大小写的子串；空=不过滤）
	Requires   string // 匹配 requires（同上）
	Observable string // 匹配 observables（同上）
	Falsifier  string // 匹配 falsifiers（同上）
	Category   string // 精确匹配分类 key
	Tier       string // 精确匹配档位（open/lab/roe）
	Side       string // 精确匹配 operator/target/both
	Platform   string // 精确匹配平台
	Kind       string // 精确匹配集成方式
	MaxNoise   int    // 噪声上限（0=不限）
	Limit      int    // 返回条数上限（0=不限）
}

// Search 按条件过滤并排序。排序规则：匹配分高者在前，同分按噪声升序，再按 id 升序，
// 保证同一输入在任何机器上输出一致（CLI 与测试都依赖这一点）。
func (c *Catalog) Search(q Query) []Resource {
	text := strings.ToLower(strings.TrimSpace(q.Text))
	capability := strings.ToLower(strings.TrimSpace(q.Capability))
	requires := strings.ToLower(strings.TrimSpace(q.Requires))
	observable := strings.ToLower(strings.TrimSpace(q.Observable))
	falsifier := strings.ToLower(strings.TrimSpace(q.Falsifier))
	type hit struct {
		r     Resource
		score int
	}
	hits := make([]hit, 0, len(c.Resources))
	for _, r := range c.Resources {
		if q.Category != "" && r.Category != q.Category {
			continue
		}
		if q.Tier != "" && string(r.Tier) != q.Tier {
			continue
		}
		if q.Side != "" && r.Side != q.Side {
			continue
		}
		if q.Platform != "" && r.Platform != q.Platform {
			continue
		}
		if q.Kind != "" && r.Integration.Kind != q.Kind {
			continue
		}
		if q.MaxNoise > 0 && r.Noise > q.MaxNoise {
			continue
		}
		if !fieldContainsFold(r.Covers, capability) ||
			!fieldContainsFold(r.Requires, requires) ||
			!fieldContainsFold(r.Observables, observable) ||
			!fieldContainsFold(r.Falsifiers, falsifier) {
			continue
		}
		s := score(r, text)
		if text != "" && s == 0 {
			continue
		}
		hits = append(hits, hit{r, s})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		if hits[i].r.Noise != hits[j].r.Noise {
			return hits[i].r.Noise < hits[j].r.Noise
		}
		return hits[i].r.ID < hits[j].r.ID
	})
	out := make([]Resource, 0, len(hits))
	for i, h := range hits {
		if q.Limit > 0 && i >= q.Limit {
			break
		}
		out = append(out, h.r)
	}
	return out
}

// fieldContainsFold 报告 values 中是否有条目包含已小写化的 needle；空 needle 视为不筛。
func fieldContainsFold(values []string, needle string) bool {
	if needle == "" {
		return true
	}
	for _, v := range values {
		if strings.Contains(strings.ToLower(v), needle) {
			return true
		}
	}
	return false
}

// MatchCapabilities 按覆盖需求检索资源：need 中每项在 covers 上做不区分大小写的
// 子串匹配，空项与重复项忽略；至少满足一项才返回。命中需求数多者在前，同分按
// 噪声升序、id 升序。maxNoise<=0 表示不限噪声；need 为空时返回 nil。
func (c *Catalog) MatchCapabilities(need []string, maxNoise int) []Resource {
	seen := make(map[string]bool, len(need))
	needs := make([]string, 0, len(need))
	for _, n := range need {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		needs = append(needs, n)
	}
	if len(needs) == 0 {
		return nil
	}
	type hit struct {
		r       Resource
		matched int
	}
	hits := make([]hit, 0, len(c.Resources))
	for _, r := range c.Resources {
		if maxNoise > 0 && r.Noise > maxNoise {
			continue
		}
		matched := 0
		for _, n := range needs {
			if fieldContainsFold(r.Covers, n) {
				matched++
			}
		}
		if matched > 0 {
			hits = append(hits, hit{r: r, matched: matched})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].matched != hits[j].matched {
			return hits[i].matched > hits[j].matched
		}
		if hits[i].r.Noise != hits[j].r.Noise {
			return hits[i].r.Noise < hits[j].r.Noise
		}
		return hits[i].r.ID < hits[j].r.ID
	})
	out := make([]Resource, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.r)
	}
	return out
}

// score 给一条资源打匹配分；text 为空时统一给 1（纯过滤模式）。
func score(r Resource, text string) int {
	if text == "" {
		return 1
	}
	id := strings.ToLower(r.ID)
	name := strings.ToLower(r.Name)
	sub := strings.ToLower(r.Subcategory)
	sum := strings.ToLower(r.Summary)
	switch {
	case id == text:
		return 1000
	case name == text:
		return 900
	case strings.HasPrefix(id, text):
		return 700
	case strings.Contains(name, text):
		return 500
	case strings.Contains(id, text):
		return 400
	case strings.Contains(sub, text):
		return 300
	case fieldContainsFold(r.Covers, text):
		return 260
	case fieldContainsFold(r.Requires, text):
		return 240
	case fieldContainsFold(r.Observables, text):
		return 230
	case fieldContainsFold(r.Falsifiers, text):
		return 220
	case strings.Contains(sum, text):
		return 200
	case strings.Contains(strings.ToLower(r.Upstream), text):
		return 100
	}
	for _, a := range r.ATT {
		if strings.Contains(strings.ToLower(a), text) {
			return 150
		}
	}
	return 0
}

// Stats 是目录的聚合统计。
type Stats struct {
	Resources  int
	Plans      int
	Categories int
	ByCategory map[string]int
	ByTier     map[string]int
	ByKind     map[string]int
}

// Stats 统计目录分布，供 CLI 概览与 doctor 使用。
func (c *Catalog) Stats() Stats {
	s := Stats{
		Resources:  len(c.Resources),
		Plans:      len(c.Plans),
		Categories: len(c.Categories),
		ByCategory: map[string]int{},
		ByTier:     map[string]int{},
		ByKind:     map[string]int{},
	}
	for _, r := range c.Resources {
		s.ByCategory[r.Category]++
		s.ByTier[string(r.Tier)]++
		s.ByKind[r.Integration.Kind]++
	}
	return s
}

// ByNoise 返回噪声不超过 max 的资源（CLI 的「低噪声优先」视图）。
func (c *Catalog) ByNoise(max int) []Resource {
	return c.Search(Query{MaxNoise: max})
}
