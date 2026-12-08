package server

import (
	"net/http"
	"strconv"
)

// pgTaskExperts lists the expert (triggered) conversation runs bound to a task.
// Status is synthesised here so the frontend only maps status to an icon:
//
//	busy in-process          → running
//	last message is a user   → pending (fired but produced nothing before a reload/restart/queue)
//	last message is an error → blocked
//	otherwise                → done
func (s *Server) pgTaskExperts(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, 400, "invalid task id")
		return
	}
	runs, err := pg.ListTaskExpertRuns(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(runs))
	s.chatMu.Lock()
	for _, run := range runs {
		status := "done"
		switch {
		case s.chatBusy[s.convBusyKey(run.ID)]:
			status = "running"
		case run.LastAt == nil || run.LastKind == "user":
			status = "pending"
		case run.LastError:
			status = "blocked"
		}
		out = append(out, map[string]any{
			"id":         run.ID,
			"agent_key":  run.AgentKey,
			"agent_name": run.AgentName,
			"title":      run.Title,
			"status":     status,
			"created_at": run.CreatedAt,
			"last_at":    run.LastAt,
		})
	}
	s.chatMu.Unlock()
	writeJSON(w, 200, map[string]any{"experts": out})
}
