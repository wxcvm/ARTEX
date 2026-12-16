package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/llmrec"
	actool "github.com/Autumn-27/norma/tool"
)

type journaledTool struct {
	actool.CoreTool
	pg       *db.DB
	fallback agent.RunInfo
	agentKey string
}

// AcceptsRawInput forwards the wrapped tool's harness schema opt-out.
func (t *journaledTool) AcceptsRawInput() bool {
	r, ok := t.CoreTool.(interface{ AcceptsRawInput() bool })
	return ok && r.AcceptsRawInput()
}

func journalTaskTools(tools []actool.CoreTool, pg *db.DB, fallback agent.RunInfo, agentKey string) []actool.CoreTool {
	if len(tools) == 0 || pg == nil {
		return tools
	}
	out := make([]actool.CoreTool, len(tools))
	for i, tool := range tools {
		if _, alreadyWrapped := tool.(*journaledTool); alreadyWrapped {
			out[i] = tool
			continue
		}
		out[i] = &journaledTool{CoreTool: tool, pg: pg, fallback: fallback, agentKey: agentKey}
	}
	return out
}

func (t *journaledTool) Call(ctx context.Context, input json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	ri := agent.RunInfoFrom(ctx)
	if ri.TaskID == 0 {
		ri = t.fallback
	} else {
		if ri.SessionID == "" {
			ri.SessionID = t.fallback.SessionID
		}
	}
	if ri.TaskID <= 0 || t.pg == nil || t.CoreTool.IsReadOnly(input) {
		return t.CoreTool.Call(ctx, input, tc)
	}
	owner, ok := llmrec.TaskOwnerFrom(ctx)
	if !ok || owner.TaskID != ri.TaskID {
		return actool.Result{}, fmt.Errorf("durable tool execution owner is unavailable for task %d", ri.TaskID)
	}
	if tc == nil || tc.ToolUseID == "" {
		return actool.Result{}, fmt.Errorf("durable tool execution requires the provider tool_use_id")
	}
	if ri.SessionID == "" {
		// The planner and main-agent lanes do not carry a transcript session id,
		// but their mutating tools are journaled under the same task owner. Use a
		// stable lane key so retries of one tool_use_id remain idempotent.
		ri.SessionID = fmt.Sprintf("task-%d-%s", ri.TaskID, t.agentKey)
	}
	sum := sha256.Sum256(append(append([]byte(t.Name()), 0), input...))
	req := db.ToolExecutionRequest{
		TaskID: owner.TaskID, RunID: owner.RunID, OwnerEpoch: owner.Epoch,
		IntentID: ri.IntentID, SessionID: ri.SessionID, ToolUseID: tc.ToolUseID,
		ToolKey: t.Name(), AgentKey: t.agentKey, InputHash: hex.EncodeToString(sum[:]),
	}
	cached, replay, err := t.pg.BeginToolExecution(req)
	if err != nil {
		return actool.Result{}, fmt.Errorf("durable tool execution blocked: %w", err)
	}
	if replay {
		var result actool.Result
		if err := json.Unmarshal(cached, &result); err != nil {
			return actool.Result{}, fmt.Errorf("decode stored tool result for %s: %w", t.Name(), err)
		}
		return result, nil
	}

	ctx = llmrec.WithToolUseID(ctx, tc.ToolUseID)
	result, callErr := t.CoreTool.Call(ctx, input, tc)
	if callErr != nil {
		_ = t.pg.MarkToolExecutionUnknown(req, "tool returned an error; side-effect outcome is not confirmed")
		return result, callErr
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		_ = t.pg.MarkToolExecutionUnknown(req, "tool result could not be serialized after execution")
		return actool.Result{}, fmt.Errorf("serialize tool result for %s: %w", t.Name(), err)
	}
	if err := t.pg.CompleteToolExecution(req, encoded); err != nil {
		_ = t.pg.MarkToolExecutionUnknown(req, "tool completed but its result could not be durably committed")
		return actool.Result{}, fmt.Errorf("persist completed tool result for %s: %w", t.Name(), err)
	}
	return result, nil
}
