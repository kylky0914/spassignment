package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kylky0914/spassignment/api/internal/dbtest"
	"github.com/kylky0914/spassignment/api/internal/httpapi"
)

func TestHealthEndpoint_ReturnsOKAgainstLiveDatabase(t *testing.T) {
	pool := dbtest.Pool(t)

	server := httptest.NewServer(httpapi.NewRouter(pool, ""))
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}

	if body.Status != "ok" {
		t.Errorf("status field = %q, want %q", body.Status, "ok")
	}
}
