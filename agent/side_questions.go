package agent

import (
	"context"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/sidequestion"
	"github.com/Autumn-27/norma/agentcore"
)

// attachSideCapture installs the side-question (/btw) capture for this run. The
// parent scope must be exactly one of the two shapes the DB constraint
// side_question_sessions_check accepts:
//
//   - conversation (chat/expert session, RunInfo.SessionID = "conv-<id>") → only ConversationID;
//   - task (main-agent turn inside a task, worker intent) → only TaskID + ExplorationID (+IntentID).
//
// Writing both sets is rejected by the constraint; worse, the failed snapshot
// stays pending and is retried, continuously. Task fields still matter for a
// session run (tool-metering attribution), but that is RunInfo's job, not parent's.
func attachSideCapture(ctx context.Context, opts *agentcore.Options) context.Context {
	ri := RunInfoFrom(ctx)
	p := sidequestion.Parent{}
	if after, ok := strings.CutPrefix(ri.SessionID, "conv-"); ok {
		p.ConversationID, _ = strconv.ParseInt(after, 10, 64)
	} else {
		p.TaskID, p.ExplorationID, p.IntentID = ri.TaskID, ri.ExplorationID, ri.IntentID
	}
	if p.ConversationID == 0 && (p.TaskID == 0 || p.ExplorationID == 0) {
		return ctx
	}
	ctx, opts.Deps = sidequestion.Attach(ctx, p, opts.Deps, opts.Provider)
	return ctx
}
