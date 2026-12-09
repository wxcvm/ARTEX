package kbclient

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// 兼容库的 FTS 是手工重建的，这里把两个维护入口钉死：
// CleanupFTS 只删孤儿索引行，RebuildFTS 按 poc 全量重灌。
func TestCleanupAndRebuildFTS(t *testing.T) {
	c := newPocFixture(t, false)
	for i, code := range []string{"k1", "k2", "k3"} {
		if _, err := c.db.Exec(`INSERT INTO poc(id, code, title) VALUES(?,?,?)`, i+1, code, "title-"+code); err != nil {
			t.Fatalf("insert poc %d: %v", i+1, err)
		}
		if _, err := c.db.Exec(`INSERT INTO poc_fts(poc_id, title) VALUES(?,?)`, i+1, "title-"+code); err != nil {
			t.Fatalf("insert fts %d: %v", i+1, err)
		}
	}
	// 制造一条孤儿：删 poc 行，索引留着。
	if _, err := c.db.Exec(`DELETE FROM poc WHERE id = 2`); err != nil {
		t.Fatalf("delete poc: %v", err)
	}
	n, err := c.CleanupFTS()
	if err != nil {
		t.Fatalf("CleanupFTS: %v", err)
	}
	if n != 1 {
		t.Fatalf("CleanupFTS removed %d, want 1", n)
	}
	n, err = c.RebuildFTS()
	if err != nil {
		t.Fatalf("RebuildFTS: %v", err)
	}
	if n != 2 {
		t.Fatalf("RebuildFTS rows %d, want 2", n)
	}
	var title string
	if err := c.db.QueryRow(`SELECT title FROM poc_fts WHERE poc_id = 3`).Scan(&title); err != nil {
		t.Fatalf("read rebuilt row: %v", err)
	}
	if title != "title-k3" {
		t.Fatalf("rebuilt title = %q", title)
	}
}

// 没有 poc_fts 的库：RebuildFTS 报错、CleanupFTS 安静返回 0。
func TestMaintenanceWithoutIndex(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "knowledge.db"))
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE poc (id INTEGER PRIMARY KEY, code TEXT, title TEXT)`); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close fixture: %v", err)
	}
	c, err := Open(dir)
	if err != nil || c == nil {
		t.Fatalf("Open: client=%v err=%v", c, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.RebuildFTS(); err == nil {
		t.Fatal("RebuildFTS without poc_fts should fail")
	}
	if n, err := c.CleanupFTS(); err != nil || n != 0 {
		t.Fatalf("CleanupFTS without poc_fts = %d, %v", n, err)
	}
}
