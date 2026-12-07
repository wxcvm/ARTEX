package agent

import (
	"regexp"
	"strings"
)

// looksLikeHTTPEvidence reports whether an evidence string carries an explicit
// HTTP request trace. report_finding uses it to tell "should have been structured
// but was not" from "not an HTTP vulnerability at all". Deliberately
// conservative: only real request/response markers count.
func looksLikeHTTPEvidence(s string) bool {
	if len(s) < 8 {
		return false
	}
	if httpRequestLine.MatchString(s) {
		return true
	}
	if strings.Contains(s, "HTTP/1.1 ") || strings.Contains(s, "HTTP/2 ") {
		return true
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "curl ") || strings.Contains(low, "curl -") {
		return true
	}
	return urlInEvidence.MatchString(s)
}

var (
	// request line: METHOD /path at the start of a line
	httpRequestLine = regexp.MustCompile(`(?m)^\s*(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s+/\S*`)
	// a direct URL (a bare domain with no path does not count)
	urlInEvidence = regexp.MustCompile(`https?://[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]{6,}`)
)
