package server

import (
	"fmt"
	"sort"
	"strings"
)

// Steering sources, recorded for the operator-facing UI. The 0.6.0 engine keeps
// one FIFO of plain strings per intent, so the source is metadata only.
const (
	steerFromPlanner  = "planner"
	steerFromOperator = "operator"
)

// steerMsg is one queued course-correction plus who issued it.
type steerMsg struct {
	text string
	from string // steerFromPlanner | steerFromOperator
}

// SteerWorkFrom is SteerWork with an explicit source: the planner's steer_work
// tool (steerFromPlanner) or an operator typing into the task page
// (steerFromOperator). The run is not interrupted — the worker's next tool call
// is held and the message handed to the model so it re-plans.
func (e *Engine) SteerWorkFrom(intentID int64, msg, from string) error {
	if strings.TrimSpace(msg) == "" {
		return fmt.Errorf("steering message must not be empty")
	}
	if from != steerFromOperator {
		from = steerFromPlanner
	}
	if strings.TrimSpace(msg) == "" {
		return fmt.Errorf("steering message must not be empty")
	}
	e.workMu.Lock()
	running := e.work[intentID] != nil
	e.workMu.Unlock()
	if !running {
		return fmt.Errorf("intent %d currently has no running work (it may have finished or was never claimed)", intentID)
	}
	e.steerMu.Lock()
	e.steerBox[intentID] = append(e.steerBox[intentID], steerMsg{text: msg, from: from})
	e.steerMu.Unlock()
	return nil
}

// RunningIntentsForTask returns the intent ids currently executing for taskID,
// ascending. Operator messages target a task, so the broadcast set has to be
// resolved from live work rather than from the intent table (which also holds
// paused and open intents).
func (e *Engine) RunningIntentsForTask(taskID string) []int64 {
	e.workMu.Lock()
	defer e.workMu.Unlock()
	out := make([]int64, 0, len(e.work))
	for id, w := range e.work {
		if w != nil && w.taskID == taskID {
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// PendingSteers reports how many steering messages are still queued for an intent.
func (e *Engine) PendingSteers(intentID int64) int {
	e.steerMu.Lock()
	defer e.steerMu.Unlock()
	return len(e.steerBox[intentID])
}
