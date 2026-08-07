// Package httpapi wires the API's HTTP surface using the standard library
// net/http ServeMux (Go 1.22+ method+wildcard patterns), per
// docs/adr — no chi, no gorilla, no gin. Named httpapi, never http, so it
// never shadows the standard library package.
package httpapi

import "net/http"

// NewRouter builds the API's top-level handler. db backs the health check
// today and, from ticket 02 onward, the domain queries — it must be a live
// *pgxpool.Pool (or anything satisfying pinger) so the health check reflects
// real connectivity.
func NewRouter(db pinger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", handleHealth(db))
	return mux
}
