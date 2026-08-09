package migrations_test

import (
	"context"
	"testing"

	"github.com/kylky0914/spassignment/api/internal/dbtest"
	"github.com/kylky0914/spassignment/api/internal/migrations"
)

func TestUp_AppliesCleanlyAndIsIdempotent(t *testing.T) {
	databaseURL := dbtest.RequireDatabaseURL(t)

	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("Up() first run: %v", err)
	}

	// Bringing the stack down and up again must not fail: golang-migrate
	// should see the recorded version and no-op.
	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("Up() second run (idempotence check): %v", err)
	}
}

func TestUp_CreatesPgTrgmExtension(t *testing.T) {
	databaseURL := dbtest.RequireDatabaseURL(t)

	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("Up(): %v", err)
	}

	pool := dbtest.Pool(t)

	var exists bool
	err := pool.QueryRow(
		context.Background(),
		`SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm')`,
	).Scan(&exists)
	if err != nil {
		t.Fatalf("query pg_extension: %v", err)
	}

	if !exists {
		t.Fatal("pg_trgm extension does not exist after migration")
	}
}
