// These are seam-2-adjacent tests: Store's SQL exercised directly against a
// real, migrated PostgreSQL, with no HTTP layer above it. Per ADR-0009,
// they commit and then TRUNCATE rather than rolling back — the composite
// foreign key is DEFERRABLE INITIALLY DEFERRED, so its check fires at
// COMMIT, and a rollback-per-test suite would never reach it.
package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kylky0914/spassignment/api/internal/dbtest"
	"github.com/kylky0914/spassignment/api/internal/migrations"
	"github.com/kylky0914/spassignment/api/internal/store"
)

func migratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := dbtest.RequireDatabaseURL(t)
	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("migrations.Up(): %v", err)
	}
	return dbtest.Pool(t)
}

func truncateAssetsOnCleanup(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "TRUNCATE assets"); err != nil {
			t.Errorf("cleanup TRUNCATE assets: %v", err)
		}
	})
}

func strPtr(s string) *string   { return &s }
func f64Ptr(f float64) *float64 { return &f }

func TestImport_EmptyAcceptedSet_IsNoOp(t *testing.T) {
	pool := migratedPool(t)

	result, err := store.Import(context.Background(), pool, nil)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if !result.Committed {
		t.Error("Committed = false, want true for an empty Accepted Set")
	}
	if result.ImportedCount != 0 {
		t.Errorf("ImportedCount = %d, want 0", result.ImportedCount)
	}
}

func TestImport_WritesAcceptedRows_ChildBeforeParentInSameCall(t *testing.T) {
	pool := migratedPool(t)
	truncateAssetsOnCleanup(t, pool)
	ctx := context.Background()

	commissioned := time.Date(2010, time.March, 12, 0, 0, 0, 0, time.UTC)

	// Child listed before its parent — ASSIGNMENT.md §2: "a child may
	// appear before its parent in the same file." The deferred composite
	// FK plus our own parent_type resolution (which looks within this
	// same Accepted Set, not just the database) must make this land.
	rows := []store.AssetWrite{
		{
			AssetID:           "TX-001",
			ParentAssetID:     strPtr("SS-001"),
			AssetType:         "TRANSFORMER",
			AssetName:         "Aurora T1",
			OperationalStatus: "IN_SERVICE",
			RatingKVA:         f64Ptr(2000),
			CommissionedDate:  &commissioned,
		},
		{
			AssetID:           "SS-001",
			AssetType:         "SUBSTATION",
			AssetName:         "Aurora Substation",
			OperationalStatus: "IN_SERVICE",
		},
	}

	result, err := store.Import(ctx, pool, rows)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if !result.Committed {
		t.Fatal("Committed = false, want true")
	}
	if result.ImportedCount != 2 {
		t.Errorf("ImportedCount = %d, want 2", result.ImportedCount)
	}

	var parentType *string
	var ratingKVA *float64
	err = pool.QueryRow(ctx, `SELECT parent_type, rating_kva FROM assets WHERE asset_id = 'TX-001'`).
		Scan(&parentType, &ratingKVA)
	if err != nil {
		t.Fatalf("query written row: %v", err)
	}
	if parentType == nil || *parentType != "SUBSTATION" {
		t.Errorf("parent_type = %v, want \"SUBSTATION\" (resolved from the parent's own row in this Accepted Set)", parentType)
	}
	if ratingKVA == nil || *ratingKVA != 2000 {
		t.Errorf("rating_kva = %v, want 2000", ratingKVA)
	}
}

func TestImport_ResolvesParentTypeFromExistingStore(t *testing.T) {
	pool := migratedPool(t)
	truncateAssetsOnCleanup(t, pool)
	ctx := context.Background()

	// Pre-existing substation, written directly — standing in for "a
	// prior Import already landed this parent."
	_, err := pool.Exec(ctx, `
		INSERT INTO assets (asset_id, asset_type, asset_name, operational_status)
		VALUES ('SS-EXIST', 'SUBSTATION', 'Existing Substation', 'IN_SERVICE')
	`)
	if err != nil {
		t.Fatalf("seed existing substation: %v", err)
	}

	rows := []store.AssetWrite{
		{
			AssetID:           "TX-NEW",
			ParentAssetID:     strPtr("SS-EXIST"),
			AssetType:         "TRANSFORMER",
			AssetName:         "New Transformer",
			OperationalStatus: "IN_SERVICE",
		},
	}

	result, err := store.Import(ctx, pool, rows)
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	if !result.Committed || result.ImportedCount != 1 {
		t.Fatalf("result = %+v, want Committed=true ImportedCount=1", result)
	}

	var parentType string
	err = pool.QueryRow(ctx, `SELECT parent_type FROM assets WHERE asset_id = 'TX-NEW'`).Scan(&parentType)
	if err != nil {
		t.Fatalf("query written row: %v", err)
	}
	if parentType != "SUBSTATION" {
		t.Errorf("parent_type = %q, want %q (resolved from the already-stored parent)", parentType, "SUBSTATION")
	}
}

func TestImport_ReimportUpdatesAttributeFieldsOnlyNeverStructuralFields(t *testing.T) {
	pool := migratedPool(t)
	truncateAssetsOnCleanup(t, pool)
	ctx := context.Background()

	first := []store.AssetWrite{
		{AssetID: "SS-UP", AssetType: "SUBSTATION", AssetName: "Upsert Substation", OperationalStatus: "IN_SERVICE"},
		{
			AssetID:           "TX-UP",
			ParentAssetID:     strPtr("SS-UP"),
			AssetType:         "TRANSFORMER",
			AssetName:         "Original Name",
			OperationalStatus: "IN_SERVICE",
		},
	}
	if _, err := store.Import(ctx, pool, first); err != nil {
		t.Fatalf("first Import() error = %v", err)
	}

	// Re-import the same asset_id: asset_name (an Attribute Field)
	// changes; asset_type (a Structural Field) also "changes" in the
	// write, per ADR-0001 that attempted change must never actually take
	// effect — ticket 04 does not reject it in Go yet, so this proves the
	// SQL's ON CONFLICT DO UPDATE itself protects Structural Fields
	// regardless.
	second := []store.AssetWrite{
		{
			AssetID:           "TX-UP",
			ParentAssetID:     strPtr("SS-UP"),
			AssetType:         "LV_BOARD", // attempted structural change
			AssetName:         "Renamed Transformer",
			OperationalStatus: "MAINTENANCE",
		},
	}
	result, err := store.Import(ctx, pool, second)
	if err != nil {
		t.Fatalf("second Import() error = %v", err)
	}
	if !result.Committed || result.ImportedCount != 1 {
		t.Fatalf("second result = %+v, want Committed=true ImportedCount=1", result)
	}

	var assetType, assetName, status, parentType string
	err = pool.QueryRow(ctx,
		`SELECT asset_type, asset_name, operational_status, parent_type FROM assets WHERE asset_id = 'TX-UP'`,
	).Scan(&assetType, &assetName, &status, &parentType)
	if err != nil {
		t.Fatalf("query written row: %v", err)
	}

	if assetType != "TRANSFORMER" {
		t.Errorf("asset_type = %q, want it to remain %q — Structural Fields must never change on conflict", assetType, "TRANSFORMER")
	}
	if assetName != "Renamed Transformer" {
		t.Errorf("asset_name = %q, want %q — Attribute Fields must update", assetName, "Renamed Transformer")
	}
	if status != "MAINTENANCE" {
		t.Errorf("operational_status = %q, want %q", status, "MAINTENANCE")
	}
	// parent_type is denormalised from the parent's own asset_type
	// (ADR-0003) and is neither a CSV column nor part of the ON CONFLICT DO
	// UPDATE SET list — it must survive an Attribute-only update
	// unchanged, exactly like the Structural Fields it derives from.
	if parentType != "SUBSTATION" {
		t.Errorf("parent_type = %q, want it to remain %q across an Attribute-only update", parentType, "SUBSTATION")
	}
}

func TestImport_ConstraintViolation_RollsBackTheWholeTransaction(t *testing.T) {
	pool := migratedPool(t)
	truncateAssetsOnCleanup(t, pool)
	ctx := context.Background()

	// SS-GOOD is a perfectly valid row; GEN-BAD violates
	// assets_asset_type_check. Per ADR-0001, the whole Import is one
	// transaction — the presence of GEN-BAD must prevent SS-GOOD from
	// landing too.
	rows := []store.AssetWrite{
		{AssetID: "SS-GOOD", AssetType: "SUBSTATION", AssetName: "Good Substation", OperationalStatus: "IN_SERVICE"},
		{AssetID: "GEN-BAD", AssetType: "GENERATOR", AssetName: "Bad Asset Type", OperationalStatus: "IN_SERVICE"},
	}

	_, err := store.Import(ctx, pool, rows)
	if err == nil {
		t.Fatal("Import() error = nil, want a constraint violation")
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("Import() error = %T (%v), want a *pgconn.PgError", err, err)
	}
	if pgErr.Code != pgerrcode.CheckViolation {
		t.Errorf("pgErr.Code = %s, want %s", pgErr.Code, pgerrcode.CheckViolation)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE asset_id = 'SS-GOOD'`).Scan(&count); err != nil {
		t.Fatalf("verify rollback: %v", err)
	}
	if count != 0 {
		t.Errorf("SS-GOOD was persisted despite the transaction failing — whole-transaction rollback did not hold")
	}
}
