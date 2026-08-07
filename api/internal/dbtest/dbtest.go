// Package dbtest provides shared helpers for integration tests that need a
// live PostgreSQL instance. Tests connect to TEST_DATABASE_URL, which must
// point at the assets_test database — never the application's own database,
// per docs/adr/0009-local-container-topology.md.
package dbtest

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testDatabaseURLEnvVar = "TEST_DATABASE_URL"

// RequireDatabaseURL returns the TEST_DATABASE_URL environment variable. If
// it is unset, the test is skipped with a clear message rather than failing,
// so `go test ./...` still succeeds for someone without a database running.
func RequireDatabaseURL(t *testing.T) string {
	t.Helper()

	databaseURL := os.Getenv(testDatabaseURLEnvVar)
	if databaseURL == "" {
		t.Skipf("%s is not set; skipping integration test", testDatabaseURLEnvVar)
	}
	return databaseURL
}

// suiteLockKey is an arbitrary but fixed key identifying this project's
// integration-test lock. Any value works provided every test process agrees
// on it.
const suiteLockKey int64 = 8_155_301_022

var acquireSuiteLock sync.Once

// suiteLockConn holds the connection owning the advisory lock for the life
// of the test binary.
//
// This package-level reference is load-bearing, not tidiness. A connection
// held only by a local variable becomes unreachable once lockSuite returns,
// and the runtime finalizer on the underlying socket can then close it —
// which ends the PostgreSQL session, which releases the session-scoped
// advisory lock, which lets another package in mid-test. That failed about
// one run in three: exactly the flake the lock was added to remove, with
// the same symptoms, so it looked like the lock had never worked at all.
var suiteLockConn *pgx.Conn

// Pool returns a connection pool to the integration test database and
// registers its cleanup with t. Skips the test if TEST_DATABASE_URL is unset.
//
// The first call in a process takes a PostgreSQL session advisory lock and
// holds it until the process exits, which serialises integration tests
// across test binaries.
//
// That is not belt-and-braces: `go test ./...` runs packages concurrently,
// and per docs/adr/0009-local-container-topology.md every package shares one
// assets_test database. Import tests must commit rather than roll back
// (the composite foreign key is DEFERRABLE INITIALLY DEFERRED, so its check
// fires at COMMIT), so their cleanup is a TRUNCATE — and one package's
// TRUNCATE lands in the middle of another package's test, which fails with a
// baffling "0 rows". Reproduced before this guard existed: roughly one run in
// three failed, in a different package each time.
//
// Fixing it here rather than by documenting `go test -p 1 ./...` is
// deliberate. Ticket 01 requires the bare `go test ./...` to work for anyone
// with a Go toolchain, and a suite that only passes with a flag the caller
// has to know about is a suite that fails for the person who did not read
// the README. The cost is that packages run one at a time; the whole suite
// is a few seconds, so there is nothing to reclaim by racing.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	databaseURL := RequireDatabaseURL(t)

	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("dbtest: create pool: %v", err)
	}

	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Fatalf("dbtest: ping %s: %v", testDatabaseURLEnvVar, err)
	}

	lockSuite(t, databaseURL)
	t.Cleanup(pool.Close)

	return pool
}

// lockSuite acquires the cross-process advisory lock once per test binary.
//
// The lock is session-scoped, so it needs a connection of its own that stays
// open — a pooled connection would be handed back and the lock released with
// it. The connection is deliberately never closed: the process exiting drops
// the session, and PostgreSQL releases the lock with it. Releasing it after
// the first test instead would let the next package in while this one is
// still running.
func lockSuite(t *testing.T, databaseURL string) {
	t.Helper()

	acquireSuiteLock.Do(func() {
		conn, err := pgx.Connect(context.Background(), databaseURL)
		if err != nil {
			t.Fatalf("dbtest: connect for suite lock: %v", err)
		}
		if _, err := conn.Exec(context.Background(),
			"SELECT pg_advisory_lock($1)", suiteLockKey); err != nil {
			t.Fatalf("dbtest: acquire suite lock: %v", err)
		}
		suiteLockConn = conn
	})
}
