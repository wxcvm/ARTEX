package server

// intentStateReopenable reports whether an intent in this state may be reopened
// for another run (a paused intent resumes; an open one is claimed again).
func intentStateReopenable(state string) bool {
	return state == "open" || state == "paused"
}
