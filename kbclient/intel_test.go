package kbclient

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const syntheticKEV = `{
  "title": "CISA Known Exploited Vulnerabilities Catalog",
  "catalogVersion": "2025.01.01",
  "dateReleased": "2025-01-01T12:00:00Z",
  "count": 3,
  "vulnerabilities": [
    {"cveID":"CVE-2024-3400","vendorProject":"Acme","product":"widget","vulnerabilityName":"Widget RCE","dateAdded":"2024-01-01","shortDescription":"widget remote execution","requiredAction":"patch","dueDate":"2024-02-01","knownRansomwareCampaignUse":"Known","notes":"n","cwes":["CWE-78"]},
    {"cveID":"CVE-2021-44228","vendorProject":"Apache","product":"log4j2","vulnerabilityName":"Log4Shell","dateAdded":"2021-12-10","shortDescription":"jndi","requiredAction":"patch","dueDate":"2021-12-24","knownRansomwareCampaignUse":"Known","notes":"","cwes":["CWE-20"]},
    {"cveID":"CVE-2025-0001","vendorProject":"Acme","product":"kevonly","vulnerabilityName":"KEV Only","dateAdded":"2025-01-01","shortDescription":"kev only row","requiredAction":"patch","dueDate":"2025-02-01","knownRansomwareCampaignUse":"Unknown","notes":"","cwes":["CWE-79"]}
  ]
}`

const syntheticEPSS = `#model_version:v2025.01.01,score_date:2025-01-02T00:00:00+0000
cve,epss,percentile
CVE-2024-3400,0.91,0.99
CVE-2021-44228,0.95,0.999
CVE-2025-0001,0.42,0.82
`

var syntheticOSVLines = []string{
	`{"schema_version":"1.6.0","id":"GHSA-widget-cve","modified":"2025-01-02T03:04:05Z","published":"2025-01-01T00:00:00Z","aliases":["CVE-2024-3400"],"summary":"Widget RCE","details":"widget details","severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"}],"references":[{"type":"ADVISORY","url":"https://example.test/widget"}],"affected":[{"package":{"ecosystem":"npm","name":"widget"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-edge-cve","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-5005"],"affected":[{"package":{"ecosystem":"npm","name":"edge"},"ranges":[{"type":"SEMVER","events":[{"introduced":"1.0.0"},{"last_affected":"1.5.0"}]}]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-multi-cve","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-5006"],"affected":[{"package":{"ecosystem":"npm","name":"multi"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"1.0.0"},{"introduced":"2.0.0"},{"fixed":"2.5.0"}]}]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-explicit-cve","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-5007"],"affected":[{"package":{"ecosystem":"npm","name":"explicit"},"versions":["1.2.3"]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-git-cve","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-5008"],"affected":[{"package":{"ecosystem":"npm","name":"gitonly"},"ranges":[{"type":"GIT","repo":"https://example.test/gitonly","events":[{"introduced":"deadbeef"},{"fixed":"cafebabe"}]}]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-prepkg-cve","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-5009"],"affected":[{"package":{"ecosystem":"npm","name":"prepkg"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-nocve","modified":"2025-01-02T03:04:05Z","affected":[{"package":{"ecosystem":"npm","name":"noalias"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"1.0.0"}]}]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-withdrawn","modified":"2025-01-02T03:04:05Z","withdrawn":"2025-01-03T00:00:00Z","aliases":["CVE-2024-6004"],"affected":[{"package":{"ecosystem":"npm","name":"withdrawnpkg"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"9.0.0"}]}]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-pypi-requests","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-6001"],"affected":[{"package":{"ecosystem":"PyPI","name":"Requests"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"2.32.0"}]}]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-pypi-pre","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-6002"],"affected":[{"package":{"ecosystem":"PyPI","name":"prereq"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}`,
	`{"schema_version":"1.6.0","id":"GHSA-ruby-rack","modified":"2025-01-02T03:04:05Z","aliases":["CVE-2024-6003"],"affected":[{"package":{"ecosystem":"RubyGems","name":"rack"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"3.0.0"}]}]}]}`,
}

const syntheticNVD = `{
  "resultsPerPage": 1,
  "startIndex": 0,
  "totalResults": 1,
  "vulnerabilities": [
    {
      "cve": {
        "id": "CVE-2026-12345",
        "published": "2026-01-02T03:04:05.000",
        "lastModified": "2026-01-03T04:05:06.000",
        "descriptions": [{"lang":"en","value":"Remote execution in SpecialWidget component."}],
        "references": [{"url":"https://example.test/nvd-advisory"}],
        "configurations": [{"nodes":[{"cpeMatch":[{"criteria":"cpe:2.3:a:acme:specialwidget:*:*:*:*:*:*:*:*"}]}]}]
      }
    }
  ]
}`

func writeFeedFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func syntheticFeeds(t *testing.T, dir string) []IntelFeedFile {
	t.Helper()
	return []IntelFeedFile{
		{Source: "kev", Path: writeFeedFile(t, filepath.Join(dir, "kev.json"), syntheticKEV)},
		{Source: "epss", Path: writeFeedFile(t, filepath.Join(dir, "epss.csv"), syntheticEPSS)},
		{Source: "osv", Path: writeFeedFile(t, filepath.Join(dir, "osv.jsonl"), strings.Join(syntheticOSVLines, "\n")+"\n")},
		{Source: "nvd", Path: writeFeedFile(t, filepath.Join(dir, "nvd.json"), syntheticNVD)},
	}
}

func rawSQLite(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func queryCount(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func buildIntelFixture(t *testing.T) (*CVEClient, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "cve.db")
	if err := buildTinyCVE(path); err != nil {
		t.Fatalf("build tiny cve db: %v", err)
	}
	feeds := syntheticFeeds(t, dir)
	if _, err := ImportIntelFeeds(context.Background(), path, feeds...); err != nil {
		t.Fatalf("ImportIntelFeeds: %v", err)
	}
	c, err := OpenCVE(path)
	if err != nil || c == nil {
		t.Fatalf("OpenCVE: %v %v", c, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, path
}

func TestImportIntelFeedsAndStatus(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cve.db")
	if err := buildTinyCVE(path); err != nil {
		t.Fatalf("build tiny cve db: %v", err)
	}
	syntheticFeeds(t, dir)

	// Discovery must work offline from conventional flat names.
	found, err := LocalFeedDir(dir)
	if err != nil {
		t.Fatalf("LocalFeedDir: %v", err)
	}
	if len(found) != 4 {
		t.Fatalf("LocalFeedDir found %d feeds, want 4: %+v", len(found), found)
	}
	res, err := ImportIntelFeeds(context.Background(), path, found...)
	if err != nil {
		t.Fatalf("ImportIntelFeeds: %v", err)
	}
	if res.Files != 4 || res.Imported == 0 || len(res.Feeds) != 6 || len(res.Errors) != 0 {
		t.Fatalf("unexpected import result: %+v", res)
	}

	c, err := OpenCVE(path)
	if err != nil || c == nil {
		t.Fatalf("OpenCVE: %v %v", c, err)
	}
	defer c.Close()

	// Existing CVE search still works and the local NVD feed updated cve_fts.
	rows, err := c.Search(CVEOpts{Query: "SpecialWidget"})
	if err != nil {
		t.Fatalf("search imported NVD CVE: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != "CVE-2026-12345" || rows[0].Published != "2026-01-02" {
		t.Fatalf("imported NVD search result = %+v", rows)
	}
	if c.Count() != 3 {
		t.Fatalf("CVE count after NVD import = %d, want 3", c.Count())
	}

	db := rawSQLite(t, path)
	if n := queryCount(t, db, `SELECT count(*) FROM cve_kev`); n != 3 {
		t.Fatalf("cve_kev count = %d, want 3", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_epss`); n != 3 {
		t.Fatalf("cve_epss count = %d, want 3", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv`); n != 11 {
		t.Fatalf("cve_osv count = %d, want 11", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv_ranges`); n != 10 {
		t.Fatalf("cve_osv_ranges count = %d, want 10", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv_versions`); n != 1 {
		t.Fatalf("cve_osv_versions count = %d, want 1", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_fts`); n != 3 {
		t.Fatalf("cve_fts count = %d, want 3", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_fts WHERE cve_fts MATCH '"SpecialWidget"'`); n != 1 {
		t.Fatalf("FTS search for imported NVD row = %d, want 1", n)
	}
	// Normalized fields, not just opaque blobs.
	var vendor, product, ransomeware, cwes string
	if err := db.QueryRow(`SELECT vendor, product, known_ransomware_campaign_use, cwes_json FROM cve_kev WHERE cve_id='CVE-2024-3400'`).Scan(&vendor, &product, &ransomeware, &cwes); err != nil {
		t.Fatal(err)
	}
	if vendor != "Acme" || product != "widget" || ransomeware != "Known" || !strings.Contains(cwes, "CWE-78") {
		t.Fatalf("normalized KEV row = %q %q %q %q", vendor, product, ransomeware, cwes)
	}
	var score, pct float64
	var model, scoreDate string
	if err := db.QueryRow(`SELECT score, percentile, model_version, score_date FROM cve_epss WHERE cve_id='CVE-2024-3400'`).Scan(&score, &pct, &model, &scoreDate); err != nil {
		t.Fatal(err)
	}
	if score != 0.91 || pct != 0.99 || model != "v2025.01.01" || scoreDate == "" {
		t.Fatalf("normalized EPSS row = %v %v %q %q", score, pct, model, scoreDate)
	}
	var eco, pkg, rangeType, events string
	if err := db.QueryRow(`SELECT o.ecosystem, o.package_name, r.range_type, r.events_json
		FROM cve_osv o JOIN cve_osv_ranges r ON r.osv_id=o.osv_id AND r.ecosystem_raw=o.ecosystem_raw AND r.package_name=o.package_name
		WHERE o.osv_id='GHSA-multi-cve'`).Scan(&eco, &pkg, &rangeType, &events); err != nil {
		t.Fatal(err)
	}
	if eco != "npm" || pkg != "multi" || rangeType != "SEMVER" || !strings.Contains(events, `"fixed":"2.5.0"`) {
		t.Fatalf("normalized OSV range = %q %q %q %q", eco, pkg, rangeType, events)
	}

	statuses, err := c.IntelStatus()
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 6 {
		t.Fatalf("IntelStatus = %d rows, want 6: %+v", len(statuses), statuses)
	}
	bySource := map[string]IntelFeedStatus{}
	for _, s := range statuses {
		bySource[s.Source] = s
		if s.Status != "ok" || s.UpdatedAt == "" || s.ImportedAt == "" || s.Checksum == "" || len(s.Checksum) != 64 {
			t.Fatalf("incomplete provenance row: %+v", s)
		}
	}
	if st := bySource["cisa_kev"]; st.Feed != "kev" || st.Count != 3 || st.Cursor != "2025.01.01" || st.UpdatedAt != "2025-01-01T12:00:00Z" {
		t.Fatalf("KEV status = %+v", st)
	}
	if st := bySource["osv:npm"]; st.Feed != "osv" || st.Count != 8 || st.UpdatedAt != "2025-01-02T03:04:05Z" {
		t.Fatalf("OSV npm status = %+v", st)
	}
	if st := bySource["first_epss"]; st.Feed != "epss" || st.Count != 3 || st.UpdatedAt != "2025-01-02T00:00:00Z" {
		t.Fatalf("EPSS status = %+v", st)
	}
	if st := bySource["nvd"]; st.Feed != "nvd" || st.Count != 1 || st.UpdatedAt != "2026-01-03T04:05:06Z" {
		t.Fatalf("NVD status = %+v", st)
	}
	now, err := parseIntelTime(statuses[0].ImportedAt)
	if err != nil {
		t.Fatal(err)
	}
	summary := SummarizeIntelStatus(statuses, now, DefaultIntelStaleAfter)
	if summary.Total != 6 || summary.OK != 6 || len(summary.Sources) != 6 {
		t.Fatalf("status summary = %+v", summary)
	}

	// Re-importing/syncing the same directory is idempotent.
	if _, err := SyncIntel(context.Background(), path, dir); err != nil {
		t.Fatalf("SyncIntel: %v", err)
	}
	for table, want := range map[string]int{
		"cve": 3, "cve_kev": 3, "cve_epss": 3, "cve_osv": 11,
		"cve_osv_ranges": 10, "cve_osv_versions": 1, "cve_fts": 3, "cve_intel_sources": 6,
	} {
		if got := queryCount(t, db, `SELECT count(*) FROM `+table); got != want {
			t.Fatalf("after idempotent SyncIntel, %s count=%d, want %d", table, got, want)
		}
	}

	// Re-importing the NVD record changes its description and must update FTS.
	updatedNVD := strings.Replace(syntheticNVD, "Remote execution", "Path traversal", 1)
	updatedPath := writeFeedFile(t, filepath.Join(dir, "nvd-updated.json"), updatedNVD)
	if _, err := ImportIntelFeeds(context.Background(), path, IntelFeedFile{Source: "nvd", Path: updatedPath}); err != nil {
		t.Fatalf("re-import NVD: %v", err)
	}
	rows, err = c.Search(CVEOpts{Query: "execution", Vendor: "acme", Product: "specialwidget"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("stale FTS token still matched old NVD description: %+v", rows)
	}
	rows, err = c.Search(CVEOpts{Query: "traversal", Vendor: "acme", Product: "specialwidget"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != "CVE-2026-12345" {
		t.Fatalf("updated FTS description not found: %+v", rows)
	}
}

func TestIntelFeedAtomicReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cve.db")
	ctx := context.Background()
	importOne := func(source, name, content string) (*IntelImportResult, error) {
		return ImportIntelFeeds(ctx, path, IntelFeedFile{Source: source, Path: writeFeedFile(t, filepath.Join(dir, name), content)})
	}

	kevV1 := `{"catalogVersion":"v1","dateReleased":"2025-01-01T00:00:00Z","vulnerabilities":[{"cveID":"CVE-2024-0001","vendorProject":"V","product":"one"},{"cveID":"CVE-2024-0002","vendorProject":"V","product":"two"}]}`
	if _, err := importOne("kev", "kev.json", kevV1); err != nil {
		t.Fatalf("import KEV v1: %v", err)
	}
	db := rawSQLite(t, path)
	if n := queryCount(t, db, `SELECT count(*) FROM cve_kev`); n != 2 {
		t.Fatalf("KEV v1 rows=%d", n)
	}
	kevV2 := `{"catalogVersion":"v2","dateReleased":"2025-02-01T00:00:00Z","vulnerabilities":[{"cveID":"CVE-2024-0002","vendorProject":"V","product":"two-updated"}]}`
	if _, err := importOne("kev", "kev.json", kevV2); err != nil {
		t.Fatalf("import KEV v2: %v", err)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_kev`); n != 1 {
		t.Fatalf("KEV v2 rows=%d, want 1", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_kev WHERE cve_id='CVE-2024-0001'`); n != 0 {
		t.Fatal("KEV replacement left old CVE behind")
	}
	var cursor, product string
	var count int
	if err := db.QueryRow(`SELECT cursor, count FROM cve_intel_sources WHERE source='cisa_kev'`).Scan(&cursor, &count); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT product FROM cve_kev WHERE cve_id='CVE-2024-0002'`).Scan(&product); err != nil {
		t.Fatal(err)
	}
	if cursor != "v2" || count != 1 || product != "two-updated" {
		t.Fatalf("KEV v2 state cursor=%q count=%d product=%q", cursor, count, product)
	}

	// A malformed replacement fails and must preserve the previous rows/status.
	if _, err := importOne("kev", "kev-bad.json", `{"catalogVersion":"broken","vulnerabilities":[`); err == nil {
		t.Fatal("malformed KEV was accepted")
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_kev`); n != 1 {
		t.Fatalf("failed KEV import changed rows: %d", n)
	}
	if err := db.QueryRow(`SELECT cursor, count FROM cve_intel_sources WHERE source='cisa_kev'`).Scan(&cursor, &count); err != nil {
		t.Fatal(err)
	}
	if cursor != "v2" || count != 1 {
		t.Fatalf("failed KEV import changed status: cursor=%q count=%d", cursor, count)
	}

	// EPSS replacement and rollback.
	if _, err := importOne("epss", "epss.csv", "cve,epss,percentile\nCVE-2024-0001,0.1,0.2\n"); err != nil {
		t.Fatalf("import EPSS v1: %v", err)
	}
	if _, err := importOne("epss", "epss.csv", "cve,epss,percentile\nCVE-2024-0002,0.3,0.4\n"); err != nil {
		t.Fatalf("import EPSS v2: %v", err)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_epss WHERE cve_id='CVE-2024-0001'`); n != 0 {
		t.Fatal("EPSS replacement left old CVE behind")
	}
	if _, err := importOne("epss", "epss-bad.csv", "cve,epss,percentile\nCVE-2024-0003,1.5,0.5\n"); err == nil {
		t.Fatal("out-of-range EPSS score was accepted")
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_epss`); n != 1 {
		t.Fatalf("failed EPSS import changed rows: %d", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_epss WHERE cve_id='CVE-2024-0002'`); n != 1 {
		t.Fatal("failed EPSS import replaced previous row")
	}

	// OSV replacement is scoped per source/ecosystem: replacing npm must not
	// remove PyPI and must remove the old npm advisories/ranges/versions.
	osvV1 := strings.Join([]string{
		`{"id":"GHSA-old-npm","modified":"2025-01-01T00:00:00Z","aliases":["CVE-2024-1001"],"affected":[{"package":{"ecosystem":"npm","name":"oldpkg"},"versions":["1.0.0"],"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}`,
		`{"id":"GHSA-pypi","modified":"2025-01-01T00:00:00Z","aliases":["CVE-2024-1002"],"affected":[{"package":{"ecosystem":"PyPI","name":"pypkg"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]}]}`,
	}, "\n")
	if _, err := importOne("osv", "osv.jsonl", osvV1); err != nil {
		t.Fatalf("import OSV v1: %v", err)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv`); n != 2 {
		t.Fatalf("OSV v1 package rows=%d, want 2", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv_ranges`); n != 2 {
		t.Fatalf("OSV v1 ranges=%d, want 2", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv_versions`); n != 1 {
		t.Fatalf("OSV v1 versions=%d, want 1", n)
	}
	osvReplacement := `{"id":"GHSA-new-npm","modified":"2025-02-01T00:00:00Z","aliases":["CVE-2024-1003"],"affected":[{"package":{"ecosystem":"npm","name":"newpkg"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"3.0.0"}]}]}]}`
	if _, err := importOne("osv", "osv-replace.jsonl", osvReplacement); err != nil {
		t.Fatalf("replace OSV npm: %v", err)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv WHERE ecosystem='npm'`); n != 1 {
		t.Fatalf("npm OSV rows after replacement=%d, want 1", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv WHERE ecosystem='npm' AND package_name='oldpkg'`); n != 0 {
		t.Fatal("OSV replacement left old npm package behind")
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv WHERE ecosystem='pypi'`); n != 1 {
		t.Fatalf("OSV npm replacement wiped PyPI rows: %d", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv_ranges`); n != 2 {
		t.Fatalf("OSV ranges after replacement=%d, want 2 (new npm + old pypi)", n)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv_versions`); n != 0 {
		t.Fatalf("OSV versions after replacement=%d, want 0", n)
	}
	var osvCursor string
	if err := db.QueryRow(`SELECT cursor, count FROM cve_intel_sources WHERE source='osv:npm'`).Scan(&osvCursor, &count); err != nil {
		t.Fatal(err)
	}
	if osvCursor != "2025-02-01T00:00:00Z" || count != 1 {
		t.Fatalf("osv:npm status cursor=%q count=%d", osvCursor, count)
	}
	if _, err := importOne("osv", "osv-replace.jsonl", osvReplacement); err != nil {
		t.Fatalf("idempotent OSV replacement: %v", err)
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv_ranges`); n != 2 {
		t.Fatalf("idempotent OSV replacement duplicated ranges: %d", n)
	}
	if _, err := importOne("osv", "osv-bad.jsonl", `{"id":"GHSA-bad","affected":[{"package":{"ecosystem":"npm","name":"newpkg"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"3.0.0"}]}]}`); err == nil {
		t.Fatal("truncated OSV feed was accepted")
	}
	if n := queryCount(t, db, `SELECT count(*) FROM cve_osv WHERE ecosystem='npm' AND package_name='newpkg'`); n != 1 {
		t.Fatal("failed OSV import changed previous rows")
	}
}

func findResult(t *testing.T, results []IntelMatchResult, cve string) IntelMatchResult {
	t.Helper()
	for _, r := range results {
		if r.CVE == cve {
			return r
		}
	}
	t.Fatalf("CVE %s not in results: %+v", cve, results)
	return IntelMatchResult{}
}

func TestCVEMatchApplicability(t *testing.T) {
	c, path := buildIntelFixture(t)
	db := rawSQLite(t, path)
	before := map[string]int{}
	for _, table := range []string{"cve", "cve_kev", "cve_epss", "cve_osv", "cve_osv_ranges", "cve_osv_versions", "cve_intel_sources"} {
		before[table] = queryCount(t, db, `SELECT count(*) FROM `+table)
	}

	match := func(pkg, eco, ver string) []IntelMatchResult {
		t.Helper()
		out, err := c.MatchIntel(IntelMatchRequest{Package: pkg, Ecosystem: eco, Version: ver})
		if err != nil {
			t.Fatalf("MatchIntel(%q,%q,%q): %v", pkg, eco, ver, err)
		}
		for _, r := range out {
			if r.Status != IntelStatusCandidate && r.Status != IntelStatusUnknown && r.Status != IntelStatusNotAffected {
				t.Fatalf("invalid status %q in %+v", r.Status, r)
			}
			if strings.Contains(strings.ToLower(r.Status), "confirmed") {
				t.Fatalf("feed match claimed confirmation: %+v", r)
			}
			if r.Rationale == "" || len(r.Sources) == 0 {
				t.Fatalf("missing rationale/sources: %+v", r)
			}
		}
		return out
	}

	// npm widget: [0, 2.0.0), plus CISA KEV and EPSS enrichment.
	res := match("widget", "npm", "1.5.0")
	w := findResult(t, res, "CVE-2024-3400")
	if w.Status != IntelStatusCandidate || !w.KnownExploited || w.Score != 0.91 || w.Percentile != 0.99 {
		t.Fatalf("widget 1.5.0 = %+v", w)
	}
	for _, src := range []string{"osv:GHSA-widget-cve", "cisa_kev", "first_epss"} {
		if !containsString(w.Sources, src) {
			t.Fatalf("widget sources %v missing %s", w.Sources, src)
		}
	}
	w = findResult(t, match("widget", "npm", "2.0.0"), "CVE-2024-3400")
	if w.Status != IntelStatusNotAffected || !w.KnownExploited {
		t.Fatalf("widget 2.0.0 = %+v", w)
	}
	w = findResult(t, match("widget", "npm", ""), "CVE-2024-3400")
	if w.Status != IntelStatusCandidate || !w.KnownExploited {
		t.Fatalf("KEV widget with unknown version must be candidate only: %+v", w)
	}
	w = findResult(t, match("widget", "npm", "latest"), "CVE-2024-3400")
	if w.Status != IntelStatusCandidate || !w.KnownExploited {
		t.Fatalf("KEV widget with unparseable version must be candidate only: %+v", w)
	}

	// Inclusive last_affected, exclusive fixed, multiple intervals.
	if r := findResult(t, match("edge", "npm", "1.5.0"), "CVE-2024-5005"); r.Status != IntelStatusCandidate {
		t.Fatalf("last_affected 1.5.0 = %+v", r)
	}
	if r := findResult(t, match("edge", "npm", "1.5.1"), "CVE-2024-5005"); r.Status != IntelStatusNotAffected {
		t.Fatalf("edge 1.5.1 = %+v", r)
	}
	if r := findResult(t, match("edge", "npm", "0.9.0"), "CVE-2024-5005"); r.Status != IntelStatusNotAffected {
		t.Fatalf("edge 0.9.0 = %+v", r)
	}
	if r := findResult(t, match("multi", "npm", "0.5.0"), "CVE-2024-5006"); r.Status != IntelStatusCandidate {
		t.Fatalf("multi 0.5.0 = %+v", r)
	}
	if r := findResult(t, match("multi", "npm", "1.5.0"), "CVE-2024-5006"); r.Status != IntelStatusNotAffected {
		t.Fatalf("multi 1.5.0 = %+v", r)
	}
	if r := findResult(t, match("multi", "npm", "2.2.0"), "CVE-2024-5006"); r.Status != IntelStatusCandidate {
		t.Fatalf("multi 2.2.0 = %+v", r)
	}
	if r := findResult(t, match("multi", "npm", "2.5.0"), "CVE-2024-5006"); r.Status != IntelStatusNotAffected {
		t.Fatalf("multi 2.5.0 = %+v", r)
	}

	// SemVer prerelease sorts before the corresponding final release.
	if r := findResult(t, match("prepkg", "npm", "2.0.0-rc.1"), "CVE-2024-5009"); r.Status != IntelStatusCandidate {
		t.Fatalf("prepkg 2.0.0-rc.1 = %+v", r)
	}
	if r := findResult(t, match("prepkg", "npm", "2.0.0"), "CVE-2024-5009"); r.Status != IntelStatusNotAffected {
		t.Fatalf("prepkg 2.0.0 = %+v", r)
	}

	// Explicit affected versions without ranges.
	if r := findResult(t, match("explicit", "npm", "1.2.3"), "CVE-2024-5007"); r.Status != IntelStatusCandidate {
		t.Fatalf("explicit 1.2.3 = %+v", r)
	}
	if r := findResult(t, match("explicit", "npm", "1.2.4"), "CVE-2024-5007"); r.Status != IntelStatusNotAffected {
		t.Fatalf("explicit 1.2.4 = %+v", r)
	}

	// GIT ranges and unparseable/missing non-KEV versions stay unknown.
	if r := findResult(t, match("gitonly", "npm", "1.0.0"), "CVE-2024-5008"); r.Status != IntelStatusUnknown {
		t.Fatalf("gitonly with parsed version = %+v", r)
	}
	if r := findResult(t, match("gitonly", "npm", ""), "CVE-2024-5008"); r.Status != IntelStatusUnknown {
		t.Fatalf("gitonly missing version = %+v", r)
	}
	if r := findResult(t, match("widget", "npm", ""), "CVE-2024-3400"); r.Status != IntelStatusCandidate {
		// covered above; kept as a guard that KEV changes the unknown branch.
		t.Fatalf("unexpected %+v", r)
	}
	if r := findResult(t, match("prepkg", "npm", "not-a-version"), "CVE-2024-5009"); r.Status != IntelStatusUnknown {
		t.Fatalf("non-KEV unparseable version = %+v", r)
	}
	if r := findResult(t, match("prepkg", "npm", ""), "CVE-2024-5009"); r.Status != IntelStatusUnknown {
		t.Fatalf("non-KEV missing version = %+v", r)
	}
	if r := findResult(t, match("noalias", "npm", "0.9.0"), "GHSA-nocve"); r.Status != IntelStatusCandidate {
		t.Fatalf("OSV id without CVE alias = %+v", r)
	}
	if r := findResult(t, match("noalias", "npm", "1.0.0"), "GHSA-nocve"); r.Status != IntelStatusNotAffected {
		t.Fatalf("OSV id without CVE alias excluded = %+v", r)
	}

	// PyPI / RubyGems ECOSYSTEM ranges, case-insensitive ecosystem/package.
	if r := findResult(t, match("Requests", "pypi", "1.0.0"), "CVE-2024-6001"); r.Status != IntelStatusCandidate {
		t.Fatalf("requests 1.0.0 = %+v", r)
	}
	if r := findResult(t, match("requests", "PyPI", "2.32.0rc1"), "CVE-2024-6001"); r.Status != IntelStatusCandidate {
		t.Fatalf("requests 2.32.0rc1 PEP440 prerelease = %+v", r)
	}
	if r := findResult(t, match("requests", "PyPI", "2.32.0.post1"), "CVE-2024-6001"); r.Status != IntelStatusNotAffected {
		t.Fatalf("requests 2.32.0.post1 = %+v", r)
	}
	if r := findResult(t, match("prereq", "PyPI", "2.0.0rc1"), "CVE-2024-6002"); r.Status != IntelStatusCandidate {
		t.Fatalf("prereq 2.0.0rc1 = %+v", r)
	}
	if r := findResult(t, match("prereq", "PyPI", "2.0.0"), "CVE-2024-6002"); r.Status != IntelStatusNotAffected {
		t.Fatalf("prereq 2.0.0 = %+v", r)
	}
	if r := findResult(t, match("rack", "RubyGems", "2.9.9"), "CVE-2024-6003"); r.Status != IntelStatusCandidate {
		t.Fatalf("rack 2.9.9 = %+v", r)
	}
	if r := findResult(t, match("rack", "RubyGems", "3.0.0"), "CVE-2024-6003"); r.Status != IntelStatusNotAffected {
		t.Fatalf("rack 3.0.0 = %+v", r)
	}

	// Withdrawn OSV records do not match.
	if out := match("withdrawnpkg", "npm", "1.0.0"); len(out) != 0 {
		t.Fatalf("withdrawn advisory matched: %+v", out)
	}

	// KEV-only package matching: candidate without a version, unknown with a
	// parsed version but no affected range available.
	k := findResult(t, match("kevonly", "npm", ""), "CVE-2025-0001")
	if k.Status != IntelStatusCandidate || !k.KnownExploited || k.Score != 0.42 || k.Percentile != 0.82 {
		t.Fatalf("kevonly unknown version = %+v", k)
	}
	if !containsString(k.Sources, "cisa_kev") || !containsString(k.Sources, "first_epss") {
		t.Fatalf("kevonly sources = %v", k.Sources)
	}
	k = findResult(t, match("kevonly", "npm", "3.0.0"), "CVE-2025-0001")
	if k.Status != IntelStatusUnknown || !k.KnownExploited {
		t.Fatalf("kevonly parsed version without OSV range = %+v", k)
	}
	if out := match("does-not-exist", "npm", "1.0.0"); len(out) != 0 {
		t.Fatalf("unknown package produced results: %+v", out)
	}

	if _, err := c.MatchIntel(IntelMatchRequest{Package: "", Ecosystem: "npm"}); err == nil {
		t.Fatal("empty package was accepted")
	}
	if _, err := c.MatchIntel(IntelMatchRequest{Package: "widget", Ecosystem: "  "}); err == nil {
		t.Fatal("empty ecosystem was accepted")
	}

	// Matching is read-only: it changes no table counts and cannot write a
	// finding/confirmation state.
	for table, want := range before {
		if got := queryCount(t, db, `SELECT count(*) FROM `+table); got != want {
			t.Fatalf("MatchIntel changed %s count from %d to %d", table, want, got)
		}
	}
	if n := queryCount(t, db, `SELECT count(*) FROM sqlite_master WHERE type='table' AND lower(name) LIKE '%finding%'`); n != 0 {
		t.Fatal("unexpected finding table created by feed match")
	}
}

func containsString(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}

func TestIntelVersionComparisons(t *testing.T) {
	semverOrder := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0"}
	for i := 0; i+1 < len(semverOrder); i++ {
		c, ok := compareVersionStrings("npm", "SEMVER", semverOrder[i], semverOrder[i+1])
		if !ok || c >= 0 {
			t.Fatalf("semver %q should sort before %q, got cmp=%d ok=%v", semverOrder[i], semverOrder[i+1], c, ok)
		}
		if c, ok := compareVersionStrings("npm", "SEMVER", semverOrder[i+1], semverOrder[i]); !ok || c <= 0 {
			t.Fatalf("semver reverse %q vs %q cmp=%d ok=%v", semverOrder[i+1], semverOrder[i], c, ok)
		}
	}
	if c, ok := compareVersionStrings("npm", "SEMVER", "v1.2.3+build.5", "1.2.3+build.9"); !ok || c != 0 {
		t.Fatalf("semver build metadata compare = %d ok=%v", c, ok)
	}
	if c, ok := compareVersionStrings("npm", "SEMVER", "1.2", "1.2.0"); !ok || c != 0 {
		t.Fatalf("short semver compare = %d ok=%v", c, ok)
	}

	pepOrder := []string{"1.0.dev1", "1.0a1", "1.0b1", "1.0rc1", "1.0", "1.0.post1.dev1", "1.0.post1", "1.1"}
	for i := 0; i+1 < len(pepOrder); i++ {
		c, ok := compareVersionStrings("pypi", "ECOSYSTEM", pepOrder[i], pepOrder[i+1])
		if !ok || c >= 0 {
			t.Fatalf("PEP440 %q should sort before %q, got cmp=%d ok=%v", pepOrder[i], pepOrder[i+1], c, ok)
		}
	}
	if c, ok := compareVersionStrings("pypi", "ECOSYSTEM", "1.0", "1.0.0"); !ok || c != 0 {
		t.Fatalf("PEP440 1.0 vs 1.0.0 cmp=%d ok=%v", c, ok)
	}
	if c, ok := compareVersionStrings("pypi", "ECOSYSTEM", "1.0+ubuntu.1", "1.0"); !ok || c <= 0 {
		t.Fatalf("PEP440 local version ordering cmp=%d ok=%v", c, ok)
	}

	gemOrder := []string{"1.0.a", "1.0.0", "1.0.1", "1.1"}
	for i := 0; i+1 < len(gemOrder); i++ {
		c, ok := compareVersionStrings("rubygems", "ECOSYSTEM", gemOrder[i], gemOrder[i+1])
		if !ok || c >= 0 {
			t.Fatalf("Gem %q should sort before %q, cmp=%d ok=%v", gemOrder[i], gemOrder[i+1], c, ok)
		}
	}
	if c, ok := compareVersionStrings("rubygems", "ECOSYSTEM", "1.0.0.rc1", "1.0.0"); !ok || c >= 0 {
		t.Fatalf("Gem rc ordering cmp=%d ok=%v", c, ok)
	}
	if c, ok := compareVersionStrings("maven", "ECOSYSTEM", "1.0.Final", "1.0.1"); ok || c != 0 {
		t.Fatalf("ambiguous Maven qualifier should be incomparable, got cmp=%d ok=%v", c, ok)
	}
	if c, ok := compareVersionStrings("maven", "ECOSYSTEM", "1.2", "1.10"); !ok || c >= 0 {
		t.Fatalf("plain numeric Maven compare cmp=%d ok=%v", c, ok)
	}
	if _, ok := compareVersionStrings("npm", "SEMVER", "1.0.0", "not-a-version"); ok {
		t.Fatal("invalid semver compared successfully")
	}
}
