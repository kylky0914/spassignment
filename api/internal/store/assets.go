// assets.go holds the read-only queries backing the lazy tree explorer
// (ticket 09, docs/adr/0006-lazy-tree-loading.md): the root Substations and
// one node's immediate children. Both share the same hasChildren shape —
// see hasChildrenExpr's doc comment for why it is an EXISTS subquery rather
// than a LEFT JOIN onto a grouped subquery.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AssetNode is one node of the substation/equipment hierarchy as the lazy
// tree explorer needs it — identity, display fields, and whether it has
// children. It intentionally omits every other Attribute Field
// (CONTEXT.md); the full Asset detail is ticket 10's endpoint, a separate
// query against a separate need.
type AssetNode struct {
	AssetID           string
	AssetType         string
	AssetName         string
	OperationalStatus string
	// HasChildren lets a leaf render with no expand control without the
	// client fetching the children it is trying to avoid fetching — the
	// requirement this field exists to satisfy (docs/adr/0006).
	HasChildren bool
}

// AssetNotFoundError is returned by Children when assetID does not exist.
// httpapi maps it to 404 with the standard error envelope, distinguishing
// "no such asset" from "an asset with zero children" — both would
// otherwise look like the same empty items list.
type AssetNotFoundError struct {
	AssetID string
}

func (e *AssetNotFoundError) Error() string {
	return fmt.Sprintf("asset %q does not exist", e.AssetID)
}

// hasChildrenExpr computes HasChildren as a correlated EXISTS subquery
// against assets_parent_asset_id_idx, rather than a LEFT JOIN onto a
// `GROUP BY parent_asset_id` subquery. The two are logically equivalent,
// but the grouped form aggregates over the *entire* assets table once
// regardless of how many rows the outer query returns, while EXISTS probes
// the index once per outer row and short-circuits on the first match. Per
// docs/adr/0006-lazy-tree-loading.md, total asset count is deliberately
// unbounded in this design, so a shape whose cost scales with the whole
// table rather than with the (fan-out-bounded) result set is the wrong
// default here — it is exactly the cost profile that ADR rejected for
// first paint.
const hasChildrenExpr = `EXISTS (
		SELECT 1 FROM assets AS child WHERE child.parent_asset_id = assets.asset_id
	)`

const assetNodeColumns = `asset_id, asset_type, asset_name, operational_status, ` + hasChildrenExpr + ` AS has_children`

// Roots returns every Substation (CONTEXT.md) — the root of an Asset tree —
// ordered by name then id for a stable listing. Per docs/adr/0006, the
// explorer's first paint fetches only these; nothing below a Substation
// loads until its node is expanded.
func Roots(ctx context.Context, pool *pgxpool.Pool) ([]AssetNode, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+assetNodeColumns+`
		FROM assets
		WHERE asset_type = 'SUBSTATION'
		ORDER BY asset_name, asset_id
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query roots: %w", err)
	}
	defer rows.Close()

	return scanAssetNodes(rows)
}

// Children returns the immediate children of assetID — one level, never
// the whole subtree. /children is structurally required rather than a
// convenience: an adjacency list's parent_asset_id points up, so a client
// holding part of the tree cannot invert an edge it does not hold to
// compute its own children (docs/adr/0006).
//
// Returns *AssetNotFoundError if assetID does not exist, so httpapi can
// return 404 instead of an indistinguishable empty items list.
func Children(ctx context.Context, pool *pgxpool.Pool, assetID string) ([]AssetNode, error) {
	var exists bool
	err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM assets WHERE asset_id = $1)`, assetID).
		Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("store: check asset %q exists: %w", assetID, err)
	}
	if !exists {
		return nil, &AssetNotFoundError{AssetID: assetID}
	}

	rows, err := pool.Query(ctx, `
		SELECT `+assetNodeColumns+`
		FROM assets
		WHERE parent_asset_id = $1
		ORDER BY asset_name, asset_id
	`, assetID)
	if err != nil {
		return nil, fmt.Errorf("store: query children of %q: %w", assetID, err)
	}
	defer rows.Close()

	return scanAssetNodes(rows)
}

// scanAssetNodes always returns a non-nil, possibly-empty slice: httpapi's
// itemsEnvelope must encode `"items": []`, never `"items": null`, so the
// frontend's empty state can be told apart from a decode failure.
func scanAssetNodes(rows pgx.Rows) ([]AssetNode, error) {
	nodes := []AssetNode{}
	for rows.Next() {
		var n AssetNode
		if err := rows.Scan(&n.AssetID, &n.AssetType, &n.AssetName, &n.OperationalStatus, &n.HasChildren); err != nil {
			return nil, fmt.Errorf("store: scan asset node: %w", err)
		}
		nodes = append(nodes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: read asset nodes: %w", err)
	}
	return nodes, nil
}
