package kbclient

import (
	"errors"
	"fmt"
	"strings"
)

// 维护面：知识库的 FTS 索引重建与残留清理。
//
// 动机来自对 ARTEX 0.4.8 的反编译：kb.(*Client) 暴露 RebuildFTS / CleanupFTS
// 两个显式维护入口，用于升级 schema 或导入外部库之后修复索引。我们此前只有
// 查询与写入，兼容库的 FTS 是手工重建的 —— 这里补上同语义的 API。

// ftsColumns 返回 poc_fts 的列集合；表不存在时返回 (nil, nil)。
func (c *Client) ftsColumns() (map[string]bool, error) {
	rows, err := c.db.Query(`PRAGMA table_info(poc_fts)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var (
			cid, notnull, pk int
			name, ctype      string
			dflt             any
		)
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		return nil, nil
	}
	return cols, nil
}

// RebuildFTS 按 poc 表重建 poc_fts，返回索引后的行数。
// 对自带 poc_id 列的镜像表逐行重灌；对外部内容表（content='poc'）走 FTS5 的 rebuild 指令。
func (c *Client) RebuildFTS() (int, error) {
	if c == nil || c.db == nil {
		return 0, errors.New("知识库未启用")
	}
	cols, err := c.ftsColumns()
	if err != nil {
		return 0, fmt.Errorf("读取 poc_fts 结构失败: %w", err)
	}
	if cols == nil {
		return 0, errors.New("知识库没有 poc_fts 索引")
	}
	if !cols["poc_id"] {
		if _, err := c.db.Exec(`INSERT INTO poc_fts(poc_fts) VALUES('rebuild')`); err != nil {
			return 0, fmt.Errorf("重建 FTS 失败: %w", err)
		}
		return c.ftsCount()
	}
	ins := []string{"poc_id"}
	sel := []string{"id"}
	for _, k := range []string{"title", "code", "cve", "component", "versions", "category", "tags", "description", "content"} {
		if cols[k] {
			ins = append(ins, k)
			sel = append(sel, k)
		}
	}
	tx, err := c.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM poc_fts`); err != nil {
		return 0, fmt.Errorf("清空 poc_fts 失败: %w", err)
	}
	q := "INSERT INTO poc_fts(" + strings.Join(ins, ", ") + ") SELECT " + strings.Join(sel, ", ") + " FROM poc"
	if _, err := tx.Exec(q); err != nil {
		return 0, fmt.Errorf("重灌 poc_fts 失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return c.ftsCount()
}

// CleanupFTS 删除指向已不存在 poc 行的索引残留，返回删除条数。
// 外部内容表由 FTS5 自身维护，无需清理，返回 0。
func (c *Client) CleanupFTS() (int, error) {
	if c == nil || c.db == nil {
		return 0, errors.New("知识库未启用")
	}
	cols, err := c.ftsColumns()
	if err != nil {
		return 0, fmt.Errorf("读取 poc_fts 结构失败: %w", err)
	}
	if cols == nil || !cols["poc_id"] {
		return 0, nil
	}
	res, err := c.db.Exec(`DELETE FROM poc_fts WHERE poc_id NOT IN (SELECT id FROM poc)`)
	if err != nil {
		return 0, fmt.Errorf("清理 poc_fts 失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return int(n), nil
}

// ftsCount 返回 poc_fts 当前行数。
func (c *Client) ftsCount() (int, error) {
	var n int
	if err := c.db.QueryRow(`SELECT count(*) FROM poc_fts`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
