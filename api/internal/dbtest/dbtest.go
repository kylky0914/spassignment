// Package dbtest provides shared helpers for integration tests that need a
// live PostgreSQL instance. Tests connect to TEST_DATABASE_URL, which must
// point at the assets_test database — never the application's own database,
// per docs/adr/0009-local-container-topology.md.
package dbtest

import (
	"context"
	"os"
	"testing"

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

// Pool returns a connection pool to the integration test database and
// registers its cleanup with t. Skips the test if TEST_DATABASE_URL is unset.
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

	t.Cleanup(pool.Close)

	return pool
}
