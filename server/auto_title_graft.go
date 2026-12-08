package server

import "strings"

// autoTitleIsUsable filters out empty, placeholder and refusal replies from the
// model. A bad title is worse than the truncated original, so anything that is
// blank or starts with a refusal phrase is rejected.
func autoTitleIsUsable(title string) bool {
	t := strings.TrimSpace(title)
	if t == "" {
		return false
	}
	for _, bad := range []string{"无法生成", "无法确定", "抱歉", "对不起", "I cannot", "I can't", "Sorry"} {
		if strings.HasPrefix(t, bad) {
			return false
		}
	}
	return true
}
