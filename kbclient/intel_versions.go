package kbclient

import (
	"regexp"
	"strings"
)

// Conservative ecosystem version comparisons used by cve_match. An unsupported
// or ambiguous version is never ordered: the caller turns that into "unknown".

func trimLeadingZerosDigits(s string) string {
	s = strings.TrimLeft(s, "0")
	if s == "" {
		return "0"
	}
	return s
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func compareNumericStrings(a, b string) int {
	a = trimLeadingZerosDigits(a)
	b = trimLeadingZerosDigits(b)
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// SemVer 2.0 (with the common v prefix and short 1 / 1.2 forms accepted)
// ---------------------------------------------------------------------------

type semVersion struct {
	core [3]string
	pre  []string
}

func validSemIdentifiers(ids []string) bool {
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		if id == "" {
			return false
		}
		for i := 0; i < len(id); i++ {
			c := id[i]
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '-') {
				return false
			}
		}
	}
	return true
}

func parseSemVersion(raw string) (semVersion, bool) {
	var v semVersion
	s := strings.TrimSpace(raw)
	if len(s) > 1 && (s[0] == 'v' || s[0] == 'V') && s[1] >= '0' && s[1] <= '9' {
		s = s[1:]
	}
	if s == "" {
		return v, false
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		build := s[idx+1:]
		if !validSemIdentifiers(strings.Split(build, ".")) {
			return v, false
		}
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre := s[idx+1:]
		if !validSemIdentifiers(strings.Split(pre, ".")) {
			return v, false
		}
		v.pre = strings.Split(pre, ".")
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return v, false
	}
	for i, part := range parts {
		if !isDigits(part) {
			return v, false
		}
		v.core[i] = trimLeadingZerosDigits(part)
	}
	for i := len(parts); i < 3; i++ {
		v.core[i] = "0"
	}
	return v, true
}

func compareSemVersion(a, b semVersion) int {
	for i := 0; i < 3; i++ {
		if c := compareNumericStrings(a.core[i], b.core[i]); c != 0 {
			return c
		}
	}
	if len(a.pre) == 0 && len(b.pre) == 0 {
		return 0
	}
	if len(a.pre) == 0 {
		return 1
	}
	if len(b.pre) == 0 {
		return -1
	}
	n := len(a.pre)
	if len(b.pre) < n {
		n = len(b.pre)
	}
	for i := 0; i < n; i++ {
		ai, bi := a.pre[i], b.pre[i]
		aNum, bNum := isDigits(ai), isDigits(bi)
		switch {
		case aNum && bNum:
			if c := compareNumericStrings(ai, bi); c != 0 {
				return c
			}
		case aNum && !bNum:
			return -1
		case !aNum && bNum:
			return 1
		default:
			if ai < bi {
				return -1
			}
			if ai > bi {
				return 1
			}
		}
	}
	if len(a.pre) < len(b.pre) {
		return -1
	}
	if len(a.pre) > len(b.pre) {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------
// PEP 440 subset (PyPI ECOSYSTEM ranges)
// ---------------------------------------------------------------------------

var pep440Pattern = regexp.MustCompile(`(?i)^v?(?:([0-9]+)!)?([0-9]+(?:[._-][0-9]+)*)(?:[._-]?(a|b|c|rc|alpha|beta|pre|preview)[._-]?([0-9]*))?(?:[._-]?(post|rev|r)[._-]?([0-9]*))?(?:[._-]?dev[._-]?([0-9]*))?(?:\+([a-z0-9]+(?:[._-][a-z0-9]+)*))?$`)

type pep440Version struct {
	epoch    string
	release  []string
	hasPre   bool
	preKind  int
	preNum   string
	hasPost  bool
	postNum  string
	hasDev   bool
	devNum   string
	hasLocal bool
	local    []string
}

func parsePEP440(raw string) (pep440Version, bool) {
	var v pep440Version
	s := strings.TrimSpace(raw)
	m := pep440Pattern.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	v.epoch = trimLeadingZerosDigits(m[1])
	if v.epoch == "" {
		v.epoch = "0"
	}
	relParts := regexp.MustCompile(`[._-]`).Split(m[2], -1)
	for _, p := range relParts {
		if !isDigits(p) {
			return v, false
		}
		v.release = append(v.release, trimLeadingZerosDigits(p))
	}
	if m[3] != "" {
		v.hasPre = true
		switch strings.ToLower(m[3]) {
		case "a", "alpha":
			v.preKind = 0
		case "b", "beta":
			v.preKind = 1
		case "c", "rc", "pre", "preview":
			v.preKind = 2
		}
		v.preNum = "0"
		if m[4] != "" {
			v.preNum = trimLeadingZerosDigits(m[4])
		}
	}
	if m[5] != "" {
		v.hasPost = true
		v.postNum = "0"
		if m[6] != "" {
			v.postNum = trimLeadingZerosDigits(m[6])
		}
	}
	if strings.Contains(strings.ToLower(s), "dev") && m[7] != "" {
		// m[7] is the dev number; it is non-empty for both ".dev1" and ".dev".
		v.hasDev = true
		v.devNum = "0"
		if m[7] != "" {
			v.devNum = trimLeadingZerosDigits(m[7])
		}
	} else if m[7] != "" {
		v.hasDev = true
		v.devNum = trimLeadingZerosDigits(m[7])
	}
	if m[8] != "" {
		v.hasLocal = true
		v.local = regexp.MustCompile(`[._-]`).Split(strings.ToLower(m[8]), -1)
	}
	return v, true
}

// parsePEP440Dev is split out because an empty dev number (1.0.dev) is valid
// and the simple capture group alone cannot distinguish it from no dev segment.
func parsePEP440Full(raw string) (pep440Version, bool) {
	v, ok := parsePEP440(raw)
	if !ok {
		return v, false
	}
	// Go's regexp capture m[7] is "" both when the optional dev group did not
	// participate and when it matched "dev" with an empty number. Re-scan the
	// public portion for an explicit dev token.
	s := strings.ToLower(strings.TrimSpace(raw))
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	if regexp.MustCompile(`(?:^|[._-])dev(?:[._-]?[0-9]*)?$`).MatchString(s) && !v.hasDev {
		v.hasDev = true
		v.devNum = "0"
	}
	return v, true
}

func pep440Phase(v pep440Version) int {
	if !v.hasPre && !v.hasPost && v.hasDev {
		return -1
	}
	if !v.hasPre {
		return 2
	}
	return 0
}

func comparePEP440(a, b pep440Version) int {
	if c := compareNumericStrings(a.epoch, b.epoch); c != 0 {
		return c
	}
	n := len(a.release)
	if len(b.release) > n {
		n = len(b.release)
	}
	for i := 0; i < n; i++ {
		ai, bi := "0", "0"
		if i < len(a.release) {
			ai = a.release[i]
		}
		if i < len(b.release) {
			bi = b.release[i]
		}
		if c := compareNumericStrings(ai, bi); c != 0 {
			return c
		}
	}
	ap, bp := pep440Phase(a), pep440Phase(b)
	if ap != bp {
		if ap < bp {
			return -1
		}
		return 1
	}
	if ap == 0 {
		if a.preKind != b.preKind {
			if a.preKind < b.preKind {
				return -1
			}
			return 1
		}
		if c := compareNumericStrings(a.preNum, b.preNum); c != 0 {
			return c
		}
	}
	if a.hasPost != b.hasPost {
		if a.hasPost {
			return 1
		}
		return -1
	}
	if a.hasPost {
		if c := compareNumericStrings(a.postNum, b.postNum); c != 0 {
			return c
		}
	}
	if a.hasDev != b.hasDev {
		if a.hasDev {
			return -1
		}
		return 1
	}
	if a.hasDev {
		if c := compareNumericStrings(a.devNum, b.devNum); c != 0 {
			return c
		}
	}
	if a.hasLocal != b.hasLocal {
		if a.hasLocal {
			return 1
		}
		return -1
	}
	if a.hasLocal {
		n := len(a.local)
		if len(b.local) > n {
			n = len(b.local)
		}
		for i := 0; i < n; i++ {
			if i >= len(a.local) {
				return -1
			}
			if i >= len(b.local) {
				return 1
			}
			ai, bi := a.local[i], b.local[i]
			an, bn := isDigits(ai), isDigits(bi)
			switch {
			case an && bn:
				if c := compareNumericStrings(ai, bi); c != 0 {
					return c
				}
			case an && !bn:
				return 1
			case !an && bn:
				return -1
			default:
				if ai < bi {
					return -1
				}
				if ai > bi {
					return 1
				}
			}
		}
	}
	return 0
}

// ---------------------------------------------------------------------------
// RubyGems version ordering
// ---------------------------------------------------------------------------

type gemToken struct {
	numeric bool
	value   string
}

func parseGemVersion(raw string) ([]gemToken, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, false
	}
	var out []gemToken
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			j := i + 1
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			out = append(out, gemToken{numeric: true, value: trimLeadingZerosDigits(s[i:j])})
			i = j
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			j := i + 1
			for j < len(s) && ((s[j] >= 'a' && s[j] <= 'z') || (s[j] >= 'A' && s[j] <= 'Z')) {
				j++
			}
			out = append(out, gemToken{numeric: false, value: strings.ToLower(s[i:j])})
			i = j
		case c == '.' || c == '-' || c == '_':
			i++
		default:
			return nil, false
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func compareGemVersion(a, b []gemToken) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		at, bt := gemToken{numeric: true, value: "0"}, gemToken{numeric: true, value: "0"}
		if i < len(a) {
			at = a[i]
		}
		if i < len(b) {
			bt = b[i]
		}
		switch {
		case at.numeric && bt.numeric:
			if c := compareNumericStrings(at.value, bt.value); c != 0 {
				return c
			}
		case at.numeric && !bt.numeric:
			return 1
		case !at.numeric && bt.numeric:
			return -1
		default:
			if at.value < bt.value {
				return -1
			}
			if at.value > bt.value {
				return 1
			}
		}
	}
	return 0
}

// ---------------------------------------------------------------------------
// Simple dotted numeric fallback (common release versions for other ecosystems)
// ---------------------------------------------------------------------------

func parseSimpleNumericVersion(raw string) ([]string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) > 1 && (s[0] == 'v' || s[0] == 'V') && s[1] >= '0' && s[1] <= '9' {
		s = s[1:]
	}
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ".")
	if len(parts) > 8 {
		return nil, false
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if !isDigits(p) {
			return nil, false
		}
		out = append(out, trimLeadingZerosDigits(p))
	}
	return out, true
}

func compareSimpleNumeric(a, b []string) int {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		ai, bi := "0", "0"
		if i < len(a) {
			ai = a[i]
		}
		if i < len(b) {
			bi = b[i]
		}
		if c := compareNumericStrings(ai, bi); c != 0 {
			return c
		}
	}
	return 0
}

func semverLikeEcosystem(ecosystem string) bool {
	switch normalizeEcosystem(ecosystem) {
	case "npm", "go", "crates.io", "hex", "pub", "swift", "github-actions", "packagist", "nuget":
		return true
	default:
		return false
	}
}

// compareVersionStrings compares a and b under an OSV range type and package
// ecosystem. ok=false means the pair is not safely comparable and callers must
// treat the range as inconclusive.
func compareVersionStrings(ecosystem, rangeType, a, b string) (int, bool) {
	eco := normalizeEcosystem(ecosystem)
	switch strings.ToUpper(strings.TrimSpace(rangeType)) {
	case "SEMVER":
		va, oka := parseSemVersion(a)
		vb, okb := parseSemVersion(b)
		if !oka || !okb {
			return 0, false
		}
		return compareSemVersion(va, vb), true
	case "ECOSYSTEM":
		switch eco {
		case "pypi":
			va, oka := parsePEP440Full(a)
			vb, okb := parsePEP440Full(b)
			if !oka || !okb {
				return 0, false
			}
			return comparePEP440(va, vb), true
		case "rubygems":
			va, oka := parseGemVersion(a)
			vb, okb := parseGemVersion(b)
			if !oka || !okb {
				return 0, false
			}
			return compareGemVersion(va, vb), true
		}
		if semverLikeEcosystem(eco) {
			if va, oka := parseSemVersion(a); oka {
				if vb, okb := parseSemVersion(b); okb {
					return compareSemVersion(va, vb), true
				}
			}
		}
		va, oka := parseSimpleNumericVersion(a)
		vb, okb := parseSimpleNumericVersion(b)
		if oka && okb {
			return compareSimpleNumeric(va, vb), true
		}
		return 0, false
	default:
		return 0, false
	}
}

func versionParsedForEcosystem(ecosystem, raw string) bool {
	eco := normalizeEcosystem(ecosystem)
	if strings.TrimSpace(raw) == "" {
		return false
	}
	switch eco {
	case "pypi":
		_, ok := parsePEP440Full(raw)
		return ok
	case "rubygems":
		_, ok := parseGemVersion(raw)
		return ok
	}
	if semverLikeEcosystem(eco) {
		if _, ok := parseSemVersion(raw); ok {
			return true
		}
	}
	_, ok := parseSimpleNumericVersion(raw)
	return ok
}

func versionsEquivalent(ecosystem, a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	eco := normalizeEcosystem(ecosystem)
	switch eco {
	case "pypi":
		va, oka := parsePEP440Full(a)
		vb, okb := parsePEP440Full(b)
		return oka && okb && comparePEP440(va, vb) == 0
	case "rubygems":
		va, oka := parseGemVersion(a)
		vb, okb := parseGemVersion(b)
		return oka && okb && compareGemVersion(va, vb) == 0
	}
	if semverLikeEcosystem(eco) {
		if va, oka := parseSemVersion(a); oka {
			if vb, okb := parseSemVersion(b); okb {
				return compareSemVersion(va, vb) == 0
			}
		}
	}
	va, oka := parseSimpleNumericVersion(a)
	vb, okb := parseSimpleNumericVersion(b)
	return oka && okb && compareSimpleNumeric(va, vb) == 0
}
