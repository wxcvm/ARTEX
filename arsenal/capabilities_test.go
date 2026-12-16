package arsenal

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func capabilityTestResource(id string) Resource {
	return Resource{
		ID: id, Name: id, Category: "exploit", Tier: TierRoE, Side: "both",
		Platform: "cross", Noise: 1, License: "MIT",
		Integration: Integration{Kind: "manual", Ref: id},
	}
}

func capabilityTestCatalog(resources ...Resource) *Catalog {
	return &Catalog{
		Version: "test",
		Categories: []CategorySpec{{
			Key: "exploit", Title: "Exploit", DefaultTier: TierRoE,
		}},
		Resources: resources,
	}
}

func TestArsenalCapabilityMetadataTrimmedAndOptional(t *testing.T) {
	annotated := capabilityTestResource("annotated")
	annotated.Covers = []string{"  LSASS credential dumping \n", "\tKerberos ticket extraction", "\n " + strings.Repeat("能", MaxCapabilityMetadataEntryRunes) + " \t"}
	annotated.Requires = []string{" elevated context "}
	annotated.Observables = []string{" LSASS handle access "}
	annotated.Falsifiers = []string{" access denied "}
	legacy := capabilityTestResource("legacy")

	c := capabilityTestCatalog(annotated, legacy)
	if err := c.Validate(); err != nil {
		t.Fatalf("valid capability metadata rejected: %v", err)
	}
	got, _ := c.Resource("annotated")
	if want := []string{"LSASS credential dumping", "Kerberos ticket extraction", strings.Repeat("能", MaxCapabilityMetadataEntryRunes)}; !reflect.DeepEqual(got.Covers, want) {
		t.Fatalf("covers not trimmed: got %q want %q", got.Covers, want)
	}
	if want := []string{"elevated context"}; !reflect.DeepEqual(got.Requires, want) {
		t.Fatalf("requires not trimmed: %q", got.Requires)
	}
	if want := []string{"LSASS handle access"}; !reflect.DeepEqual(got.Observables, want) {
		t.Fatalf("observables not trimmed: %q", got.Observables)
	}
	if want := []string{"access denied"}; !reflect.DeepEqual(got.Falsifiers, want) {
		t.Fatalf("falsifiers not trimmed: %q", got.Falsifiers)
	}

	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"covers"`, `"requires"`, `"observables"`, `"falsifiers"`} {
		if !strings.Contains(string(raw), field) {
			t.Fatalf("annotated resource JSON should expose %s: %s", field, raw)
		}
	}
	legacyResource, _ := c.Resource("legacy")
	raw, err = json.Marshal(legacyResource)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"covers"`, `"requires"`, `"observables"`, `"falsifiers"`} {
		if strings.Contains(string(raw), field) {
			t.Fatalf("absent metadata should be omitted for legacy resource: %s", raw)
		}
	}

	// The limits themselves are inclusive and measured after trimming.
	limits := capabilityTestResource("limits")
	entries := make([]string, MaxCapabilityMetadataEntries)
	for i := range entries {
		entries[i] = fmt.Sprintf("cap-%02d", i)
	}
	entries[0] = " " + strings.Repeat("界", MaxCapabilityMetadataEntryRunes) + " "
	limits.Covers, limits.Requires, limits.Observables, limits.Falsifiers = entries, entries, entries, entries
	limitCatalog := capabilityTestCatalog(limits)
	if err := limitCatalog.Validate(); err != nil {
		t.Fatalf("documented inclusive limits rejected: %v", err)
	}
	normalized, _ := limitCatalog.Resource("limits")
	if got := normalized.Covers[0]; got != strings.Repeat("界", MaxCapabilityMetadataEntryRunes) {
		t.Fatalf("boundary entry not normalized: %q", got)
	}
}

func TestArsenalCapabilityMetadataValidationRejectsBadEntries(t *testing.T) {
	tooMany := make([]string, MaxCapabilityMetadataEntries+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("item-%d", i)
	}
	fields := []struct {
		name string
		set  func(*Resource, []string)
	}{
		{"covers", func(r *Resource, v []string) { r.Covers = v }},
		{"requires", func(r *Resource, v []string) { r.Requires = v }},
		{"observables", func(r *Resource, v []string) { r.Observables = v }},
		{"falsifiers", func(r *Resource, v []string) { r.Falsifiers = v }},
	}
	cases := []struct {
		name   string
		values []string
		reason string
	}{
		{"empty", []string{"valid", " \t\n "}, "不能为空"},
		{"too-many", tooMany, "超过上限"},
		{"too-long", []string{strings.Repeat("x", MaxCapabilityMetadataEntryRunes+1)}, "超过上限"},
	}
	for _, field := range fields {
		for _, tc := range cases {
			t.Run(field.name+"/"+tc.name, func(t *testing.T) {
				r := capabilityTestResource("bad")
				field.set(&r, tc.values)
				err := capabilityTestCatalog(r).Validate()
				if err == nil {
					t.Fatal("invalid capability metadata should be rejected")
				}
				if !strings.Contains(err.Error(), field.name) || !strings.Contains(err.Error(), tc.reason) {
					t.Fatalf("error should name %s and %q, got: %v", field.name, tc.reason, err)
				}
			})
		}
	}
}

func capabilitySearchCatalogForTest() *Catalog {
	alpha := capabilityTestResource("alpha")
	alpha.Name, alpha.Noise = "Alpha Tool", 2
	alpha.Covers = []string{"credential dumping", "Kerberos ticket extraction"}
	alpha.Requires = []string{"administrator context"}
	alpha.Observables = []string{"LSASS push handle access"}
	alpha.Falsifiers = []string{"EDR blocks credential access"}

	beta := capabilityTestResource("beta")
	beta.Name, beta.Noise = "Beta Tool", 1
	beta.Covers = []string{"credential dumping"}

	gamma := capabilityTestResource("gamma")
	gamma.Name, gamma.Noise, gamma.Summary = "Gamma Tool", 0, "credential dumping overview"

	delta := capabilityTestResource("delta")
	delta.Name, delta.Noise, delta.Summary = "Delta Tool", 0, "unrelated helper"
	delta.Covers = []string{"network tunneling"}
	return capabilityTestCatalog(alpha, beta, gamma, delta)
}

func resourceIDs(resources []Resource) []string {
	ids := make([]string, len(resources))
	for i, r := range resources {
		ids[i] = r.ID
	}
	return ids
}

func TestArsenalCapabilityFilters(t *testing.T) {
	c := capabilitySearchCatalogForTest()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		q    Query
		want []string
	}{
		{"capability trims and folds", Query{Capability: " KERBEROS ticket "}, []string{"alpha"}},
		{"capability excludes summary-only", Query{Capability: "credential dumping"}, []string{"beta", "alpha"}},
		{"requires", Query{Requires: "ADMINISTRATOR"}, []string{"alpha"}},
		{"observable", Query{Observable: "lsass push"}, []string{"alpha"}},
		{"falsifier", Query{Falsifier: "edr blocks"}, []string{"alpha"}},
		{"all filters intersect", Query{Capability: "credential", Requires: "admin", Observable: "handle", Falsifier: "edr"}, []string{"alpha"}},
		{"filter mismatch", Query{Capability: "credential", Falsifier: "no such signal"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := c.Search(tc.q)
			if ids := resourceIDs(got); !reflect.DeepEqual(ids, tc.want) && !(len(ids) == 0 && len(tc.want) == 0) {
				t.Fatalf("ids = %v, want %v", ids, tc.want)
			}
		})
	}
}

func TestArsenalCapabilityTextScoringDeterministic(t *testing.T) {
	c := capabilitySearchCatalogForTest()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	// Covers outranks a summary-only mention; equal scores break ties by noise then id.
	if got := resourceIDs(c.Search(Query{Text: "credential dumping"})); !reflect.DeepEqual(got, []string{"beta", "alpha", "gamma"}) {
		t.Fatalf("unexpected covers/summary ranking: %v", got)
	}
	for field, query := range map[string]string{
		"covers":      "kerberos ticket extraction",
		"requires":    "administrator context",
		"observables": "lsass push",
		"falsifiers":  "edr blocks",
	} {
		t.Run(field, func(t *testing.T) {
			if got := resourceIDs(c.Search(Query{Text: query})); !reflect.DeepEqual(got, []string{"alpha"}) {
				t.Fatalf("text search over %s returned %v", field, got)
			}
		})
	}
	q := Query{Text: "credential", Capability: "credential", MaxNoise: 2}
	first, second := c.Search(q), c.Search(q)
	if !reflect.DeepEqual(resourceIDs(first), resourceIDs(second)) || !reflect.DeepEqual(resourceIDs(first), []string{"beta", "alpha"}) {
		t.Fatalf("combined ranked search is not deterministic: %v vs %v", resourceIDs(first), resourceIDs(second))
	}
}

func TestArsenalMatchCapabilities(t *testing.T) {
	alpha := capabilityTestResource("alpha")
	alpha.Noise = 2
	alpha.Covers = []string{"credential dumping", "Kerberos ticket extraction"}
	beta := capabilityTestResource("beta")
	beta.Noise = 1
	beta.Covers = []string{"credential dumping"}
	omega := capabilityTestResource("omega")
	omega.Noise = 5
	omega.Covers = []string{"credential dumping", "Kerberos ticket extraction"}
	legacy := capabilityTestResource("legacy")
	c := capabilityTestCatalog(alpha, beta, omega, legacy)

	need := []string{" credential dumping ", "KERBEROS TICKET EXTRACTION", "credential dumping", " "}
	if got := resourceIDs(c.MatchCapabilities(need, 0)); !reflect.DeepEqual(got, []string{"alpha", "omega", "beta"}) {
		t.Fatalf("coverage count/noise/id ranking mismatch: %v", got)
	}
	if got := resourceIDs(c.MatchCapabilities(need, 2)); !reflect.DeepEqual(got, []string{"alpha", "beta"}) {
		t.Fatalf("maxNoise filter mismatch: %v", got)
	}
	if got := resourceIDs(c.MatchCapabilities(need, 1)); !reflect.DeepEqual(got, []string{"beta"}) {
		t.Fatalf("maxNoise=1 mismatch: %v", got)
	}
	if got := c.MatchCapabilities([]string{"not covered"}, 0); len(got) != 0 {
		t.Fatalf("unmatched need should return no resources: %v", resourceIDs(got))
	}
	if got := c.MatchCapabilities([]string{" ", "\t"}, 0); got != nil {
		t.Fatalf("blank needs should return nil, got %v", resourceIDs(got))
	}
}

func TestArsenalRenderPreservesCapabilityMetadata(t *testing.T) {
	c := mustDefault(t)
	source, ok := c.Resource("httpx")
	if !ok {
		t.Fatal("built-in httpx resource missing")
	}
	rb, err := c.Render("web-to-rce", nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ph := range rb.Phases {
		for _, st := range ph.Steps {
			if st.ID != "httpx" {
				continue
			}
			found = true
			if !reflect.DeepEqual(st.Covers, source.Covers) ||
				!reflect.DeepEqual(st.Requires, source.Requires) ||
				!reflect.DeepEqual(st.Observables, source.Observables) ||
				!reflect.DeepEqual(st.Falsifiers, source.Falsifiers) {
				t.Fatalf("runbook step lost capability metadata: %+v", st)
			}
		}
	}
	if !found {
		t.Fatal("web-to-rce runbook should contain httpx")
	}
	raw, err := json.Marshal(rb)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"covers":["HTTP service liveness probing"`) {
		t.Fatalf("runbook JSON lost covers: %s", raw)
	}
	md := rb.Markdown()
	for _, want := range []string{"覆盖：HTTP service liveness probing", "前提：candidate hosts or URLs", "可观测信号：HTTP requests to probed paths", "证伪条件：connections time out across all candidates"} {
		if !strings.Contains(md, want) {
			t.Fatalf("runbook Markdown missing %q", want)
		}
	}
}
