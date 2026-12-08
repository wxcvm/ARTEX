package agent

import "strings"

// Fact confidence has three levels. The lesson from the red-team replay: a
// negative conclusion from a home-grown tool ("445 is filtered") was treated as
// settled fact and the planner spun on it for rounds. Inferred conclusions must
// be distinguishable from direct observation.
const (
	FactConfidenceObserved  = "observed"  // evidence seen directly in tool output (default)
	FactConfidenceInferred  = "inferred"  // inference / indirect evidence / negative result from a custom tool
	FactConfidenceConfirmed = "confirmed" // corroborated by review or a mature tool
)

// normalizeFactConfidence collapses a model-reported confidence into the three
// levels: empty or unrecognised becomes observed (the default).
func normalizeFactConfidence(c string) string {
	switch strings.ToLower(strings.TrimSpace(c)) {
	case FactConfidenceInferred:
		return FactConfidenceInferred
	case FactConfidenceConfirmed:
		return FactConfidenceConfirmed
	default:
		return FactConfidenceObserved
	}
}

// negativeConclusionPatterns force observed→inferred for conservative negative
// conclusions (Chinese and English). Over-tagging beats a missed downgrade: a
// negative conclusion needs a mature tool to be raised to confirmed.
var negativeConclusionPatterns = []string{
	"不可用", "被封", "无响应", "不存在", "不支持",
	"not supported", "blocked", "unreachable", "no response", "filtered",
}

// isNegativeConclusion reports whether text reads as a conservative negative
// conclusion, which must be downgraded to inferred.
func isNegativeConclusion(text string) bool {
	s := strings.ToLower(text)
	for _, p := range negativeConclusionPatterns {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// factDowngradeNote tells the model why its negative conclusion was downgraded.
const factDowngradeNote = "阴性结论已标 inferred（不可直接当铁案事实）；用成熟工具/直接证据复核后可调 confirm_fact 升级为 confirmed。"
