package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/selfupdate"
)

// ARTEX_RELEASE_API_MIRRORS replaces the whole chain, first entry first.
func TestReleaseAPIEndpointsOverride(t *testing.T) {
	t.Setenv("ARTEX_RELEASE_API_MIRRORS", "https://a.example/, https://b.example")
	got := releaseAPIEndpoints()
	if len(got) != 2 || got[0] != "https://a.example" || got[1] != "https://b.example" {
		t.Fatalf("override chain = %v", got)
	}
}

// The default chain is canonical GitHub followed by the built-in mirrors.
func TestReleaseAPIEndpointsDefaultChain(t *testing.T) {
	os.Unsetenv("ARTEX_RELEASE_API_MIRRORS")
	got := releaseAPIEndpoints()
	if len(got) < 2 || !strings.HasSuffix(got[0], "api.github.com") {
		t.Fatalf("default chain = %v", got)
	}
}

func TestEndpointShort(t *testing.T) {
	for in, want := range map[string]string{
		"https://api.github.com":                     "api.github.com",
		"https://gh-proxy.com/https://api.github.com": "gh-proxy.com",
		"not a url":                                  "not a url",
	} {
		if got := endpointShort(in); got != want {
			t.Fatalf("endpointShort(%q) = %q, want %q", in, got, want)
		}
	}
}

// resetRelCache isolates the process-wide release cache between tests.
func resetRelCache(t *testing.T) {
	t.Helper()
	old := relCache
	relCache = &releaseCache{}
	t.Cleanup(func() { relCache = old })
}

func releaseJSON(tag string) string {
	return `{"tag_name":"` + tag + `","body":"notes","html_url":"https://example/` + tag +
		`","published_at":"2026-12-01T00:00:00Z","assets":[{"name":"SHA256SUMS","size":668,"browser_download_url":"https://example/SHA256SUMS"}]}`
}

// A dead first hop falls through to the mirror, and the result keeps the shape the
// self-update engine expects (tag, assets with download URLs).
func TestFetchLatestFallsBackToMirror(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer dead.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/repos/"+selfupdate.Repo+"/releases/latest") {
			t.Errorf("unexpected mirror path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(releaseJSON("v0.7.0")))
	}))
	defer mirror.Close()

	ctx := withReleaseEndpoints(context.Background(), dead.URL, mirror.URL)
	rel, err := fetchLatestWithMirrors(ctx, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	if rel.TagName != "v0.7.0" || rel.HTMLURL != "https://example/v0.7.0" || len(rel.Assets) != 1 || rel.Assets[0].URL == "" {
		t.Fatalf("mirror release = %+v", rel)
	}
}

// Every hop down: the error names each endpoint that failed.
func TestFetchLatestAllEndpointsFail(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer dead.Close()
	ctx := withReleaseEndpoints(context.Background(), dead.URL)
	_, err := fetchLatestWithMirrors(ctx, http.DefaultClient)
	if err == nil {
		t.Fatal("all endpoints dead must fail")
	}
	msg := err.Error()
	if !strings.Contains(msg, "release check failed on all endpoints") || !strings.Contains(msg, "127.0.0.1") {
		t.Fatalf("joined error should name the failing hosts: %s", msg)
	}
}

// The HTTP handler reports the mirror result in the self-update shape the UI reads.
func TestUpdateCheckUsesMirror(t *testing.T) {
	resetRelCache(t)
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(releaseJSON("v0.7.0")))
	}))
	defer mirror.Close()

	s := &Server{}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/update/check", nil).
		WithContext(withReleaseEndpoints(context.Background(), mirror.URL))
	s.updateCheck(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, want := range []string{`"latest":"v0.7.0"`, `"repo":"`, `"mode":"`, `"asset"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("update check body missing %s: %s", want, body)
		}
	}
	if strings.Contains(body, `"error":`) {
		t.Fatalf("reachable mirror must not report an error: %s", body)
	}
}

// Total failure stays a 200 with an error field — the card renders the reason
// instead of a transport failure, and the endpoint list is still named.
func TestUpdateCheckReportsAllEndpointsFailed(t *testing.T) {
	resetRelCache(t)
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer dead.Close()

	s := &Server{}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/update/check", nil).
		WithContext(withReleaseEndpoints(context.Background(), dead.URL))
	s.updateCheck(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, `"error"`) || !strings.Contains(body, "release check failed on all endpoints") {
		t.Fatalf("expected a joined failure reason: %s", body)
	}
	if !strings.Contains(body, "127.0.0.1") {
		t.Fatalf("joined errors should name the failing hosts: %s", body)
	}
}

func withReleaseEndpoints(ctx context.Context, endpoints ...string) context.Context {
	return context.WithValue(ctx, releaseEndpointsKey{}, endpoints)
}
