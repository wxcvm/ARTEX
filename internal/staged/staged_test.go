package staged

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

func TestRollbackRestoresEveryPath(t *testing.T) {
	dir := t.TempDir()
	a := write(t, dir, "a.tar.zst")
	bdir := filepath.Join(dir, "b-dir")
	if err := os.MkdirAll(bdir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, bdir, "inner.txt")

	batch, err := New(filepath.Join(dir, ".trash"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for _, p := range []string{a, bdir} {
		if err := batch.Add(p); err != nil {
			t.Fatalf("Add %s: %v", p, err)
		}
	}
	if batch.Len() != 2 {
		t.Fatalf("Len = %d, want 2", batch.Len())
	}
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Fatalf("a still visible before commit: %v", err)
	}
	if err := batch.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if _, err := os.Stat(a); err != nil {
		t.Fatalf("a not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(bdir, "inner.txt")); err != nil {
		t.Fatalf("b-dir contents not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".trash")); !os.IsNotExist(err) {
		t.Fatalf("trash not cleaned: %v", err)
	}
}

func TestCommitDeletesAndMissingPathIsNoop(t *testing.T) {
	dir := t.TempDir()
	a := write(t, dir, "a.txt")
	batch, err := New(filepath.Join(dir, ".trash"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := batch.Add(filepath.Join(dir, "missing.txt")); err != nil {
		t.Fatalf("Add missing: %v", err)
	}
	if err := batch.Add(a); err != nil {
		t.Fatalf("Add a: %v", err)
	}
	if err := batch.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Fatalf("a survived commit: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".trash")); !os.IsNotExist(err) {
		t.Fatalf("trash not removed: %v", err)
	}
}
