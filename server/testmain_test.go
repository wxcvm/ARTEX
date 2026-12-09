package server

import (
	"database/sql"
	"log"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestMain acquires a PostgreSQL advisory lock (7337741002) for the entire
// server test suite so cross-package DELETE cleanup races with db/agent
// packages are avoided when running `go test ./...`.
func TestMain(m *testing.M) {
	// Child-process mode: this binary was spawned as a stdio MCP server (see
	// runFakeMCPChild in mcpdiscover_test.go). Handled first — the child must not
	// touch the database or enter m.Run().
	if mode := os.Getenv("ARTEX_TEST_MCP_MODE"); mode != "" {
		runFakeMCPChild(mode)
		os.Exit(0)
	}
	// The executor tests (execpriv_root_linux_test.go) start this binary as the bash
	// shim and as the MCP drop shim, the way cmd/artex's main does.
	RunExecShimIfRequested(os.Args)
	// Norma keeps background-task output in os.TempDir()/norma. The tests get a temp
	// directory of their own, so a session they start never writes the host's
	// <temp>/norma. It is world-writable and sticky like /tmp: MkdirTemp makes it
	// 0700, which the executor of the root tests could not traverse.
	tmp, err := os.MkdirTemp("", "artex-test-tmp-")
	if err != nil {
		log.Fatalf("test temp directory: %v", err)
	}
	if err := os.Chmod(tmp, 0o777|os.ModeSticky); err != nil {
		os.RemoveAll(tmp)
		log.Fatalf("test temp directory: %v", err)
	}
	os.Setenv("TMPDIR", tmp)
	// run removes the temp directory on every exit path: os.Exit runs no defer.
	run := func() int {
		code := m.Run()
		os.RemoveAll(tmp)
		return code
	}
	// Own database per package (#80): with separate databases, packages stop
	// contending on shared tables and the advisory lock below stops
	// serializing go test ./... across packages.
	db.SuffixTestDatabase("server")
	// Fixed test key via env: NewManager's InitSecrets then writes no key file.
	// Not in the sealed-environment helper process (envseal_linux_test.go): it must see
	// the empty ARTEX_SECRET_KEY the parent test set.
	if os.Getenv("ARTEX_SEAL_TEST_HELPER") != "1" {
		os.Setenv("ARTEX_SECRET_KEY", "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	}
	dsn, _, err := db.DSN()
	if err != nil {
		os.Exit(run())
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil || conn.Ping() != nil {
		os.Exit(run())
	}
	defer conn.Close()
	if _, err := conn.Exec(`SELECT pg_advisory_lock(7337741002)`); err != nil {
		os.Exit(run())
	}
	defer conn.Exec(`SELECT pg_advisory_unlock(7337741002)`) //nolint:errcheck
	sweepAbandonedTasks(dsn, conn)
	os.Exit(run())
}

// sweepAbandonedTasks closes out non-terminal tasks left behind in the test
// database by an interrupted run. Every NewManager lists tasks and restarts the
// planner/worker loops for non-terminal ones, so a stale "created" task comes back
// as a background writer in every later test — writing into a data dir that
// t.TempDir is about to remove (fatal on Windows) and logging against a closed DB.
//
// Only ever runs against a test database (name ends in _test or contains _test_).
func sweepAbandonedTasks(dsn string, conn *sql.DB) {
	u, err := url.Parse(dsn)
	if err != nil {
		return
	}
	name := strings.TrimPrefix(u.Path, "/")
	if !(strings.HasSuffix(name, "_test") || strings.Contains(name, "_test_")) {
		log.Printf("[testmain] target database %q does not look like a test database; skipping the stale-task sweep", name)
		return
	}
	res, err := conn.Exec(`UPDATE tasks SET status='done', paused=true
		WHERE status NOT IN ('done','failed','timeout')`)
	if err != nil {
		log.Printf("[testmain] stale-task sweep failed (tests unaffected): %v", err)
		return
	}
	if n, _ := res.RowsAffected(); n > 0 {
		log.Printf("[testmain] closed out %d non-terminal stale task(s) so NewManager does not revive them", n)
	}
}

// skipWithoutDSN skips the test when neither ARTEX_PG_DSN nor a config file
// supplies a database, so fixtures that t.Fatal on a NewManager error skip
// instead of failing. A configured database that cannot be reached still fails.
func skipWithoutDSN(t *testing.T) {
	t.Helper()
	if _, _, err := db.DSN(); err != nil {
		db.SkipPGUnavailable(t, err)
	}
}
