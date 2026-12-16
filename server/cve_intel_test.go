package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/agent"
	kb "github.com/Autumn-27/artex/kbclient"
	"github.com/Autumn-27/artex/server/perm"
)

const serverCVEKEV = `{
  "catalogVersion":"2025.01.01",
  "dateReleased":"2025-01-01T00:00:00Z",
  "vulnerabilities":[
    {"cveID":"CVE-2024-3400","vendorProject":"Acme","product":"widget","vulnerabilityName":"Widget RCE","dateAdded":"2024-01-01","shortDescription":"widget","requiredAction":"patch","dueDate":"2024-02-01","knownRansomwareCampaignUse":"Known","notes":"","cwes":["CWE-78"]}
  ]
}`

const serverCVEEPSS = `#model_version:v2025.01.01,score_date:2025-01-02T00:00:00+0000
cve,epss,percentile
CVE-2024-3400,0.91,0.99
`

const serverCVEOSV = `{"id":"GHSA-widget-cve","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-3400"],"affected":[{"package":{"ecosystem":"npm","name":"widget"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}
{"id":"GHSA-other-cve","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-6001"],"affected":[{"package":{"ecosystem":"npm","name":"other"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"1.0.0"}]}]}]}
`

func withServerCVEClient(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	dbPath := filepath.Join(dir, "cve.db")
	if _, err := kb.ImportIntelFeeds(context.Background(), dbPath,
		kb.IntelFeedFile{Source: "kev", Path: write("kev.json", serverCVEKEV)},
		kb.IntelFeedFile{Source: "epss", Path: write("epss.csv", serverCVEEPSS)},
		kb.IntelFeedFile{Source: "osv", Path: write("osv.jsonl", serverCVEOSV)},
	); err != nil {
		t.Fatalf("import server CVE fixture: %v", err)
	}
	c, err := kb.OpenCVE(dbPath)
	if err != nil || c == nil {
		t.Fatalf("OpenCVE: %v %v", c, err)
	}
	old := agent.CVE
	agent.CVE = c
	t.Cleanup(func() {
		agent.CVE = old
		_ = c.Close()
	})
}

func TestCVEMatchRoutePermissionAndHandler(t *testing.T) {
	withServerCVEClient(t)
	t.Setenv("ARTEX_PRIVACY_BRIDGE_TOKEN", "")
	t.Setenv("ARTEX_PRIVACY_OVERVIEW_TOKEN", "")
	t.Setenv("ARTEX_PURGE_INTEL_TOKEN", "")
	s := &Server{jwtKey: []byte("01234567890123456789012345678901")}

	// The real route table records the new endpoint as Authenticated.
	allRoutes := s.apiRoutes()
	if p, ok := allRoutes.perms["POST /api/cve/match"]; !ok || p != perm.Authenticated {
		t.Fatalf("POST /api/cve/match permission = %v (registered=%v), want Authenticated", p, ok)
	}

	mux := newAPIMux()
	s.handleAuth(mux, "POST /api/cve/match", s.cveMatch)
	guarded := s.requireAuth(s.requirePerm(mux))
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body, bearer string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		guarded.ServeHTTP(rec, req)
		return rec
	}
	valid := `{"package":"widget","ecosystem":"npm","version":"1.5.0"}`

	// Authentication is enforced before the handler.
	if rec := do("POST", "/api/cve/match", valid, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST /api/cve/match = %d, want 401; body=%s", rec.Code, rec.Body.String())
	}
	if rec := do("POST", "/api/cve/match", valid, "wrong-token"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad bearer POST /api/cve/match = %d, want 401", rec.Code)
	}

	// Authenticated handler returns the shared query result with advisory-only
	// status and source membership provenance.
	rec := do("POST", "/api/cve/match", valid, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated POST /api/cve/match = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" && got != "" {
		// writeJSON is not expected to add cache headers; just ensure no weird error.
		t.Logf("Cache-Control=%q", got)
	}
	var payload struct {
		Count    int                   `json:"count"`
		Matches  []kb.IntelMatchResult `json:"matches"`
		ReadOnly bool                  `json:"read_only"`
		Note     string                `json:"note"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode match response: %v body=%s", err, rec.Body.String())
	}
	if payload.Count != 1 || len(payload.Matches) != 1 || !payload.ReadOnly {
		t.Fatalf("unexpected match response: %+v", payload)
	}
	m := payload.Matches[0]
	if m.CVE != "CVE-2024-3400" || m.Status != kb.IntelStatusCandidate || !m.KnownExploited || m.Score != 0.91 || m.Percentile != 0.99 {
		t.Fatalf("unexpected match: %+v", m)
	}
	if !strings.Contains(strings.ToLower(payload.Note), "never confirm") || strings.Contains(strings.ToLower(m.Status), "confirmed") {
		t.Fatalf("response suggested finding confirmation: %+v note=%q", m, payload.Note)
	}
	notAffected := do("POST", "/api/cve/match", `{"package":"widget","ecosystem":"npm","version":"2.0.0"}`, token)
	if notAffected.Code != http.StatusOK || !strings.Contains(notAffected.Body.String(), `"status":"not_affected"`) {
		t.Fatalf("not_affected response = %d %s", notAffected.Code, notAffected.Body.String())
	}
	unknown := do("POST", "/api/cve/match", `{"package":"other","ecosystem":"npm"}`, token)
	if unknown.Code != http.StatusOK || !strings.Contains(unknown.Body.String(), `"status":"unknown"`) {
		t.Fatalf("unknown response = %d %s", unknown.Code, unknown.Body.String())
	}

	// Bad bodies and missing fields are 400; method mismatch is 405.
	for name, body := range map[string]string{
		"malformed":     `{"package":`,
		"missing-pkg":   `{"ecosystem":"npm"}`,
		"missing-eco":   `{"package":"widget"}`,
		"trailing-json": `{"package":"widget","ecosystem":"npm"} {}`,
	} {
		if rec := do("POST", "/api/cve/match", body, token); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status=%d, want 400; body=%s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := do("GET", "/api/cve/match", "", token); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/cve/match = %d, want 405", rec.Code)
	}
}

func TestCVEMatchHandlerDisabledAndStatusSummary(t *testing.T) {
	// Disabled corpus: 503 with explanation, never a panic.
	old := agent.CVE
	agent.CVE = nil
	w := httptest.NewRecorder()
	(&Server{}).cveMatch(w, httptest.NewRequest("POST", "/api/cve/match", strings.NewReader(`{"package":"widget","ecosystem":"npm"}`)))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled /api/cve/match = %d, want 503; body=%s", w.Code, w.Body.String())
	}
	agent.CVE = old

	withServerCVEClient(t)
	w = httptest.NewRecorder()
	(&Server{}).cveStatus(w, httptest.NewRequest("GET", "/api/cve/status", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("cveStatus = %d: %s", w.Code, w.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"enabled", "total", "years", "feeds", "intel"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("cveStatus response missing %q: %s", key, w.Body.String())
		}
	}
	var st struct {
		Enabled bool                  `json:"enabled"`
		Total   int                   `json:"total"`
		Years   []string              `json:"years"`
		Feeds   []kb.IntelFeedStatus  `json:"feeds"`
		Intel   kb.IntelSourceSummary `json:"intel"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if !st.Enabled || st.Total != 0 || len(st.Feeds) != 3 {
		t.Fatalf("status fields unexpected: %+v", st)
	}
	if st.Intel.Total != 3 || st.Intel.OK != 3 || len(st.Intel.Sources) != 3 || st.Intel.LatestUpdatedAt == "" || st.Intel.StaleAfterHours != 168 {
		t.Fatalf("intel summary unexpected: %+v", st.Intel)
	}
	sources := map[string]bool{}
	for _, f := range st.Feeds {
		sources[f.Source] = true
		if f.UpdatedAt == "" || f.ImportedAt == "" || f.Count == 0 {
			t.Fatalf("feed status missing freshness/count: %+v", f)
		}
	}
	for _, want := range []string{"cisa_kev", "first_epss", "osv:npm"} {
		if !sources[want] {
			t.Fatalf("status feeds missing %q: %+v", want, st.Feeds)
		}
	}

	// Disabled status still keeps old fields and returns an empty, valid summary.
	agent.CVE = nil
	w = httptest.NewRecorder()
	(&Server{}).cveStatus(w, httptest.NewRequest("GET", "/api/cve/status", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("disabled cveStatus = %d: %s", w.Code, w.Body.String())
	}
	var disabled struct {
		Enabled bool                  `json:"enabled"`
		Feeds   []kb.IntelFeedStatus  `json:"feeds"`
		Intel   kb.IntelSourceSummary `json:"intel"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &disabled); err != nil {
		t.Fatal(err)
	}
	if disabled.Enabled || len(disabled.Feeds) != 0 || disabled.Intel.Total != 0 {
		t.Fatalf("disabled status summary unexpected: %+v", disabled)
	}
}
