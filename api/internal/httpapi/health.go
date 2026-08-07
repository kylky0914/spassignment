package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
)

// pinger is the minimum a database handle must support to back the health
// check. *pgxpool.Pool satisfies it; defining the interface here — accept
// interfaces, return structs — keeps this package free of a pgx import in
// its exported surface and makes the handler testable without a live
// database.
type pinger interface {
	Ping(ctx context.Context) error
}

type healthResponse struct {
	Status string `json:"status"`
}

// handleHealth reports whether the database is reachable. A health check
// that only proves the process is alive is not worth having, so this pings
// db on every call: 200 {"status":"ok"} when reachable, 503 otherwise.
func handleHealth(db pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if err := db.Ping(r.Context()); err != nil {
			slog.Error("health check: database unreachable", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(healthResponse{Status: "unavailable"})
			return
		}

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(healthResponse{Status: "ok"})
	}
}
