// Package staged 提供「全有或全无」的批量文件删除：
// 先把每个路径 rename 进暂存目录，全部成功才真正删除；任一步失败则整体回滚。
//
// 动机来自对 ARTEX 0.4.8 的反编译：traffic.(*HostDeleteStage) 用
// Deleted/Rollback/Commit 三态做可回滚删除，避免清理只做一半。
package staged

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type move struct {
	from string
	to   string
}

// Batch 收集一次批量的暂存移动。零值不可用，必须经 New 创建。
type Batch struct {
	trash string
	moves []move
}

// New 准备一个暂存目录（同卷才能 rename；跨卷会在 Add 时报错并回滚）。
func New(trashRoot string) (*Batch, error) {
	if err := os.MkdirAll(trashRoot, 0o755); err != nil {
		return nil, fmt.Errorf("建暂存目录失败: %w", err)
	}
	return &Batch{trash: trashRoot}, nil
}

// Len 返回已暂存的条目数。
func (b *Batch) Len() int {
	if b == nil {
		return 0
	}
	return len(b.moves)
}

// Add 把一个路径移进暂存区。路径不存在视为无事可做（返回 nil）。
func (b *Batch) Add(path string) error {
	if b == nil {
		return errors.New("staged: nil batch")
	}
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	dst := filepath.Join(b.trash, fmt.Sprintf("%d", len(b.moves)))
	if err := os.Rename(path, dst); err != nil {
		return fmt.Errorf("移入暂存失败 %s: %w", filepath.Base(path), err)
	}
	b.moves = append(b.moves, move{from: path, to: dst})
	return nil
}

// Commit 真正删除暂存区里的全部内容。
func (b *Batch) Commit() error {
	if b == nil {
		return nil
	}
	err := os.RemoveAll(b.trash)
	b.moves = nil
	return err
}

// Rollback 把已暂存的路径按逆序移回原位，再清掉暂存目录。
func (b *Batch) Rollback() error {
	if b == nil {
		return nil
	}
	var firstErr error
	for i := len(b.moves) - 1; i >= 0; i-- {
		m := b.moves[i]
		if err := os.Rename(m.to, m.from); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	b.moves = nil
	if err := os.RemoveAll(b.trash); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}
