package httpapi_test

import (
	"context"
	"net/http"
	"testing"
)

func TestHandleReset_TruncatesEveryAsset(t *testing.T) {
	server, pool := testServer(t)

	// Seed one row through the real import path, so this exercises the same
	// table Reset must empty.
	csv := csvHeader + "\nSS-001,,SUBSTATION,Aurora Substation,IN_SERVICE,22,,,,SUB-1,15/2/09\n"
	resp := postCSV(t, server.URL, csv)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("setup import status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	resetResp, err := http.Post(server.URL+"/api/reset", "", nil)
	if err != nil {
		t.Fatalf("POST /api/reset: %v", err)
	}
	defer resetResp.Body.Close()
	if resetResp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resetResp.StatusCode, http.StatusOK)
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM assets").Scan(&count); err != nil {
		t.Fatalf("count assets: %v", err)
	}
	if count != 0 {
		t.Errorf("assets table has %d rows after reset, want 0", count)
	}
}
