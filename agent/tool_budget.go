package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Autumn-27/norma/llm"
	actool "github.com/Autumn-27/norma/tool"
)

// Task 6 telemetry: tool results were 36.8% of all input bytes (70.5 MB).
// Oversized text results are now saved under the work dir and only head+tail
// enter the conversation. ARTEX_TOOL_RESULT_BUDGET=0 restores full results;
// ARTEX_TOOL_RESULT_LIMIT overrides the per-result byte limit.
type budgetedTool struct {
	actool.CoreTool
	dir string
}

var toolResultSeq uint64

func toolResultLimit() int {
	if v := strings.TrimSpace(os.Getenv("ARTEX_TOOL_RESULT_LIMIT")); v != "" {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil && n >= 1024 {
			return n
		}
	}
	return 12000
}

func (t *budgetedTool) Call(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	res, err := t.CoreTool.Call(ctx, in, tc)
	if err != nil {
		return res, err
	}
	limit := toolResultLimit()
	for i, b := range res.Content {
		if b.Type != llm.BlockText || len(b.Text) <= limit {
			continue
		}
		full := b.Text
		path := ""
		if t.dir != "" {
			dir := filepath.Join(t.dir, ".artex_tool_results")
			if os.MkdirAll(dir, 0o755) == nil {
				safe := strings.Map(func(r rune) rune {
					if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
						return r
					}
					return '_'
				}, t.CoreTool.Name())
				path = filepath.Join(dir, fmt.Sprintf("%s-%d-%d.txt", safe, time.Now().UnixNano(), atomic.AddUint64(&toolResultSeq, 1)))
				_ = os.WriteFile(path, []byte(full), 0o644)
			}
		}
		head := limit * 2 / 3
		tail := limit - head
		if head > len(full) {
			head = len(full)
		}
		if tail > len(full)-head {
			tail = len(full) - head
		}
		var bld strings.Builder
		bld.WriteString(full[:head])
		fmt.Fprintf(&bld, "\n\n[... ARTeX truncated tool result: %d bytes total, kept %d head + %d tail bytes.", len(full), head, tail)
		if path != "" {
			fmt.Fprintf(&bld, " Full output saved at %s — use Read with offset/limit or Grep on that file if you need the rest.", path)
		}
		bld.WriteString(" ...]\n\n")
		bld.WriteString(full[len(full)-tail:])
		res.Content[i].Text = bld.String()
	}
	return res, nil
}

func withToolResultBudget(tools []actool.CoreTool, dir string) []actool.CoreTool {
	if os.Getenv("ARTEX_TOOL_RESULT_BUDGET") == "0" {
		return tools
	}
	out := make([]actool.CoreTool, len(tools))
	for i, tool := range tools {
		out[i] = &budgetedTool{CoreTool: tool, dir: dir}
	}
	return out
}

// Per-round limits for planner-only read-only archaeology tools.
type limitedTool struct {
	actool.CoreTool
	mu     sync.Mutex
	left   int
	reason string
}

func (t *limitedTool) Call(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	t.mu.Lock()
	if t.left <= 0 {
		t.mu.Unlock()
		return actool.Errorf(fmt.Sprintf("%s 本轮调用预算已用完（%s）。不要重复查询：使用已有结果、派发/结束 intent，或结束本轮规划。", t.CoreTool.Name(), t.reason)), nil
	}
	t.left--
	t.mu.Unlock()
	return t.CoreTool.Call(ctx, in, tc)
}

func limitPlannerReadTools(tools []actool.CoreTool) []actool.CoreTool {
	return limitPlannerReadToolsIn(tools, "")
}

func limitPlannerReadToolsIn(tools []actool.CoreTool, dir string) []actool.CoreTool {
	tools = withPlannerReadCache(tools, dir)
	// Hard per-round caps can block a legitimate deep investigation, so they
	// are opt-in. By default planner discipline is prompt-guided and every
	// tool remains callable; oversized outputs are still offloaded to files.
	if os.Getenv("ARTEX_PLANNER_QUERY_LIMITS") != "1" {
		return tools
	}
	limits := map[string]int{"get_worker_trace": 1, "node_detail": 4, "list_assets": 2, "list_facts": 1, "get_worker_output": 2}
	for i, tool := range tools {
		if n, ok := limits[tool.Name()]; ok {
			tools[i] = &limitedTool{CoreTool: tool, left: n, reason: "每轮只读追溯上限，避免空转烧 token"}
		}
	}
	return tools
}

// Planner-only identical read calls are executed once per round. A repeat
// returns a pointer to the saved full result instead of duplicating thousands
// of tokens; the file keeps every byte retrievable, so no capability is lost.
var plannerCacheable = map[string]bool{
	"get_worker_trace": true, "get_worker_output": true, "node_detail": true,
	"list_facts": true, "list_findings": true, "list_assets": true, "graph_overview": true,
	"list_goals": true, "list_untested_assets": true, "lease_status": true, "list_companies": true,
}

type readCache struct {
	mu   sync.Mutex
	dir  string
	seen map[string]string // key -> saved full-result path ("" if save failed)
	full map[string]string // key -> full text fallback
}

type cachedReadTool struct {
	actool.CoreTool
	c *readCache
}

func (t *cachedReadTool) Call(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	key := t.CoreTool.Name() + "\x00" + string(in)
	t.c.mu.Lock()
	if path, ok := t.c.seen[key]; ok {
		full := t.c.full[key]
		t.c.mu.Unlock()
		if path != "" {
			return actool.Text(fmt.Sprintf("[cached] 本轮已用相同参数调用过 %s，结果未变，未重复输出。完整结果保存在 %s —— 需要时用 Read offset/limit 或 Grep 读取。", t.CoreTool.Name(), path)), nil
		}
		return actool.Text(full), nil
	}
	t.c.mu.Unlock()
	res, err := t.CoreTool.Call(ctx, in, tc)
	if err != nil || res.IsError {
		return res, err
	}
	full := res.Flatten()
	if full == "" {
		return res, nil
	}
	path := ""
	if t.c.dir != "" {
		if err := os.MkdirAll(t.c.dir, 0o755); err == nil {
			h := fnv.New32a()
			_, _ = h.Write([]byte(key))
			safe := strings.Map(func(r rune) rune {
				if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
					return r
				}
				return '_'
			}, t.CoreTool.Name())
			p := filepath.Join(t.c.dir, fmt.Sprintf("%s-%08x.txt", safe, h.Sum32()))
			if os.WriteFile(p, []byte(full), 0o644) == nil {
				path = p
			}
		}
	}
	t.c.mu.Lock()
	t.c.seen[key] = path
	t.c.full[key] = full
	t.c.mu.Unlock()
	return res, nil
}

func withPlannerReadCache(tools []actool.CoreTool, dir string) []actool.CoreTool {
	if os.Getenv("ARTEX_PLANNER_READ_CACHE") == "0" {
		return tools
	}
	cacheDir := ""
	if dir != "" {
		cacheDir = filepath.Join(dir, ".artex_read_cache")
	}
	shared := &readCache{dir: cacheDir, seen: map[string]string{}, full: map[string]string{}}
	out := make([]actool.CoreTool, len(tools))
	for i, tool := range tools {
		if tool != nil && plannerCacheable[tool.Name()] {
			out[i] = &cachedReadTool{CoreTool: tool, c: shared}
		} else {
			out[i] = tool
		}
	}
	return out
}
