package kbclient

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

type osvStoredRow struct {
	OSVID        string
	Ecosystem    string
	EcosystemRaw string
	PackageName  string
	CVEID        string
	CVEIDsJSON   string
	Source       string
	Withdrawn    string
	Summary      string
}

type osvStoredRange struct {
	RangeType  string
	EventsJSON string
}

type intelAggregate struct {
	CVE                string
	OSVIDs             map[string]bool
	Affected           bool
	Excluded           bool
	Inconclusive       bool
	AffectedReason     string
	InconclusiveReason string
}

type kevStoredRow struct {
	CVE     string
	Vendor  string
	Product string
}

const (
	osvVerdictAffected     = "affected"
	osvVerdictExcluded     = "excluded"
	osvVerdictInconclusive = "inconclusive"
)

// MatchIntel evaluates package-version applicability using the normalized local
// feeds. It is read-only and returns at most candidate/unknown/not_affected;
// feeds never create or confirm a finding.
func (c *CVEClient) MatchIntel(req IntelMatchRequest) ([]IntelMatchResult, error) {
	out := []IntelMatchResult{}
	if c == nil || c.db == nil {
		return out, nil
	}
	req.Package = strings.TrimSpace(req.Package)
	req.Ecosystem = strings.TrimSpace(req.Ecosystem)
	req.Version = strings.TrimSpace(req.Version)
	if req.Package == "" {
		return nil, errors.New("cve.intel: package is required")
	}
	if req.Ecosystem == "" {
		return nil, errors.New("cve.intel: ecosystem is required")
	}
	eco := normalizeEcosystem(req.Ecosystem)
	if eco == "" {
		return nil, errors.New("cve.intel: ecosystem is required")
	}
	pkgNorm := normalizePackageName(eco, req.Package)

	osvOK, err := tableExists(c.db, "cve_osv")
	if err != nil {
		return nil, fmt.Errorf("cve.intel: inspect OSV table: %w", err)
	}
	if osvOK {
		rangesOK, err := tableExists(c.db, "cve_osv_ranges")
		if err != nil {
			return nil, err
		}
		versionsOK, err := tableExists(c.db, "cve_osv_versions")
		if err != nil {
			return nil, err
		}
		osvOK = rangesOK && versionsOK
	}
	kevOK, err := tableExists(c.db, "cve_kev")
	if err != nil {
		return nil, fmt.Errorf("cve.intel: inspect KEV table: %w", err)
	}
	epssOK, err := tableExists(c.db, "cve_epss")
	if err != nil {
		return nil, fmt.Errorf("cve.intel: inspect EPSS table: %w", err)
	}
	if !osvOK && !kevOK {
		return out, nil
	}

	versionUsable := versionParsedForEcosystem(eco, req.Version)
	aggregates := map[string]*intelAggregate{}
	var order []string
	getAgg := func(cve string) *intelAggregate {
		if a, ok := aggregates[cve]; ok {
			return a
		}
		a := &intelAggregate{CVE: cve, OSVIDs: map[string]bool{}}
		aggregates[cve] = a
		order = append(order, cve)
		return a
	}

	if osvOK {
		rows, err := loadOSVStoredRows(c.db, eco, pkgNorm)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			ranges, versions, err := loadOSVRangesAndVersions(c.db, row)
			if err != nil {
				return nil, err
			}
			verdict, reason := evaluateOSVStoredRow(eco, req.Version, ranges, versions)
			ids := osvRowCVEIDs(row)
			for _, cve := range ids {
				a := getAgg(cve)
				a.OSVIDs[row.OSVID] = true
				switch verdict {
				case osvVerdictAffected:
					a.Affected = true
					if a.AffectedReason == "" {
						a.AffectedReason = reason
					}
				case osvVerdictExcluded:
					a.Excluded = true
				default:
					a.Inconclusive = true
					if a.InconclusiveReason == "" {
						a.InconclusiveReason = reason
					}
				}
			}
		}
	}

	kevByCVE := map[string]kevStoredRow{}
	var kevRows []kevStoredRow
	if kevOK {
		kevRows, err = loadKEVStoredRows(c.db)
		if err != nil {
			return nil, err
		}
		for _, k := range kevRows {
			kevByCVE[k.CVE] = k
		}
	}

	epssFor := func(cve string) (float64, float64, bool, error) {
		if !epssOK {
			return 0, 0, false, nil
		}
		var score, pct float64
		err := c.db.QueryRow(`SELECT score, percentile FROM cve_epss WHERE cve_id = ?`, cve).Scan(&score, &pct)
		if err == sql.ErrNoRows {
			return 0, 0, false, nil
		}
		if err != nil {
			return 0, 0, false, fmt.Errorf("cve.intel: read EPSS for %s: %w", cve, err)
		}
		return score, pct, true, nil
	}

	results := make([]IntelMatchResult, 0, len(order)+len(kevRows))
	for _, cve := range order {
		a := aggregates[cve]
		_, known := kevByCVE[cve]
		score, pct, hasEPSS, err := epssFor(cve)
		if err != nil {
			return nil, err
		}
		sources := make([]string, 0, len(a.OSVIDs)+2)
		osvIDs := make([]string, 0, len(a.OSVIDs))
		for id := range a.OSVIDs {
			osvIDs = append(osvIDs, id)
		}
		sort.Strings(osvIDs)
		for _, id := range osvIDs {
			sources = append(sources, "osv:"+id)
		}
		if known {
			sources = append(sources, "cisa_kev")
		}
		if hasEPSS {
			sources = append(sources, "first_epss")
		}
		res := IntelMatchResult{
			CVE: cve, Score: score, Percentile: pct, KnownExploited: known, Sources: sources,
		}
		switch {
		case a.Affected:
			res.Status = IntelStatusCandidate
			res.Rationale = "candidate only: installed version falls inside an affected OSV range (" + a.AffectedReason + "); local feeds do not confirm an exploitable finding"
		case known && !versionUsable:
			res.Status = IntelStatusCandidate
			res.Rationale = "candidate only: CISA KEV lists this CVE as known exploited and the installed version is missing or unparseable; applicability is not proven"
		case a.Inconclusive:
			res.Status = IntelStatusUnknown
			reason := a.InconclusiveReason
			if reason == "" {
				reason = "affected ranges could not be evaluated for the installed version"
			}
			res.Rationale = "unknown: " + reason
		case a.Excluded:
			res.Status = IntelStatusNotAffected
			res.Rationale = "not_affected: the installed version was parsed and excluded by every affected OSV range"
			if known {
				res.Rationale += "; the CISA KEV listing does not establish that this installed version is affected"
			}
		default:
			res.Status = IntelStatusUnknown
			res.Rationale = "unknown: no conclusive OSV range or KEV applicability evidence"
		}
		results = append(results, res)
	}

	// KEV entries also act as a package-name-only signal. Without OSV ranges
	// they can only produce a candidate when the installed version is unknown.
	if kevOK {
		for _, k := range kevRows {
			if _, exists := aggregates[k.CVE]; exists {
				continue
			}
			if !kevMatchesPackage(k, req.Package) {
				continue
			}
			score, pct, hasEPSS, err := epssFor(k.CVE)
			if err != nil {
				return nil, err
			}
			sources := []string{"cisa_kev"}
			if hasEPSS {
				sources = append(sources, "first_epss")
			}
			res := IntelMatchResult{
				CVE: k.CVE, Score: score, Percentile: pct, KnownExploited: true, Sources: sources,
			}
			if !versionUsable {
				res.Status = IntelStatusCandidate
				res.Rationale = "candidate only: CISA KEV lists this product/CVE as known exploited and the installed version is missing or unparseable; applicability is not proven"
			} else {
				res.Status = IntelStatusUnknown
				res.Rationale = fmt.Sprintf("unknown: CISA KEV lists this product/CVE as known exploited, but no OSV affected range is available to compare installed version %q", req.Version)
			}
			results = append(results, res)
		}
	}

	sort.SliceStable(results, func(i, j int) bool {
		pi, pj := intelStatusRank(results[i].Status), intelStatusRank(results[j].Status)
		if pi != pj {
			return pi < pj
		}
		if results[i].KnownExploited != results[j].KnownExploited {
			return results[i].KnownExploited
		}
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].CVE < results[j].CVE
	})
	return results, nil
}

// Match is a concise alias for MatchIntel.
func (c *CVEClient) Match(req IntelMatchRequest) ([]IntelMatchResult, error) {
	return c.MatchIntel(req)
}

func intelStatusRank(status string) int {
	switch status {
	case IntelStatusCandidate:
		return 0
	case IntelStatusUnknown:
		return 1
	default:
		return 2
	}
}

func loadOSVStoredRows(db *sql.DB, ecosystem, packageNorm string) ([]osvStoredRow, error) {
	rows, err := db.Query(`SELECT osv_id, ecosystem, ecosystem_raw, package_name, cve_id, cve_ids_json, source, withdrawn, summary
		FROM cve_osv
		WHERE ecosystem = ? AND package_norm = ? AND withdrawn = ''
		ORDER BY osv_id, ecosystem_raw, package_name`, ecosystem, packageNorm)
	if err != nil {
		return nil, fmt.Errorf("cve.intel: query OSV: %w", err)
	}
	defer rows.Close()
	var out []osvStoredRow
	for rows.Next() {
		var r osvStoredRow
		if err := rows.Scan(&r.OSVID, &r.Ecosystem, &r.EcosystemRaw, &r.PackageName, &r.CVEID, &r.CVEIDsJSON, &r.Source, &r.Withdrawn, &r.Summary); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func loadOSVRangesAndVersions(db *sql.DB, row osvStoredRow) ([]osvStoredRange, []string, error) {
	rrows, err := db.Query(`SELECT range_type, events_json FROM cve_osv_ranges
		WHERE source = ? AND osv_id = ? AND ecosystem_raw = ? AND package_name = ?
		ORDER BY id`, row.Source, row.OSVID, row.EcosystemRaw, row.PackageName)
	if err != nil {
		return nil, nil, fmt.Errorf("cve.intel: query OSV ranges: %w", err)
	}
	var ranges []osvStoredRange
	for rrows.Next() {
		var r osvStoredRange
		if err := rrows.Scan(&r.RangeType, &r.EventsJSON); err != nil {
			rrows.Close()
			return nil, nil, err
		}
		ranges = append(ranges, r)
	}
	if err := rrows.Err(); err != nil {
		rrows.Close()
		return nil, nil, err
	}
	rrows.Close()

	vrows, err := db.Query(`SELECT version FROM cve_osv_versions
		WHERE source = ? AND osv_id = ? AND ecosystem_raw = ? AND package_name = ?
		ORDER BY version`, row.Source, row.OSVID, row.EcosystemRaw, row.PackageName)
	if err != nil {
		return nil, nil, fmt.Errorf("cve.intel: query OSV versions: %w", err)
	}
	defer vrows.Close()
	var versions []string
	for vrows.Next() {
		var v string
		if err := vrows.Scan(&v); err != nil {
			return nil, nil, err
		}
		versions = append(versions, v)
	}
	return ranges, versions, vrows.Err()
}

func osvRowCVEIDs(row osvStoredRow) []string {
	var ids []string
	if strings.TrimSpace(row.CVEIDsJSON) != "" {
		_ = json.Unmarshal([]byte(row.CVEIDsJSON), &ids)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(ids)+1)
	add := func(s string) {
		s = strings.TrimSpace(s)
		if cveIDPattern.MatchString(s) {
			s = strings.ToUpper(s)
		}
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, id := range ids {
		add(id)
	}
	if len(out) == 0 {
		if strings.TrimSpace(row.CVEID) != "" {
			add(row.CVEID)
		} else {
			add(row.OSVID)
		}
	}
	return out
}

func loadKEVStoredRows(db *sql.DB) ([]kevStoredRow, error) {
	rows, err := db.Query(`SELECT cve_id, vendor, product FROM cve_kev ORDER BY cve_id`)
	if err != nil {
		return nil, fmt.Errorf("cve.intel: query KEV: %w", err)
	}
	defer rows.Close()
	var out []kevStoredRow
	for rows.Next() {
		var k kevStoredRow
		if err := rows.Scan(&k.CVE, &k.Vendor, &k.Product); err != nil {
			return nil, err
		}
		k.CVE = strings.ToUpper(strings.TrimSpace(k.CVE))
		out = append(out, k)
	}
	return out, rows.Err()
}

func normalizeIntelToken(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func kevMatchesPackage(k kevStoredRow, pkg string) bool {
	prod := normalizeIntelToken(k.Product)
	if prod == "" {
		return false
	}
	candidates := []string{pkg}
	if idx := strings.LastIndexAny(pkg, "/\\"); idx >= 0 && idx+1 < len(pkg) {
		candidates = append(candidates, pkg[idx+1:])
	}
	for _, c := range candidates {
		if normalizeIntelToken(c) == prod {
			return true
		}
	}
	return false
}

func evaluateOSVStoredRow(ecosystem, installed string, ranges []osvStoredRange, versions []string) (string, string) {
	installed = strings.TrimSpace(installed)
	if installed != "" {
		for _, v := range versions {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			if installed == v || versionsEquivalent(ecosystem, installed, v) {
				return osvVerdictAffected, fmt.Sprintf("installed version %q is explicitly listed as affected", installed)
			}
		}
	}
	if installed == "" {
		return osvVerdictInconclusive, "installed version is missing"
	}
	if len(ranges) == 0 {
		if len(versions) > 0 {
			if versionParsedForEcosystem(ecosystem, installed) {
				return osvVerdictExcluded, fmt.Sprintf("installed version %q is not in the advisory's explicit affected version list", installed)
			}
			return osvVerdictInconclusive, fmt.Sprintf("installed version %q could not be parsed for ecosystem %s", installed, ecosystem)
		}
		return osvVerdictInconclusive, "OSV advisory has no affected ranges or explicit versions"
	}
	var inconclusiveReason string
	for _, rg := range ranges {
		verdict, reason := evaluateOSVRange(ecosystem, installed, rg)
		switch verdict {
		case osvVerdictAffected:
			return verdict, reason
		case osvVerdictExcluded:
			continue
		default:
			if inconclusiveReason == "" {
				inconclusiveReason = reason
			}
		}
	}
	if inconclusiveReason != "" {
		return osvVerdictInconclusive, inconclusiveReason
	}
	return osvVerdictExcluded, fmt.Sprintf("installed version %q was parsed and excluded by every affected range", installed)
}

func evaluateOSVRange(ecosystem, installed string, rg osvStoredRange) (string, string) {
	rt := strings.ToUpper(strings.TrimSpace(rg.RangeType))
	if rt == "GIT" {
		return osvVerdictInconclusive, "GIT commit range cannot be evaluated from an installed package version"
	}
	if rt != "SEMVER" && rt != "ECOSYSTEM" {
		return osvVerdictInconclusive, fmt.Sprintf("unsupported OSV range type %q", rg.RangeType)
	}
	if _, ok := compareVersionStrings(ecosystem, rt, installed, installed); !ok {
		return osvVerdictInconclusive, fmt.Sprintf("installed version %q could not be parsed for %s range in ecosystem %s", installed, rt, ecosystem)
	}
	var events []map[string]string
	if err := json.Unmarshal([]byte(rg.EventsJSON), &events); err != nil || len(events) == 0 {
		return osvVerdictInconclusive, "malformed or empty OSV range events"
	}
	return evaluateOSVRangeEvents(ecosystem, rt, installed, events)
}

func evaluateOSVRangeEvents(ecosystem, rangeType, installed string, events []map[string]string) (string, string) {
	open := false
	inside := false
	for _, ev := range events {
		if len(ev) != 1 {
			return osvVerdictInconclusive, "malformed OSV range event"
		}
		for key, val := range ev {
			switch key {
			case "introduced":
				if open {
					return osvVerdictInconclusive, "malformed OSV range: introduced event inside an open interval"
				}
				open = true
				if val == "0" {
					inside = true
				} else {
					cmp, ok := compareVersionStrings(ecosystem, rangeType, installed, val)
					if !ok {
						return osvVerdictInconclusive, fmt.Sprintf("cannot compare installed version %q with introduced boundary %q", installed, val)
					}
					inside = cmp >= 0
				}
			case "fixed", "last_affected", "limit":
				if !open {
					return osvVerdictInconclusive, "malformed OSV range: closing event without introduced"
				}
				cmp, ok := compareVersionStrings(ecosystem, rangeType, installed, val)
				if !ok {
					return osvVerdictInconclusive, fmt.Sprintf("cannot compare installed version %q with %s boundary %q", installed, key, val)
				}
				hit := false
				switch key {
				case "fixed", "limit":
					hit = cmp < 0
				case "last_affected":
					hit = cmp <= 0
				}
				if inside && hit {
					return osvVerdictAffected, fmt.Sprintf("installed version %q satisfies %s range boundary %s=%s", installed, rangeType, key, val)
				}
				open = false
				inside = false
			default:
				return osvVerdictInconclusive, fmt.Sprintf("unsupported OSV range event %q", key)
			}
		}
	}
	if open && inside {
		return osvVerdictAffected, fmt.Sprintf("installed version %q is at or above an open-ended introduced boundary", installed)
	}
	return osvVerdictExcluded, fmt.Sprintf("installed version %q is outside this %s affected range", installed, rangeType)
}
