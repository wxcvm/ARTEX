package kbclient

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var cveIDPattern = regexp.MustCompile(`(?i)^CVE-\d{4}-\d{4,}$`)

func parseIntelTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, errors.New("empty timestamp")
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000Z07:00",
		"2006-01-02T15:04:05.000-0700",
		"2006-01-02T15:04:05-0700",
		"2006-01-02T15:04:05.000",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
		"01/02/2006 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized timestamp %q", raw)
}

func formatIntelTime(t, fallback time.Time) string {
	if t.IsZero() {
		t = fallback
	}
	if t.IsZero() {
		t = time.Now()
	}
	return t.UTC().Format(time.RFC3339)
}

func newFeedStatus(source, feed, cursor string, updated, fallback time.Time, count int, checksum, path string) IntelFeedStatus {
	updatedAt := formatIntelTime(updated, fallback)
	if strings.TrimSpace(cursor) == "" {
		cursor = updatedAt
	}
	return IntelFeedStatus{
		Source: source, Feed: feed, Status: "ok", Cursor: cursor,
		UpdatedAt: updatedAt, ImportedAt: time.Now().UTC().Format(time.RFC3339),
		Count: count, Checksum: checksum, Path: path,
	}
}

func upsertFeedStatusTx(ctx context.Context, tx *sql.Tx, s IntelFeedStatus) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO cve_intel_sources
		(source, feed, status, cursor, updated_at, imported_at, count, checksum, path, error)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(source) DO UPDATE SET
			feed=excluded.feed, status=excluded.status, cursor=excluded.cursor,
			updated_at=excluded.updated_at, imported_at=excluded.imported_at,
			count=excluded.count, checksum=excluded.checksum, path=excluded.path, error=excluded.error`,
		s.Source, s.Feed, s.Status, s.Cursor, s.UpdatedAt, s.ImportedAt, s.Count, s.Checksum, s.Path, s.Error)
	return err
}

func importIntelFile(ctx context.Context, db *sql.DB, kind, path string, data []byte, checksum string, fallback time.Time) ([]IntelFeedStatus, int, error) {
	switch kind {
	case IntelFeedKEV:
		return importKEVFeed(ctx, db, path, data, checksum, fallback)
	case IntelFeedEPSS:
		return importEPSSFeed(ctx, db, path, data, checksum, fallback)
	case IntelFeedOSV:
		return importOSVFeed(ctx, db, path, data, checksum, fallback)
	case IntelFeedNVD:
		return importNVDFeed(ctx, db, path, data, checksum, fallback)
	default:
		return nil, 0, fmt.Errorf("unsupported feed kind %q", kind)
	}
}

// ---------------------------------------------------------------------------
// CISA KEV
// ---------------------------------------------------------------------------

type kevVulnerability struct {
	CVEID                      string   `json:"cveID"`
	VendorProject              string   `json:"vendorProject"`
	Product                    string   `json:"product"`
	VulnerabilityName          string   `json:"vulnerabilityName"`
	DateAdded                  string   `json:"dateAdded"`
	ShortDescription           string   `json:"shortDescription"`
	RequiredAction             string   `json:"requiredAction"`
	DueDate                    string   `json:"dueDate"`
	KnownRansomwareCampaignUse string   `json:"knownRansomwareCampaignUse"`
	Notes                      string   `json:"notes"`
	CWEs                       []string `json:"cwes"`
}

type kevCatalog struct {
	Title           string             `json:"title"`
	CatalogVersion  string             `json:"catalogVersion"`
	DateReleased    string             `json:"dateReleased"`
	Count           int                `json:"count"`
	Vulnerabilities []kevVulnerability `json:"vulnerabilities"`
}

func parseKEVFeed(data []byte) ([]kevVulnerability, string, time.Time, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, "", time.Time{}, fmt.Errorf("parse KEV JSON: %w", err)
	}
	rawVulns, ok := top["vulnerabilities"]
	if !ok {
		return nil, "", time.Time{}, errors.New("parse KEV JSON: missing vulnerabilities array")
	}
	var cat kevCatalog
	if err := json.Unmarshal(data, &cat); err != nil {
		return nil, "", time.Time{}, fmt.Errorf("parse KEV catalog: %w", err)
	}
	_ = rawVulns
	rows := make([]kevVulnerability, 0, len(cat.Vulnerabilities))
	pos := make(map[string]int, len(cat.Vulnerabilities))
	for i, v := range cat.Vulnerabilities {
		id := strings.ToUpper(strings.TrimSpace(v.CVEID))
		if !cveIDPattern.MatchString(id) {
			return nil, "", time.Time{}, fmt.Errorf("KEV entry %d has invalid cveID %q", i, v.CVEID)
		}
		v.CVEID = id
		if v.CWEs == nil {
			v.CWEs = []string{}
		}
		if idx, ok := pos[id]; ok {
			rows[idx] = v
			continue
		}
		pos[id] = len(rows)
		rows = append(rows, v)
	}
	cursor := strings.TrimSpace(cat.CatalogVersion)
	if cursor == "" {
		cursor = strings.TrimSpace(cat.DateReleased)
	}
	released, _ := parseIntelTime(cat.DateReleased)
	return rows, cursor, released, nil
}

func importKEVFeed(ctx context.Context, db *sql.DB, path string, data []byte, checksum string, fallback time.Time) ([]IntelFeedStatus, int, error) {
	rows, cursor, released, err := parseKEVFeed(data)
	if err != nil {
		return nil, 0, err
	}
	status := newFeedStatus("cisa_kev", IntelFeedKEV, cursor, released, fallback, len(rows), checksum, path)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM cve_kev`); err != nil {
		return nil, 0, err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO cve_kev
		(cve_id, vendor, product, name, description, required_action, date_added, due_date,
		 known_ransomware_campaign_use, notes, cwes_json, source, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, 0, err
	}
	defer stmt.Close()
	for _, v := range rows {
		cwes, _ := json.Marshal(v.CWEs)
		if _, err := stmt.ExecContext(ctx,
			v.CVEID, v.VendorProject, v.Product, v.VulnerabilityName, v.ShortDescription,
			v.RequiredAction, v.DateAdded, v.DueDate, v.KnownRansomwareCampaignUse,
			v.Notes, string(cwes), "cisa_kev", status.UpdatedAt); err != nil {
			return nil, 0, err
		}
	}
	if err := upsertFeedStatusTx(ctx, tx, status); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return []IntelFeedStatus{status}, len(rows), nil
}

// ---------------------------------------------------------------------------
// FIRST EPSS CSV
// ---------------------------------------------------------------------------

type epssRow struct {
	CVE          string
	Score        float64
	Percentile   float64
	ModelVersion string
	ScoreDate    string
}

func parseEPSSFeed(data []byte) ([]epssRow, string, time.Time, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	meta := map[string]string{}
	var kept []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "#") {
			body := strings.TrimLeft(trim, "#")
			for _, part := range strings.Split(body, ",") {
				if kv := strings.SplitN(part, ":", 2); len(kv) == 2 {
					meta[strings.ToLower(strings.TrimSpace(kv[0]))] = strings.TrimSpace(kv[1])
				}
			}
			continue
		}
		kept = append(kept, line)
	}
	if len(kept) == 0 {
		return nil, "", time.Time{}, errors.New("parse EPSS CSV: missing header")
	}
	r := csv.NewReader(strings.NewReader(strings.Join(kept, "\n")))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	header, err := r.Read()
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("parse EPSS CSV header: %w", err)
	}
	cols := map[string]int{}
	for i, h := range header {
		cols[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\uFEFF")))] = i
	}
	cveIdx, okCVE := cols["cve"]
	scoreIdx, okScore := cols["epss"]
	pctIdx, okPct := cols["percentile"]
	if !okCVE || !okScore || !okPct {
		return nil, "", time.Time{}, errors.New("parse EPSS CSV: required columns cve, epss, percentile not found")
	}
	modelIdx, hasModelCol := cols["model_version"]
	dateIdx, hasDateCol := cols["score_date"]
	maxIdx := cveIdx
	if scoreIdx > maxIdx {
		maxIdx = scoreIdx
	}
	if pctIdx > maxIdx {
		maxIdx = pctIdx
	}
	metaModel := strings.TrimSpace(meta["model_version"])
	metaDate := strings.TrimSpace(meta["score_date"])
	rows := []epssRow{}
	pos := map[string]int{}
	var latestRowDate time.Time
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", time.Time{}, fmt.Errorf("parse EPSS CSV: %w", err)
		}
		if len(rec) == 0 {
			continue
		}
		if len(rec) <= maxIdx {
			return nil, "", time.Time{}, fmt.Errorf("parse EPSS CSV: short row with %d fields", len(rec))
		}
		cve := strings.ToUpper(strings.TrimSpace(rec[cveIdx]))
		if !cveIDPattern.MatchString(cve) {
			return nil, "", time.Time{}, fmt.Errorf("parse EPSS CSV: invalid CVE id %q", rec[cveIdx])
		}
		score, err := strconv.ParseFloat(strings.TrimSpace(rec[scoreIdx]), 64)
		if err != nil || math.IsNaN(score) || math.IsInf(score, 0) || score < 0 || score > 1 {
			return nil, "", time.Time{}, fmt.Errorf("parse EPSS CSV: invalid score in %s: %q", cve, rec[scoreIdx])
		}
		pct, err := strconv.ParseFloat(strings.TrimSpace(rec[pctIdx]), 64)
		if err != nil || math.IsNaN(pct) || math.IsInf(pct, 0) || pct < 0 || pct > 1 {
			return nil, "", time.Time{}, fmt.Errorf("parse EPSS CSV: invalid percentile in %s: %q", cve, rec[pctIdx])
		}
		model := metaModel
		if hasModelCol && modelIdx < len(rec) && strings.TrimSpace(rec[modelIdx]) != "" {
			model = strings.TrimSpace(rec[modelIdx])
		}
		scoreDate := metaDate
		if hasDateCol && dateIdx < len(rec) && strings.TrimSpace(rec[dateIdx]) != "" {
			scoreDate = strings.TrimSpace(rec[dateIdx])
		}
		if t, err := parseIntelTime(scoreDate); err == nil && t.After(latestRowDate) {
			latestRowDate = t
		}
		row := epssRow{CVE: cve, Score: score, Percentile: pct, ModelVersion: model, ScoreDate: scoreDate}
		if idx, ok := pos[cve]; ok {
			rows[idx] = row
			continue
		}
		pos[cve] = len(rows)
		rows = append(rows, row)
	}
	cursor := metaDate
	if cursor == "" {
		cursor = metaModel
	}
	updated, _ := parseIntelTime(metaDate)
	if updated.IsZero() {
		updated = latestRowDate
	}
	return rows, cursor, updated, nil
}

func importEPSSFeed(ctx context.Context, db *sql.DB, path string, data []byte, checksum string, fallback time.Time) ([]IntelFeedStatus, int, error) {
	rows, cursor, updated, err := parseEPSSFeed(data)
	if err != nil {
		return nil, 0, err
	}
	status := newFeedStatus("first_epss", IntelFeedEPSS, cursor, updated, fallback, len(rows), checksum, path)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM cve_epss`); err != nil {
		return nil, 0, err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO cve_epss
		(cve_id, score, percentile, model_version, score_date, source, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, 0, err
	}
	defer stmt.Close()
	for _, row := range rows {
		if _, err := stmt.ExecContext(ctx, row.CVE, row.Score, row.Percentile, row.ModelVersion, row.ScoreDate, "first_epss", status.UpdatedAt); err != nil {
			return nil, 0, err
		}
	}
	if err := upsertFeedStatusTx(ctx, tx, status); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return []IntelFeedStatus{status}, len(rows), nil
}

// ---------------------------------------------------------------------------
// OSV JSON / JSON Lines
// ---------------------------------------------------------------------------

type osvVulnerability struct {
	SchemaVersion string            `json:"schema_version"`
	ID            string            `json:"id"`
	Modified      string            `json:"modified"`
	Published     string            `json:"published"`
	Withdrawn     string            `json:"withdrawn"`
	Aliases       []string          `json:"aliases"`
	Summary       string            `json:"summary"`
	Details       string            `json:"details"`
	Severity      []json.RawMessage `json:"severity"`
	References    []json.RawMessage `json:"references"`
	Affected      []osvAffected     `json:"affected"`
}

type osvAffected struct {
	Package  osvPackage    `json:"package"`
	Ranges   []osvRawRange `json:"ranges"`
	Versions []string      `json:"versions"`
}

type osvPackage struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
}

type osvRawRange struct {
	Type   string                       `json:"type"`
	Repo   string                       `json:"repo"`
	Events []map[string]json.RawMessage `json:"events"`
}

type osvRangeRow struct {
	RangeType    string
	Introduced   string
	Fixed        string
	LastAffected string
	Limit        string
	EventsJSON   string
}

type osvPackageRow struct {
	Source         string
	OSVID          string
	Ecosystem      string
	EcosystemRaw   string
	PackageName    string
	PackageNorm    string
	CVEPrimary     string
	CVEIDsJSON     string
	AliasesJSON    string
	Summary        string
	Details        string
	Published      string
	Modified       string
	Withdrawn      string
	SeverityJSON   string
	ReferencesJSON string
	Ranges         []osvRangeRow
	Versions       []string
}

func decodeOSVRecords(data []byte) ([]osvVulnerability, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, errors.New("parse OSV: empty feed")
	}
	if data[0] == '[' {
		var arr []osvVulnerability
		if err := json.Unmarshal(data, &arr); err != nil {
			return nil, fmt.Errorf("parse OSV JSON array: %w", err)
		}
		return arr, nil
	}
	if data[0] != '{' {
		return nil, errors.New("parse OSV: expected JSON object, array or JSON Lines objects")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var out []osvVulnerability
	for {
		var v osvVulnerability
		err := dec.Decode(&v)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse OSV record %d: %w", len(out)+1, err)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, errors.New("parse OSV: no records")
	}
	return out, nil
}

func normalizeEcosystem(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return ""
	}
	if idx := strings.IndexByte(s, ':'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	switch s {
	case "golang", "go":
		return "go"
	case "cargo", "crates", "crate", "rust", "crates.io":
		return "crates.io"
	case "pip", "python", "python3", "pypi":
		return "pypi"
	case "gem", "ruby", "rubygems":
		return "rubygems"
	case "npmjs", "node", "nodejs", "npm":
		return "npm"
	case "composer", "php", "packagist":
		return "packagist"
	case "dotnet", "nuget":
		return "nuget"
	case "java", "maven":
		return "maven"
	case "github actions", "github-actions", "actions":
		return "github-actions"
	case "swifturl", "swift":
		return "swift"
	default:
		return s
	}
}

func normalizePackageName(ecosystem, name string) string {
	s := strings.TrimSpace(name)
	switch ecosystem {
	case "pypi":
		s = strings.ToLower(s)
		var b strings.Builder
		lastSep := false
		for _, r := range s {
			if r == '-' || r == '_' || r == '.' {
				if !lastSep {
					b.WriteByte('-')
					lastSep = true
				}
				continue
			}
			lastSep = false
			b.WriteRune(r)
		}
		return b.String()
	case "npm", "nuget", "rubygems", "crates.io", "hex", "pub", "packagist", "github-actions", "alpine", "debian", "ubuntu":
		return strings.ToLower(s)
	default:
		return s
	}
}

func osvSourceFor(ecosystemRaw string) string {
	raw := strings.ToLower(strings.TrimSpace(ecosystemRaw))
	raw = strings.Join(strings.Fields(raw), " ")
	return "osv:" + raw
}

func cveIDsForOSV(id string, aliases []string) []string {
	seen := map[string]bool{}
	var ids []string
	add := func(s string) {
		s = strings.ToUpper(strings.TrimSpace(s))
		if cveIDPattern.MatchString(s) && !seen[s] {
			seen[s] = true
			ids = append(ids, s)
		}
	}
	add(id)
	for _, a := range aliases {
		add(a)
	}
	return ids
}

func parseOSVFeed(data []byte) ([]osvPackageRow, map[string]osvFeedMeta, error) {
	recs, err := decodeOSVRecords(data)
	if err != nil {
		return nil, nil, err
	}
	var rows []osvPackageRow
	metas := map[string]osvFeedMeta{}
	for i, v := range recs {
		id := strings.TrimSpace(v.ID)
		if id == "" {
			return nil, nil, fmt.Errorf("OSV record %d has empty id", i+1)
		}
		if len(v.Affected) == 0 {
			return nil, nil, fmt.Errorf("OSV record %s has no affected packages", id)
		}
		aliasesJSON, _ := json.Marshal(nonNilStrings(v.Aliases))
		cveIDs := cveIDsForOSV(id, v.Aliases)
		cveIDsJSON, _ := json.Marshal(cveIDs)
		primary := ""
		if len(cveIDs) > 0 {
			primary = cveIDs[0]
		}
		severityJSON := marshalRawList(v.Severity)
		referencesJSON := marshalRawList(v.References)
		modified := strings.TrimSpace(v.Modified)
		eventTime, _ := parseIntelTime(modified)
		if eventTime.IsZero() {
			eventTime, _ = parseIntelTime(v.Published)
		}
		for ai, aff := range v.Affected {
			rawEco := strings.TrimSpace(aff.Package.Ecosystem)
			pkg := strings.TrimSpace(aff.Package.Name)
			eco := normalizeEcosystem(rawEco)
			if eco == "" || pkg == "" {
				return nil, nil, fmt.Errorf("OSV record %s affected[%d] missing package ecosystem or name", id, ai)
			}
			source := osvSourceFor(rawEco)
			prow := osvPackageRow{
				Source: source, OSVID: id, Ecosystem: eco, EcosystemRaw: rawEco,
				PackageName: pkg, PackageNorm: normalizePackageName(eco, pkg),
				CVEPrimary: primary, CVEIDsJSON: string(cveIDsJSON), AliasesJSON: string(aliasesJSON),
				Summary: v.Summary, Details: v.Details, Published: strings.TrimSpace(v.Published),
				Modified: modified, Withdrawn: strings.TrimSpace(v.Withdrawn),
				SeverityJSON: severityJSON, ReferencesJSON: referencesJSON,
			}
			for ri, rr := range aff.Ranges {
				rt := strings.ToUpper(strings.TrimSpace(rr.Type))
				if rt == "" {
					return nil, nil, fmt.Errorf("OSV record %s affected[%d].ranges[%d] has empty type", id, ai, ri)
				}
				if len(rr.Events) == 0 {
					return nil, nil, fmt.Errorf("OSV record %s affected[%d].ranges[%d] has no events", id, ai, ri)
				}
				var events []map[string]string
				var bounds osvRangeRow
				bounds.RangeType = rt
				for ei, ev := range rr.Events {
					if len(ev) != 1 {
						return nil, nil, fmt.Errorf("OSV record %s affected[%d].ranges[%d].events[%d] must have exactly one key", id, ai, ri, ei)
					}
					for key, rawVal := range ev {
						var val string
						if err := json.Unmarshal(rawVal, &val); err != nil {
							return nil, nil, fmt.Errorf("OSV record %s range event %s must be a string", id, key)
						}
						if strings.TrimSpace(val) == "" {
							return nil, nil, fmt.Errorf("OSV record %s range event %s is empty", id, key)
						}
						switch key {
						case "introduced":
							if bounds.Introduced == "" {
								bounds.Introduced = val
							}
						case "fixed":
							if bounds.Fixed == "" {
								bounds.Fixed = val
							}
						case "last_affected":
							if bounds.LastAffected == "" {
								bounds.LastAffected = val
							}
						case "limit":
							if bounds.Limit == "" {
								bounds.Limit = val
							}
						default:
							return nil, nil, fmt.Errorf("OSV record %s has unknown range event %q", id, key)
						}
						events = append(events, map[string]string{key: val})
					}
				}
				eventsJSON, _ := json.Marshal(events)
				bounds.EventsJSON = string(eventsJSON)
				prow.Ranges = append(prow.Ranges, bounds)
			}
			for _, ver := range aff.Versions {
				ver = strings.TrimSpace(ver)
				if ver == "" {
					return nil, nil, fmt.Errorf("OSV record %s has empty affected version", id)
				}
				prow.Versions = append(prow.Versions, ver)
			}
			rows = append(rows, prow)
			m := metas[source]
			if m.feed == "" {
				m.feed = IntelFeedOSV
			}
			if modified != "" {
				if m.cursor == "" || modified > m.cursor {
					m.cursor = modified
				}
			}
			if eventTime.After(m.updated) {
				m.updated = eventTime
			}
			metas[source] = m
		}
	}
	if len(rows) == 0 {
		return nil, nil, errors.New("parse OSV: no affected package records")
	}
	return rows, metas, nil
}

type osvFeedMeta struct {
	feed    string
	cursor  string
	updated time.Time
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func marshalRawList(in []json.RawMessage) string {
	if len(in) == 0 {
		return "[]"
	}
	b, err := json.Marshal(in)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func importOSVFeed(ctx context.Context, db *sql.DB, path string, data []byte, checksum string, fallback time.Time) ([]IntelFeedStatus, int, error) {
	rows, metas, err := parseOSVFeed(data)
	if err != nil {
		return nil, 0, err
	}
	sources := make([]string, 0, len(metas))
	for s := range metas {
		sources = append(sources, s)
	}
	// Stable status ordering.
	for i := 0; i < len(sources); i++ {
		for j := i + 1; j < len(sources); j++ {
			if sources[j] < sources[i] {
				sources[i], sources[j] = sources[j], sources[i]
			}
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	for _, src := range sources {
		for _, q := range []string{
			`DELETE FROM cve_osv_ranges WHERE source = ?`,
			`DELETE FROM cve_osv_versions WHERE source = ?`,
			`DELETE FROM cve_osv WHERE source = ?`,
		} {
			if _, err := tx.ExecContext(ctx, q, src); err != nil {
				return nil, 0, err
			}
		}
	}
	metaStmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO cve_osv
		(osv_id, ecosystem, ecosystem_raw, package_name, package_norm, cve_id,
		 cve_ids_json, aliases_json, summary, details, published, modified, withdrawn,
		 severity_json, references_json, source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, 0, err
	}
	defer metaStmt.Close()
	rangeStmt, err := tx.PrepareContext(ctx, `INSERT INTO cve_osv_ranges
		(source, osv_id, ecosystem, ecosystem_raw, package_name, cve_id, range_type,
		 introduced, fixed, last_affected, "limit", events_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, 0, err
	}
	defer rangeStmt.Close()
	verStmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO cve_osv_versions
		(source, osv_id, ecosystem, ecosystem_raw, package_name, cve_id, version)
		VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, 0, err
	}
	defer verStmt.Close()
	for _, row := range rows {
		if _, err := metaStmt.ExecContext(ctx,
			row.OSVID, row.Ecosystem, row.EcosystemRaw, row.PackageName, row.PackageNorm,
			row.CVEPrimary, row.CVEIDsJSON, row.AliasesJSON, row.Summary, row.Details,
			row.Published, row.Modified, row.Withdrawn, row.SeverityJSON, row.ReferencesJSON, row.Source); err != nil {
			return nil, 0, err
		}
		for _, rg := range row.Ranges {
			if _, err := rangeStmt.ExecContext(ctx,
				row.Source, row.OSVID, row.Ecosystem, row.EcosystemRaw, row.PackageName, row.CVEPrimary,
				rg.RangeType, rg.Introduced, rg.Fixed, rg.LastAffected, rg.Limit, rg.EventsJSON); err != nil {
				return nil, 0, err
			}
		}
		for _, ver := range row.Versions {
			if _, err := verStmt.ExecContext(ctx,
				row.Source, row.OSVID, row.Ecosystem, row.EcosystemRaw, row.PackageName, row.CVEPrimary, ver); err != nil {
				return nil, 0, err
			}
		}
	}
	statuses := make([]IntelFeedStatus, 0, len(sources))
	total := 0
	for _, src := range sources {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM cve_osv WHERE source = ?`, src).Scan(&count); err != nil {
			return nil, 0, err
		}
		m := metas[src]
		st := newFeedStatus(src, IntelFeedOSV, m.cursor, m.updated, fallback, count, checksum, path)
		if err := upsertFeedStatusTx(ctx, tx, st); err != nil {
			return nil, 0, err
		}
		statuses = append(statuses, st)
		total += count
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return statuses, total, nil
}

// ---------------------------------------------------------------------------
// Local NVD API 2.0 JSON
// ---------------------------------------------------------------------------

func importNVDFeed(ctx context.Context, db *sql.DB, path string, data []byte, checksum string, fallback time.Time) ([]IntelFeedStatus, int, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, 0, fmt.Errorf("parse NVD JSON: %w", err)
	}
	if _, ok := top["vulnerabilities"]; !ok {
		return nil, 0, errors.New("parse NVD JSON: missing vulnerabilities array")
	}
	var resp nvdResp
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, 0, fmt.Errorf("parse NVD JSON: %w", err)
	}
	var records []cveRecord
	var latestRaw string
	var latest time.Time
	for _, v := range resp.Vulnerabilities {
		c := v.CVE
		if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(c.ID)), "CVE-") {
			continue
		}
		rec, ok := nvdToRecord(c)
		if !ok {
			continue
		}
		rec.id = strings.ToUpper(strings.TrimSpace(rec.id))
		records = append(records, rec)
		if strings.TrimSpace(c.LastModified) != "" {
			if t, err := parseIntelTime(c.LastModified); err == nil && t.After(latest) {
				latest = t
				latestRaw = c.LastModified
			} else if latestRaw == "" {
				latestRaw = c.LastModified
			}
		}
	}
	status := newFeedStatus("nvd", IntelFeedNVD, latestRaw, latest, fallback, len(records), checksum, path)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	for _, rec := range records {
		if err := upsertCVETx(ctx, tx, rec); err != nil {
			return nil, 0, fmt.Errorf("upsert %s: %w", rec.id, err)
		}
	}
	if err := upsertFeedStatusTx(ctx, tx, status); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return []IntelFeedStatus{status}, len(records), nil
}
