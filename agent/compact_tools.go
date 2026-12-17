package agent

import (
	"os"

	actool "github.com/Autumn-27/norma/tool"
)

// ARTEX_COMPACT_TOOLSET=0 restores the full tool list. Default is the compact
// list: task 6 telemetry showed ~64 tool schemas taking 30.5% of worker input;
// these niche/rarely-used schemas are not worth that per-call cost.
var workerCompactDrop = map[string]bool{
	"ingest_bbot": true, "ingest_scan_output": true, "ingest_android_surface": true,
	"wait_for_lease": true, "arsenal_runbook": true, "confirm_fact": true,
}

var plannerCompactDrop = map[string]bool{
	"lease_status": true, "wait_for_lease": true, "arsenal_runbook": true,
	"list_companies": true, "add_company_scope": true, "upsert_hypothesis": true,
	"record_capability": true, "report_planning_wait": true, "list_planning_continuations": true,
	"search_all_worker_traces": true, "expand_digest": true,
}

func compactToolList(tools []actool.CoreTool, drop map[string]bool) []actool.CoreTool {
	// Capability-preserving default: every tool stays available. The compact
	// list is opt-in only (ARTEX_COMPACT_TOOLSET=1) for operators who prefer
	// smaller schemas over immediate access to niche tools.
	if os.Getenv("ARTEX_COMPACT_TOOLSET") != "1" {
		return tools
	}
	out := make([]actool.CoreTool, 0, len(tools))
	for _, tool := range tools {
		if tool == nil || drop[tool.Name()] {
			continue
		}
		out = append(out, tool)
	}
	return out
}
