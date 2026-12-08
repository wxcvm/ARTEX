package kbclient

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// pocSchema is the DSH knowledge.db shape (28 columns + UNIQUE(code), which the
// upsert in Add depends on) plus the FTS mirror the writers maintain. optionalCols
// adds the columns newer kb.mjs versions introduced, so both schema generations are
// exercised: polarity (stored verdict) and reuse_log (reuse tail).
func pocSchema(optionalCols bool) string {
	cols := `
CREATE TABLE poc (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL, title TEXT NOT NULL, kind TEXT, category TEXT, cve TEXT, component TEXT,
  versions TEXT, severity TEXT, language TEXT, source TEXT, source_url TEXT, description TEXT,
  usage TEXT, content TEXT, path TEXT, verified INTEGER DEFAULT 0, verified_note TEXT,
  hit_count INTEGER DEFAULT 0, used_on TEXT, engagement_id TEXT, engagement_name TEXT,
  asset_target TEXT, found_by_agent TEXT, tags TEXT, created_by TEXT, created_at TEXT, updated_at TEXT,`
	if optionalCols {
		cols += `
  polarity TEXT, reuse_log TEXT,`
	}
	cols += `
  UNIQUE(code)
);
CREATE TABLE poc_fts (poc_id TEXT PRIMARY KEY, title TEXT, cve TEXT, component TEXT,
  versions TEXT, tags TEXT, description TEXT, content TEXT);`
	return cols
}

// newPocFixture builds a knowledge.db with the given schema generation, opens it
// through Open (so probe()/hasFTS detection runs for real) and returns the client.
func newPocFixture(t *testing.T, optionalCols bool) *Client {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "knowledge.db"))
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	if _, err := db.Exec(pocSchema(optionalCols)); err != nil {
		t.Fatalf("fixture schema: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close fixture: %v", err)
	}
	c, err := Open(dir)
	if err != nil || c == nil {
		t.Fatalf("Open: client=%v err=%v", c, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// fakeMeta is an in-memory MetaStore: enough to prove the override chain
// (sidecar > stored column > heuristic) without a PostgreSQL dependency.
type fakeMeta struct{ m map[string]Meta }

func (f *fakeMeta) LookupKB(codes []string) (map[string]Meta, error) {
	out := map[string]Meta{}
	for _, c := range codes {
		if v, ok := f.m[c]; ok {
			out[c] = v
		}
	}
	return out, nil
}

func (f *fakeMeta) SaveKB(code, polarity, category string) error {
	if f.m == nil {
		f.m = map[string]Meta{}
	}
	cur := f.m[code]
	if polarity != "" {
		cur.Polarity = polarity
	}
	if category != "" {
		cur.Category = category
	}
	f.m[code] = cur
	return nil
}

// validAdd is a complete three-piece entry; tests override single fields.
func validAdd(title string) AddInput {
	return AddInput{
		Title:        title,
		Category:     "sqli",
		EngagementID: "eng-1",
		AssetTarget:  "https://demo.test",
		Verified:     true,
		VerifiedNote: "回显 1=1 且报错消失",
	}
}

func missingFields(t *testing.T, err error) []string {
	t.Helper()
	var me *MissingError
	if !errors.As(err, &me) {
		t.Fatalf("want *MissingError, got %T %v", err, err)
	}
	return me.Missing
}

func containsField(missing []string, field string) bool {
	for _, m := range missing {
		if strings.HasPrefix(m, field) {
			return true
		}
	}
	return false
}

// The three-piece set is the write gate: each missing piece is named in the
// rejection so an agent can supply it and retry. A context entry is the documented
// exemption from verified/verified_note.
func TestAddEnforcesThreePieceSet(t *testing.T) {
	c := newPocFixture(t, false)

	cases := []struct {
		name  string
		mut   func(*AddInput)
		field string
	}{
		{"title", func(in *AddInput) { in.Title = "  " }, "title"},
		{"category empty", func(in *AddInput) { in.Category = "" }, "category"},
		{"category other", func(in *AddInput) { in.Category = "other" }, "category"},
		{"category unknown", func(in *AddInput) { in.Category = "not-a-category" }, "category"},
		{"engagement", func(in *AddInput) { in.EngagementID, in.EngagementName = "", "" }, "engagement"},
		{"asset_target", func(in *AddInput) { in.AssetTarget = "" }, "asset_target"},
		{"verified", func(in *AddInput) { in.Verified = false }, "verified"},
		{"verified_note", func(in *AddInput) { in.VerifiedNote = "" }, "verified_note"},
		{"polarity value", func(in *AddInput) { in.Polarity = "maybe" }, "polarity"},
	}
	for _, tc := range cases {
		in := validAdd("demo-" + tc.name)
		tc.mut(&in)
		_, err := c.Add(in)
		if err == nil {
			t.Fatalf("%s: incomplete entry must be rejected", tc.name)
		}
		if missing := missingFields(t, err); !containsField(missing, tc.field) {
			t.Fatalf("%s: rejection should name %q, got %v", tc.name, tc.field, missing)
		}
	}

	// context entry:资料类没有实测证据，verified 免检（但仍需 engagement/asset_target）。
	ctx := AddInput{Title: "资料：某框架鉴权判据", Category: "methodology", Polarity: "context",
		EngagementID: "eng-1", AssetTarget: "https://demo.test"}
	res, err := c.Add(ctx)
	if err != nil {
		t.Fatalf("context entry must be accepted without verified: %v", err)
	}
	if res.ID <= 0 || res.Code == "" {
		t.Fatalf("context entry not stored: %+v", res)
	}
}

// Add is an upsert by code: the second write reuses the row (created=false), keeps
// fields the caller left empty (COALESCE), and replaces the ones it supplied.
func TestAddCreatesThenMergesByCode(t *testing.T) {
	c := newPocFixture(t, false)

	first := validAdd("Demo 面板 SQL 注入")
	first.Code = "demo-sqli"
	first.CVE = "CVE-2026-0001"
	first.Content = "curl -s 'https://demo.test/item?id=1%27'"
	first.Language = "bash"
	first.Usage = "先跑 payload，再按报错定位注入点"
	created, err := c.Add(first)
	if err != nil {
		t.Fatalf("first add: %v", err)
	}
	if !created.Created || created.ID <= 0 || created.Code != "demo-sqli" {
		t.Fatalf("first add should create: %+v", created)
	}
	if created.Path == "" {
		t.Fatal("content write should report a payload path")
	}
	if _, err := os.Stat(created.Path); err != nil {
		t.Fatalf("payload file missing at %s: %v", created.Path, err)
	}
	if !strings.HasSuffix(created.Path, filepath.Join("demo-sqli", "poc.sh")) {
		t.Fatalf("payload should land in pocs/<code>/ with the language extension: %s", created.Path)
	}

	// 第二次：空 CVE 保留旧值，标题/用法被替换，created=false 且 id 不变。
	second := validAdd("Demo 面板 SQL 注入（复核更新）")
	second.Code = "demo-sqli"
	second.Usage = "复核：布尔盲注同样成立"
	merged, err := c.Add(second)
	if err != nil {
		t.Fatalf("second add: %v", err)
	}
	if merged.Created || merged.ID != created.ID {
		t.Fatalf("second add must merge onto the same row: first=%+v second=%+v", created, merged)
	}
	e, err := c.Get("demo-sqli", GetOptions{})
	if err != nil {
		t.Fatalf("get merged: %v", err)
	}
	if !strings.Contains(e.Title, "复核更新") || !strings.Contains(e.Usage, "布尔盲注") {
		t.Fatalf("supplied fields should be replaced: %+v", e)
	}
	if e.CVE != "CVE-2026-0001" {
		t.Fatalf("empty CVE must keep the stored value, got %q", e.CVE)
	}
	if e.Content == "" || !strings.Contains(e.Content, "curl") {
		t.Fatalf("content must survive a merge that omits it, got %q", e.Content)
	}
	if !c.hasFTS {
		t.Fatal("fixture declares poc_fts: reindex path should be active")
	}
	var ftsRows int
	if err := c.db.QueryRow(`SELECT count(*) FROM poc_fts WHERE poc_id = ?`, ftsPocID(created.ID)).Scan(&ftsRows); err != nil {
		t.Fatalf("fts lookup: %v", err)
	}
	if ftsRows != 1 {
		t.Fatalf("merge must keep one FTS row per entry, got %d", ftsRows)
	}
}

// An entry added without a code derives one from the title, and the same title
// derives the same code — so a retry merges instead of duplicating.
func TestAddDerivesStableCode(t *testing.T) {
	c := newPocFixture(t, false)
	first, err := c.Add(validAdd("Demo 面板 未授权读取"))
	if err != nil {
		t.Fatalf("first add: %v", err)
	}
	if first.Code == "" || strings.ContainsAny(first.Code, " \t") {
		t.Fatalf("derived code should be slug-like: %q", first.Code)
	}
	second, err := c.Add(validAdd("Demo 面板 未授权读取"))
	if err != nil {
		t.Fatalf("second add: %v", err)
	}
	if second.Created || second.ID != first.ID || second.Code != first.Code {
		t.Fatalf("same title must derive the same code: first=%+v second=%+v", first, second)
	}
}

// Search buckets by effective polarity: verified/positive → ammo, negative → the
// "already proven dead" bucket, everything else → playbook.
func TestSearchBuckets(t *testing.T) {
	c := newPocFixture(t, false)

	ammo := validAdd("Widget 面板 SQL 注入")
	ammo.Code = "widget-sqli"
	ammo.Description = "布尔盲注可读全库"
	if _, err := c.Add(ammo); err != nil {
		t.Fatalf("ammo add: %v", err)
	}

	playbook := AddInput{Title: "Widget 接口鉴权判据清单", Category: "methodology",
		EngagementID: "eng-1", AssetTarget: "https://demo.test", Polarity: "context",
		Description: "逐条对照判据，先看回显再看状态码"}
	if _, err := c.Add(playbook); err != nil {
		t.Fatalf("playbook add: %v", err)
	}

	negative := validAdd("Widget 上传绕过已证否")
	negative.Code = "widget-upload-negative"
	// 负面情报也是"实测过"的结论：verified 必须为真，桶由极性决定。没有侧车时
	// 极性来自启发式——标题里的「已证否」正是负面标记。
	negative.VerifiedNote = "试过三种后缀绕过，全部被拦，判定不可行"
	if _, err := c.Add(negative); err != nil {
		t.Fatalf("negative add: %v", err)
	}

	res, err := c.Search(SearchOptions{Query: "widget"})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(res.Ammo) != 1 || res.Ammo[0].Code != "widget-sqli" {
		t.Fatalf("ammo bucket = %v", codesOf(res.Ammo))
	}
	if len(res.Playbook) != 1 || res.Playbook[0].Code == "" {
		t.Fatalf("playbook bucket = %v", codesOf(res.Playbook))
	}
	if len(res.Negative) != 1 || res.Negative[0].Code != "widget-upload-negative" {
		t.Fatalf("negative bucket = %v", codesOf(res.Negative))
	}
	if res.Total() != 3 {
		t.Fatalf("total = %d, want 3", res.Total())
	}
	if res.Hint == "" {
		t.Fatal("search must render a hint")
	}
	if res.Stats.Total < 3 || res.Stats.Verified < 1 || res.Stats.Negative < 1 {
		t.Fatalf("stats = %+v", res.Stats)
	}

	// 极性过滤：只要负面情报时，其它桶必须为空。
	only, err := c.Search(SearchOptions{Query: "widget", Polarity: []string{"negative"}})
	if err != nil {
		t.Fatalf("filtered search: %v", err)
	}
	if len(only.Ammo) != 0 || len(only.Playbook) != 0 || len(only.Negative) != 1 {
		t.Fatalf("polarity filter leaked: ammo=%v playbook=%v negative=%v",
			codesOf(only.Ammo), codesOf(only.Playbook), codesOf(only.Negative))
	}
}

func codesOf(es []*Entry) []string {
	out := make([]string, 0, len(es))
	for _, e := range es {
		out = append(out, e.Code)
	}
	return out
}

// Get resolves a code or a numeric id, serves the inline body (falling back to the
// payload file), and records reuse only when asked.
func TestGetByCodeAndIDRecordsReuse(t *testing.T) {
	c := newPocFixture(t, false)
	in := validAdd("Demo 命令执行")
	in.Code = "demo-rce"
	in.Language = "python"
	in.Content = "print('rce')"
	added, err := c.Add(in)
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	e, err := c.Get("demo-rce", GetOptions{})
	if err != nil {
		t.Fatalf("get by code: %v", err)
	}
	if e.Code != "demo-rce" || e.Content != "print('rce')" || !e.HasContent {
		t.Fatalf("inline content not served: %+v", e)
	}
	if e.HitCount != 0 {
		t.Fatalf("plain read must not record reuse, hit_count=%d", e.HitCount)
	}

	used, err := c.Get("demo-rce", GetOptions{CountReuse: true, UsedOn: "ARTEX task#7/i3"})
	if err != nil {
		t.Fatalf("get with reuse: %v", err)
	}
	if used.HitCount != 1 {
		t.Fatalf("reuse not recorded, hit_count=%d", used.HitCount)
	}
	again, err := c.Get("demo-rce", GetOptions{})
	if err != nil {
		t.Fatalf("re-read: %v", err)
	}
	if again.HitCount != 1 || !strings.Contains(again.UsedOn, "task#7") {
		t.Fatalf("reuse attribution lost: hit_count=%d used_on=%q", again.HitCount, again.UsedOn)
	}

	// 数字 id 与 code 指向同一条目。
	byID, err := c.Get(ftsPocID(added.ID), GetOptions{})
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}
	if byID.Code != "demo-rce" {
		t.Fatalf("id lookup returned %q", byID.Code)
	}

	// 行内正文为空时回退到 pocs/ 下的文件。
	if _, err := c.db.Exec(`UPDATE poc SET content='' WHERE code='demo-rce'`); err != nil {
		t.Fatalf("clear inline content: %v", err)
	}
	fromFile, err := c.Get("demo-rce", GetOptions{})
	if err != nil {
		t.Fatalf("get with file fallback: %v", err)
	}
	if !strings.Contains(fromFile.Content, "print('rce')") || !fromFile.HasContent {
		t.Fatalf("file fallback failed: %q", fromFile.Content)
	}

	if _, err := c.Get("no-such-entry", GetOptions{}); err == nil ||
		!strings.Contains(err.Error(), "知识库中没有条目") {
		t.Fatalf("unknown key should report a miss, got %v", err)
	}
}

// Effective polarity is sidecar override > stored column > heuristic, and it is
// what both Search and Get report.
func TestPolarityPrecedence(t *testing.T) {
	c := newPocFixture(t, true) // schema with the polarity column
	if !c.hasPolarity {
		t.Fatal("fixture declares polarity: probe should detect it")
	}
	// 标题含"已证否"（启发式判 negative），但库里的列写 positive —— 列优先。
	if _, err := c.db.Exec(`INSERT INTO poc (code, title, kind, category, description, verified, hit_count, polarity, created_at, updated_at)
VALUES ('widget-mixed','Widget 已证否字样的正例','poc','sqli','别被标题骗了',1,0,'positive','2026-01-01T00:00:00.000Z','2026-01-02T00:00:00.000Z')`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	res, err := c.Search(SearchOptions{Query: "widget"})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(res.Ammo) != 1 || res.Ammo[0].Polarity != "positive" {
		t.Fatalf("stored polarity should beat the heuristic: ammo=%v negative=%v",
			codesOf(res.Ammo), codesOf(res.Negative))
	}

	// 侧车覆盖压过列值。
	meta := &fakeMeta{m: map[string]Meta{"widget-mixed": {Polarity: "negative"}}}
	c.SetMetaStore(meta)
	res, err = c.Search(SearchOptions{Query: "widget"})
	if err != nil {
		t.Fatalf("search with sidecar: %v", err)
	}
	if len(res.Negative) != 1 || len(res.Ammo) != 0 {
		t.Fatalf("sidecar override ignored: ammo=%v negative=%v", codesOf(res.Ammo), codesOf(res.Negative))
	}
	e, err := c.Get("widget-mixed", GetOptions{})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if e.Polarity != "negative" {
		t.Fatalf("Get should report the override, got %q", e.Polarity)
	}

	// Add 显式 polarity 会写进侧车。
	in := validAdd("Widget 侧车写入验证")
	in.Code = "widget-sidecar"
	in.Polarity = "negative"
	if _, err := c.Add(in); err != nil {
		t.Fatalf("add with polarity: %v", err)
	}
	if meta.m["widget-sidecar"].Polarity != "negative" {
		t.Fatalf("explicit polarity not saved to the sidecar: %+v", meta.m)
	}
}
