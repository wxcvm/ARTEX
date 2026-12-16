package kbclient

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Intel feed directory import and provenance.
//
// The CVE corpus keeps its original cve/cve_fts tables. Local threat-intel feeds
// are normalized into side tables in the same SQLite file:
//
//	cve_kev            CISA Known Exploited Vulnerabilities
//	cve_epss           FIRST EPSS score / percentile
//	cve_osv            OSV affected package records
//	cve_osv_ranges     OSV affected ranges (events stored as JSON + first bounds)
//	cve_osv_versions   OSV explicitly affected versions
//	cve_intel_sources  per-feed/source status, cursor, freshness and row count
//
// A feed replacement is one SQLite transaction. A failed or truncated feed
// leaves both the previous normalized rows and the previous source status
// untouched.

const (
	IntelFeedKEV  = "kev"
	IntelFeedEPSS = "epss"
	IntelFeedOSV  = "osv"
	IntelFeedNVD  = "nvd"
)

// IntelFeedFile identifies one local feed file. Source may be nvd, kev
// (cisa_kev), epss (first_epss) or osv; when empty it is inferred from the
// path and extension.
type IntelFeedFile struct {
	Source string `json:"source"`
	Path   string `json:"path"`
}

// IntelFeedStatus is the provenance/freshness row for one imported source.
// OSV is tracked per ecosystem (source = "osv:<ecosystem>"), while KEV, EPSS
// and NVD use the source names "cisa_kev", "first_epss" and "nvd".
type IntelFeedStatus struct {
	Source     string `json:"source"`
	Feed       string `json:"feed"`
	Status     string `json:"status"`
	Cursor     string `json:"cursor,omitempty"`
	UpdatedAt  string `json:"updated_at"`
	ImportedAt string `json:"imported_at"`
	Count      int    `json:"count"`
	Checksum   string `json:"checksum,omitempty"`
	Path       string `json:"path,omitempty"`
	Error      string `json:"error,omitempty"`
}

// IntelImportResult summarizes one ImportIntelFeeds/SyncIntel call. Feeds is
// the list of source-status rows written by this call, not a full status dump.
type IntelImportResult struct {
	Files    int               `json:"files"`
	Imported int               `json:"imported"`
	Feeds    []IntelFeedStatus `json:"feeds"`
	Errors   []string          `json:"errors,omitempty"`
}

// IntelMatchRequest asks whether a package version is in the affected range of
// known advisories. Version may be empty when only a KEV-exposed package name
// is known; in that case the result is at most a candidate, never a finding.
type IntelMatchRequest struct {
	Package   string `json:"package"`
	Ecosystem string `json:"ecosystem"`
	Version   string `json:"version"`
}

// IntelMatchResult is an advisory applicability candidate, not a confirmed
// finding. Status is one of candidate, not_affected or unknown.
type IntelMatchResult struct {
	CVE            string   `json:"cve"`
	Status         string   `json:"status"`
	Score          float64  `json:"score"`
	Percentile     float64  `json:"percentile"`
	KnownExploited bool     `json:"known_exploited"`
	Rationale      string   `json:"rationale"`
	Sources        []string `json:"sources"`
}

// Applicability statuses. There is deliberately no "confirmed" value.
const (
	IntelStatusCandidate   = "candidate"
	IntelStatusNotAffected = "not_affected"
	IntelStatusUnknown     = "unknown"
)

// IntelSourceSummary is the freshness/source summary embedded in the CVE
// status endpoint.
type IntelSourceSummary struct {
	Total           int               `json:"total"`
	OK              int               `json:"ok"`
	Error           int               `json:"error"`
	Stale           int               `json:"stale"`
	LatestUpdatedAt string            `json:"latest_updated_at,omitempty"`
	StaleAfterHours int               `json:"stale_after_hours"`
	Sources         []IntelFeedStatus `json:"sources"`
}

// DefaultIntelStaleAfter is the age at which a feed is reported as stale.
const DefaultIntelStaleAfter = 7 * 24 * time.Hour

var intelImportMu sync.Mutex

const intelSchemaSQL = `
CREATE TABLE IF NOT EXISTS cve (
    id TEXT PRIMARY KEY, year INTEGER, vendor TEXT, products TEXT,
    published TEXT, desc TEXT, refs TEXT
);
CREATE VIRTUAL TABLE IF NOT EXISTS cve_fts USING fts5(
    id, vendor, products, desc, content='cve', content_rowid='rowid',
    tokenize='unicode61 remove_diacritics 2'
);

CREATE TABLE IF NOT EXISTS cve_intel_sources (
    source TEXT PRIMARY KEY,
    feed TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'ok',
    cursor TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    imported_at TEXT NOT NULL,
    count INTEGER NOT NULL DEFAULT 0,
    checksum TEXT NOT NULL DEFAULT '',
    path TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS cve_kev (
    cve_id TEXT PRIMARY KEY,
    vendor TEXT NOT NULL DEFAULT '',
    product TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    required_action TEXT NOT NULL DEFAULT '',
    date_added TEXT NOT NULL DEFAULT '',
    due_date TEXT NOT NULL DEFAULT '',
    known_ransomware_campaign_use TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    cwes_json TEXT NOT NULL DEFAULT '[]',
    source TEXT NOT NULL DEFAULT 'kev',
    updated_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_cve_kev_product ON cve_kev(product COLLATE NOCASE);

CREATE TABLE IF NOT EXISTS cve_epss (
    cve_id TEXT PRIMARY KEY,
    score REAL NOT NULL,
    percentile REAL NOT NULL,
    model_version TEXT NOT NULL DEFAULT '',
    score_date TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT 'epss',
    updated_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_cve_epss_score ON cve_epss(score DESC);

CREATE TABLE IF NOT EXISTS cve_osv (
    osv_id TEXT NOT NULL,
    ecosystem TEXT NOT NULL,
    ecosystem_raw TEXT NOT NULL,
    package_name TEXT NOT NULL,
    package_norm TEXT NOT NULL,
    cve_id TEXT NOT NULL DEFAULT '',
    cve_ids_json TEXT NOT NULL DEFAULT '[]',
    aliases_json TEXT NOT NULL DEFAULT '[]',
    summary TEXT NOT NULL DEFAULT '',
    details TEXT NOT NULL DEFAULT '',
    published TEXT NOT NULL DEFAULT '',
    modified TEXT NOT NULL DEFAULT '',
    withdrawn TEXT NOT NULL DEFAULT '',
    severity_json TEXT NOT NULL DEFAULT '[]',
    references_json TEXT NOT NULL DEFAULT '[]',
    source TEXT NOT NULL,
    PRIMARY KEY (osv_id, ecosystem_raw, package_name)
);
CREATE INDEX IF NOT EXISTS idx_cve_osv_package ON cve_osv(ecosystem, package_norm);
CREATE INDEX IF NOT EXISTS idx_cve_osv_cve ON cve_osv(cve_id);
CREATE INDEX IF NOT EXISTS idx_cve_osv_source ON cve_osv(source);

CREATE TABLE IF NOT EXISTS cve_osv_ranges (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    source TEXT NOT NULL,
    osv_id TEXT NOT NULL,
    ecosystem TEXT NOT NULL,
    ecosystem_raw TEXT NOT NULL,
    package_name TEXT NOT NULL,
    cve_id TEXT NOT NULL DEFAULT '',
    range_type TEXT NOT NULL,
    introduced TEXT NOT NULL DEFAULT '',
    fixed TEXT NOT NULL DEFAULT '',
    last_affected TEXT NOT NULL DEFAULT '',
    "limit" TEXT NOT NULL DEFAULT '',
    events_json TEXT NOT NULL DEFAULT '[]'
);
CREATE INDEX IF NOT EXISTS idx_cve_osv_ranges_osv ON cve_osv_ranges(osv_id, ecosystem_raw, package_name);
CREATE INDEX IF NOT EXISTS idx_cve_osv_ranges_source ON cve_osv_ranges(source);

CREATE TABLE IF NOT EXISTS cve_osv_versions (
    source TEXT NOT NULL,
    osv_id TEXT NOT NULL,
    ecosystem TEXT NOT NULL,
    ecosystem_raw TEXT NOT NULL,
    package_name TEXT NOT NULL,
    cve_id TEXT NOT NULL DEFAULT '',
    version TEXT NOT NULL,
    PRIMARY KEY (osv_id, ecosystem_raw, package_name, version)
);
CREATE INDEX IF NOT EXISTS idx_cve_osv_versions_source ON cve_osv_versions(source);
`

func openIntelWriteDB(dbPath string) (*sql.DB, error) {
	dbPath = strings.TrimSpace(dbPath)
	if dbPath == "" {
		return nil, errors.New("cve.intel: database path is empty")
	}
	dsn := "file:" + dbPath + "?_pragma=busy_timeout(15000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("cve.intel: open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("cve.intel: ping database: %w", err)
	}
	return db, nil
}

func ensureIntelSchema(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, intelSchemaSQL); err != nil {
		return fmt.Errorf("cve.intel: ensure schema: %w", err)
	}
	return nil
}

func normalizeFeedKind(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "kev", "cisa_kev", "cisa-kev", "known_exploited_vulnerabilities":
		return IntelFeedKEV
	case "epss", "first_epss", "first-epss":
		return IntelFeedEPSS
	case "osv":
		return IntelFeedOSV
	case "nvd":
		return IntelFeedNVD
	default:
		return ""
	}
}

func classifyFeedPath(path string) string {
	lower := strings.ToLower(filepath.ToSlash(path))
	base := filepath.Base(filepath.FromSlash(lower))
	ext := strings.ToLower(filepath.Ext(base))
	segments := strings.Split(strings.Trim(lower, "/"), "/")
	dirHint := ""
	for _, seg := range segments[:max(0, len(segments)-1)] {
		switch seg {
		case "kev", "cisa_kev", "cisa-kev":
			dirHint = IntelFeedKEV
		case "epss", "first_epss", "first-epss":
			dirHint = IntelFeedEPSS
		case "nvd":
			dirHint = IntelFeedNVD
		case "osv":
			dirHint = IntelFeedOSV
		}
	}
	switch ext {
	case ".csv":
		if dirHint == IntelFeedEPSS || strings.Contains(base, "epss") {
			return IntelFeedEPSS
		}
	case ".json", ".jsonl", ".ndjson":
		if dirHint != "" {
			return dirHint
		}
		switch {
		case strings.Contains(base, "known_exploited") || strings.Contains(base, "kev"):
			return IntelFeedKEV
		case strings.Contains(base, "nvd"):
			return IntelFeedNVD
		case strings.Contains(base, "osv") || ext == ".jsonl" || ext == ".ndjson":
			return IntelFeedOSV
		}
	}
	return ""
}

// LocalFeedDir discovers supported local feed files below dir. Directory names
// may carry the source (feeds/kev/a.json, feeds/osv/npm.jsonl), and the common
// flat names kev.json / known_exploited_vulnerabilities.json, epss.csv,
// osv.json / osv.jsonl and nvd.json are recognized as well. Discovery performs
// no network access.
func LocalFeedDir(dir string) ([]IntelFeedFile, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, errors.New("cve.intel: feed directory is empty")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("cve.intel: stat feed directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("cve.intel: %s is not a directory", dir)
	}
	var out []IntelFeedFile
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			rel = path
		}
		src := classifyFeedPath(filepath.ToSlash(rel))
		if src == "" {
			return nil
		}
		out = append(out, IntelFeedFile{Source: src, Path: path})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("cve.intel: scan feed directory: %w", err)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// SyncIntel imports every supported local feed found below feedDir. It is the
// offline counterpart of SyncCVE and never opens a network connection.
func SyncIntel(ctx context.Context, dbPath, feedDir string) (*IntelImportResult, error) {
	feeds, err := LocalFeedDir(feedDir)
	if err != nil {
		return nil, err
	}
	if len(feeds) == 0 {
		return nil, fmt.Errorf("cve.intel: no supported feed files found in %s", feedDir)
	}
	return ImportIntelFeeds(ctx, dbPath, feeds...)
}

// ImportIntelDir is a convenience alias for SyncIntel.
func ImportIntelDir(ctx context.Context, dbPath, feedDir string) (*IntelImportResult, error) {
	return SyncIntel(ctx, dbPath, feedDir)
}

// ImportIntelFeeds imports the supplied local files into the CVE SQLite
// database. Each feed/source is replaced atomically; errors are isolated per
// feed and returned together, with successfully imported feeds retained.
func ImportIntelFeeds(ctx context.Context, dbPath string, feeds ...IntelFeedFile) (*IntelImportResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	res := &IntelImportResult{Feeds: []IntelFeedStatus{}}
	if len(feeds) == 0 {
		return res, errors.New("cve.intel: no feeds supplied")
	}
	intelImportMu.Lock()
	defer intelImportMu.Unlock()

	db, err := openIntelWriteDB(dbPath)
	if err != nil {
		return res, err
	}
	defer db.Close()
	if err := ensureIntelSchema(ctx, db); err != nil {
		return res, err
	}

	var errs []string
	for _, feed := range feeds {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err.Error())
			break
		}
		kind := normalizeFeedKind(feed.Source)
		if kind == "" {
			kind = classifyFeedPath(feed.Path)
		}
		if kind == "" {
			errs = append(errs, fmt.Sprintf("%s: unsupported feed source or path", feed.Path))
			continue
		}
		path := strings.TrimSpace(feed.Path)
		if path == "" {
			errs = append(errs, fmt.Sprintf("%s: empty feed path", kind))
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		sum := sha256.Sum256(data)
		checksum := hex.EncodeToString(sum[:])
		fallbackTime := time.Now().UTC()
		if st, statErr := os.Stat(path); statErr == nil {
			fallbackTime = st.ModTime().UTC()
		}
		statuses, n, err := importIntelFile(ctx, db, kind, path, data, checksum, fallbackTime)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", path, err))
			continue
		}
		res.Files++
		res.Imported += n
		res.Feeds = append(res.Feeds, statuses...)
	}
	if len(errs) > 0 {
		res.Errors = errs
		return res, fmt.Errorf("cve.intel: %d feed operation(s) failed: %s", len(errs), strings.Join(errs, "; "))
	}
	return res, nil
}

// IntelStatus returns imported feed source status rows. A database without the
// intel tables returns an empty list, not an error.
func (c *CVEClient) IntelStatus() ([]IntelFeedStatus, error) {
	out := []IntelFeedStatus{}
	if c == nil || c.db == nil {
		return out, nil
	}
	ok, err := tableExists(c.db, "cve_intel_sources")
	if err != nil || !ok {
		return out, err
	}
	rows, err := c.db.Query(`SELECT source, feed, status, cursor, updated_at, imported_at, count, checksum, path, error
		FROM cve_intel_sources ORDER BY feed, source`)
	if err != nil {
		return out, fmt.Errorf("cve.intel: read feed status: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s IntelFeedStatus
		if err := rows.Scan(&s.Source, &s.Feed, &s.Status, &s.Cursor, &s.UpdatedAt, &s.ImportedAt, &s.Count, &s.Checksum, &s.Path, &s.Error); err != nil {
			return out, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// FeedStatuses is an alias for IntelStatus that drops the error for read-only
// status displays.
func (c *CVEClient) FeedStatuses() []IntelFeedStatus {
	rows, err := c.IntelStatus()
	if err != nil {
		return []IntelFeedStatus{}
	}
	return rows
}

// SummarizeIntelStatus builds the feed freshness/source summary used by
// GET /api/cve/status.
func SummarizeIntelStatus(feeds []IntelFeedStatus, now time.Time, staleAfter time.Duration) IntelSourceSummary {
	if staleAfter <= 0 {
		staleAfter = DefaultIntelStaleAfter
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if feeds == nil {
		feeds = []IntelFeedStatus{}
	}
	sum := IntelSourceSummary{
		Total:           len(feeds),
		StaleAfterHours: int(staleAfter / time.Hour),
		Sources:         feeds,
	}
	var latest time.Time
	for _, f := range feeds {
		if strings.EqualFold(f.Status, "ok") || f.Status == "" {
			sum.OK++
		} else {
			sum.Error++
		}
		t, err := parseIntelTime(f.UpdatedAt)
		if err != nil || !strings.EqualFold(f.Status, "ok") || now.Sub(t) > staleAfter {
			sum.Stale++
		}
		if err == nil && t.After(latest) {
			latest = t
		}
	}
	if !latest.IsZero() {
		sum.LatestUpdatedAt = latest.UTC().Format(time.RFC3339)
	}
	return sum
}

func tableExists(db *sql.DB, name string) (bool, error) {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type IN ('table','view') AND name = ?`, name).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}
