package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/Autumn-27/artex/readiness"
)

// systemReadiness reports the shared deployment diagnostics to a signed-in
// operator. It is read-only: no target traffic, model calls or secret values.
func (s *Server) systemReadiness(w http.ResponseWriter, r *http.Request) {
	opts := readiness.Options{
		DataDir:  s.dataDir,
		SkillDir: s.skillDir,
		DBPing: func(context.Context) (int, error) {
			if s.m == nil || s.m.pg == nil {
				return 0, errors.New("PostgreSQL is not configured")
			}
			profiles, err := s.m.pg.ListProfiles()
			if err != nil {
				return 0, err
			}
			return len(profiles), nil
		},
	}
	report := readiness.Collect(r.Context(), opts)
	code := http.StatusOK
	if !report.Ready {
		code = http.StatusServiceUnavailable
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, code, report)
}
