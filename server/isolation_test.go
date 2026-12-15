package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
)

// captureLog collects what the standard logger writes while fn runs.
func captureLog(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	prev, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() { log.SetOutput(prev); log.SetFlags(flags) }()
	fn()
	return buf.String()
}

// The start decision, branch by branch.
func TestEnforceIsolation(t *testing.T) {
	cause := errors.New("Bash runs as uid 0, not the executor uid 10001")
	root := ExecPrivilege{Enabled: true, UID: 10001, GID: 10001} // drop on: the server is root
	off := ExecPrivilege{}                                       // not root, or -exec-uid=-1
	const banner = "AGENT ISOLATION IS DEGRADED"

	t.Run("fail closed only on Linux with the privilege drop on", func(t *testing.T) {
		var st IsolationStatus
		var err error
		out := captureLog(t, func() { st, err = EnforceIsolation("linux", root, cause, false) })
		if err == nil || !strings.Contains(err.Error(), cause.Error()) || !strings.Contains(err.Error(), AllowUnisolatedEnv+"=1") {
			t.Fatalf("linux root: err = %v, want fatal error naming cause and %s=1", err, AllowUnisolatedEnv)
		}
		if st.Mode != "" || strings.Contains(out, banner) {
			t.Fatalf("linux root: status %+v, unexpected banner in\n%s", st, out)
		}
	})

	t.Run("hosts that cannot apply the drop start degraded without opt-out", func(t *testing.T) {
		// Windows is the case from issue #243: it has no privilege drop, so the
		// missing isolation is a platform limit and must not stop the server.
		for _, c := range []struct {
			goos string
			p    ExecPrivilege
		}{
			{"linux", off}, {"windows", off}, {"windows", root},
			{"darwin", off}, {"darwin", root}, {"freebsd", off},
		} {
			var st IsolationStatus
			var err error
			out := captureLog(t, func() { st, err = EnforceIsolation(c.goos, c.p, cause, false) })
			if err != nil || st.Mode != IsolationDegraded || st.Reason != cause.Error() {
				t.Fatalf("%s drop=%v: status %+v err %v, want degraded without opt-out", c.goos, c.p.Enabled, st, err)
			}
			for _, want := range []string{banner, cause.Error(), "No opt-out is required", "keys", "database"} {
				if !strings.Contains(out, want) {
					t.Errorf("%s drop=%v auto-degraded banner lacks %q:\n%s", c.goos, c.p.Enabled, want, out)
				}
			}
			if strings.Contains(out, "DEVELOPMENT ONLY") {
				t.Errorf("%s drop=%v auto-degraded banner must not claim an opt-out was set:\n%s", c.goos, c.p.Enabled, out)
			}
		}
	})

	t.Run("explicit opt-out is loud and names the flag", func(t *testing.T) {
		for _, c := range []struct {
			goos string
			p    ExecPrivilege
		}{
			{"linux", root}, {"linux", off}, {"windows", off}, {"windows", root}, {"darwin", off},
		} {
			var st IsolationStatus
			var err error
			out := captureLog(t, func() { st, err = EnforceIsolation(c.goos, c.p, cause, true) })
			if err != nil || st.Mode != IsolationDegraded || st.Reason != cause.Error() {
				t.Fatalf("%s drop=%v with opt-out: status %+v err %v, want degraded", c.goos, c.p.Enabled, st, err)
			}
			for _, want := range []string{banner, AllowUnisolatedEnv + "=1", DevNoIsolationFlag, "DEVELOPMENT ONLY", cause.Error(), "keys", "database"} {
				if !strings.Contains(out, want) {
					t.Errorf("%s drop=%v opt-out banner lacks %q:\n%s", c.goos, c.p.Enabled, want, out)
				}
			}
		}
	})

	t.Run("passing self-test starts isolated", func(t *testing.T) {
		for _, c := range []struct {
			goos string
			p    ExecPrivilege
		}{{"linux", root}, {"windows", off}, {"darwin", off}} {
			for _, escape := range []bool{false, true} {
				var st IsolationStatus
				var err error
				out := captureLog(t, func() { st, err = EnforceIsolation(c.goos, c.p, nil, escape) })
				if err != nil || st.Mode != IsolationIsolated || !strings.Contains(out, "self-test passed") || strings.Contains(out, banner) {
					t.Fatalf("%s passing self-test (escape %v): status %+v err=%v\n%s", c.goos, escape, st, err, out)
				}
				if escape != strings.Contains(out, "is set and not needed") {
					t.Errorf("%s passing self-test (escape %v): unexpected opt-out notice:\n%s", c.goos, escape, out)
				}
			}
		}
	})
}

func TestIsolationRequired(t *testing.T) {
	root := ExecPrivilege{Enabled: true, UID: 10001, GID: 10001}
	for _, c := range []struct {
		goos string
		p    ExecPrivilege
		want bool
	}{
		{"linux", root, true},
		{"linux", ExecPrivilege{}, false},
		{"windows", root, false},
		{"windows", ExecPrivilege{}, false},
		{"darwin", root, false},
		{"", root, false},
	} {
		if got := isolationRequired(c.goos, c.p); got != c.want {
			t.Errorf("isolationRequired(%q, enabled=%v) = %v, want %v", c.goos, c.p.Enabled, got, c.want)
		}
	}
}

// GET /api/health reports the isolation status to a signed-in caller only: the web
// UI shows the degraded banner from it.
func TestHealthReportsIsolation(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	s := &Server{jwtKey: key}
	WithIsolationStatus(IsolationStatus{Mode: IsolationDegraded, Reason: "the server is not root"})(s)

	w := httptest.NewRecorder()
	s.health(w, httptest.NewRequest("GET", "/api/health", nil))
	if got := strings.TrimSpace(w.Body.String()); got != `{"ok":true,"service":"artex"}` {
		t.Fatalf("no token: %s, want no isolation status", got)
	}

	tok, err := signJWT(key)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/health", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w = httptest.NewRecorder()
	s.health(w, r)
	var body struct {
		Isolation *IsolationStatus `json:"isolation"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Isolation == nil ||
		body.Isolation.Mode != IsolationDegraded || body.Isolation.Reason != "the server is not root" {
		t.Fatalf("signed in: %s, want the degraded status", w.Body.String())
	}
}

// With the drop disabled (the server is not root, -exec-uid=-1, or no credentials
// on this platform) the self-test reports isolation as unavailable.
func TestIsolationSelfTestUnavailableWithoutDrop(t *testing.T) {
	if err := IsolationSelfTest(ExecPrivilege{}, IsolationTargets{}); err == nil {
		t.Fatal("a disabled drop must fail the self-test")
	}
}
