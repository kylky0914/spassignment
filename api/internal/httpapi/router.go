// Package httpapi wires the API's HTTP surface using the standard library
// net/http ServeMux (Go 1.22+ method+wildcard patterns), per
// docs/adr — no chi, no gorilla, no gin. Named httpapi, never http, so it
// never shadows the standard library package.
package httpapi

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewRouter builds the API's top-level handler. pool backs the health
// check and, from ticket 04 onward, the Store module — a live
// *pgxpool.Pool so the health check reflects real connectivity and imports
// can open real transactions. Every route is wrapped in request logging
// and panic recovery, per ticket 04's logging decision. corsAllowedOrigin
// is the cloud deployment's single allowed cross-origin caller — see
// withCORS and docs/agents/cloud.md; empty under local Compose.
func NewRouter(pool *pgxpool.Pool, corsAllowedOrigin string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", handleHealth(pool))
	mux.HandleFunc("POST /api/imports", handleImports(pool))
	// Dev/demo convenience: truncates every Asset. See handleReset's own
	// doc comment for why this ships with no confirmation server-side.
	mux.HandleFunc("POST /api/reset", handleReset(pool))
	// Lazy tree explorer (ticket 09, docs/adr/0006): roots first paint,
	// then one node's children on expansion.
	mux.HandleFunc("GET /api/assets/roots", handleAssetRoots(pool))
	// Search (ticket 11): find an Asset by a fragment of its Asset ID or
	// Asset Name without knowing where it sits in the hierarchy.
	mux.HandleFunc("GET /api/assets/search", handleAssetSearch(pool))
	mux.HandleFunc("GET /api/assets/{id}/children", handleAssetChildren(pool))
	// Deep links (ticket 12): the parent chain of a selected Asset, so the
	// tree can expand to reveal it after a refresh or a pasted link.
	mux.HandleFunc("GET /api/assets/{id}/ancestors", handleAssetAncestors(pool))
	// Details panel (ticket 10): one Asset's full detail plus descendant
	// counts. Registered after the more specific patterns above —
	// net/http's ServeMux prefers the literal "roots"/"search" segments and
	// the longer "{id}/children" pattern over this bare wildcard for any
	// request any of them would also match, so there is no ambiguity
	// despite all four sharing the /api/assets/ prefix.
	mux.HandleFunc("GET /api/assets/{id}", handleAssetDetail(pool))
	return withPanicRecovery(withRequestLogging(withCORS(corsAllowedOrigin)(mux)))
}
