package agent

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/goaltext"
	"github.com/Autumn-27/artex/kb"
	dskb "github.com/Autumn-27/artex/kbclient"
	actool "github.com/Autumn-27/norma/tool"
)

// Two knowledge stores, one read surface.
//
//   - knowledgeBase is this deployment's read-only knowledge.db (poc table):
//     curated PoCs, playbooks and negative results that ship with the product.
//     Opened mode=ro on purpose — ARTEX never writes into the source base.
//   - KB is the cross-target client (kbclient), the store kb_add writes to:
//     entries with a stable code, a polarity and a verified flag.
//
// kb_search merges both into one tiered list and names the origin on every hit;
// kb_get accepts either a numeric id (deployment) or a code/key (cross-target).
// A deployment with neither store behaves exactly as before: the tools are not
// registered at all.

var knowledgeBase *kb.KB

// Sources named on each hit.
const (
	kbSourceDeployment  = "deployment"
	kbSourceCrossTarget = "cross-target"
)

// SetKnowledge installs the deployment knowledge base (nil = disabled). Call it
// once at startup, before any task is created.
func SetKnowledge(k *kb.KB) { knowledgeBase = k }

// Knowledge returns the installed deployment handle (nil when the feature is off).
func Knowledge() *kb.KB { return knowledgeBase }

// kbTools returns the two knowledge tools, or nil when neither store is usable.
func kbTools() []actool.CoreTool {
	if knowledgeBase == nil && KB == nil {
		return nil
	}
	return []actool.CoreTool{kbSearchTool(), kbGetTool()}
}

// withKB appends the knowledge tools to a role's base list, together with the
// cross-target write/lookup tools. kb_add, cve_search and cve_match are
// registered unconditionally so they always appear in the tools table and can
// be bound per agent; each degrades with an explanatory error when its store
// is off.
func (t *ToolSet) withKB(tools []actool.CoreTool) []actool.CoreTool {
	out := append(tools, kbTools()...)
	return append(out, t.kbAdd(), t.cveSearch(), t.cveMatch())
}

// kbSearchTool searches both stores and returns one merged, tiered list.
func kbSearchTool() actool.CoreTool {
	return readTool("kb_search",
		"Search the knowledge base before hand-crafting a payload: past engagements with POCs, playbooks and negative results. Two stores are queried and merged — this deployment's curated base (source=deployment) and the cross-target base written by kb_add (source=cross-target). q takes a product name / component / CVE / technique keyword (Chinese or English). Returns compact hits (id, code, title, tier, source, snippet). tier=ammo is verified and directly reusable; tier=negative means that direction was already proven dead, so do not retry it. Read the full entry with kb_get(id) or kb_get(code). Read-only, no side effects.",
		obj(map[string]any{
			"q":     str("keywords: product / component / CVE / technique, e.g. '1panel 验证码绕过' or 'phpwind 写文件'"),
			"limit": intp("max hits to return, default 8, max 30"),
		}, "q"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Q     string `json:"q"`
				Limit int    `json:"limit"`
			}
			_ = json.Unmarshal(in, &a)
			q := strings.TrimSpace(a.Q)
			if q == "" {
				return actool.Errorf("q is required"), nil
			}
			if knowledgeBase == nil && KB == nil {
				return actool.Errorf("kb_search: no knowledge base is configured (knowledge_dir / ARTEX_KB_DIR)"), nil
			}
			limit := a.Limit
			if limit <= 0 {
				limit = 8
			}
			if limit > 30 {
				limit = 30
			}

			var (
				hits       []kb.Hit
				degraded   bool
				depCount   int
				crossCount int
				depErr     string
				crossErr   string
			)
			if knowledgeBase != nil {
				dep, deg, err := knowledgeBase.Search(q, limit)
				if err != nil {
					depErr = err.Error()
				} else {
					degraded = deg
					for i := range dep {
						dep[i].Source = kbSourceDeployment
					}
					hits = append(hits, dep...)
					depCount = len(dep)
				}
			}
			if KB != nil && len(hits) < limit {
				cross, err := crossTargetHits(q, limit-len(hits))
				if err != nil {
					crossErr = err.Error()
				} else {
					hits = append(hits, cross...)
					crossCount = len(cross)
				}
			}
			if len(hits) == 0 {
				if depErr != "" || crossErr != "" {
					return actool.Errorf("kb_search failed: " + strings.TrimSpace(depErr+" "+crossErr)), nil
				}
				return actool.Text("no matching knowledge entries"), nil
			}
			out := map[string]any{
				"hits":     hits,
				"count":    len(hits),
				"degraded": degraded,
				"sources": map[string]int{
					kbSourceDeployment:  depCount,
					kbSourceCrossTarget: crossCount,
				},
			}
			if depErr != "" || crossErr != "" {
				out["source_errors"] = strings.TrimSpace(depErr + " " + crossErr)
			}
			return jsonResult(out)
		})
}

// crossTargetHits runs the cross-target search and flattens its tiered buckets
// into the shared hit shape, actionability order: ammo, playbook, negative.
func crossTargetHits(q string, limit int) ([]kb.Hit, error) {
	res, err := KB.Search(dskb.SearchOptions{Query: q, Limit: limit, SearchContent: true})
	if err != nil {
		return nil, err
	}
	var out []kb.Hit
	add := func(entries []*dskb.Entry, tier string) {
		for _, e := range entries {
			if e == nil || len(out) >= limit {
				continue
			}
			out = append(out, crossTargetHit(e, tier))
		}
	}
	add(res.Ammo, "ammo")
	add(res.Playbook, "playbook")
	add(res.Negative, "negative")
	return out, nil
}

// crossTargetHit maps one cross-target entry to a hit. The snippet prefers the
// usage line (what a reuser actually needs) over the description.
func crossTargetHit(e *dskb.Entry, tier string) kb.Hit {
	snippet := strings.TrimSpace(e.Usage)
	if snippet == "" {
		snippet = strings.TrimSpace(e.Description)
	}
	return kb.Hit{
		ID:       e.ID,
		Code:     e.Code,
		Title:    e.Title,
		Category: e.Category,
		Kind:     e.Kind,
		Tags:     e.Tags,
		Tier:     tier,
		Verified: e.Verified,
		Snippet:  goaltext.Normalize(snippet),
		Source:   kbSourceCrossTarget,
		Polarity: e.Polarity,
	}
}

// kbGetTool reads one entry in full from either store: a numeric id addresses the
// deployment base, a code/key addresses the cross-target base.
func kbGetTool() actool.CoreTool {
	return readTool("kb_get",
		"Read one knowledge entry in full. Pass id for a hit with source=deployment, or code (or the hit's key) for source=cross-target; kb_search returns both. Targets are placeholders such as <target>. Cross-target reads record one reuse. Read-only.",
		obj(map[string]any{
			"id":   intp("entry id from a source=deployment hit"),
			"code": str("entry code from a source=cross-target hit (its stable slug)"),
		}),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				ID   int64  `json:"id"`
				Code string `json:"code"`
				Key  string `json:"key"` // accepted for callers that pass the hit's key
				Q    string `json:"q"`   // ignored; kept so a stray field cannot 500
			}
			_ = json.Unmarshal(in, &a)
			key := strings.TrimSpace(a.Code)
			if key == "" {
				key = strings.TrimSpace(a.Key)
			}
			switch {
			case key != "" && KB != nil:
				return crossTargetGet(ctx, key)
			case a.ID > 0 && knowledgeBase != nil:
				e, err := knowledgeBase.Get(a.ID)
				if err != nil {
					return actool.Errorf("kb_get: " + err.Error()), nil
				}
				if e != nil {
					e.Content = goaltext.Normalize(e.Content)
					return jsonResult(e)
				}
				// A numeric id can also address the cross-target store.
				if KB != nil {
					return crossTargetGet(ctx, strconv.FormatInt(a.ID, 10))
				}
				return actool.Errorf("no knowledge entry with that id"), nil
			case a.ID > 0 && KB != nil:
				return crossTargetGet(ctx, strconv.FormatInt(a.ID, 10))
			case key != "" && KB == nil:
				return actool.Errorf("kb_get: the cross-target knowledge base is not configured (knowledge_dir / ARTEX_KB_DIR)"), nil
			}
			return actool.Errorf("id or code is required (take it from kb_search)"), nil
		})
}

// crossTargetGet reads one cross-target entry and records the reuse. Bodies go
// through goaltext.Normalize on the way out: the store holds real historical
// offensive text, and letting it reach the model verbatim burns the run on a
// refusal. The stored original is untouched — the UI and exports stay literal.
func crossTargetGet(ctx context.Context, key string) (actool.Result, error) {
	e, err := KB.Get(key, dskb.GetOptions{CountReuse: true, UsedOn: kbUsedOn(ctx)})
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	if e == nil {
		return actool.Errorf("no knowledge entry with that code"), nil
	}
	return jsonResult(map[string]any{
		"id": e.ID, "code": e.Code,
		"title": goaltext.Normalize(e.Title),
		"kind":  e.Kind, "category": e.Category, "polarity": e.Polarity,
		"cve": e.CVE, "component": e.Component, "severity": e.Severity, "language": e.Language,
		"description":    goaltext.Normalize(e.Description),
		"usage":          goaltext.Normalize(e.Usage),
		"verified":       e.Verified,
		"verified_note":  goaltext.Normalize(e.VerifiedNote),
		"hit_count":      e.HitCount,
		"engagement":     firstNonEmptyStr(e.EngagementName, e.EngagementID),
		"asset_target":   e.AssetTarget,
		"tags":           e.Tags,
		"path":           e.Path,
		"content":        goaltext.Normalize(e.Content),
		"source":         kbSourceCrossTarget,
		"reuse_recorded": true,
		"note":           "已记一次复用；本条目若对本次任务有效，基于它改用（改参数/换目标）而不是重新手搓。",
	})
}
