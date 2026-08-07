// lookup.go holds the read the Validation module needs before it can judge
// an Import. Per docs/adr/0002-parent-must-be-present-and-accepted.md a
// parent reference resolves against the Accepted Set **plus what is already
// stored**, so validity is a function of the file plus current database
// state rather than of the file alone.
package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// StoredTypes returns the Asset Type of every asset_id in ids that already
// exists, keyed by asset_id. Ids that do not exist are simply absent from
// the result rather than mapping to an empty string, so a caller can
// distinguish "stored, and it is a SWITCHBOARD" from "not stored".
//
// One query with an = ANY($1) rather than a query per id: an Import is
// bounded by the upload cap, so the whole set fits comfortably in a single
// round trip, and a per-id loop would be an N+1 against the very path that
// runs on every upload.
//
// The empty case short-circuits without touching the database — an Import
// of nothing but Substations references no parents at all, and PostgreSQL
// should not be asked a question with no subjects.
func StoredTypes(ctx context.Context, pool *pgxpool.Pool, ids []string) (map[string]string, error) {
	if len(ids) == 0 {
		return map[string]string{}, nil
	}

	rows, err := pool.Query(ctx,
		`SELECT asset_id, asset_type FROM assets WHERE asset_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	types := make(map[string]string)
	for rows.Next() {
		var assetID, assetType string
		if err := rows.Scan(&assetID, &assetType); err != nil {
			return nil, err
		}
		types[assetID] = assetType
	}
	return types, rows.Err()
}
