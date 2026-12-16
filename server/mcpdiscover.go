package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/mcphttp"
	"github.com/Autumn-27/norma/mcp"
	actool "github.com/Autumn-27/norma/tool"
)

// mcpClient is the shared surface of a connected MCP server (stdio, Streamable HTTP,
// or legacy SSE),
// so tools/list and cleanup are handled uniformly regardless of transport.
type mcpClient interface {
	Tools(context.Context) ([]actool.CoreTool, error)
	Close() error
}

// connectMCP dials one MCP server per its transport. Callers must Close the client.
func connectMCP(ctx context.Context, m *db.MCPServer, priv ExecPrivilege) (mcpClient, error) {
	if sandboxBlocksStdioMCP(m) {
		return connectTaskMCP(ctx, m)
	}
	switch m.Transport {
	case "stdio":
		return connectLocalStdioMCP(ctx, m, priv)
	case "http":
		if m.URL == "" {
			return nil, fmt.Errorf("http transport is missing a URL")
		}
		// env map doubles as HTTP headers (e.g. Authorization).
		return mcphttp.New(ctx, m.Name, m.URL, jsonStrMap(m.Env), m.Insecure, m.TimeoutSeconds)
	case "sse":
		if m.URL == "" {
			return nil, fmt.Errorf("sse transport is missing a URL")
		}
		return mcphttp.NewSSE(ctx, m.Name, m.URL, jsonStrMap(m.Env), m.Insecure)
	default:
		return nil, fmt.Errorf("unknown transport %q", m.Transport)
	}
}

// sandboxBlocksStdioMCP reports whether this stdio MCP must not run on the
// panel. In ARTEX_SANDBOX=required the panel never starts agent-controlled
// local processes: task stdio calls go to the runner; global discovery has no
// task workspace and stays refused. HTTP and SSE are platform-owned transports and
// keep their existing checks.
func sandboxBlocksStdioMCP(m *db.MCPServer) bool {
	return agent.SandboxRequired() && (m.Transport == "" || m.Transport == "stdio")
}

// mcpConnectTimeout 是单次 MCP 握手（initialize）和单次 tools/list 的上限。
// 没有它时，任务未配超时的情况下一个不回应的 MCP server 会让整次运行永久阻塞。
// 是变量而非常量：测试里可以缩短。
var mcpConnectTimeout = 15 * time.Second

// mcpStdioConnectTimeout 只用于 stdio 握手：stdio server 是真实子进程
// （uv → python / npx → node），冷启动要过解释器启动与依赖导入，放宽到 30s。
var mcpStdioConnectTimeout = 30 * time.Second

// mcpHandshakeTimeout 返回该 transport 单次握手的上限。
func mcpHandshakeTimeout(m *db.MCPServer) time.Duration {
	if m != nil && m.Transport == "stdio" {
		return mcpStdioConnectTimeout
	}
	return mcpConnectTimeout
}

// connectMCPWithRetry 在 connectMCP 外面加一次有界重试：瞬时故障（本机桥短暂
// 不 accept、stdio 冷启动慢）重试一次；ctx 已取消则立即返回，不重试。
// stdio 的单次握手 DeadlineExceeded 例外：冷启动超时后再给一次机会。
// priv 为可变参数以兼容只传 ctx+m 的调用（默认不降权），生产装配传 s.execPriv。
func connectMCPWithRetry(ctx context.Context, m *db.MCPServer, privs ...ExecPrivilege) (mcpClient, error) {
	var priv ExecPrivilege
	if len(privs) > 0 {
		priv = privs[0]
	}
	var lastErr error
	timeout := mcpHandshakeTimeout(m)
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(400 * time.Millisecond):
			}
		}
		// 单次握手单独限时：卡住的 server 只能拖住 timeout，不能拖住整次运行。
		actx, acancel := context.WithTimeout(ctx, timeout)
		cl, err := connectMCP(actx, m, priv)
		acancel() // 握手已出结果；SSE 的长连接用独立 streamCtx，不受影响
		if err == nil {
			return cl, nil
		}
		lastErr = err
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return nil, err // 运行本身被取消：不重试
		}
		if errors.Is(err, context.DeadlineExceeded) {
			if m.Transport == "stdio" && attempt == 0 {
				continue // 冷启动超时：再给一次
			}
			return nil, err
		}
	}
	return nil, lastErr
}

// connectPreparedSharedBrowserMCP is the sole exception to the required-mode
// panel stdio ban. It accepts only the seeded Playwright MCP after its arguments
// have been rewritten to an authenticated loopback CDP endpoint by
// prepareSharedBrowserMCP. Browser calls are still wrapped by sharedBrowserTool,
// which applies task-scope checks and the shared-browser operator gate.
func connectPreparedSharedBrowserMCP(ctx context.Context, m *db.MCPServer, priv ExecPrivilege) (mcpClient, error) {
	if !isPreparedSharedBrowserMCP(m) {
		return nil, fmt.Errorf("refusing to start a panel shared-browser MCP without its authenticated loopback CDP endpoint")
	}
	return connectLocalStdioMCP(ctx, m, priv)
}

// connectLocalStdioMCP starts an explicitly selected stdio MCP under the
// configured executor identity. Ordinary calls reach this only outside
// required sandbox mode; the prepared shared-browser path is separately
// allowlisted above.
func connectLocalStdioMCP(ctx context.Context, m *db.MCPServer, priv ExecPrivilege) (mcpClient, error) {
	if m == nil || m.Command == "" {
		return nil, fmt.Errorf("stdio transport is missing a command")
	}
	command, args, err := execDropCommand(priv, m.Command, jsonStrSlice(m.Args))
	if err != nil {
		return nil, err
	}
	return mcp.NewStdioClient(ctx, m.Name, command, withExecKeep(priv, jsonStrMap(m.Env)), args...)
}

// discoverAndCacheMCP connects to one MCP, lists its tools, and persists the tool
// names to mcp_tools_cache so the UI shows them without a live connection.
func (s *Server) discoverAndCacheMCP(ctx context.Context, m *db.MCPServer) error {
	if sandboxBlocksStdioMCP(m) {
		return fmt.Errorf("stdio MCP servers are not started on the panel while ARTEX_SANDBOX=required; configure an administrator MCP runtime profile on the runner; discovery takes place in a task")
	}
	cl, err := connectMCPWithRetry(ctx, m, s.execPriv)
	if err != nil {
		_ = s.m.pg.UpdateMCPHealth(m.ID, false, "connect: "+err.Error())
		return err
	}
	defer cl.Close()
	// tools/list 同样限时：握手成功但列表调用卡住的 server 一样会冻住调用方
	// （UI 的「测试连接」按钮、启动发现都走这里）。
	tctx, tcancel := context.WithTimeout(ctx, mcpConnectTimeout)
	ts, err := cl.Tools(tctx)
	tcancel()
	if err != nil {
		_ = s.m.pg.UpdateMCPHealth(m.ID, false, "tools/list: "+err.Error())
		return err
	}
	tools := make([]db.MCPTool, 0, len(ts))
	for _, t := range ts {
		tools = append(tools, db.MCPTool{Name: t.Name(), Description: t.Description()})
	}
	if err := s.m.pg.SaveMCPDiscovery(m.ID, tools); err != nil {
		_ = s.m.pg.UpdateMCPHealth(m.ID, false, "cache: "+err.Error())
		return err
	}
	log.Printf("[mcp] %s discovered %d tools and cached them", m.Name, len(tools))
	return nil
}

// discoverEmptyMCPsOnStartup fills the tool cache for any enabled MCP that has none
// yet (notably the seeded browser MCP on first run). Runs sequentially in one
// goroutine so we never spawn many stdio servers at once, and never blocks
// startup. Best-effort: a failure leaves the cache empty to retry next start.
func (s *Server) discoverEmptyMCPsOnStartup() {
	servers, err := retryDB(s.m.pg.ListMCP)
	if err != nil {
		log.Printf("[mcp] startup auto-discovery: failed to read the list: %v", err)
		return
	}
	for _, m := range servers {
		if !m.Enabled || len(m.Tools) > 0 || sandboxBlocksStdioMCP(m) {
			continue
		}
		ctx, cancel := context.WithTimeout(s.ctx, 90*time.Second)
		if err := s.discoverAndCacheMCP(ctx, m); err != nil {
			log.Printf("[mcp] startup auto-discovery of %s failed: %v", m.Name, err)
		}
		cancel()
	}
}
