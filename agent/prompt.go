package agent

import (
	"bytes"
	"sync"
	"text/template"
	"time"
)

// PromptOverride, if set, returns the stored system-prompt template for an agent
// key and whether one exists. The server wires it to the PG agent_prompts table.
// When nil or no override exists, agents use their built-in default prompt — so
// behavior is identical until a user edits a prompt in the UI.
// Guarded by a lock: server wiring can run while agents render prompts.
var (
	promptOverrideMu sync.RWMutex
	promptOverride   func(agentKey string) (string, bool)
)

// SetPromptOverride installs (or, with nil, removes) the PromptOverride hook.
func SetPromptOverride(f func(agentKey string) (string, bool)) {
	promptOverrideMu.Lock()
	promptOverride = f
	promptOverrideMu.Unlock()
}

// PromptOverride returns the current hook, or nil when none is set.
func PromptOverride() func(agentKey string) (string, bool) {
	promptOverrideMu.RLock()
	defer promptOverrideMu.RUnlock()
	return promptOverride
}

// Prompt-variable structs — fields mirror each agent's catalog (docs §5a) so a
// user template referencing a catalog variable renders; referencing anything else
// fails template execution and falls back to the built-in default.
type PlannerVars struct{ Goal, Scope, AssetSummary, DataDir, Now string }
type WorkerVars struct {
	ProxyAddr, WorkerName, DataDir, Now string
	// Intranet marks whether the task is in the intranet phase (a foothold session
	// or an active tunnel exists). When true, workerSystem uses the worker.intranet
	// variant body and appends the code-owned intranet discipline tail.
	Intranet bool
}
type MainVars struct{ Goal, AssetSummary, FindingsSummary, DataDir, Now string }
type GoalsVars struct{ EngagementDescription, DataDir, Now string }

// nowStr is the server-local wall-clock string exposed as the universal {{.Now}}
// prompt variable. renderSystem runs on every agent turn/round, so this is fresh
// each run — a prompt can subtract it from a fixed start stamp to reason about
// elapsed time (e.g. a timed benchmark's "last N hours" window).
func nowStr() string { return time.Now().Format("2006-01-02 15:04:05 MST") }

// renderSystem returns the rendered system-prompt BODY (section [A]) for agentKey.
// Precedence: the DB-stored template (if any) over the built-in default template
// (def). BOTH are Go templates now — the built-in default is seeded into the DB
// verbatim, so the two paths render identically until a user edits the prompt.
// Rendering always runs (def used to be pre-substituted plain text; it is now a
// {{.Var}} template like the DB one). On any render error we fall back to the
// default template, then to the raw default string — an agent never starts with a
// half-rendered prompt. Callers append the code-owned tail (trafficTool /
// intermediate artifact output rules) AFTER this, so those can't be edited away via
// the DB body.
func renderSystem(agentKey, def string, vars any) string {
	tmpl := def
	if override := PromptOverride(); override != nil {
		if t, ok := override(agentKey); ok && t != "" {
			tmpl = t
		}
	}
	if out, err := renderTmpl(tmpl, vars); err == nil {
		return out
	}
	// DB template broke (e.g. references an out-of-catalog var) → code default.
	if out, err := renderTmpl(def, vars); err == nil {
		return out
	}
	return def
}

// renderSystemVariant is renderSystem with a variant key (e.g. the worker's
// "intranet"): it first tries the DB override of agentKey+"."+variant, then falls
// back to agentKey's own resolution chain (DB override → code default). The
// PromptOverride mechanism itself is unchanged; only key resolution gains a layer.
// A variant template that fails to render (out-of-catalog variable) falls back to
// the key itself as well — never a half-rendered prompt.
func renderSystemVariant(agentKey, variant, def string, vars any) string {
	if variant != "" {
		if override := PromptOverride(); override != nil {
			if t, ok := override(agentKey + "." + variant); ok && t != "" {
				if out, err := renderTmpl(t, vars); err == nil {
					return out
				}
			}
		}
	}
	return renderSystem(agentKey, def, vars)
}

func renderTmpl(tmpl string, vars any) (string, error) {
	t, err := template.New("p").Option("missingkey=error").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, vars); err != nil {
		return "", err
	}
	return b.String(), nil
}
