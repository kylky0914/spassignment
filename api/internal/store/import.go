// Package store is the Store module from ticket 04's module-boundary
// decision: all SQL, all scanning, all transaction control. Hand-written
// SQL against pgx/v5, no ORM, no generated code — per
// docs/adr/0008-pgx-direct-for-data-access.md.
package store

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AssetWrite is one row of the Accepted Set ready to persist. Its field
// types already match their Postgres columns — dates and numbers already
// parsed, nil for a blank optional field — since parsing is
// internal/importvalidate's job, not Store's. Store only writes.
type AssetWrite struct {
	AssetID           string
	ParentAssetID     *string
	AssetType         string
	AssetName         string
	OperationalStatus string
	VoltageKV         *float64
	RatingKVA         *float64
	Manufacturer      *string
	Model             *string
	SerialNumber      *string
	CommissionedDate  *time.Time
}

// ImportResult reports what Import actually did.
type ImportResult struct {
	// Committed is true only if the transaction committed — per
	// ADR-0001, the Accepted Set lands in full or not at all.
	Committed bool
	// ImportedCount is the number of rows written. It is only meaningful
	// when Committed is true; Import returns a non-nil error whenever the
	// transaction did not commit, and callers should treat ImportedCount
	// as 0 in that case regardless of this field's value.
	ImportedCount int
}

// assetColumns is the width of one VALUES row: the 11 CSV fields plus the
// denormalised parent_type ADR-0003 requires for the composite foreign
// key.
const assetColumns = 12

// Import writes rows inside a single transaction: it either lands the
// whole Accepted Set or none of it, per
// docs/adr/0001-partial-import-with-constrained-upsert.md. The write
// itself is one multi-row INSERT ... VALUES ... ON CONFLICT (asset_id) DO
// UPDATE, per docs/adr/0008-pgx-direct-for-data-access.md — unnest arrays
// were considered and declined there, specifically to keep row data
// row-shaped rather than transposed into parallel column slices.
//
// A non-nil error means the transaction did not commit — nothing was
// written. The caller (internal/httpapi) decides how to report that: a
// *pgconn.PgError means the database itself refused a row (a constraint
// ticket 05/06 will eventually catch in Go first); anything else is an
// infrastructure failure.
func Import(ctx context.Context, pool *pgxpool.Pool, rows []AssetWrite) (ImportResult, error) {
	if len(rows) == 0 {
		return ImportResult{Committed: true, ImportedCount: 0}, nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return ImportResult{}, fmt.Errorf("store: begin transaction: %w", err)
	}
	// No-op once the transaction has committed; pgx returns
	// pgx.ErrTxClosed in that case, which is expected and safe to ignore.
	defer func() { _ = tx.Rollback(ctx) }()

	parentTypes, err := resolveParentTypes(ctx, tx, rows)
	if err != nil {
		return ImportResult{}, fmt.Errorf("store: resolve parent types: %w", err)
	}

	query, args := buildUpsert(rows, parentTypes)
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return ImportResult{}, fmt.Errorf("store: write accepted set: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return ImportResult{}, fmt.Errorf("store: commit: %w", err)
	}

	return ImportResult{Committed: true, ImportedCount: len(rows)}, nil
}

// resolveParentTypes computes, for every row that has a parent, the
// parent's asset_type — the denormalised parent_type column ADR-0003
// requires so the composite foreign key can catch a parent_asset_id that
// points at a real row of the wrong type. Per ticket 04's decision #6, a
// parent's type is looked up first from this same Accepted Set (a child
// may precede its parent in the file — ASSIGNMENT.md §2 — and the deferred
// foreign key lets that land within one transaction), then from what is
// already stored.
//
// A parent found in neither place is left unresolved: the row still
// reaches the database with a NULL parent_type, where the
// assets_permitted_parent_check CHECK or the deferred foreign key rejects
// it at commit. That is expected in this ticket — parent-existence
// validation in Go arrives in tickets 05/06 — not a bug to work around
// here.
func resolveParentTypes(ctx context.Context, tx pgx.Tx, rows []AssetWrite) (map[string]string, error) {
	typeByID := make(map[string]string, len(rows))
	for _, row := range rows {
		typeByID[row.AssetID] = row.AssetType
	}

	var unresolved []string
	for _, row := range rows {
		if row.ParentAssetID == nil {
			continue
		}
		if _, ok := typeByID[*row.ParentAssetID]; !ok {
			unresolved = append(unresolved, *row.ParentAssetID)
		}
	}
	if len(unresolved) == 0 {
		return typeByID, nil
	}

	queryRows, err := tx.Query(ctx,
		`SELECT asset_id, asset_type FROM assets WHERE asset_id = ANY($1)`,
		unresolved,
	)
	if err != nil {
		return nil, fmt.Errorf("query existing parent types: %w", err)
	}
	defer queryRows.Close()

	for queryRows.Next() {
		var id, assetType string
		if err := queryRows.Scan(&id, &assetType); err != nil {
			return nil, fmt.Errorf("scan existing parent type: %w", err)
		}
		typeByID[id] = assetType
	}
	if err := queryRows.Err(); err != nil {
		return nil, fmt.Errorf("read existing parent types: %w", err)
	}

	return typeByID, nil
}

// buildUpsert builds the single multi-row
// INSERT ... VALUES ... ON CONFLICT (asset_id) DO UPDATE statement, one
// VALUES group per row with sequential placeholders — never a transposed
// unnest($1::text[], …) call, per ADR-0008. Only Attribute Fields
// (CONTEXT.md) are updated on conflict; asset_type, parent_asset_id and
// parent_type are Structural Fields and are left untouched by a re-import,
// per ADR-0001.
func buildUpsert(rows []AssetWrite, parentTypes map[string]string) (string, []any) {
	var sb strings.Builder
	sb.WriteString(`INSERT INTO assets (
		asset_id, parent_asset_id, asset_type, parent_type,
		asset_name, operational_status, voltage_kv, rating_kva,
		manufacturer, model, serial_number, commissioned_date
	) VALUES `)

	args := make([]any, 0, len(rows)*assetColumns)
	for i, row := range rows {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(placeholderGroup(i*assetColumns+1, assetColumns))

		var parentType *string
		if row.ParentAssetID != nil {
			if t, ok := parentTypes[*row.ParentAssetID]; ok {
				parentType = &t
			}
		}

		args = append(args,
			row.AssetID, row.ParentAssetID, row.AssetType, parentType,
			row.AssetName, row.OperationalStatus, row.VoltageKV, row.RatingKVA,
			row.Manufacturer, row.Model, row.SerialNumber, row.CommissionedDate,
		)
	}

	sb.WriteString(` ON CONFLICT (asset_id) DO UPDATE SET
		asset_name = EXCLUDED.asset_name,
		operational_status = EXCLUDED.operational_status,
		voltage_kv = EXCLUDED.voltage_kv,
		rating_kva = EXCLUDED.rating_kva,
		manufacturer = EXCLUDED.manufacturer,
		model = EXCLUDED.model,
		serial_number = EXCLUDED.serial_number,
		commissioned_date = EXCLUDED.commissioned_date`)

	return sb.String(), args
}

// placeholderGroup returns "($base, $base+1, …, $base+n-1)".
func placeholderGroup(base, n int) string {
	placeholders := make([]string, n)
	for i := range placeholders {
		placeholders[i] = "$" + strconv.Itoa(base+i)
	}
	return "(" + strings.Join(placeholders, ", ") + ")"
}
