package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kb "github.com/Autumn-27/artex/kbclient"
	actool "github.com/Autumn-27/norma/tool"
)

const agentMatchKEV = `{
  "catalogVersion":"2025.01.01",
  "dateReleased":"2025-01-01T00:00:00Z",
  "vulnerabilities":[
    {"cveID":"CVE-2024-3400","vendorProject":"Acme","product":"widget","vulnerabilityName":"Widget RCE","dateAdded":"2024-01-01","shortDescription":"widget","requiredAction":"patch","dueDate":"2024-02-01","knownRansomwareCampaignUse":"Known","notes":"","cwes":["CWE-78"]}
  ]
}`

const agentMatchEPSS = `#model_version:v2025.01.01,score_date:2025-01-02T00:00:00+0000
cve,epss,percentile
CVE-2024-3400,0.91,0.99
`

const agentMatchOSV = `{"id":"GHSA-widget-cve","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-3400"],"affected":[{"package":{"ecosystem":"npm","name":"widget"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}
{"id":"GHSA-pre-cve","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-5009"],"affected":[{"package":{"ecosystem":"npm","name":"prepkg"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}
`

func withCVEFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	kevPath := filepath.Join(dir, "kev.json")
	epssPath := filepath.Join(dir, "epss.csv")
	osvPath := filepath.Join(dir, "osv.jsonl")
	if err := os.WriteFile(kevPath, []byte(agentMatchKEV), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(epssPath, []byte(agentMatchEPSS), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(osvPath, []byte(agentMatchOSV), 0o600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "cve.db")
	if _, err := kb.ImportIntelFeeds(context.Background(), dbPath,
		kb.IntelFeedFile{Source: "kev", Path: kevPath},
		kb.IntelFeedFile{Source: "epss", Path: epssPath},
		kb.IntelFeedFile{Source: "osv", Path: osvPath},
	); err != nil {
		t.Fatalf("import CVE intel fixture: %v", err)
	}
	c, err := kb.OpenCVE(dbPath)
	if err != nil || c == nil {
		t.Fatalf("OpenCVE: %v %v", c, err)
	}
	old := CVE
	CVE = c
	t.Cleanup(func() {
		CVE = old
		_ = c.Close()
	})
	return dbPath
}

func findCoreTool(tools []actool.CoreTool, name string) actool.CoreTool {
	for _, tl := range tools {
		if tl.Name() == name {
			return tl
		}
	}
	return nil
}

func TestCVEMatchToolRegisteredAlongsideCVESearch(t *testing.T) {
	withCVEFixture(t)
	tools := (&ToolSet{}).withKB(nil)
	search := findCoreTool(tools, "cve_search")
	match := findCoreTool(tools, "cve_match")
	if search == nil {
		t.Fatalf("cve_search not registered by withKB: %+v", tools)
	}
	if match == nil {
		t.Fatalf("cve_match not registered by withKB alongside cve_search")
	}
	if !match.IsReadOnly(nil) {
		t.Fatal("cve_match must be read-only")
	}
	if !match.IsConcurrencySafe(nil) {
		t.Fatal("cve_match should be concurrency-safe (read-only query)")
	}
	desc := strings.ToLower(match.Description())
	for _, want := range []string{"read-only", "candidate", "never confirm"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("cve_match description missing %q: %s", want, match.Description())
		}
	}
}

func TestCVEMatchToolReturnsAdvisoryMatchesOnly(t *testing.T) {
	dbPath := withCVEFixture(t)
	tools := (&ToolSet{}).withKB(nil)
	match := findCoreTool(tools, "cve_match")
	if match == nil {
		t.Fatal("cve_match not registered")
	}
	before, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	call := func(args string) string {
		t.Helper()
		res, err := match.Call(context.Background(), json.RawMessage(args), nil)
		if err != nil {
			t.Fatalf("cve_match transport error: %v", err)
		}
		if res.IsError {
			t.Fatalf("cve_match returned tool error for %s: %s", args, res.Flatten())
		}
		return res.Flatten()
	}

	var out struct {
		Count   int                   `json:"count"`
		Matches []kb.IntelMatchResult `json:"matches"`
		Note    string                `json:"note"`
	}
	if err := json.Unmarshal([]byte(call(`{"package":"widget","ecosystem":"npm","version":"1.5.0"}`)), &out); err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Matches) != 1 {
		t.Fatalf("candidate match count = %d len=%d", out.Count, len(out.Matches))
	}
	m := out.Matches[0]
	if m.CVE != "CVE-2024-3400" || m.Status != kb.IntelStatusCandidate || !m.KnownExploited || m.Score != 0.91 || m.Percentile != 0.99 {
		t.Fatalf("unexpected candidate match: %+v", m)
	}
	if !strings.Contains(strings.ToLower(out.Note), "never confirm") {
		t.Fatalf("tool note does not disclaim finding confirmation: %q", out.Note)
	}

	// Parsed installed version excluded by every range => not_affected, even
	// though KEV/EPSS enrichment is still returned.
	out = struct {
		Count   int                   `json:"count"`
		Matches []kb.IntelMatchResult `json:"matches"`
		Note    string                `json:"note"`
	}{}
	if err := json.Unmarshal([]byte(call(`{"package":"widget","ecosystem":"npm","version":"2.0.0"}`)), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Matches) != 1 || out.Matches[0].Status != kb.IntelStatusNotAffected || !out.Matches[0].KnownExploited {
		t.Fatalf("unexpected not_affected match: %+v", out.Matches)
	}

	// Missing version with KEV => candidate only; without KEV => unknown.
	out.Matches = nil
	if err := json.Unmarshal([]byte(call(`{"package":"widget","ecosystem":"npm"}`)), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Matches) != 1 || out.Matches[0].Status != kb.IntelStatusCandidate {
		t.Fatalf("KEV with unknown version should be candidate: %+v", out.Matches)
	}
	out.Matches = nil
	if err := json.Unmarshal([]byte(call(`{"package":"prepkg","ecosystem":"npm"}`)), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Matches) != 1 || out.Matches[0].Status != kb.IntelStatusUnknown {
		t.Fatalf("non-KEV missing version should be unknown: %+v", out.Matches)
	}

	// No tool output may claim a confirmed finding or change the read-only DB.
	if strings.Contains(strings.ToLower(out.Note), "confirmed:") || strings.Contains(call(`{"package":"widget","ecosystem":"npm","version":"1.5.0"}`), `"status":"confirmed"`) {
		t.Fatal("cve_match claimed a confirmed finding")
	}
	after, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("cve_match modified the CVE database; it must remain read-only")
	}

	// Invalid input is a tool error, not a transport failure or panic.
	res, err := match.Call(context.Background(), json.RawMessage(`{"package":"","ecosystem":"npm"}`), nil)
	if err != nil {
		t.Fatalf("invalid input transport error: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Flatten(), "package is required") {
		t.Fatalf("missing package should be a clear tool error, got IsError=%v %q", res.IsError, res.Flatten())
	}
}

func TestCVEMatchToolDegradesWithoutCorpus(t *testing.T) {
	old := CVE
	CVE = nil
	t.Cleanup(func() { CVE = old })
	match := (&ToolSet{}).cveMatch()
	if match == nil {
		t.Fatal("cve_match should still be registered when corpus is disabled")
	}
	res, err := match.Call(context.Background(), json.RawMessage(`{"package":"widget","ecosystem":"npm","version":"1.5.0"}`), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Flatten(), "CVE") {
		t.Fatalf("disabled corpus should return explanatory tool error, got IsError=%v %q", res.IsError, res.Flatten())
	}
}
