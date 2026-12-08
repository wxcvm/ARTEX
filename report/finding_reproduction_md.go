package report

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Autumn-27/artex/db"
)

// reproductionMarkdown renders one finding's structured reproduction recipe
// (finding.reproduction JSON) as a Markdown section. It is separate from
// findingReproductionMarkdown, which renders the manually curated steps table;
// both can exist on the same finding.
//
// A legacy row with no reproduction returns an empty string, so the report never
// shows an empty "## 复现步骤（无内容）" heading.
func reproductionMarkdown(f *db.DBFinding, heading string) string {
	if f == nil || len(f.Reproduction) == 0 {
		return ""
	}
	var rep db.Reproduction
	if err := json.Unmarshal(f.Reproduction, &rep); err != nil {
		return ""
	}
	if len(rep.Steps) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString(heading)
	b.WriteString("\n\n")

	if ep := strings.TrimSpace(rep.EntryPoint); ep != "" {
		fmt.Fprintf(&b, "**入口**：`%s`\n\n", ep)
	}

	if len(rep.Prerequisites) > 0 {
		b.WriteString("**前置条件**：\n\n")
		for _, p := range rep.Prerequisites {
			fmt.Fprintf(&b, "- %s\n", p)
		}
		b.WriteString("\n")
	}

	for i, step := range rep.Steps {
		fmt.Fprintf(&b, "#### 第 %d 步\n\n", i+1)
		if req := strings.TrimSpace(step.Request); req != "" {
			b.WriteString("```http\n")
			b.WriteString(req)
			b.WriteString("\n```\n\n")
		}
		if resp := strings.TrimSpace(step.Response); resp != "" {
			b.WriteString("**响应**：\n\n```http\n")
			b.WriteString(resp)
			b.WriteString("\n```\n\n")
		}
		if exp := strings.TrimSpace(step.Expected); exp != "" {
			fmt.Fprintf(&b, "**预期**：%s\n\n", exp)
		}
		if proves := strings.TrimSpace(step.Proves); proves != "" {
			fmt.Fprintf(&b, "**这一步证明**：%s\n\n", proves)
		}
		if len(step.TrafficIDs) > 0 {
			fmt.Fprintf(&b, "**关联流量**：%s\n\n", strings.Join(step.TrafficIDs, "、"))
		}
	}

	if prov := strings.TrimSpace(rep.Provenance); prov != "" {
		fmt.Fprintf(&b, "**证据来源**：%s\n\n", prov)
	}
	return b.String()
}
