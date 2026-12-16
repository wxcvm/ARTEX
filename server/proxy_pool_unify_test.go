package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

func TestManagerForkAndCandidateProxyPoolOwnership(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	t.Cleanup(func() {
		_, _, _ = m.DisableForkProxyPool()
		_ = m.SetGlobalProxy("")
		_, _ = m.pg.Exec(`DELETE FROM settings WHERE key='proxy_pool'`)
	})
	if err := m.SetGlobalProxy(""); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano()
	entry, err := m.pg.CreateProxyPoolEntry(fmt.Sprintf("t-unify-%d", stamp), fmt.Sprintf("http://candidate-%d.example:3128", stamp), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = m.SetGlobalProxy("")
		_ = m.pg.DeleteProxyPoolEntry(entry.ID)
	})
	if _, _, err := m.ActivateProxyPoolEntry(entry.ID); err != nil {
		t.Fatal(err)
	}
	p := &db.ProxyPool{Nodes: []db.ProxyPoolNode{{Name: "n1"}}}
	apply, err := m.EnableForkProxyPool(p)
	if err != nil {
		t.Fatal(err)
	}
	if apply.Saved != true || m.GlobalProxy() != db.ProxyPoolURL() {
		t.Fatalf("enable apply=%+v proxy=%q", apply, m.GlobalProxy())
	}
	if p.PrevProxyEntryID != entry.ID {
		t.Fatalf("enable did not remember candidate %d: %+v", entry.ID, p)
	}
	if active, _ := m.pg.ActiveProxyPoolEntry(); active != nil {
		t.Fatalf("candidate remained active under dynamic pool: %+v", active)
	}
	restored, applied, err := m.DisableForkProxyPool()
	if err != nil || restored != entry.Address || m.GlobalProxy() != entry.Address || applied == nil {
		t.Fatalf("disable restored=%q proxy=%q applied=%+v err=%v", restored, m.GlobalProxy(), applied, err)
	}
	active, err := m.pg.ActiveProxyPoolEntry()
	if err != nil || active == nil || active.ID != entry.ID {
		t.Fatalf("candidate not restored active: %+v %v", active, err)
	}
}

func TestManagerForkProxyPoolPreservesManualOwner(t *testing.T) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	t.Cleanup(func() {
		_, _, _ = m.DisableForkProxyPool()
		_ = m.SetGlobalProxy("")
		_, _ = m.pg.Exec(`DELETE FROM settings WHERE key='proxy_pool'`)
	})
	if err := m.SetGlobalProxy("http://manual.example:8080"); err != nil {
		t.Fatal(err)
	}
	p := &db.ProxyPool{Nodes: []db.ProxyPoolNode{{Name: "n1"}}}
	if _, err := m.EnableForkProxyPool(p); err != nil {
		t.Fatal(err)
	}
	// A newer manual write must survive the dynamic pool's later disable.
	if err := m.SetGlobalProxy("http://newer.example:9090"); err != nil {
		t.Fatal(err)
	}
	restored, applied, err := m.DisableForkProxyPool()
	if err != nil || restored != "" || applied != nil {
		t.Fatalf("disable restored=%q applied=%+v err=%v", restored, applied, err)
	}
	if got := m.GlobalProxy(); got != "http://newer.example:9090" {
		t.Fatalf("newer manual proxy overwritten: %q", got)
	}
	stored, _ := m.pg.GetProxyPool()
	if stored == nil || stored.Enabled {
		t.Fatalf("dynamic pool still enabled: %+v", stored)
	}
}
