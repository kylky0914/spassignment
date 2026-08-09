// assets.go serves the lazy tree explorer's read endpoints (ticket 09,
// docs/adr/0006-lazy-tree-loading.md) and the details panel's endpoint
// (ticket 10). The tree's root/children responses share one JSON shape and
// one converter; the detail response is a separate, wider shape — see
// assetDetailResponse.
package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kylky0914/spassignment/api/internal/domain"
	"github.com/kylky0914/spassignment/api/internal/store"
)

// assetNodeResponse is one AssetNode (CONTEXT.md) as the tree explorer's
// contract needs it: identity, display fields, and hasChildren — the field
// that lets a leaf render with no expand control without the client
// fetching the children it is trying to avoid fetching (docs/adr/0006).
// Every other Attribute Field (CONTEXT.md) belongs to ticket 10's detail
// endpoint, a separate response for a separate need.
type assetNodeResponse struct {
	AssetID           string `json:"assetId"`
	AssetType         string `json:"assetType"`
	AssetName         string `json:"assetName"`
	OperationalStatus string `json:"operationalStatus"`
	HasChildren       bool   `json:"hasChildren"`
}

// toAssetNodeResponses always returns a non-nil, possibly-empty slice, so
// the itemsEnvelope it feeds encodes `"items": []` rather than
// `"items": null` — the frontend's empty state depends on being able to
// tell "zero rows" apart from a decode failure.
func toAssetNodeResponses(nodes []store.AssetNode) []assetNodeResponse {
	out := make([]assetNodeResponse, len(nodes))
	for i, n := range nodes {
		out[i] = assetNodeResponse{
			AssetID:           n.AssetID,
			AssetType:         n.AssetType,
			AssetName:         n.AssetName,
			OperationalStatus: n.OperationalStatus,
			HasChildren:       n.HasChildren,
		}
	}
	return out
}

// handleAssetRoots serves GET /api/assets/roots: every Substation
// (CONTEXT.md) and nothing below it — the explorer's first paint, per
// docs/adr/0006-lazy-tree-loading.md. Nothing below a Substation loads
// until its node is expanded, at which point the client calls
// handleAssetChildren instead.
func handleAssetRoots(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nodes, err := store.Roots(r.Context(), pool)
		if err != nil {
			slog.Error("assets: query roots failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error",
				"could not load Substations")
			return
		}
		writeJSON(w, http.StatusOK, itemsEnvelope[assetNodeResponse]{
			Items: toAssetNodeResponses(nodes),
		})
	}
}

// handleAssetChildren serves GET /api/assets/{id}/children: the immediate
// children of one Asset, one level, never the whole subtree
// (docs/adr/0006). This endpoint is structurally required, not a
// convenience — an adjacency list's parent_asset_id points up, so a client
// holding part of the tree cannot invert an edge it does not hold to
// compute its own children.
//
// Returns 404 with the standard error envelope when id does not exist, so
// an empty items list unambiguously means "no children" rather than "no
// such Asset" — the two would otherwise be indistinguishable.
func handleAssetChildren(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		assetID := r.PathValue("id")

		nodes, err := store.Children(r.Context(), pool, assetID)
		if err != nil {
			var notFound *store.AssetNotFoundError
			if errors.As(err, &notFound) {
				writeError(w, http.StatusNotFound, "asset_not_found", notFound.Error())
				return
			}
			slog.Error("assets: query children failed", "asset_id", assetID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error",
				"could not load children")
			return
		}
		writeJSON(w, http.StatusOK, itemsEnvelope[assetNodeResponse]{
			Items: toAssetNodeResponses(nodes),
		})
	}
}

// searchQueryParam and searchTypeParam name GET /api/assets/search's two
// query parameters — ticket 11.
const (
	searchQueryParam = "q"
	searchTypeParam  = "type"
)

// handleAssetSearch serves GET /api/assets/search?q=&type=: every Asset
// whose Asset ID or Asset Name contains q, case-insensitively, optionally
// narrowed to one Asset Type — ticket 11's answer to "find an Asset without
// knowing where it sits in the hierarchy". Returns the same
// assetNodeResponse shape /roots and /children return — identity, display
// fields, hasChildren, never the full Asset record — so a result renders
// and selects through the same tree-row component; selecting one loads its
// own detail via the existing GET /api/assets/{id} (ticket 10).
//
// A missing or empty q is a 400, not an empty result list. The alternative
// — treating no q as "match everything" — would turn this endpoint into an
// unfiltered, arbitrarily-ordered-by-relevance-to-nothing page of the whole
// register, which is not a search result by any reasonable reading of the
// ticket's acceptance criteria ("an asset data manager finds an Asset by
// typing part of its Asset ID or Name"): there is no fragment to match
// against, so there is nothing to search for. 400 says that plainly rather
// than silently returning up to searchResultLimit arbitrary rows. In
// practice the frontend never issues this request before the user has
// typed something, so this mainly protects a direct API caller.
//
// An unknown type is also a 400 with the same error envelope, per the
// ticket's contract — never an empty result set, which would be
// indistinguishable from "no Assets of a real, known type matched".
func handleAssetSearch(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get(searchQueryParam))
		if q == "" {
			writeError(w, http.StatusBadRequest, "missing_query",
				"q is required and must not be empty")
			return
		}

		assetType := r.URL.Query().Get(searchTypeParam)
		if assetType != "" && !domain.AssetType(assetType).IsKnown() {
			writeError(w, http.StatusBadRequest, "unknown_asset_type",
				fmt.Sprintf("unknown Asset Type %q", assetType))
			return
		}

		nodes, err := store.Search(r.Context(), pool, q, assetType)
		if err != nil {
			slog.Error("assets: search failed", "q", q, "type", assetType, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error",
				"could not search Assets")
			return
		}
		writeJSON(w, http.StatusOK, itemsEnvelope[assetNodeResponse]{
			Items: toAssetNodeResponses(nodes),
		})
	}
}

// commissionedDateLayout formats AssetDetail.CommissionedDate for the wire
// as a bare calendar date (no time-of-day, no offset) — the schema column
// is `date`, not `timestamptz`, so encoding it as a full RFC3339 instant
// would claim precision the data does not have.
const commissionedDateLayout = "2006-01-02"

// assetDetailResponse is one Asset's full detail (CONTEXT.md), ticket 10's
// GET /api/assets/{id}: every Attribute Field the tree's assetNodeResponse
// omits, plus descendantCounts. Pointer fields use `omitempty`, the same
// convention rejectionResponse.AssetID already established for a field
// that is legitimately absent on some rows — a Substation's parentAssetId,
// or an Attribute Field the CSV left blank.
type assetDetailResponse struct {
	AssetID           string  `json:"assetId"`
	AssetType         string  `json:"assetType"`
	AssetName         string  `json:"assetName"`
	OperationalStatus string  `json:"operationalStatus"`
	ParentAssetID     *string `json:"parentAssetId,omitempty"`

	VoltageKV        *float64 `json:"voltageKv,omitempty"`
	RatingKVA        *float64 `json:"ratingKva,omitempty"`
	Manufacturer     *string  `json:"manufacturer,omitempty"`
	Model            *string  `json:"model,omitempty"`
	SerialNumber     *string  `json:"serialNumber,omitempty"`
	CommissionedDate *string  `json:"commissionedDate,omitempty"`

	// DescendantCounts is never omitted, even for a leaf: it always has all
	// four non-Substation Asset Type keys (store.nonSubstationAssetTypes),
	// zeros included, per ticket 10's acceptance checklist. A leaf panel's
	// response therefore has the same shape as a substation's — the client
	// never has to special-case "no children" as "no counts field".
	DescendantCounts map[string]int `json:"descendantCounts"`
}

// toAssetDetailResponse converts store.AssetDetail to the wire shape,
// formatting CommissionedDate per commissionedDateLayout.
func toAssetDetailResponse(d store.AssetDetail) assetDetailResponse {
	var commissionedDate *string
	if d.CommissionedDate != nil {
		formatted := d.CommissionedDate.Format(commissionedDateLayout)
		commissionedDate = &formatted
	}

	return assetDetailResponse{
		AssetID:           d.AssetID,
		AssetType:         d.AssetType,
		AssetName:         d.AssetName,
		OperationalStatus: d.OperationalStatus,
		ParentAssetID:     d.ParentAssetID,
		VoltageKV:         d.VoltageKV,
		RatingKVA:         d.RatingKVA,
		Manufacturer:      d.Manufacturer,
		Model:             d.Model,
		SerialNumber:      d.SerialNumber,
		CommissionedDate:  commissionedDate,
		DescendantCounts:  d.DescendantCounts,
	}
}

// handleAssetDetail serves GET /api/assets/{id}: the full Asset
// (CONTEXT.md) plus descendantCounts, ticket 10. Counts arrive in this
// same response — computed per request by a recursive query scoped to
// this Asset's subtree (store.descendantCounts,
// docs/adr/0005-adjacency-list-for-the-hierarchy.md) — rather than from a
// separate call or a maintained counter column.
//
// Returns 404 with the standard error envelope when id does not exist,
// mirroring handleAssetChildren.
func handleAssetDetail(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		assetID := r.PathValue("id")

		detail, err := store.Detail(r.Context(), pool, assetID)
		if err != nil {
			var notFound *store.AssetNotFoundError
			if errors.As(err, &notFound) {
				writeError(w, http.StatusNotFound, "asset_not_found", notFound.Error())
				return
			}
			slog.Error("assets: query detail failed", "asset_id", assetID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error",
				"could not load asset")
			return
		}
		writeJSON(w, http.StatusOK, toAssetDetailResponse(detail))
	}
}

// handleAssetAncestors serves GET /api/assets/{id}/ancestors: the Asset's
// parent chain root-first, excluding the Asset itself.
//
// It exists so a client can expand the tree far enough to reveal a
// deep-linked or searched-for Asset (ticket 12). Without it the client
// would have to walk up one request at a time, not knowing how many levels
// were left, before it could draw the path to the selection.
//
// A Substation returns an empty list; an unknown Asset returns 404. Those
// are different answers and the store separates them deliberately —
// collapsing both to an empty list would render a stale link as a
// root-level Asset instead of a not-found.
func handleAssetAncestors(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		assetID := r.PathValue("id")

		nodes, err := store.Ancestors(r.Context(), pool, assetID)
		if err != nil {
			var notFound *store.AssetNotFoundError
			if errors.As(err, &notFound) {
				writeError(w, http.StatusNotFound, "asset_not_found", notFound.Error())
				return
			}
			slog.Error("assets: query ancestors failed", "asset_id", assetID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error",
				"could not load ancestors")
			return
		}
		writeJSON(w, http.StatusOK, itemsEnvelope[assetNodeResponse]{
			Items: toAssetNodeResponses(nodes),
		})
	}
}
