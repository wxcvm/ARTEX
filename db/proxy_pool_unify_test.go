package db

import "testing"

func readGlobalProxySetting(t *testing.T, d *DB) string {
	t.Helper()
	v, ok, err := d.GetSetting(GlobalProxySetting)
	if err != nil || !ok {
		t.Fatalf("read global proxy: ok=%v err=%v", ok, err)
	}
	return v
}

func TestForkProxyPoolRestoresManualGlobalProxy(t *testing.T) {
	d := openProxyPool(t)
	t.Cleanup(func() {
		_, _, _ = d.DisableForkProxyPool(false)
		_ = d.SetSetting(proxyPoolKey, "")
		_ = d.SetManualGlobalProxy("")
	})
	if err := d.SetManualGlobalProxy("http://manual.example:8080"); err != nil {
		t.Fatal(err)
	}
	p := &ProxyPool{Nodes: []ProxyPoolNode{{Name: "n1"}}}
	if err := d.EnableForkProxyPool(p, "http://manual.example:8080", true); err != nil {
		t.Fatal(err)
	}
	if got := readGlobalProxySetting(t, d); got != ProxyPoolURL() {
		t.Fatalf("global proxy=%q, want dynamic pool URL", got)
	}
	if p.PrevProxy != "http://manual.example:8080" || p.PrevProxyEntryID != 0 {
		t.Fatalf("remembered previous owner=%+v", p)
	}
	stored, _ := d.GetProxyPool()
	if !stored.Enabled || stored.PrevProxy != "http://manual.example:8080" {
		t.Fatalf("stored pool=%+v", stored)
	}

	restored, changed, err := d.DisableForkProxyPool(true)
	if err != nil || !changed || restored != "http://manual.example:8080" {
		t.Fatalf("disable restored=%q changed=%v err=%v", restored, changed, err)
	}
	if got := readGlobalProxySetting(t, d); got != restored {
		t.Fatalf("global proxy after disable=%q want %q", got, restored)
	}
	stored, _ = d.GetProxyPool()
	if stored.Enabled || stored.PrevProxy != "" || stored.PrevProxyEntryID != 0 {
		t.Fatalf("disabled pool retained ownership: %+v", stored)
	}
}

func TestForkProxyPoolRestoresUpstreamCandidateAsActive(t *testing.T) {
	d := openProxyPool(t)
	t.Cleanup(func() {
		_, _, _ = d.DisableForkProxyPool(false)
		_ = d.SetSetting(proxyPoolKey, "")
		_ = d.SetManualGlobalProxy("")
		d.Exec(`DELETE FROM proxy_pool WHERE label LIKE 't-pp-unify-%'`)
	})
	e, err := d.CreateProxyPoolEntry("t-pp-unify-candidate", "http://candidate.example:3128", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.ActivateProxyPoolEntry(e.ID, func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	p := &ProxyPool{Nodes: []ProxyPoolNode{{Name: "n1"}}}
	if err := d.EnableForkProxyPool(p, e.Address, true); err != nil {
		t.Fatal(err)
	}
	if p.PrevProxyEntryID != e.ID {
		t.Fatalf("remembered candidate id=%d, want %d", p.PrevProxyEntryID, e.ID)
	}
	if active, err := d.ActiveProxyPoolEntry(); err != nil || active != nil {
		t.Fatalf("upstream candidate still active under dynamic pool: %+v %v", active, err)
	}
	if got := readGlobalProxySetting(t, d); got != ProxyPoolURL() {
		t.Fatalf("global proxy=%q, want dynamic URL", got)
	}
	restored, changed, err := d.DisableForkProxyPool(true)
	if err != nil || !changed || restored != e.Address {
		t.Fatalf("restore=%q changed=%v err=%v", restored, changed, err)
	}
	active, err := d.ActiveProxyPoolEntry()
	if err != nil || active == nil || active.ID != e.ID {
		t.Fatalf("previous candidate not reactivated: %+v %v", active, err)
	}
	if got := readGlobalProxySetting(t, d); got != e.Address {
		t.Fatalf("global proxy after restore=%q, want %q", got, e.Address)
	}
}

func TestForkProxyPoolDoesNotOverwriteNewerOwner(t *testing.T) {
	d := openProxyPool(t)
	t.Cleanup(func() {
		_, _, _ = d.DisableForkProxyPool(false)
		_ = d.SetSetting(proxyPoolKey, "")
		_ = d.SetManualGlobalProxy("")
	})
	p := &ProxyPool{Nodes: []ProxyPoolNode{{Name: "n1"}}}
	if err := d.EnableForkProxyPool(p, "", true); err != nil {
		t.Fatal(err)
	}
	// A manual write (or candidate activation) wins while the dynamic pool is
	// enabled. Its later disable must preserve that newer value.
	if err := d.SetManualGlobalProxy("http://newer.example:9090"); err != nil {
		t.Fatal(err)
	}
	restored, changed, err := d.DisableForkProxyPool(false)
	if err != nil || changed || restored != "" {
		t.Fatalf("disable with newer owner: restored=%q changed=%v err=%v", restored, changed, err)
	}
	if got := readGlobalProxySetting(t, d); got != "http://newer.example:9090" {
		t.Fatalf("newer proxy overwritten: %q", got)
	}
	stored, _ := d.GetProxyPool()
	if stored.Enabled {
		t.Fatal("dynamic pool remained enabled after disable")
	}
}

func TestForkProxyPoolDisabledCandidateFallsBackDirect(t *testing.T) {
	d := openProxyPool(t)
	t.Cleanup(func() {
		_, _, _ = d.DisableForkProxyPool(false)
		_ = d.SetSetting(proxyPoolKey, "")
		_ = d.SetManualGlobalProxy("")
		d.Exec(`DELETE FROM proxy_pool WHERE label LIKE 't-pp-unify-%'`)
	})
	e, err := d.CreateProxyPoolEntry("t-pp-unify-disabled", "http://gone.example:3128", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.ActivateProxyPoolEntry(e.ID, func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	p := &ProxyPool{Nodes: []ProxyPoolNode{{Name: "n1"}}}
	if err := d.EnableForkProxyPool(p, e.Address, true); err != nil {
		t.Fatal(err)
	}
	off := false
	if _, err := d.UpdateProxyPoolEntry(e.ID, ProxyPoolEdit{Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	restored, changed, err := d.DisableForkProxyPool(true)
	if err != nil || !changed || restored != "" {
		t.Fatalf("fallback restore=%q changed=%v err=%v", restored, changed, err)
	}
	if got := readGlobalProxySetting(t, d); got != "" {
		t.Fatalf("disabled candidate revived as global proxy: %q", got)
	}
}
