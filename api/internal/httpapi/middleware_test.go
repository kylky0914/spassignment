package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWithCORS(t *testing.T) {
	tests := []struct {
		name           string
		allowedOrigin  string
		method         string
		wantStatus     int
		wantNextCalled bool
		wantOriginHdr  string
	}{
		{
			name:           "empty allowed origin sets no CORS headers and passes through",
			allowedOrigin:  "",
			method:         http.MethodGet,
			wantStatus:     http.StatusOK,
			wantNextCalled: true,
			wantOriginHdr:  "",
		},
		{
			name:           "configured origin is echoed on a normal request, which still reaches the handler",
			allowedOrigin:  "https://spassignment.pages.dev",
			method:         http.MethodGet,
			wantStatus:     http.StatusOK,
			wantNextCalled: true,
			wantOriginHdr:  "https://spassignment.pages.dev",
		},
		{
			name:           "configured origin short-circuits an OPTIONS preflight before the handler runs",
			allowedOrigin:  "https://spassignment.pages.dev",
			method:         http.MethodOptions,
			wantStatus:     http.StatusNoContent,
			wantNextCalled: false,
			wantOriginHdr:  "https://spassignment.pages.dev",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusOK)
			})

			handler := withCORS(tt.allowedOrigin)(next)

			req := httptest.NewRequest(tt.method, "/api/imports", nil)
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, req)

			resp := w.Result()
			if resp.StatusCode != tt.wantStatus {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if nextCalled != tt.wantNextCalled {
				t.Errorf("next called = %v, want %v", nextCalled, tt.wantNextCalled)
			}
			if got := resp.Header.Get("Access-Control-Allow-Origin"); got != tt.wantOriginHdr {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tt.wantOriginHdr)
			}
		})
	}
}
