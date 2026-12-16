package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSystemReadinessRequiresAuthAndHidesSecrets(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer m.Close()
	key := []byte("0123456789abcdef0123456789abcdef")
	s := &Server{m: m, jwtKey: key, dataDir: t.TempDir(), skillDir: t.TempDir()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/system/readiness", s.systemReadiness)
	h := s.requireAuth(mux)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/system/readiness", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous readiness status=%d, want 401", rec.Code)
	}

	tok, err := signJWT(key)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/system/readiness", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK && rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("authenticated readiness status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Ready   bool           `json:"ready"`
		Status  string         `json:"status"`
		Checks  []readinessRow `json:"checks"`
		Summary map[string]int `json:"summary"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	seenPG, seenData := false, false
	for _, c := range body.Checks {
		if c.ID == "postgresql" {
			seenPG = true
			if c.Status != "ok" {
				t.Fatalf("postgres check=%+v, want ok", c)
			}
		}
		if c.ID == "data_dir" {
			seenData = true
		}
	}
	if !seenPG || !seenData || body.Status == "" || body.Summary["fail"] != 0 {
		t.Fatalf("unexpected readiness body: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "postgres:postgres@") || strings.Contains(rec.Body.String(), "postgres://postgres") {
		t.Fatalf("readiness leaked DSN: %s", rec.Body.String())
	}
}

type readinessRow struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

func TestSystemReadinessWithoutDatabaseIs503(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	s := &Server{jwtKey: key, dataDir: t.TempDir()}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/system/readiness", nil)
	s.systemReadiness(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s, want 503", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"ready":false`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}
