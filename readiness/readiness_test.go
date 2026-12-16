package readiness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestCollectReportsOKAndDegraded(t *testing.T) {
	t.Setenv("ARTEX_TOOLS_MANIFEST", t.TempDir()+"/missing-manifest.json")
	rep := Collect(context.Background(), Options{
		DataDir:  t.TempDir(),
		Addr:     "127.0.0.1:8787",
		DBPing:   func(context.Context) (int, error) { return 2, nil },
		DBSource: "environment",
	})
	if !rep.Ready || rep.Status == "not_ready" || rep.Summary.Fail != 0 {
		t.Fatalf("expected ready report without hard failures: %+v", rep)
	}
	got := map[string]Check{}
	for _, c := range rep.Checks {
		got[c.ID] = c
	}
	for _, id := range []string{"postgresql", "llm_profile", "data_dir", "gate", "callback_addr", "arsenal_catalog"} {
		if _, ok := got[id]; !ok {
			t.Errorf("missing check %q", id)
		}
	}
	if got["postgresql"].Status != StatusOK || got["llm_profile"].Note != "已配置 2 个" {
		t.Errorf("database/model checks = %+v %+v", got["postgresql"], got["llm_profile"])
	}
	if strings.Contains(got["postgresql"].Note, "://") {
		t.Errorf("report must not include a DSN: %q", got["postgresql"].Note)
	}
}

func TestCollectRedactsDatabaseErrors(t *testing.T) {
	secret := "s3cr3t-password"
	rep := Collect(context.Background(), Options{
		DataDir:     t.TempDir(),
		DBConfigErr: errors.New("postgres://artex:" + secret + "@db.test/artex?sslmode=disable"),
	})
	if rep.Ready || rep.Status != "not_ready" || rep.Summary.Fail == 0 {
		t.Fatalf("database config error must fail readiness: %+v", rep)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatalf("report leaked database credential: %s", raw)
	}
}

func TestCollectPingFailureAndMissingProfile(t *testing.T) {
	t.Setenv("ARTEX_TOOLS_MANIFEST", t.TempDir()+"/missing-manifest.json")
	rep := Collect(context.Background(), Options{
		DataDir: t.TempDir(),
		DBPing:  func(context.Context) (int, error) { return 0, errors.New("dial failed: password=leak-me") },
	})
	if rep.Ready || rep.Summary.Fail != 1 {
		t.Fatalf("ping failure not fail: %+v", rep)
	}
	raw, _ := json.Marshal(rep)
	if strings.Contains(string(raw), "leak-me") {
		t.Fatalf("report leaked probe credential: %s", raw)
	}
	okRep := Collect(context.Background(), Options{
		DataDir: t.TempDir(),
		Addr:    "127.0.0.1:8787",
		DBPing:  func(context.Context) (int, error) { return 0, nil },
	})
	if !okRep.Ready {
		t.Fatalf("zero profiles should be a warning, not fail: %+v", okRep)
	}
	if okRep.Status != "degraded" {
		t.Fatalf("status=%q, want degraded due warnings", okRep.Status)
	}
}

func TestIsLoopbackAddr(t *testing.T) {
	for _, tc := range []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:8787", true}, {"localhost:8787", true}, {"[::1]:8787", true},
		{":8787", false}, {"0.0.0.0:8787", false}, {"192.0.2.10:8787", false},
	} {
		if got := IsLoopbackAddr(tc.addr); got != tc.want {
			t.Errorf("IsLoopbackAddr(%q)=%v, want %v", tc.addr, got, tc.want)
		}
	}
}
