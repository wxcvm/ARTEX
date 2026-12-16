package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Autumn-27/artex/arsenal"
	actool "github.com/Autumn-27/norma/tool"
)

// arsenal_search 把军火库目录（arsenal/catalog.json）接进规划与执行：模型在决定
// 「这一步用什么」之前先查目录，比凭记忆点工具名更可靠——尤其是档位（open/lab/roe）
// 与噪声，后者直接决定这一步会不会把目标打醒。
//
// 只读、无副作用：目录内嵌在二进制里，不查 DB、不碰目标。plan 参数可以展开一条
// 能力链模板（阶段 + gate + 退出条件），用于「从入口到落点」的整体排序。
func (t *ToolSet) arsenalSearch() actool.CoreTool {
	return readTool("arsenal_search",
		"Query the ARTEX arsenal catalog: the capability index of tools/skills this platform knows how to drive. "+
			"Each entry carries tier (open=read-only, lab=isolated lab only, roe=target-side action under scope+RoE), "+
			"noise 0-5 (how loudly it hits the target), side (operator/target/both) and integration (binary/skill/builtin/external/manual). "+
			"Optional coverage metadata exposes covers (capabilities), requires (prerequisites), observables (detectable signals) and falsifiers (evidence against). "+
			"Use it before picking a tool for an intent, when choosing between a loud and a quiet path, or to check what a step requires. "+
			"Pass plan=<id> to expand a capability chain (phases, gates, exit criteria) instead of listing resources. Read-only.",
		obj(map[string]any{
			"query":      str("optional keyword over id/name/subcategory/summary/coverage metadata/upstream"),
			"capability": str("optional case-insensitive filter over covers (capability coverage)"),
			"requires":   str("optional case-insensitive filter over requires (prerequisites)"),
			"observable": str("optional case-insensitive filter over observables (detectable signals)"),
			"falsifier":  str("optional case-insensitive filter over falsifiers (evidence against)"),
			"category":   str("optional category key: exploit|evasion|implant|credential|persistence|c2|automate|covert|exposure|resilience"),
			"tier":       str("optional tier filter: open|lab|roe"),
			"kind":       str("optional integration filter: binary|skill|builtin|external|manual"),
			"max_noise":  intp("optional noise ceiling 0-5 (prefer low-noise paths when the target is watched)"),
			"limit":      intp("max results, default 15, capped at 60"),
			"plan":       str("optional capability chain id to expand instead of searching (e.g. web-to-rce)"),
		}),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Query      string `json:"query"`
				Capability string `json:"capability"`
				Requires   string `json:"requires"`
				Observable string `json:"observable"`
				Falsifier  string `json:"falsifier"`
				Category   string `json:"category"`
				Tier       string `json:"tier"`
				Kind       string `json:"kind"`
				MaxNoise   int    `json:"max_noise"`
				Limit      int    `json:"limit"`
				Plan       string `json:"plan"`
			}
			if len(in) > 0 {
				if err := json.Unmarshal(in, &a); err != nil {
					return actool.Errorf(fmt.Sprintf("invalid input: %v", err)), nil
				}
			}
			cat, err := arsenal.Default()
			if err != nil {
				return actool.Errorf(fmt.Sprintf("arsenal catalog unavailable: %v", err)), nil
			}
			if a.Plan != "" {
				p, perr := cat.CompilePlan(a.Plan)
				if perr != nil {
					return actool.Errorf(fmt.Sprintf("%v", perr)), nil
				}
				return jsonResult(p)
			}
			limit := a.Limit
			if limit <= 0 {
				limit = 15
			}
			if limit > 60 {
				limit = 60
			}
			res := cat.Search(arsenal.Query{
				Text: a.Query, Capability: a.Capability, Requires: a.Requires,
				Observable: a.Observable, Falsifier: a.Falsifier,
				Category: a.Category, Tier: a.Tier, Kind: a.Kind,
				MaxNoise: a.MaxNoise, Limit: limit,
			})
			out := make([]arsenalRow, 0, len(res))
			for _, r := range res {
				out = append(out, arsenalRow{
					ID: r.ID, Name: r.Name, Category: r.Category, Tier: string(r.Tier),
					Noise: r.Noise, Side: r.Side, Kind: r.Integration.Kind,
					Ref: r.Integration.Ref, Summary: r.Summary, HasUsage: len(r.Usage) > 0,
					Covers: r.Covers, Requires: r.Requires,
					Observables: r.Observables, Falsifiers: r.Falsifiers,
				})
			}
			combinedTier := arsenal.TierOpen
			for _, r := range res {
				if r.Tier.Rank() > combinedTier.Rank() {
					combinedTier = r.Tier
				}
			}
			note := fmt.Sprintf("%d of %d resources matched (limit %d)", len(out), len(cat.Resources), limit)
			if len(out) == 0 {
				note = "no match; call with a category key or a shorter keyword"
			}
			return jsonResult(map[string]any{
				"count": len(out), "max_tier": string(combinedTier), "note": note, "resources": out,
			})
		})
}

// arsenal_runbook 把选定的能力链渲染成「这一步敲什么」：每个阶段的资源带命令模板，
// 占位符用参数替换，没给的值原样保留并列入 missing。模型据此执行，而不是凭记忆编参数。
func (t *ToolSet) arsenalRunbook() actool.CoreTool {
	return readTool("arsenal_runbook",
		"Render a capability-chain runbook: ordered phases with gate/tier, per-resource command lines ({{placeholders}} filled from the arguments), "+
			"exit criteria, and the values still missing. Use it after arsenal_search picked a plan, so each step runs the documented command "+
			"instead of an invented one. Read-only.",
		obj(map[string]any{
			"plan":   str("capability chain id, e.g. web-to-rce (see arsenal_search plan=...)"),
			"target": str("optional target host/URL; replaces {{target}}"),
			"lhost":  str("optional operator address; replaces {{lhost}}"),
			"vars": map[string]any{
				"type":                 "object",
				"description":          "optional extra placeholder values as a string map (url, out, domain, user, ...)",
				"additionalProperties": map[string]any{"type": "string"},
			},
		}, "plan"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Plan   string            `json:"plan"`
				Target string            `json:"target"`
				Lhost  string            `json:"lhost"`
				Vars   map[string]string `json:"vars"`
			}
			if len(in) > 0 {
				if err := json.Unmarshal(in, &a); err != nil {
					return actool.Errorf(fmt.Sprintf("invalid input: %v", err)), nil
				}
			}
			cat, err := arsenal.Default()
			if err != nil {
				return actool.Errorf(fmt.Sprintf("arsenal catalog unavailable: %v", err)), nil
			}
			vars := make(map[string]string, len(a.Vars)+2)
			for k, v := range a.Vars {
				vars[k] = v
			}
			if a.Target != "" {
				vars["target"] = a.Target
			}
			if a.Lhost != "" {
				vars["lhost"] = a.Lhost
			}
			rb, err := cat.Render(a.Plan, vars)
			if err != nil {
				return actool.Errorf(fmt.Sprintf("%v", err)), nil
			}
			return jsonResult(map[string]any{
				"plan": rb.PlanID, "tier": string(rb.Tier), "phases": rb.Phases,
				"preflight": rb.Preflight, "missing": rb.Missing,
				"note": fmt.Sprintf("%d steps; {{placeholders}} without a value stay literal and are listed in missing", rb.Steps()),
			})
		})
}

// arsenalRow 是给模型看的精简视图：只保留选型需要的字段，摘要压到一行。
type arsenalRow struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Tier        string   `json:"tier"`
	Noise       int      `json:"noise"`
	Side        string   `json:"side"`
	Kind        string   `json:"kind"`
	Ref         string   `json:"ref"`
	Summary     string   `json:"summary"`
	Covers      []string `json:"covers,omitempty"`
	Requires    []string `json:"requires,omitempty"`
	Observables []string `json:"observables,omitempty"`
	Falsifiers  []string `json:"falsifiers,omitempty"`
	// HasUsage 表示目录里有命令模板：为真时可以再用 arsenal_runbook 取可直接执行的命令行。
	HasUsage bool `json:"has_usage"`
}
