// permitted_parent_drift_test.go is the test
// docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md calls required
// rather than optional.
//
// The Permitted Parent table (ASSIGNMENT.md §3) is deliberately encoded
// twice: once in Go, so an Import can explain to a human which rule a row
// broke, and once as the assets_permitted_parent_check CHECK constraint, so
// the database refuses an invalid hierarchy whoever is writing to it. Two
// encodings of one rule can drift, and if they do the database wins
// silently — the Go validator would accept a row PostgreSQL then rejects,
// turning a clean per-row Rejection into a failed transaction.
//
// This test drives ONE table of type/parent-type pairs through BOTH paths
// and asserts they agree on every pair. The table is generated from
// domain.PermittedParents(), so there is a single source for the matrix
// rather than a third hand-maintained copy that could itself drift.
package importvalidate_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kylky0914/spassignment/api/internal/dbtest"
	"github.com/kylky0914/spassignment/api/internal/domain"
	"github.com/kylky0914/spassignment/api/internal/importcsv"
	"github.com/kylky0914/spassignment/api/internal/importvalidate"
	"github.com/kylky0914/spassignment/api/internal/migrations"
)

// noParent is the CSV/SQL representation of "this row names no parent at
// all", distinct from naming one of the five Asset Types.
const noParent = ""

// pair is one cell of the matrix: an Asset Type, and the Asset Type of the
// row it names as its parent (or noParent).
type pair struct {
	assetType  string
	parentType string
}

// permittedParentMatrix returns every combination of Asset Type and parent
// Asset Type, including "no parent", together with whether the Permitted
// Parent table permits it. Both the Go assertion and the SQL assertion read
// their expectation from this one function.
func permittedParentMatrix() []struct {
	pair
	legal bool
} {
	permitted := domain.PermittedParents()

	parentOptions := []string{noParent}
	for _, t := range domain.AssetTypes() {
		parentOptions = append(parentOptions, string(t))
	}

	var matrix []struct {
		pair
		legal bool
	}
	for _, assetType := range domain.AssetTypes() {
		want := string(permitted[assetType]) // domain.NoParent is "", same as noParent
		for _, parentType := range parentOptions {
			matrix = append(matrix, struct {
				pair
				legal bool
			}{
				pair:  pair{assetType: string(assetType), parentType: parentType},
				legal: parentType == want,
			})
		}
	}
	return matrix
}

// TestPermittedParent_GoValidatorAndSchemaCheckAgree is the anti-drift
// test. Each subtest asks the same question of both encodings — "may an
// Asset of type X be parented by an Asset of type Y?" — and fails if they
// disagree, whichever way round the disagreement runs.
func TestPermittedParent_GoValidatorAndSchemaCheckAgree(t *testing.T) {
	pool := migratedPoolForDrift(t)

	for _, tc := range permittedParentMatrix() {
		name := fmt.Sprintf("%s_under_%s", tc.assetType, orNone(tc.parentType))
		t.Run(name, func(t *testing.T) {
			goAccepts := goValidatorAccepts(t, tc.pair)
			sqlAccepts := schemaCheckAccepts(t, pool, tc.pair)

			if goAccepts != sqlAccepts {
				t.Fatalf(
					"DRIFT: Go validator accepts = %t but schema CHECK accepts = %t for %s under %s",
					goAccepts, sqlAccepts, tc.assetType, orNone(tc.parentType),
				)
			}
			if goAccepts != tc.legal {
				t.Errorf(
					"both paths agree on accepts = %t, but the Permitted Parent table says legal = %t",
					goAccepts, tc.legal,
				)
			}
		})
	}
}

// TestPermittedParent_HalfNullParentIsSchemaOnly records why the matrix
// above cannot cover one case the schema still has to defend against.
//
// A row carrying a parent_asset_id with a NULL parent_type (or the reverse)
// is unrepresentable through the Go path: parent_type never comes from the
// CSV — there is no such column — it is derived by the store from the
// parent's own Asset Type, so the validator has nothing to disagree with.
// The schema is the only encoding that can be asked, which is exactly the
// backstop role docs/adr/0003 gives it.
//
// It is worth pinning because it is where a real bug lived: with a plain
// `parent_type = 'SUBSTATION'` comparison, a NULL parent_type made the
// CHECK evaluate to SQL NULL, and PostgreSQL passes a CHECK that evaluates
// to NULL — only an outright FALSE fails it. The composite foreign key does
// not catch it either, because MATCH SIMPLE is satisfied whenever any
// referencing column is NULL. Both backstops were open at once until the
// constraint switched to IS NOT DISTINCT FROM.
func TestPermittedParent_HalfNullParentIsSchemaOnly(t *testing.T) {
	pool := migratedPoolForDrift(t)

	halfNulls := []struct {
		name       string
		parentID   any
		parentType any
	}{
		{"parent_asset_id_set_parent_type_null", "SS-PARENT", nil},
		{"parent_asset_id_null_parent_type_set", nil, "SUBSTATION"},
	}

	for _, tc := range halfNulls {
		t.Run(tc.name, func(t *testing.T) {
			err := insertInRollback(t, pool,
				"TX-HALF", tc.parentID, "TRANSFORMER", tc.parentType)
			if err == nil {
				t.Fatal("INSERT succeeded, want a CHECK violation — " +
					"a half-specified parent must satisfy no branch of the Permitted Parent CHECK")
			}
			if !isCheckViolation(err) {
				t.Fatalf("INSERT failed with %v, want a CHECK violation", err)
			}
		})
	}
}

// goValidatorAccepts runs one pair through the real, public entry point —
// importvalidate.Validate over a two-row file — and reports whether the
// child row made the Accepted Set. Going through Validate rather than an
// unexported rule keeps this asserting on behaviour a caller can observe,
// so it survives the rules being reorganised.
func goValidatorAccepts(t *testing.T, p pair) bool {
	t.Helper()

	const childID, parentID, rootID = "CHILD-1", "PARENT-1", "SS-ROOT"

	rows := []string{csvRow(childID, parentIDFor(p, parentID), p.assetType)}
	if p.parentType != noParent {
		// The parent row must itself be valid and rooted, or the graph pass
		// would Cascade-Reject the child for its ancestor's sake and this
		// test would report a drift that is really just a broken fixture.
		// So a non-Substation parent gets a Substation of its own, and the
		// only thing left varying between subtests is the type pair under
		// test.
		parentsParent := ""
		if p.parentType != string(domain.AssetTypeSubstation) {
			parentsParent = rootID
			rows = append(rows, csvRow(rootID, "", string(domain.AssetTypeSubstation)))
		}
		rows = append(rows, csvRow(parentID, parentsParent, p.parentType))
	}

	records := decodeRecords(t, rows)
	accepted, _ := importvalidate.Validate(records, nil)

	for _, row := range accepted {
		if row.AssetID == childID {
			return true
		}
	}
	return false
}

// schemaCheckAccepts runs the same pair through the migrated schema as a
// raw INSERT inside a transaction that is always rolled back. The CHECK is
// immediate so it fires here; the composite foreign key is DEFERRABLE
// INITIALLY DEFERRED and so would only fire at COMMIT, which this never
// reaches — that isolation is deliberate, since this test is about the
// CHECK and not about referential integrity.
func schemaCheckAccepts(t *testing.T, pool *pgxpool.Pool, p pair) bool {
	t.Helper()

	var parentID, parentType any
	if p.parentType != noParent {
		parentID, parentType = "PARENT-1", p.parentType
	}

	err := insertInRollback(t, pool, "CHILD-1", parentID, p.assetType, parentType)
	if err == nil {
		return true
	}
	if isCheckViolation(err) {
		return false
	}
	t.Fatalf("INSERT failed with an unexpected error (wanted success or a CHECK violation): %v", err)
	return false
}

// insertInRollback inserts one row inside a transaction it always rolls
// back, so the matrix can be driven through the real schema without any
// row surviving into the next subtest.
func insertInRollback(t *testing.T, pool *pgxpool.Pool, assetID string, parentID any, assetType string, parentType any) error {
	t.Helper()
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil && err != pgx.ErrTxClosed {
			t.Errorf("rollback: %v", err)
		}
	}()

	_, err = tx.Exec(ctx, `
		INSERT INTO assets (asset_id, parent_asset_id, asset_type, parent_type, asset_name, operational_status)
		VALUES ($1, $2, $3, $4, $5, 'IN_SERVICE')`,
		assetID, parentID, assetType, parentType, "drift matrix row")
	return err
}

func isCheckViolation(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.ConstraintName == "assets_permitted_parent_check"
}

func csvRow(assetID, parentAssetID, assetType string) string {
	return strings.Join([]string{
		assetID, parentAssetID, assetType, "drift matrix row", "IN_SERVICE",
		"", "", "", "", "", "",
	}, ",")
}

func parentIDFor(p pair, parentID string) string {
	if p.parentType == noParent {
		return ""
	}
	return parentID
}

func decodeRecords(t *testing.T, rows []string) []importcsv.Record {
	t.Helper()
	csv := strings.Join(importcsv.Header, ",") + "\n" + strings.Join(rows, "\n") + "\n"
	records, err := importcsv.Decode(strings.NewReader(csv))
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return records
}

func orNone(parentType string) string {
	if parentType == noParent {
		return "NO_PARENT"
	}
	return parentType
}

func migratedPoolForDrift(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := dbtest.RequireDatabaseURL(t)
	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("migrations.Up(): %v", err)
	}
	return dbtest.Pool(t)
}
