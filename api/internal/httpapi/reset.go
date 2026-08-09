package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kylky0914/spassignment/api/internal/store"
)

// resetResponse confirms the reset happened. apiFetch (web/src/api/client.ts)
// always parses a JSON body, so this returns one even though there is
// nothing else meaningful to report.
type resetResponse struct {
	Reset bool `json:"reset"`
}

// handleReset serves POST /api/reset: truncates every Asset. A dev/demo
// convenience with no confirmation of its own — the frontend's
// window.confirm is the only guard, and, per KNOWN_LIMITATIONS.md, there is
// no authentication in front of this endpoint at all.
func handleReset(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := store.Reset(r.Context(), pool); err != nil {
			slog.Error("reset: truncate failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "could not reset the register")
			return
		}
		writeJSON(w, http.StatusOK, resetResponse{Reset: true})
	}
}
