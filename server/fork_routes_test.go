package server

import (
	"testing"

	"github.com/Autumn-27/artex/server/perm"
)

// Every fork feature page must stay backed by authenticated routes. These
// patterns were lost during an upstream sync; GET /api/webshell answering 404
// while the shell handlers still existed is the regression this test prevents.
func TestForkRoutesRegistered(t *testing.T) {
	s := &Server{}
	mux := s.apiRoutes()
	want := []string{
		"GET /api/webshell", "POST /api/webshell", "PATCH /api/webshell/{id}",
		"DELETE /api/webshell/{id}", "POST /api/webshell/{id}/test",
		"POST /api/webshell/{id}/chat", "GET /api/webshell/{id}/history",
		"DELETE /api/webshell/{id}/history", "POST /api/webshell/{id}/register-asset",
		"GET /api/sessions", "GET /api/sessions/{id}", "POST /api/sessions/{id}/exec",
		"POST /api/sessions/{id}/eval", "POST /api/sessions/{id}/fileop",
		"POST /api/sessions/{id}/probe", "POST /api/sessions/{id}/list",
		"POST /api/sessions/{id}/read", "POST /api/sessions/{id}/write",
		"GET /api/sessions/{id}/download", "DELETE /api/sessions/{id}",
		"POST /api/sessions/{id}/handoff", "GET /api/tunnels",
		"POST /api/tunnels/{id}/teardown", "GET /api/credentials",
		"GET /api/intranet/topology",
		"GET /api/c2/listeners", "POST /api/c2/listeners",
		"POST /api/c2/listeners/{id}/start", "POST /api/c2/listeners/{id}/stop",
		"DELETE /api/c2/listeners/{id}", "GET /api/c2/listeners/{id}/payload",
		"GET /api/c2/sessions", "DELETE /api/c2/sessions/{id}",
		"POST /api/c2/sessions/{id}/tasks", "POST /api/c2/sessions/{id}/chat",
		"GET /api/c2/sessions/{id}/files", "GET /api/c2/tasks",
		"POST /api/c2/tasks/{id}/cancel", "GET /api/c2/events",
		"POST /api/stage", "GET /api/stage", "DELETE /api/stage/{token}",
		"GET /api/armor/status", "GET /api/armor/presets", "POST /api/armor/presets",
		"PUT /api/armor/presets/{id}", "DELETE /api/armor/presets/{id}",
		"GET /api/egress/proxies", "POST /api/egress/proxies",
		"PUT /api/egress/proxies/{id}", "DELETE /api/egress/proxies/{id}",
		"POST /api/egress/proxies/{id}/activate", "POST /api/settings/proxy/test",
		"GET /api/vps", "POST /api/vps", "PATCH /api/vps/{id}",
		"DELETE /api/vps/{id}", "POST /api/vps/{id}/check",
		"GET /api/kb/status", "GET /api/kb/search", "GET /api/kb/entry",
		"POST /api/kb/entry", "GET /api/kb/export", "POST /api/kb/import",
		"GET /api/cve/status", "GET /api/cve/search", "POST /api/cve/match", "POST /api/cve/sync",
		"POST /api/cve/sync/stop", "GET /api/cve/sync", "GET /api/cve/autosync",
		"POST /api/cve/autosync", "GET /api/maintenance/cleanup",
		"POST /api/maintenance/cleanup", "GET /api/sidebar-status",
		"GET /api/system/resources", "GET /api/system/readiness", "DELETE /api/logs", "DELETE /api/intercept/history",
		"GET /api/ip-proxy-pool/state", "POST /api/ip-proxy-pool/fetch", "POST /api/ip-proxy-pool/gateway",
		"POST /api/ip-proxy-pool/gateway/refresh", "POST /api/ip-proxy-pool/rotate",
		"POST /api/ip-proxy-pool/static", "POST /api/ip-proxy-pool/test",
		"POST /api/ip-proxy-pool/enable", "POST /api/ip-proxy-pool/disable",
		"POST /api/ip-proxy-pool/switch", "POST /api/ip-proxy-pool/autoswitch",
		"POST /api/ip-proxy-pool/gateway/rotate-sid",
	}
	for _, pattern := range want {
		p, ok := mux.perms[pattern]
		if !ok {
			t.Errorf("route %q is not registered", pattern)
			continue
		}
		if p != perm.Authenticated {
			t.Errorf("route %q permission = %v, want Authenticated", pattern, p)
		}
	}
}
