package db

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// The price columns use NUMERIC(12,6). An out-of-range price must not leave
// behind a partially created or partially updated profile.
func TestSaveProfilePricesAtomic(t *testing.T) {
	t.Setenv(profileSecretEnv, "")
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer d.Close()

	name := fmt.Sprintf("test-price-atomic-%d", time.Now().UnixNano())
	defer d.Exec("DELETE FROM llm_profiles WHERE name=$1 OR name=$2", name, name+"-edited")
	p := LLMProfile{Name: name, Format: "openai", Model: "fixture", APIKey: "fixture-key", PriceInputPerM: 1000000}
	if _, err := d.SaveProfile(&p); err == nil {
		t.Fatal("out-of-range price accepted")
	}
	var count int
	if err := d.QueryRow("SELECT count(*) FROM llm_profiles WHERE name=$1", name).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed insert left %d profiles: %v", count, err)
	}

	p.PriceInputPerM = 1.5
	p.PriceOutputPerM = 4
	p.PriceCacheReadPerM = 0.15
	p.PriceCacheWritePerM = 0.25
	id, err := d.SaveProfile(&p)
	if err != nil {
		t.Fatal(err)
	}
	p.ID = id
	for _, key := range []string{"", "replacement-fixture-key"} {
		edit := p
		edit.Name = name + "-edited"
		edit.Model = "edited"
		edit.APIKey = key
		edit.PriceInputPerM = 1000000
		if _, err := d.SaveProfile(&edit); err == nil {
			t.Fatal("out-of-range update accepted")
		}
		got, err := d.ProfileByID(id)
		if err != nil || got == nil {
			t.Fatalf("profile read: %v", err)
		}
		if got.Name != name || got.Model != p.Model || got.APIKey != p.APIKey ||
			got.PriceInputPerM != 1.5 || got.PriceOutputPerM != 4 ||
			got.PriceCacheReadPerM != 0.15 || got.PriceCacheWritePerM != 0.25 {
			t.Fatal("failed update changed persisted profile")
		}
	}

	p.APIKey = ""
	p.PriceInputPerM = 2
	if _, err := d.SaveProfile(&p); err != nil {
		t.Fatal(err)
	}
	got, err := d.ProfileByID(id)
	if err != nil || got == nil || got.PriceInputPerM != 2 || got.APIKey != "fixture-key" {
		t.Fatal("valid price-only update failed or changed key")
	}
	if _, err := d.Exec("DELETE FROM llm_profiles WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SaveProfile(&p); !errors.Is(err, ErrLLMProfileNotFound) {
		t.Fatalf("missing profile update: got %v", err)
	}
}
