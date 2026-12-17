package server

import "net/http"

// One-click auto-allow API (「一键放行」). The frontend already called
// /api/guard/auto-allow, but no handler was registered, so the switch returned
// 404 and operators had to babysit every ask approval.
func (s *Server) guardAutoAllow(w http.ResponseWriter, r *http.Request) {
	if s.m == nil || s.m.interceptor == nil {
		writeErr(w, 503, "guard interceptor unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, s.m.interceptor.AutoAllowStatus())
	case http.MethodPut:
		var body struct {
			Enabled bool `json:"enabled"`
			Hours   int  `json:"hours"`
		}
		if err := decode(w, r, &body); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if err := s.m.interceptor.SetAutoAllow(body.Enabled, body.Hours); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, s.m.interceptor.AutoAllowStatus())
	default:
		writeErr(w, 405, "method not allowed")
	}
}
