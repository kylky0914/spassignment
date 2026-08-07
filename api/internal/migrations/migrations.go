// Package migrations embeds the SQL migration files and applies them using
// golang-migrate as a library — never a CLI, per
// docs/adr/0009-local-container-topology.md. The API calls Up at startup;
// there is no separate "run migrations" step for a reviewer to remember.
package migrations

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
)

//go:embed sql/*.sql
var sqlFiles embed.FS

// Up applies every pending migration in sql/ to the database at databaseURL.
// It is idempotent: golang-migrate records the applied version in
// schema_migrations, so calling Up again once everything has applied is a
// no-op rather than an error.
func Up(databaseURL string) error {
	source, err := iofs.New(sqlFiles, "sql")
	if err != nil {
		return fmt.Errorf("migrations: load embedded source: %w", err)
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("migrations: open database: %w", err)
	}

	driver, err := pgxmigrate.WithInstance(db, &pgxmigrate.Config{})
	if err != nil {
		_ = db.Close()
		return fmt.Errorf("migrations: create database driver: %w", err)
	}

	m, err := migrate.NewWithInstance("iofs", source, "pgx5", driver)
	if err != nil {
		_ = db.Close()
		return fmt.Errorf("migrations: create migrator: %w", err)
	}
	defer m.Close() // closes both the source and the underlying *sql.DB

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrations: apply: %w", err)
	}

	return nil
}
