// lookup.go holds the read the Validation module needs before it can judge
// an Import. Per docs/adr/0002-parent-must-be-present-and-accepted.md a
// parent reference resolves against the Accepted Set **plus what is already
// stored**, so validity is a function of the file plus current database
// state rather than of the file alone.
package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// StoredAsset is one row already in the database, as much of it as
// importvalidate.Validate needs to judge a re-imported row against, per
// docs/adr/0001-partial-import-with-constrained-upsert.md: AssetType and
// ParentAssetID (the Structural Fields CONTEXT.md defines, which an Import
// may never change on an existing Asset) plus every Attribute Field
// (CONTEXT.md), which classifying a row as Updated vs Unchanged requires
// comparing.
//
// This is ticket 07's widening of ticket 05's StoredTypes, which returned
// only AssetType — enough for the Permitted Parent check, but not enough to
// catch a row trying to re-parent an existing Asset or to tell "nothing
// changed" from "something changed". One read now serves both the
// Structural Field check and the Updated/Unchanged classification, per
// ADR-0001's consequence that the two are "nearly free" together.
type StoredAsset struct {
	AssetType         string
	ParentAssetID     *string
	AssetName         string
	OperationalStatus string
	VoltageKV         *float64
	RatingKVA         *float64
	Manufacturer      *string
	Model             *string
	SerialNumber      *string
	CommissionedDate  *time.Time
}

// StoredAssets returns every asset_id in ids that already exists, keyed by
// asset_id. Ids that do not exist are simply absent from the result rather
// than mapping to a zero StoredAsset, so a caller can distinguish "stored"
// from "not stored" — the same contract StoredTypes offered.
//
// One query with an = ANY($1) rather than a query per id: an Import is
// bounded by the upload cap, so the whole referenced set fits comfortably in
// a single round trip, and a per-id loop would be an N+1 against the very
// path that runs on every upload.
//
// The empty case short-circuits without touching the database — an Import
// of nothing but Substations references no parents at all, and PostgreSQL
// should not be asked a question with no subjects.
func StoredAssets(ctx context.Context, pool *pgxpool.Pool, ids []string) (map[string]StoredAsset, error) {
	if len(ids) == 0 {
		return map[string]StoredAsset{}, nil
	}

	rows, err := pool.Query(ctx, `
		SELECT asset_id, asset_type, parent_asset_id, asset_name, operational_status,
		       voltage_kv, rating_kva, manufacturer, model, serial_number, commissioned_date
		FROM assets WHERE asset_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	assets := make(map[string]StoredAsset)
	for rows.Next() {
		var assetID string
		var asset StoredAsset
		if err := rows.Scan(
			&assetID, &asset.AssetType, &asset.ParentAssetID, &asset.AssetName, &asset.OperationalStatus,
			&asset.VoltageKV, &asset.RatingKVA, &asset.Manufacturer, &asset.Model, &asset.SerialNumber, &asset.CommissionedDate,
		); err != nil {
			return nil, err
		}
		assets[assetID] = asset
	}
	return assets, rows.Err()
}
