package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func TestSkillGapsReport(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		db.SkipPGUnavailable(t, err)
	}
	defer m.Close()
	task, err := m.CreateTask("skill gaps", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	taskID, _ := strconv.ParseInt(task.ID, 10, 64)
	defer func() { _ = m.pg.DeleteTask(taskID) }()
	defer func() { _, _ = m.pg.Exec(`DELETE FROM skill_usage WHERE task_id=$1`, taskID) }()
	// Hermetic fixture: rows left behind by an interrupted earlier run (whose
	// per-task cleanup never executed) would compete for the top spot — the report
	// is ordered by miss count, so a stale row with equal misses and a newer
	// last_seen legitimately sorts first and the ordering assertion below would
	// fail on state, not on behaviour.
	if _, err := m.pg.Exec(`DELETE FROM skill_usage WHERE skill LIKE 'rsi-test-%'`); err != nil {
		t.Fatal(err)
	}

	if _, err := m.pg.Exec(`
INSERT INTO skill_usage(skill,agent_key,task_id,found) VALUES
 ('rsi-test-graphql','worker',$1,false),
 ('rsi-test-graphql','worker',$1,false),
 ('rsi-test-graphql','worker',$1,true),
 ('rsi-test-cloud','worker',$1,false),
 ('rsi-test-known','worker',$1,true)`, taskID); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := New(ctx, m, t.TempDir(), t.TempDir(), t.TempDir())
	defer stopTestServer(t, s, cancel)
	token, err := signJWT(s.jwtKey)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec
	}

	rec := get("/api/skill-gaps")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Gaps []struct {
			Skill    string `json:"skill"`
			AgentKey string `json:"agent_key"`
			Misses   int    `json:"misses"`
			Hits     int    `json:"hits"`
		} `json:"gaps"`
		Count int `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	bySkill := map[string]struct {
		misses, hits int
		agent        string
	}{}
	for _, g := range out.Gaps {
		bySkill[g.Skill] = struct {
			misses, hits int
			agent        string
		}{g.Misses, g.Hits, g.AgentKey}
	}
	if got := bySkill["rsi-test-graphql"]; got.misses != 2 || got.hits != 1 || got.agent != "worker" {
		t.Fatalf("graphql gap=%+v want misses=2 hits=1 agent=worker", got)
	}
	if got := bySkill["rsi-test-cloud"]; got.misses != 1 {
		t.Fatalf("cloud gap=%+v want misses=1", got)
	}
	if _, ok := bySkill["rsi-test-known"]; ok {
		t.Fatal("a hit-only skill must not appear in the miss report")
	}
	// Other suites in this shared test database may leave usage rows behind.
	// Assert ordering among this fixture and against any globally higher row.
	pos := map[string]int{}
	for i, g := range out.Gaps {
		pos[g.Skill] = i
	}
	if pos["rsi-test-graphql"] >= pos["rsi-test-cloud"] {
		t.Fatalf("ordering: graphql=%d cloud=%d, want graphql first (higher misses)", pos["rsi-test-graphql"], pos["rsi-test-cloud"])
	}
	first := out.Gaps[0].Skill
	if first != "rsi-test-graphql" && out.Gaps[0].Misses <= bySkill["rsi-test-graphql"].misses {
		t.Fatalf("ordering: first=%q misses=%d, want rsi-test-graphql or a higher-miss row", first, out.Gaps[0].Misses)
	}

	rec = get("/api/skill-gaps?limit=1")
	if rec.Code != http.StatusOK {
		t.Fatalf("limit status=%d body=%s", rec.Code, rec.Body.String())
	}
	var limited struct {
		Gaps []struct {
			Skill string `json:"skill"`
		} `json:"gaps"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &limited); err != nil {
		t.Fatal(err)
	}
	if len(limited.Gaps) != 1 || limited.Gaps[0].Skill != first {
		t.Fatalf("limit=1 returned %+v, want the top row %q", limited.Gaps, first)
	}
	if rec := get("/api/skill-gaps?limit=abc"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad limit status=%d want 400", rec.Code)
	}

	// Installing a real Skill resolves the backlog entry without erasing old
	// usage rows. The other missing skill remains visible.
	skillPath := filepath.Join(s.skillDir, "rsi-test-cloud")
	if err := os.MkdirAll(skillPath, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: rsi-test-cloud\ndescription: Review cloud configuration\n---\n# Review\n"
	if err := os.WriteFile(filepath.Join(skillPath, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = get("/api/skill-gaps")
	if rec.Code != http.StatusOK {
		t.Fatalf("resolved gap status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	foundGraphql := false
	for _, g := range out.Gaps {
		if g.Skill == "rsi-test-cloud" {
			t.Fatal("installed skill still appears as a gap")
		}
		if g.Skill == "rsi-test-graphql" {
			foundGraphql = true
		}
	}
	if !foundGraphql {
		t.Fatal("unresolved skill disappeared after installing another skill")
	}
	rec = get("/api/skills/missing?limit=200")
	if rec.Code != http.StatusOK {
		t.Fatalf("missing list status=%d body=%s", rec.Code, rec.Body.String())
	}
	var missing struct {
		Items []struct {
			Skill string `json:"skill"`
		} `json:"missing"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &missing); err != nil {
		t.Fatal(err)
	}
	for _, m := range missing.Items {
		if m.Skill == "rsi-test-cloud" {
			t.Fatal("installed skill still listed as missing")
		}
	}
}
