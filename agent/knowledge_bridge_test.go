package agent

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/kb"
	dskb "github.com/Autumn-27/artex/kbclient"

	_ "modernc.org/sqlite"
)

// kbDeploymentFixture builds a read-only deployment knowledge base (the poc table
// kb.Open expects) with one verified entry, so the merge can be tested against two
// real stores instead of one.
func kbDeploymentFixture(t *testing.T) *kb.KB {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "knowledge.db"))
	if err != nil {
		t.Fatalf("open deployment fixture: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE poc (id INTEGER PRIMARY KEY, title TEXT, category TEXT, kind TEXT, tags TEXT, verified INTEGER, description TEXT, usage TEXT, content TEXT)`); err != nil {
		t.Fatalf("deployment schema: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO poc (id, title, category, kind, tags, verified, description, usage, content)
VALUES (1,'Demo 面板未授权读取','unauthorized','poc','demo',1,'直接读配置接口','curl -s <target>/api/config','{"demo":true}')`); err != nil {
		t.Fatalf("deployment row: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close deployment fixture: %v", err)
	}
	k, err := kb.Open(dir)
	if err != nil || k == nil {
		t.Fatalf("open deployment kb: %v", err)
	}
	t.Cleanup(func() { _ = k.Close() })
	return k
}

// 只有跨靶标库时，kb_search 仍走统一入口，命中都标 source=cross-target。
func TestKBSearchCrossTargetOnly(t *testing.T) {
	oldBase, oldClient := knowledgeBase, KB
	t.Cleanup(func() { knowledgeBase, KB = oldBase, oldClient })
	knowledgeBase = nil
	KB = kbFixture(t)

	res, err := kbSearchTool().Call(context.Background(), json.RawMessage(`{"q":"demo 验证码"}`), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if res.IsError {
		t.Fatalf("cross-target search failed: %s", res.Flatten())
	}
	var out struct {
		Hits    []kb.Hit       `json:"hits"`
		Count   int            `json:"count"`
		Sources map[string]int `json:"sources"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &out); err != nil {
		t.Fatalf("decode hits: %v raw=%s", err, res.Flatten())
	}
	if out.Count == 0 || len(out.Hits) == 0 {
		t.Fatalf("expected cross-target hits, got %s", res.Flatten())
	}
	for _, h := range out.Hits {
		if h.Source != kbSourceCrossTarget {
			t.Fatalf("hit from the cross-target store must say so: %+v", h)
		}
		if h.Tier == "" || h.Code == "" {
			t.Fatalf("cross-target hit needs tier and code: %+v", h)
		}
	}
	if out.Sources[kbSourceCrossTarget] != out.Count || out.Sources[kbSourceDeployment] != 0 {
		t.Fatalf("sources tally = %v, want only cross-target (%d)", out.Sources, out.Count)
	}
}

// 两个库都在时合并返回：本部署条目在前，跨靶标条目在后，且各自标源。
func TestKBSearchMergesBothStores(t *testing.T) {
	oldBase, oldClient := knowledgeBase, KB
	t.Cleanup(func() { knowledgeBase, KB = oldBase, oldClient })
	knowledgeBase = kbDeploymentFixture(t)
	KB = kbFixture(t)

	res, err := kbSearchTool().Call(context.Background(), json.RawMessage(`{"q":"demo"}`), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if res.IsError {
		t.Fatalf("merged search failed: %s", res.Flatten())
	}
	var out struct {
		Hits    []kb.Hit       `json:"hits"`
		Sources map[string]int `json:"sources"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &out); err != nil {
		t.Fatalf("decode hits: %v raw=%s", err, res.Flatten())
	}
	if out.Sources[kbSourceDeployment] == 0 {
		t.Fatalf("deployment store produced no hit: %s", res.Flatten())
	}
	if out.Sources[kbSourceCrossTarget] == 0 {
		t.Fatalf("cross-target store produced no hit: %s", res.Flatten())
	}
	if out.Hits[0].Source != kbSourceDeployment {
		t.Fatalf("deployment hits must lead (curated for this deployment): %+v", out.Hits[0])
	}
}

// kb_get 用 code 取跨靶标条目：返回正文并记一次复用。
func TestKBGetCrossTargetByCode(t *testing.T) {
	oldBase, oldClient := knowledgeBase, KB
	t.Cleanup(func() { knowledgeBase, KB = oldBase, oldClient })
	knowledgeBase = nil
	KB = kbFixture(t)

	res, err := kbGetTool().Call(context.Background(), json.RawMessage(`{"code":"demo-验证码绕过"}`), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if res.IsError {
		t.Fatalf("kb_get by code failed: %s", res.Flatten())
	}
	var entry struct {
		Code          string `json:"code"`
		Content       string `json:"content"`
		ReuseRecorded bool   `json:"reuse_recorded"`
		Source        string `json:"source"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &entry); err != nil {
		t.Fatalf("decode entry: %v raw=%s", err, res.Flatten())
	}
	if entry.Code != "demo-验证码绕过" || entry.Content == "" || !entry.ReuseRecorded || entry.Source != kbSourceCrossTarget {
		t.Fatalf("unexpected entry: %+v", entry)
	}
}

// kbTools 只在两个库都不可用时才不注册。
func TestKBToolsRegistrationMatrix(t *testing.T) {
	oldBase, oldClient := knowledgeBase, KB
	t.Cleanup(func() { knowledgeBase, KB = oldBase, oldClient })

	knowledgeBase, KB = nil, nil
	if got := len(kbTools()); got != 0 {
		t.Fatalf("no store configured must register no kb tool, got %d", got)
	}

	KB = &dskb.Client{}
	if got := len(kbTools()); got != 2 {
		t.Fatalf("cross-target store alone must register kb_search + kb_get, got %d", got)
	}

	KB = nil
	if got := len(kbTools()); got != 0 {
		t.Fatalf("client cleared: expected no tools, got %d", got)
	}
}

// 跨靶标条目映射到统一 hit：tier 由桶决定，source 标来源，snippet 优先取 usage。
func TestCrossTargetHitMapping(t *testing.T) {
	e := &dskb.Entry{
		ID: 7, Code: "demo-code", Title: "demo 标题", Category: "sqli", Kind: "poc",
		Tags: "a,b", Verified: true, Polarity: "positive",
		Usage: "用法：./run.sh <target>", Description: "描述",
	}
	got := crossTargetHit(e, "ammo")
	if got.ID != 7 || got.Code != "demo-code" || got.Tier != "ammo" ||
		got.Source != kbSourceCrossTarget || got.Polarity != "positive" || !got.Verified {
		t.Fatalf("mapping lost fields: %+v", got)
	}
	if !strings.Contains(got.Snippet, "用法") {
		t.Fatalf("snippet should prefer usage, got %q", got.Snippet)
	}

	// 无 usage 时退到 description。
	e.Usage = ""
	if got := crossTargetHit(e, "playbook"); !strings.Contains(got.Snippet, "描述") {
		t.Fatalf("snippet should fall back to description, got %q", got.Snippet)
	}
}

// 两个库都没配时，kb_search 要明确报配置缺失而不是静默空结果。
func TestKBSearchWithoutStores(t *testing.T) {
	oldBase, oldClient := knowledgeBase, KB
	t.Cleanup(func() { knowledgeBase, KB = oldBase, oldClient })
	knowledgeBase, KB = nil, nil

	res, err := kbSearchTool().Call(context.Background(), json.RawMessage(`{"q":"demo"}`), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Flatten(), "no knowledge base is configured") {
		t.Fatalf("want the configuration refusal, got IsError=%v %q", res.IsError, res.Flatten())
	}
}

// q 为空要拒绝（两个库都靠它检索）。
func TestKBSearchRequiresQuery(t *testing.T) {
	oldBase, oldClient := knowledgeBase, KB
	t.Cleanup(func() { knowledgeBase, KB = oldBase, oldClient })
	KB = &dskb.Client{}
	knowledgeBase = nil

	res, err := kbSearchTool().Call(context.Background(), json.RawMessage(`{"q":"  "}`), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Flatten(), "q is required") {
		t.Fatalf("want the q refusal, got IsError=%v %q", res.IsError, res.Flatten())
	}
}

// kb_get：无参要明确要求 id/code；只有 code 但跨靶标库未配时要报配置缺失。
func TestKBGetArgumentHandling(t *testing.T) {
	oldBase, oldClient := knowledgeBase, KB
	t.Cleanup(func() { knowledgeBase, KB = oldBase, oldClient })
	knowledgeBase, KB = nil, nil

	res, err := kbGetTool().Call(context.Background(), json.RawMessage(`{}`), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Flatten(), "id or code is required") {
		t.Fatalf("want the id/code refusal, got IsError=%v %q", res.IsError, res.Flatten())
	}

	res, err = kbGetTool().Call(context.Background(), json.RawMessage(`{"code":"demo-code"}`), nil)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !res.IsError || !strings.Contains(res.Flatten(), "cross-target knowledge base is not configured") {
		t.Fatalf("want the cross-target config refusal, got IsError=%v %q", res.IsError, res.Flatten())
	}
}
