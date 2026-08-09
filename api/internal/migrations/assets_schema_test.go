// These are seam-2 tests, per docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md:
// raw SQL against the migrated schema, using pgx/v5 directly, with no Go
// validator layer above it. The schema must refuse an invalid hierarchy on
// its own.
package migrations_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/kylky0914/spassignment/api/internal/dbtest"
	"github.com/kylky0914/spassignment/api/internal/domain"
	"github.com/kylky0914/spassignment/api/internal/migrations"
)

// permittedParentCase is one row of the type/parent-type matrix table used
// by TestAssets_PermittedParentCheck.
type permittedParentCase struct {
	name          string
	assetType     domain.AssetType
	parentAssetID *string
	parentType    *string
	wantLegal     bool
}

func strPtr(s string) *string { return &s }

func parentLabel(a domain.AssetType) string {
	if a == domain.NoParent {
		return "NONE"
	}
	return string(a)
}

// permittedParentMatrixCases builds all 5 Asset Types × all 6 parent
// possibilities (the 5 known Asset Types plus NoParent/NULL) = 30 cases,
// driven directly from internal/domain's Permitted Parent table so this
// test and the schema's CHECK are exercised against the same source of
// truth ticket 05 will later drive the Go validator from too.
func permittedParentMatrixCases() []permittedParentCase {
	assetTypes := domain.AssetTypes()
	parentCandidates := append(append([]domain.AssetType{}, assetTypes...), domain.NoParent)

	var cases []permittedParentCase
	for _, assetType := range assetTypes {
		for _, parentCandidate := range parentCandidates {
			permitted, _ := domain.PermittedParentOf(assetType)
			wantLegal := permitted == parentCandidate

			var parentAssetID, parentType *string
			if parentCandidate != domain.NoParent {
				parentAssetID = strPtr(fmt.Sprintf("PARENT-%s", parentCandidate))
				parentType = strPtr(string(parentCandidate))
			}

			cases = append(cases, permittedParentCase{
				name:          fmt.Sprintf("%s parented by %s", assetType, parentLabel(parentCandidate)),
				assetType:     assetType,
				parentAssetID: parentAssetID,
				parentType:    parentType,
				wantLegal:     wantLegal,
			})
		}
	}
	return cases
}

// permittedParentHalfNullCases covers the requirement that
// parent_asset_id and parent_type must be both NULL or both non-NULL —
// the matrix above only ever sets both or neither together, so it can
// never by itself catch a CHECK that was accidentally satisfiable by
// setting one without the other.
func permittedParentHalfNullCases() []permittedParentCase {
	someParentID := strPtr("PARENT-HALF-NULL")
	substationType := strPtr(string(domain.AssetTypeSubstation))

	return []permittedParentCase{
		{
			name:          "SUBSTATION with parent_asset_id set but parent_type NULL",
			assetType:     domain.AssetTypeSubstation,
			parentAssetID: someParentID,
			parentType:    nil,
			wantLegal:     false,
		},
		{
			name:          "SUBSTATION with parent_type set but parent_asset_id NULL",
			assetType:     domain.AssetTypeSubstation,
			parentAssetID: nil,
			parentType:    substationType,
			wantLegal:     false,
		},
		{
			name:          "TRANSFORMER with parent_asset_id set but parent_type NULL",
			assetType:     domain.AssetTypeTransformer,
			parentAssetID: someParentID,
			parentType:    nil,
			wantLegal:     false,
		},
		{
			name:          "TRANSFORMER with parent_type set but parent_asset_id NULL",
			assetType:     domain.AssetTypeTransformer,
			parentAssetID: nil,
			parentType:    substationType,
			wantLegal:     false,
		},
	}
}

// TestAssets_PermittedParentCheck drives the Permitted Parent table
// (ASSIGNMENT.md §3) through the assets_permitted_parent_check CHECK
// constraint directly. Each case runs in its own transaction that is
// always rolled back — CHECK constraints are not deferrable in
// PostgreSQL, so they fire at INSERT regardless, and rolling back means
// the (deferred) composite FK is never evaluated even for cases whose
// placeholder parent_asset_id does not exist.
func TestAssets_PermittedParentCheck(t *testing.T) {
	databaseURL := dbtest.RequireDatabaseURL(t)
	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("Up(): %v", err)
	}

	pool := dbtest.Pool(t)
	ctx := context.Background()

	cases := append(permittedParentMatrixCases(), permittedParentHalfNullCases()...)

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatalf("Begin: %v", err)
			}
			t.Cleanup(func() {
				_ = tx.Rollback(ctx)
			})

			assetID := fmt.Sprintf("CHECK-TEST-%d", i)
			_, err = tx.Exec(ctx, `
				INSERT INTO assets (asset_id, parent_asset_id, asset_type, parent_type, asset_name, operational_status)
				VALUES ($1, $2, $3, $4, 'Test Asset', 'IN_SERVICE')
			`, assetID, tc.parentAssetID, string(tc.assetType), tc.parentType)

			if tc.wantLegal {
				if err != nil {
					t.Fatalf("insert of legal pair (%s parented by type %v) unexpectedly failed: %v", tc.assetType, tc.parentType, err)
				}
				return
			}

			if err == nil {
				t.Fatalf("insert of illegal pair (%s parented by type %v) unexpectedly succeeded", tc.assetType, tc.parentType)
			}

			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) {
				t.Fatalf("expected a *pgconn.PgError, got %T: %v", err, err)
			}
			if pgErr.Code != pgerrcode.CheckViolation {
				t.Fatalf("expected check_violation (%s), got %s: %v", pgerrcode.CheckViolation, pgErr.Code, pgErr)
			}
			if pgErr.ConstraintName != "assets_permitted_parent_check" {
				t.Fatalf("expected assets_permitted_parent_check, got %q", pgErr.ConstraintName)
			}
		})
	}
}

// TestAssets_UnknownAssetType_Rejected proves an Asset Type outside
// ASSIGNMENT.md §3's table entirely — GENERATOR is not merely an unknown
// type/parent combination — is rejected by the dedicated
// assets_asset_type_check CHECK, not only incidentally by the
// permitted-parent CHECK (which would also reject it, since no branch
// matches an unrecognised asset_type). Asserting the specific constraint
// name pins down which CHECK actually fired: verified against PostgreSQL
// 16.14, when a row violates more than one CHECK constraint, the server
// reports the one whose name sorts first, and "assets_asset_type_check"
// sorts before "assets_permitted_parent_check".
func TestAssets_UnknownAssetType_Rejected(t *testing.T) {
	databaseURL := dbtest.RequireDatabaseURL(t)
	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("Up(): %v", err)
	}

	pool := dbtest.Pool(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback(ctx)
	})

	_, err = tx.Exec(ctx, `
		INSERT INTO assets (asset_id, asset_type, asset_name, operational_status)
		VALUES ('UNKNOWN-TYPE-TEST', 'GENERATOR', 'Test Generator', 'IN_SERVICE')
	`)

	if err == nil {
		t.Fatal("insert with unknown asset_type GENERATOR unexpectedly succeeded")
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected a *pgconn.PgError, got %T: %v", err, err)
	}
	if pgErr.Code != pgerrcode.CheckViolation {
		t.Fatalf("expected check_violation (%s), got %s: %v", pgerrcode.CheckViolation, pgErr.Code, pgErr)
	}
	if pgErr.ConstraintName != "assets_asset_type_check" {
		t.Fatalf("expected assets_asset_type_check, got %q", pgErr.ConstraintName)
	}
}

// TestAssets_ChildBeforeParent_CommitsSuccessfully proves the deferred
// composite FK does its job: ASSIGNMENT.md §2 requires that CSV row order
// must not determine validity, so a child inserted before its parent in
// the same transaction must still commit. This test reaches a real
// COMMIT — a rollback-per-test suite would pass whether or not the
// deferral actually worked — so it cleans up with TRUNCATE afterward
// rather than rolling back.
func TestAssets_ChildBeforeParent_CommitsSuccessfully(t *testing.T) {
	databaseURL := dbtest.RequireDatabaseURL(t)
	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("Up(): %v", err)
	}

	pool := dbtest.Pool(t)
	ctx := context.Background()

	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, "TRUNCATE assets"); err != nil {
			t.Errorf("cleanup TRUNCATE assets: %v", err)
		}
	})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}

	// Child written first. SUB-CHILD-FIRST does not exist yet at this
	// point — the composite FK is DEFERRABLE INITIALLY DEFERRED, so this
	// must still succeed.
	_, err = tx.Exec(ctx, `
		INSERT INTO assets (asset_id, parent_asset_id, asset_type, parent_type, asset_name, operational_status)
		VALUES ('TRF-CHILD-FIRST', 'SUB-CHILD-FIRST', 'TRANSFORMER', 'SUBSTATION', 'Child Transformer', 'IN_SERVICE')
	`)
	if err != nil {
		t.Fatalf("insert child before parent: %v", err)
	}

	// Parent written second, within the same transaction.
	_, err = tx.Exec(ctx, `
		INSERT INTO assets (asset_id, parent_asset_id, asset_type, parent_type, asset_name, operational_status)
		VALUES ('SUB-CHILD-FIRST', NULL, 'SUBSTATION', NULL, 'Parent Substation', 'IN_SERVICE')
	`)
	if err != nil {
		t.Fatalf("insert parent after child: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	var count int
	err = pool.QueryRow(ctx,
		"SELECT count(*) FROM assets WHERE asset_id IN ('TRF-CHILD-FIRST', 'SUB-CHILD-FIRST')",
	).Scan(&count)
	if err != nil {
		t.Fatalf("verify rows persisted: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 rows persisted after commit, got %d", count)
	}
}

// TestAssets_ParentNeverArrives_FailsAtCommitNotInsert proves deferral
// postpones the FK check rather than waiving it: the INSERT of a child
// whose parent never arrives in the transaction must itself succeed, and
// the failure must surface only at COMMIT.
func TestAssets_ParentNeverArrives_FailsAtCommitNotInsert(t *testing.T) {
	databaseURL := dbtest.RequireDatabaseURL(t)
	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("Up(): %v", err)
	}

	pool := dbtest.Pool(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO assets (asset_id, parent_asset_id, asset_type, parent_type, asset_name, operational_status)
		VALUES ('TRF-ORPHAN', 'SUB-NEVER-ARRIVES', 'TRANSFORMER', 'SUBSTATION', 'Orphan Transformer', 'IN_SERVICE')
	`)
	if err != nil {
		t.Fatalf("INSERT itself must succeed — the FK check is deferred to COMMIT — got: %v", err)
	}

	err = tx.Commit(ctx)
	if err == nil {
		t.Fatal("Commit unexpectedly succeeded with a parent that never arrived")
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected a *pgconn.PgError, got %T: %v", err, err)
	}
	if pgErr.Code != pgerrcode.ForeignKeyViolation {
		t.Fatalf("expected foreign_key_violation (%s), got %s: %v", pgerrcode.ForeignKeyViolation, pgErr.Code, pgErr)
	}
	if pgErr.ConstraintName != "assets_parent_fkey" {
		t.Fatalf("expected assets_parent_fkey, got %q", pgErr.ConstraintName)
	}

	// A failed COMMIT rolls the transaction back on the server; nothing
	// was persisted, so there is nothing to TRUNCATE.
}
