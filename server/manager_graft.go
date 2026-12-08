package server

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strings"
	"time"
)

// writeBrowserMCPProxyConfig writes the MCP proxy config consumed by the browser
// MCP server so its egress follows the platform's proxy.
func writeBrowserMCPProxyConfig(path, server, username, password string) error {
	cfg := map[string]any{
		"browser": map[string]any{
			"launchOptions": map[string]any{
				"proxy": map[string]string{
					"server":   server,
					"username": username,
					"password": password,
				},
			},
		},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return err
	}
	_ = os.Chmod(path, 0o600) // umask backstop
	return nil
}

// RefreshTaskProxy re-resolves one task's MITM upstream after a tunnel state
// change (tunnel.Manager.OnStateChange). No-op when the feature is off or the
// task has no live instance (lazy-build semantics).
//
// TaskProxyForTask is the worker's per-task proxy resolver (tunnel phase): with
// capture on and the feature enabled it lazily builds/returns the task's own MITM
// instance (addr + CA); an empty addr means "fall back to the global proxy".
func (m *Manager) TaskProxyForTask(taskID int64) (addr, caCert string) {
	if m.taskProxy == nil || !m.TrafficEnabled() {
		return "", ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return m.taskProxy.ForTask(ctx, taskID)
}

func (m *Manager) RefreshTaskProxy(taskID int64) {
	if m.taskProxy == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	m.taskProxy.Refresh(ctx, taskID)
}

// effectiveEgressProxy resolves the egress actually in use: a registered SOCKS5
// VPS (the preferred one, else the first enabled) wins; only when none is
// available does it fall back to settings.global_proxy.
func (m *Manager) effectiveEgressProxy() string {
	if m != nil && m.pg != nil {
		if v, ok := m.pg.PreferredEgressVPS(); ok && v != nil {
			if u := vpsEgressURL(v); u != "" {
				return u
			}
		}
	}
	if m == nil || m.pg == nil {
		return ""
	}
	v, _, _ := m.pg.GetSetting(settingGlobalProxy)
	return strings.TrimSpace(v)
}

// ApplyEgressProxy recomputes the global egress and pushes it down immediately
// (MITM upstream / per-task MITM instances / browser MCP egress). It follows the
// same path as SetGlobalProxy but never writes settings: a VPS-derived egress
// must not be persisted as global_proxy, or deregistering the VPS would leave a
// ghost proxy behind.
func (m *Manager) ApplyEgressProxy() {
	if m == nil {
		return
	}
	eff := m.effectiveEgressProxy()
	m.mu.Lock()
	prev := m.globalProxy
	m.globalProxy = eff
	m.mu.Unlock()
	if prev == eff {
		return
	}
	if m.traffic != nil {
		if err := m.traffic.SetUpstreamProxy(eff); err != nil {
			log.Printf("[proxy] VPS egress %q is invalid, ignored: %v", eff, err)
		}
	}
	if m.taskProxy != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		m.taskProxy.RefreshAll(ctx)
		cancel()
	}
	m.syncBrowserMCPProxy()
	log.Printf("[vps] global egress switched to %s", orDirect(eff))
}

// orDirect renders an empty egress as "<direct>" for logs.
func orDirect(s string) string {
	if strings.TrimSpace(s) == "" {
		return "<direct>"
	}
	return s
}

// stripManagedProxyConfig removes a previously injected "--config <path>" (both
// "--flag val" and "--flag=val" forms) so it can be re-added cleanly. Only OUR
// path is stripped — a user-supplied --config is left untouched.
func stripManagedProxyConfig(args []string, cfgPath string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--config" && i+1 < len(args) && args[i+1] == cfgPath {
			i++ // skip our value too
			continue
		}
		if args[i] == "--config="+cfgPath {
			continue
		}
		out = append(out, args[i])
	}
	return out
}

// hasForeignProxyConfig reports whether the args carry a --config that is not
// the ARTEX-managed one.
func hasForeignProxyConfig(args []string, cfgPath string) bool {
	for i, a := range args {
		if a == "--config" && i+1 < len(args) && args[i+1] != cfgPath {
			return true
		}
		if strings.HasPrefix(a, "--config=") && a != "--config="+cfgPath {
			return true
		}
	}
	return false
}

// referencesConfig reports whether the args still attach the managed config.
func referencesConfig(args []string, cfgPath string) bool {
	for i, a := range args {
		if a == "--config" && i+1 < len(args) && args[i+1] == cfgPath {
			return true
		}
		if a == "--config="+cfgPath {
			return true
		}
	}
	return false
}
