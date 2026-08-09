// assets.go holds the read-only queries backing the lazy tree explorer
// (ticket 09, docs/adr/0006-lazy-tree-loading.md) and the details panel
// (ticket 10): the root Substations, one node's immediate children, and
// one Asset's full detail plus its descendant counts. The tree queries
// share the same hasChildren shape — see hasChildrenExpr's doc comment for
// why it is an EXISTS subquery rather than a LEFT JOIN onto a grouped
// subquery.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kylky0914/spassignment/api/internal/domain"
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

// searchResultLimit caps how many rows GET /api/assets/search returns —
// ticket 11's acceptance checklist requires a server-side LIMIT, since the
// register is not bounded in size, and a named constant rather than a
// magic number inline in the query below.
const searchResultLimit = 50

// Search returns every Asset whose asset_id or asset_name contains q,
// case-insensitively, optionally narrowed to one Asset Type — ticket 11.
// This is how an asset data manager finds an Asset without knowing where it
// sits in the hierarchy: by a fragment of either identifying field, rather
// than by walking the tree from a Substation down.
//
// Matching uses ILIKE '%' || q || '%', the operator pg_trgm's GIN indexes
// (assets_asset_id_trgm_idx, assets_asset_name_trgm_idx — see
// migrations/sql/000002_create_assets_table.up.sql's comment) accelerate at
// scale; the trigram index needs at least three characters of q to be
// chosen over a sequential scan, but a shorter q still returns correct
// results via the scan, so no minimum-length restriction is imposed here.
//
// assetType empty means no filter. httpapi validates assetType against the
// known Asset Types before calling Search, so an unknown value never
// reaches this query — Search itself trusts its caller on that point rather
// than re-validating, the same division of responsibility store.Import
// already draws with importvalidate upstream of it.
//
// Results share Roots/Children's stable name-then-id order and are capped
// at searchResultLimit, returned as AssetNode — identity, display fields
// and hasChildren, never the full Asset record — so a result can be
// rendered and selected by the same tree-row component; selecting one loads
// its own detail through the existing GET /api/assets/{id}.
func Search(ctx context.Context, pool *pgxpool.Pool, q string, assetType string) ([]AssetNode, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+assetNodeColumns+`
		FROM assets
		WHERE (asset_id ILIKE '%' || $1 || '%' OR asset_name ILIKE '%' || $1 || '%')
		  AND ($2 = '' OR asset_type = $2)
		ORDER BY asset_name, asset_id
		LIMIT $3
	`, q, assetType, searchResultLimit)
	if err != nil {
		return nil, fmt.Errorf("store: search assets q=%q type=%q: %w", q, assetType, err)
	}
	defer rows.Close()

	return scanAssetNodes(rows)
}

// AssetDetail is the full Asset (CONTEXT.md) — every Attribute Field the
// tree's AssetNode omits, plus DescendantCounts. GET /api/assets/{id}
// (ticket 10) is the only caller; the tree explorer stays on AssetNode's
// slimmer shape because it never needs these fields for every visible row.
type AssetDetail struct {
	AssetID           string
	AssetType         string
	AssetName         string
	OperationalStatus string
	// ParentAssetID is nil for a Substation (CONTEXT.md: "the only Asset
	// Type with no parent") and set for everything else.
	ParentAssetID *string

	VoltageKV        *float64
	RatingKVA        *float64
	Manufacturer     *string
	Model            *string
	SerialNumber     *string
	CommissionedDate *time.Time

	// DescendantCounts counts every descendant beneath this Asset — not
	// only its immediate children — broken down by Asset Type. Computed
	// per request by a WITH RECURSIVE CTE scoped to this Asset's subtree
	// (docs/adr/0005-adjacency-list-for-the-hierarchy.md), not maintained
	// on write. Every non-Substation Asset Type is always a key, zeros
	// included (see nonSubstationAssetTypes) — a leaf panel reports the
	// same four keys a substation does, all zero. SUBSTATION is never a
	// key: see descendantCounts' doc comment for why that is structural,
	// not merely filtered.
	DescendantCounts map[string]int
}

// nonSubstationAssetTypes returns the four Asset Types a descendant count
// can ever report, in domain.AssetTypes() order. Sourced from that table
// rather than a second hardcoded list, so the two cannot drift — the same
// anti-drift reasoning ADR-0003 applies to the Permitted Parent table.
// Every caller of descendantCounts seeds its result map from this list, so
// a subtree with zero panels still reports SWITCHBOARD_PANEL: 0 instead of
// omitting the key — the frontend must not have to hardcode the type list
// to render a missing one.
func nonSubstationAssetTypes() []string {
	all := domain.AssetTypes()
	out := make([]string, 0, len(all)-1)
	for _, t := range all {
		if t == domain.AssetTypeSubstation {
			continue
		}
		out = append(out, string(t))
	}
	return out
}

// Detail returns the full Asset identified by assetID, plus counts of
// every descendant beneath it broken down by Asset Type — ticket 10.
// Returns *AssetNotFoundError if assetID does not exist, mirroring
// Children, so httpapi can return 404 rather than a response with an empty
// or zeroed body that would look like a real, empty Asset.
func Detail(ctx context.Context, pool *pgxpool.Pool, assetID string) (AssetDetail, error) {
	var detail AssetDetail
	err := pool.QueryRow(ctx, `
		SELECT asset_id, asset_type, asset_name, operational_status, parent_asset_id,
		       voltage_kv, rating_kva, manufacturer, model, serial_number, commissioned_date
		FROM assets
		WHERE asset_id = $1
	`, assetID).Scan(
		&detail.AssetID, &detail.AssetType, &detail.AssetName, &detail.OperationalStatus, &detail.ParentAssetID,
		&detail.VoltageKV, &detail.RatingKVA, &detail.Manufacturer, &detail.Model, &detail.SerialNumber, &detail.CommissionedDate,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AssetDetail{}, &AssetNotFoundError{AssetID: assetID}
		}
		return AssetDetail{}, fmt.Errorf("store: query asset %q: %w", assetID, err)
	}

	counts, err := descendantCounts(ctx, pool, assetID)
	if err != nil {
		return AssetDetail{}, fmt.Errorf("store: count descendants of %q: %w", assetID, err)
	}
	detail.DescendantCounts = counts

	return detail, nil
}

// descendantCounts computes, for every Asset Type, how many of assetID's
// descendants — at any depth, not only immediate children — have that
// type. It returns for every Asset, not only Substations: a switchboard
// reports its panels, a panel reports zeros, and the API does not branch
// on asset_type to decide whether counting applies.
//
// The query is a single WITH RECURSIVE CTE anchored on assetID and walked
// outward through parent_asset_id, so its cost is bounded by this Asset's
// fan-out (docs/adr/0006-lazy-tree-loading.md's argument applied to this
// endpoint) rather than by the size of the whole assets table — the
// opposite of `SELECT count(*) ... WHERE parent_asset_id = $1`, which
// would only see immediate children and is exactly the shape ADR-0005
// warns a closure table would otherwise exist to avoid computing this way.
//
// No CYCLE clause: PostgreSQL 16 supports WITH RECURSIVE ... CYCLE, but it
// is not used here. ASSIGNMENT.md §3's Permitted Parent table is strictly
// levelled (SUBSTATION → {TRANSFORMER, LV_BOARD, SWITCHBOARD} →
// SWITCHBOARD_PANEL, per docs/adr/0005), and the schema enforces it: the
// assets_permitted_parent_check CHECK ties parent_type to a fixed literal
// per asset_type, and the deferrable composite foreign key requires that
// parent to already exist as a real row of that exact type. A cycle would
// require some Asset to be its own descendant, which would require a
// child's level to be less than or equal to its parent's — impossible
// under a CHECK that only ever permits level+1. The schema makes a cycle
// unrepresentable, the same guarantee ADR-0005 already leans on to rule
// out a closure table; adding CYCLE here would pay a bookkeeping cost
// (tracking a visited-path array) against a failure mode this data cannot
// reach.
//
// SUBSTATION never appears in the result for the same structural reason:
// CONTEXT.md defines Substation as "the only Asset Type with no parent",
// so no row can have parent_type = 'SUBSTATION' pointing at a Substation
// child — a Substation can never be anyone's descendant. The seeded result
// map only has keys for nonSubstationAssetTypes(), so even a defensively
// unexpected asset_type value from the query is dropped rather than
// silently added as a new key.
func descendantCounts(ctx context.Context, pool *pgxpool.Pool, assetID string) (map[string]int, error) {
	counts := make(map[string]int)
	for _, t := range nonSubstationAssetTypes() {
		counts[t] = 0
	}

	rows, err := pool.Query(ctx, `
		WITH RECURSIVE descendants AS (
			SELECT asset_id, asset_type
			FROM assets
			WHERE parent_asset_id = $1

			UNION ALL

			SELECT child.asset_id, child.asset_type
			FROM assets AS child
			JOIN descendants AS d ON child.parent_asset_id = d.asset_id
		)
		SELECT asset_type, count(*)
		FROM descendants
		GROUP BY asset_type
	`, assetID)
	if err != nil {
		return nil, fmt.Errorf("store: query descendant counts of %q: %w", assetID, err)
	}
	defer rows.Close()

	for rows.Next() {
		var assetType string
		var n int
		if err := rows.Scan(&assetType, &n); err != nil {
			return nil, fmt.Errorf("store: scan descendant count: %w", err)
		}
		// Only ever overwrites a key the map was seeded with — see the
		// SUBSTATION note above.
		if _, known := counts[assetType]; known {
			counts[assetType] = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: read descendant counts: %w", err)
	}

	return counts, nil
}

// Ancestors returns assetID's parent chain root-first, excluding assetID
// itself — the Substation comes first and the Asset's immediate parent
// last. Returns an empty slice for a Substation, which has no ancestors.
//
// One recursive query rather than a walk of unknown depth from the client:
// an adjacency list stores a pointer to the parent, so following the chain
// by repeated GET /api/assets/{id} would be strictly sequential, one round
// trip per level, with the client unable to know how many are coming. The
// hierarchy is only three deep today, but the depth is a property of the
// data rather than of the API, and this endpoint costs the same at any
// depth.
//
// The client needs this to expand the tree far enough to reveal a
// deep-linked Asset — see ticket 12. It is the ancestors, not the Asset
// itself, that have to be expanded.
func Ancestors(ctx context.Context, pool *pgxpool.Pool, assetID string) ([]AssetNode, error) {
	if err := requireAssetExists(ctx, pool, assetID); err != nil {
		return nil, err
	}

	// The CTE's columns are aliased (chain_id, chain_parent_id) rather than
	// carrying their natural names: assetNodeColumns selects bare, unqualified
	// column names so it can be shared across every node query, and an
	// unaliased chain would make `asset_id` ambiguous across the two
	// relations in the join.
	//
	// depth counts hops away from assetID, so ordering by it descending
	// yields root-first. assetID itself is depth 0 and is filtered out at
	// the end rather than skipped in the anchor, which keeps the anchor a
	// plain lookup.
	rows, err := pool.Query(ctx, `
		WITH RECURSIVE chain AS (
			SELECT asset_id AS chain_id, parent_asset_id AS chain_parent_id, 0 AS depth
			FROM assets
			WHERE asset_id = $1
		UNION ALL
			SELECT parent.asset_id, parent.parent_asset_id, chain.depth + 1
			FROM assets AS parent
			JOIN chain ON parent.asset_id = chain.chain_parent_id
		)
		SELECT `+assetNodeColumns+`
		FROM assets
		JOIN chain ON chain.chain_id = assets.asset_id
		WHERE chain.depth > 0
		ORDER BY chain.depth DESC
	`, assetID)
	if err != nil {
		return nil, fmt.Errorf("store: ancestors of %q: %w", assetID, err)
	}
	defer rows.Close()

	return scanAssetNodes(rows)
}

// requireAssetExists turns "no such Asset" into an AssetNotFoundError so a
// caller can distinguish it from an Asset that legitimately has no
// ancestors. Both would otherwise return an empty list, and a stale deep
// link would render as a Substation rather than as a clear not-found.
func requireAssetExists(ctx context.Context, pool *pgxpool.Pool, assetID string) error {
	var exists bool
	err := pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM assets WHERE asset_id = $1)`, assetID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("store: check asset %q exists: %w", assetID, err)
	}
	if !exists {
		return &AssetNotFoundError{AssetID: assetID}
	}
	return nil
}
