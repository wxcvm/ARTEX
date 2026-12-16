package config

import (
	"regexp"
	"strconv"
	"strings"
)

// These patterns are intended for diagnostic text, not raw request/response
// captures or evidence. Keep the surrounding error context and mask only
// recognizable credential representations.
var (
	logURLUserinfo = regexp.MustCompile("(?i)([a-z][a-z0-9+.-]*://)[^\\s/?#\"'<>]+@")
	logURLUserPass = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@?#]*):[^/\s?#]*@`)
	logAuthValue   = regexp.MustCompile("(?i)(\\b(?:proxy-)?authorization\\b[\"']?[ \\t]*[:=][ \\t]*[\"']?(?:bearer|basic)[ \\t]+)[A-Za-z0-9._~+/-]+=*")
	logBearer      = regexp.MustCompile("(?i)(\\bbearer[ \\t]+)[A-Za-z0-9._~+/-]+=*")
	logQuerySecret = regexp.MustCompile("(?i)([?&](?:api[_-]?key|access[_-]?token|refresh[_-]?token|token|password|passwd|client[_-]?secret|secret|key|sig|signature)=)[^\\s&#\"'<>]+")
	logNamedSecret = regexp.MustCompile("(?i)(\\b(?:api[_-]?key|password|passwd|client[_-]?secret|access[_-]?token|refresh[_-]?token|proxy[_-]?password|pgpassword|ARTEX_LLM_SECRET_KEY|ARTEX_PRIVACY_BRIDGE_TOKEN|OPENAI_API_KEY|ANTHROPIC_API_KEY)\\b[\"']?[ \\t]*[:=][ \\t]*)(?:\"(?:\\\\.|[^\"\\\\])*\"|'(?:\\\\.|[^'\\\\])*'|[^\\s,;}\\]&]+)")
)

// RedactLogText masks common credential representations before diagnostics are
// displayed or persisted. It cannot recognize arbitrary unlabelled secrets.
func RedactLogText(text string) string {
	text = logURLUserinfo.ReplaceAllString(text, "${1}***@")
	text = logAuthValue.ReplaceAllString(text, "${1}***")
	text = logBearer.ReplaceAllString(text, "${1}***")
	text = logQuerySecret.ReplaceAllString(text, "${1}***")
	return logNamedSecret.ReplaceAllStringFunc(text, func(match string) string {
		indices := logNamedSecret.FindStringSubmatchIndex(match)
		if len(indices) < 4 {
			return "***"
		}
		prefix := match[:indices[3]]
		value := match[indices[3]:]
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			return prefix + string(value[0]) + "***" + string(value[0])
		}
		return prefix + "***"
	})
}

// RedactLogTextKeepUser is RedactLogText with the log sink's user:xxxxx@
// presentation for URL credentials. It is used where historical log rows are
// read back for the UI, so the reader gets the same masked form as live lines.
func RedactLogTextKeepUser(text string) string {
	var masked []string
	protected := logURLUserPass.ReplaceAllStringFunc(text, func(match string) string {
		idx := logURLUserPass.FindStringSubmatchIndex(match)
		if len(idx) < 4 {
			return "***"
		}
		masked = append(masked, match[:idx[3]]+":xxxxx@")
		return "\x00artex-log-url-" + strconv.Itoa(len(masked)-1) + "\x00"
	})
	protected = RedactLogText(protected)
	for i, value := range masked {
		protected = strings.ReplaceAll(protected, "\x00artex-log-url-"+strconv.Itoa(i)+"\x00", value)
	}
	return protected
}
