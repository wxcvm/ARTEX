package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// confirmFact upgrades an inferred fact to confirmed. Only call it after the
// conclusion has been re-tested with a mature tool or direct evidence — e.g. a
// negative conclusion record_fact downgraded is later settled with nmap/nc.
func (t *ToolSet) confirmFact() actool.CoreTool {
	return t.writeExpTool("confirm_fact",
		"Upgrade an inferred fact to confirmed. Only call this once the conclusion has been verified with a mature tool or direct evidence — for example a negative conclusion that record_fact downgraded automatically, re-tested with nmap/nc. Input: fact_id (the fact node id from graph_overview/list_facts in this task).",
		obj(map[string]any{
			"fact_id": idp("fact node id to upgrade to confirmed (must belong to this task)"),
		}, "fact_id"),
		func(_ context.Context, in json.RawMessage) (actool.Result, error) {
			if t.ts == nil {
				return actool.Errorf("confirm_fact unavailable: ExplorationStore not initialised"), nil
			}
			var a struct {
				FactID json.RawMessage `json:"fact_id"`
			}
			_ = json.Unmarshal(in, &a)
			id := pid(a.FactID)
			if id <= 0 {
				return actool.Errorf("fact_id 必填"), nil
			}
			node, err := t.ts.GetNode(id)
			if err != nil || node == nil || node.Kind != db.KindFact {
				return actool.Errorf("fact_id 必须是本任务的事实节点（关联任务的节点只读）"), nil
			}
			var p map[string]any
			_ = json.Unmarshal(node.Payload, &p)
			if prev, _ := p["confidence"].(string); prev == FactConfidenceConfirmed {
				return actool.Text(fmt.Sprintf("事实 %d 已是 confirmed，无需重复确认", id)), nil
			}
			if err := t.ts.ConfirmFact(id, t.worker); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if t.notify != nil {
				t.notify() // an inferred fact just became solid; the planner may re-plan
			}
			return actool.Text(fmt.Sprintf("事实 %d 已升级为 confirmed（确认人 %s）", id, t.worker)), nil
		})
}
