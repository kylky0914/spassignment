package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// errorEnvelope is the API's one error shape: a machine-readable code plus
// a human-readable message, per ticket 04. Later tickets slot new codes in
// (404 for an unknown asset, 413 for a Refused Import) without changing
// this shape.
type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeJSON encodes body as the JSON response, after writing status. Encode
// failures are logged, not returned — by the time encoding fails, the
// status line is already on the wire and there is nothing else to do.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("httpapi: write json response", "error", err)
	}
}

// writeError writes the one error envelope every endpoint uses.
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorEnvelope{Error: errorBody{Code: code, Message: message}})
}
