package arsenal

import (
	"sort"
	"strings"
)

// Query 是目录检索条件。零值字段一律表示不过滤；Limit=0 表示不限条数。
type Query struct {
	Text     string // 匹配 id / 名称 / 子类 / 摘要 / 上游地址 / ATT&CK 编号
	Category string // 精确匹配分类 key
	Tier     string // 精确匹配档位（open/lab/roe）
	Side     string // 精确匹配 operator/target/both
	Platform string // 精确匹配平台
	Kind     string // 精确匹配集成方式
	MaxNoise int    // 噪声上限（0=不限）
	Limit    int    // 返回条数上限（0=不限）
}

// Search 按条件过滤并排序。排序规则：匹配分高者在前，同分按噪声升序，再按 id 升序，
// 保证同一输入在任何机器上输出一致（CLI 与测试都依赖这一点）。
func (c *Catalog) Search(q Query) []Resource {
	text := strings.ToLower(strings.TrimSpace(q.Text))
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
	Excluded   int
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
		Excluded:   len(c.Excluded),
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
