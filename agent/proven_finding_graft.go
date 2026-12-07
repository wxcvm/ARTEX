package agent

import "github.com/Autumn-27/artex/db"

// provenFinding reports whether a finding's triage status lets it count as a
// confirmed breakthrough for the planner. Pending placeholder nodes do not count
// toward prove_goal evidence or the confirmed-finding tally, but they still show
// up in finding_list for same-direction deduplication. An empty status means the
// node has no standalone findings row (synthetic/legacy) — keep it countable.
func provenFinding(status string) bool {
	return status == "" || status == db.FindingConfirmed
}
