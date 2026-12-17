package server

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func poolTestGroups(t *testing.T, cfg map[string]any) map[string]map[string]any {
	t.Helper()
	raw, ok := cfg["proxy-groups"].([]any)
	if !ok {
		t.Fatalf("proxy-groups missing: %T", cfg["proxy-groups"])
	}
	out := map[string]map[string]any{}
	for _, g := range raw {
		m := g.(map[string]any)
		out[m["name"].(string)] = m
	}
	return out
}

func poolTestStrings(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			s, _ := e.(string)
			out = append(out, s)
		}
		return out
	}
	return nil
}

// ARTEX-POOL must be a select over auto groups and leaf nodes, otherwise all
// PUT /proxies/ARTEX-POOL operations (rotate, switch, pin) are rejected.
func TestBuildMihomoConfigTopology(t *testing.T) {
	staticNodes, _ := parseStaticLines("http://u:p@203.0.113.10:8080\nhttp://u:p@203.0.113.11:8080", "http")
	g := &db.GatewayConfig{Host: "gw.example", Port: 3010, Username: "acct-region-US", Password: "pw",
		Duration: 15, NodeCount: 2, Scheme: "http", Upstream: "http://127.0.0.1:7892"}
	if err := normalizeGateway(g); err != nil {
		t.Fatal(err)
	}
	nodes := append(staticNodes, buildGatewayNodes(g)...)
	p := &db.ProxyPool{Kind: db.PoolKindGateway, Gateway: g, Static: &db.StaticConfig{Upstream: "http://127.0.0.1:7892"}, Nodes: nodes}

	cfg := buildMihomoConfig(p)
	groups := poolTestGroups(t, cfg)
	top, ok := groups[db.ProxyPoolGroupTag]
	if !ok {
		t.Fatal("missing top group")
	}
	if top["type"] != "select" {
		t.Fatalf("top type = %v, want select", top["type"])
	}
	topProxies := poolTestStrings(top["proxies"])
	if len(topProxies) < 5 || topProxies[0] != "ARTEX-AUTO" {
		t.Fatalf("top proxies = %v, want ARTEX-AUTO first", topProxies)
	}
	joined := strings.Join(topProxies, ",")
	for _, want := range append([]string{"ARTEX-AUTO"}, nodeNamesForTest(nodes)...) {
		if !strings.Contains(","+joined+",", ","+want+",") {
			t.Errorf("top proxies missing %q: %v", want, topProxies)
		}
	}
	if groups["ARTEX-STATIC"]["type"] != "url-test" || groups["ARTEX-GATEWAY"]["type"] != "url-test" {
		t.Error("auto child groups must be url-test")
	}
	if got := poolTestStrings(groups["ARTEX-AUTO"]["proxies"]); len(got) != 2 || got[0] != "ARTEX-STATIC" || got[1] != "ARTEX-GATEWAY" {
		t.Errorf("ARTEX-AUTO proxies = %v", got)
	}

	// Raw must not be mutated: the old code wrote dialer-proxy into n.Raw,
	// poisoning later configs after the upstream was removed.
	for _, n := range p.Nodes {
		if _, leaked := n.Raw["dialer-proxy"]; leaked {
			t.Fatalf("node %s Raw was mutated with dialer-proxy", n.Name)
		}
	}
	proxies := cfg["proxies"].([]any)
	for _, pr := range proxies {
		m := pr.(map[string]any)
		if m["name"] == upstreamNodeName {
			continue
		}
		if m["dialer-proxy"] != upstreamNodeName {
			t.Errorf("node %v missing dialer-proxy", m["name"])
		}
	}
	p.Static.Upstream = ""
	p.Gateway.Upstream = ""
	cfg2 := buildMihomoConfig(p)
	for _, pr := range cfg2["proxies"].([]any) {
		if m := pr.(map[string]any); m["dialer-proxy"] != nil {
			t.Errorf("stale dialer-proxy survived upstream removal: %v", m["name"])
		}
	}

	// Manual pin: the selector defaults to the pinned leaf.
	p.ActiveName = "ST-02"
	groups = poolTestGroups(t, buildMihomoConfig(p))
	if got := poolTestStrings(groups[db.ProxyPoolGroupTag]["proxies"]); len(got) == 0 || got[0] != "ST-02" {
		t.Errorf("pinned top proxies = %v, want ST-02 first", got)
	}
}

func nodeNamesForTest(nodes []db.ProxyPoolNode) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.Name)
	}
	return out
}

func TestParseSubscriptionDeduplicatesNodeNames(t *testing.T) {
	line := func(ps, add string, port int) string {
		j, _ := json.Marshal(map[string]any{"v": "2", "ps": ps, "add": add, "port": port, "id": "11111111-2222-3333-4444-555555555555", "aid": "0", "net": "tcp"})
		return "vmess://" + base64.StdEncoding.EncodeToString(j)
	}
	sub := line("dup", "a.example", 443) + "\n" + line("dup", "b.example", 443) + "\n"
	nodes, err := parseSubscription([]byte(sub))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(nodes))
	}
	if nodes[0].Name != "dup" || nodes[1].Name != "dup #2" {
		t.Fatalf("names = %q, %q", nodes[0].Name, nodes[1].Name)
	}
	if nodes[1].Raw["name"] != "dup #2" {
		t.Fatalf("Raw name not updated: %v", nodes[1].Raw["name"])
	}
}

func TestParseStaticLinesRejectsOversizePort(t *testing.T) {
	nodes, errs := parseStaticLines("http://1.2.3.4:70000\n5.6.7.8:99999|u|p", "http")
	if len(nodes) != 0 || len(errs) != 2 {
		t.Fatalf("nodes=%d errs=%v, want 0 nodes and 2 errors", len(nodes), errs)
	}
}

func TestRefreshGatewayNodesKeepsStatic(t *testing.T) {
	g := &db.GatewayConfig{Host: "gw.example", Port: 3010, Username: "acct-region-US", Password: "pw", Duration: 15, NodeCount: 2, Scheme: "http"}
	if err := normalizeGateway(g); err != nil {
		t.Fatal(err)
	}
	p := &db.ProxyPool{Kind: db.PoolKindGateway, Gateway: g, ActiveName: "GW-01"}
	static, _ := parseStaticLines("http://203.0.113.10:8080", "http")
	p.Nodes = append(static, buildGatewayNodes(g)...)
	oldGW := strings.TrimSpace(p.Nodes[1].Raw["username"].(string))
	if err := refreshGatewayNodes(p); err != nil {
		t.Fatal(err)
	}
	if len(p.Nodes) != 3 || !strings.HasPrefix(p.Nodes[0].Name, staticNodePrefix) {
		t.Fatalf("static node lost after refresh: %+v", nodeNamesForTest(p.Nodes))
	}
	if p.Nodes[1].Raw["username"] == oldGW {
		t.Error("gateway sid was not rotated")
	}
}

func TestMihomoAcceptsGeneratedConfig(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("binary check is pinned to the local windows/amd64 mihomo")
	}
	wd, _ := os.Getwd()
	bin := filepath.Join(wd, "..", "data", "tools", "mihomo", "mihomo-windows-amd64.exe")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("mihomo binary not present under repo data/tools/mihomo")
	}
	static, _ := parseStaticLines("http://u:p@203.0.113.10:8080", "http")
	g := &db.GatewayConfig{Host: "gw.example", Port: 3010, Username: "acct-region-US", Password: "pw", Duration: 15, NodeCount: 2, Scheme: "http"}
	if err := normalizeGateway(g); err != nil {
		t.Fatal(err)
	}
	p := &db.ProxyPool{Kind: db.PoolKindGateway, Gateway: g, Nodes: append(static, buildGatewayNodes(g)...)}
	dir := t.TempDir()
	cfg := buildMihomoConfig(p)
	b, _ := json.MarshalIndent(cfg, "", "  ")
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, "-t", "-f", path, "-d", dir).CombinedOutput()
	if err != nil {
		t.Fatalf("mihomo rejected generated config: %v\n%s", err, out)
	}
}

// Live check against the real mihomo: the selector must accept switching to a
// leaf node, and the current-node resolver must follow nested auto groups.
func TestLiveMihomoSelectorSwitch(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("live check is pinned to the local windows/amd64 mihomo")
	}
	wd, _ := os.Getwd()
	if _, err := os.Stat(filepath.Join(wd, "..", "data", "tools", "mihomo", "mihomo-windows-amd64.exe")); err != nil {
		t.Skip("mihomo binary not present")
	}
	if !portFree(db.ProxyPoolPort) || !portFree(db.ProxyPoolAPIPort) {
		t.Skip("proxy pool ports are already in use")
	}
	srv := &Server{dataDir: filepath.Join(wd, "..", "data")}
	nodes, _ := parseStaticLines("http://127.0.0.1:1\nhttp://127.0.0.1:2", "http")
	p := &db.ProxyPool{Kind: db.PoolKindStatic, Nodes: nodes}
	if err := srv.startMihomo(p); err != nil {
		t.Fatalf("startMihomo: %v", err)
	}
	defer func() {
		srv.stopMihomo()
		_ = os.RemoveAll(filepath.Join(srv.dataDir, "proxy-pool"))
	}()
	for _, want := range []string{"ST-01", "ST-02", "ST-01"} {
		if err := poolSwitchTo(want); err != nil {
			t.Fatalf("switch to %s: %v", want, err)
		}
		if got := poolCurrentNode(); got != want {
			t.Fatalf("current node = %q, want %q", got, want)
		}
	}
	// Reload with a pinned ActiveName: config default must become that leaf.
	p.ActiveName = "ST-02"
	if err := srv.reloadPoolConfig(p); err != nil {
		t.Fatalf("reloadPoolConfig: %v", err)
	}
	if err := poolSwitchTo("ST-02"); err != nil {
		t.Fatalf("switch after reload: %v", err)
	}
	if got := poolCurrentNode(); got != "ST-02" {
		t.Fatalf("after reload current node = %q, want ST-02", got)
	}
}
