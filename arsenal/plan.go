package arsenal

import (
	"fmt"
	"sort"
	"strings"
)

// ResolvedPhase 是编译后的阶段：模板字段 + 展开后的资源对象。
type ResolvedPhase struct {
	PhaseSpec
	Items []Resource `json:"items"`
}

// Plan 是编译后的能力链：阶段顺序固定，档位取所有资源与 gate 的最高要求。
type Plan struct {
	PlanSpec
	Tier   Tier            `json:"tier"`
	Gates  []string        `json:"gates"`
	Phases []ResolvedPhase `json:"phases"`
}

// PlanSummary 是能力链的列表视图（CLI `artex arsenal` 概览用）。
type PlanSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Tier      Tier   `json:"tier"`
	Phases    int    `json:"phases"`
	Resources int    `json:"resources"`
}

// CompilePlan 按 id 编译能力链。阶段顺序即 JSON 中的顺序（人工定序，不重排）；
// 每个阶段解析出资源对象，任一引用失效即返回错误。
func (c *Catalog) CompilePlan(id string) (*Plan, error) {
	var spec *PlanSpec
	for i := range c.Plans {
		if c.Plans[i].ID == id {
			spec = &c.Plans[i]
			break
		}
	}
	if spec == nil {
		return nil, fmt.Errorf("没有能力链 %q（可用：%s）", id, strings.Join(c.PlanIDs(), ", "))
	}
	p := &Plan{PlanSpec: *spec, Tier: TierOpen}
	gateSet := map[string]bool{}
	for _, ph := range spec.Phases {
		rp := ResolvedPhase{PhaseSpec: ph}
		for _, rid := range ph.Resources {
			r, ok := c.Resource(rid)
			if !ok {
				return nil, fmt.Errorf("能力链 %s/%s 引用了不存在的资源 %q", id, ph.Key, rid)
			}
			rp.Items = append(rp.Items, r)
			if r.Tier.Rank() > p.Tier.Rank() {
				p.Tier = r.Tier
			}
		}
		if floor := gateFloor(ph.Gate); floor.Rank() > p.Tier.Rank() {
			p.Tier = floor
		}
		if !gateSet[ph.Gate] {
			gateSet[ph.Gate] = true
			p.Gates = append(p.Gates, ph.Gate)
		}
		p.Phases = append(p.Phases, rp)
	}
	return p, nil
}

// gateFloor 把 gate 折算成最低档位：需要作用域或审批的阶段本身就是目标侧动作。
func gateFloor(gate string) Tier {
	switch gate {
	case "scope", "approval":
		return TierRoE
	case "lab":
		return TierLab
	}
	return TierOpen
}

// PlanIDs 返回全部能力链 id（按声明顺序）。
func (c *Catalog) PlanIDs() []string {
	out := make([]string, 0, len(c.Plans))
	for _, p := range c.Plans {
		out = append(out, p.ID)
	}
	return out
}

// PlanSummaries 返回列表视图，按 id 排序。
func (c *Catalog) PlanSummaries() []PlanSummary {
	out := make([]PlanSummary, 0, len(c.Plans))
	for _, p := range c.Plans {
		ps, err := c.CompilePlan(p.ID)
		if err != nil {
			continue
		}
		n := 0
		for _, ph := range ps.Phases {
			n += len(ph.Items)
		}
		out = append(out, PlanSummary{
			ID: p.ID, Title: p.Title, Category: p.Category,
			Tier: ps.Tier, Phases: len(ps.Phases), Resources: n,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Steps 返回能力链的资源条目总数。
func (p *Plan) Steps() int {
	n := 0
	for _, ph := range p.Phases {
		n += len(ph.Items)
	}
	return n
}
