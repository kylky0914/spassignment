// Seam 1 for ticket 11: GET /api/assets/search against a real, migrated
// PostgreSQL. Same testServer/insertAsset helpers as
// assets_integration_test.go (same package, same file) — search is a read
// path over rows seeded the same short way.
//
// Per the ticket's testing note, these are read-path tests and may roll
// back safely; they instead reuse testServer's existing TRUNCATE-on-cleanup
// contract for consistency with every other read-path test in this file,
// rather than introducing a second seeding convention just for this
// endpoint.
package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

// searchURL builds GET /api/assets/search?q=&type= against serverURL,
// omitting the type param entirely when assetType is empty rather than
// sending type= — an absent filter and an explicitly empty one are the same
// request as far as this endpoint's contract goes, but building the URL
// this way keeps the no-filter tests honest about what a caller with no
// opinion on type actually sends.
func searchURL(serverURL, q, assetType string) string {
	values := url.Values{}
	if q != "" {
		values.Set("q", q)
	}
	if assetType != "" {
		values.Set("type", assetType)
	}
	return serverURL + "/api/assets/search?" + values.Encode()
}

func TestAssetSearch_ExactAssetID_ReturnsThatAsset(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "TX-001", "SS-001", "SUBSTATION", "TRANSFORMER", "Aurora T1")

	var body assetNodeItemsBody
	resp := getJSON(t, searchURL(server.URL, "TX-001", ""), &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if len(body.Items) != 1 {
		t.Fatalf("got %d items, want 1: %+v", len(body.Items), body.Items)
	}
	if body.Items[0].AssetID != "TX-001" {
		t.Errorf("AssetID = %q, want TX-001", body.Items[0].AssetID)
	}
}

func TestAssetSearch_PartialAssetID_ReturnsEveryMatch(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "TX-001", "SS-001", "SUBSTATION", "TRANSFORMER", "Aurora T1")
	insertAsset(t, pool, "TX-002", "SS-001", "SUBSTATION", "TRANSFORMER", "Aurora T2")
	insertAsset(t, pool, "SWB-001", "SS-001", "SUBSTATION", "SWITCHBOARD", "Switchboard A")

	var body assetNodeItemsBody
	resp := getJSON(t, searchURL(server.URL, "TX-00", ""), &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if len(body.Items) != 2 {
		t.Fatalf("got %d items, want 2 (TX-001, TX-002): %+v", len(body.Items), body.Items)
	}
	gotIDs := map[string]bool{}
	for _, item := range body.Items {
		gotIDs[item.AssetID] = true
	}
	if !gotIDs["TX-001"] || !gotIDs["TX-002"] {
		t.Errorf("items = %+v, want TX-001 and TX-002, not SWB-001", body.Items)
	}
}

func TestAssetSearch_PartialAssetName_ReturnsEveryMatch(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "TX-001", "SS-001", "SUBSTATION", "TRANSFORMER", "Aurora Transformer One")
	insertAsset(t, pool, "TX-002", "SS-001", "SUBSTATION", "TRANSFORMER", "Beta Transformer Two")

	var body assetNodeItemsBody
	resp := getJSON(t, searchURL(server.URL, "Transformer", ""), &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if len(body.Items) != 2 {
		t.Fatalf("got %d items, want 2 (both transformers by name fragment): %+v", len(body.Items), body.Items)
	}
}

// TestAssetSearch_MixedCaseQuery_MatchesDifferentlyCasedRow is the
// case-insensitivity proof the ticket calls for specifically: the seeded
// row is stored with its own natural capitalisation, and the query casing
// deliberately does not match it in either direction, so a plain (not
// case-folded) comparison would fail this test even though a
// lowercase-only query happening to match would not.
func TestAssetSearch_MixedCaseQuery_MatchesDifferentlyCasedRow(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "TX-AbCdEf", "SS-001", "SUBSTATION", "TRANSFORMER", "AURORA Transformer")

	var body assetNodeItemsBody
	// Query casing is the inverse of the stored value's casing in both
	// fields: "abcdef" against "AbCdEf" in the id, "aurora" against
	// "AURORA" in the name.
	resp := getJSON(t, searchURL(server.URL, "abcdef", ""), &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if len(body.Items) != 1 || body.Items[0].AssetID != "TX-AbCdEf" {
		t.Fatalf("mixed-case id query: items = %+v, want exactly TX-AbCdEf", body.Items)
	}

	var nameBody assetNodeItemsBody
	resp2 := getJSON(t, searchURL(server.URL, "aurora transformer", ""), &nameBody)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp2.StatusCode, http.StatusOK)
	}
	if len(nameBody.Items) != 1 || nameBody.Items[0].AssetID != "TX-AbCdEf" {
		t.Fatalf("mixed-case name query: items = %+v, want exactly TX-AbCdEf", nameBody.Items)
	}
}

func TestAssetSearch_TypeFilter_NarrowsResults(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "TX-001", "SS-001", "SUBSTATION", "TRANSFORMER", "Aurora Unit")
	insertAsset(t, pool, "SWB-001", "SS-001", "SUBSTATION", "SWITCHBOARD", "Aurora Unit")

	// Without a filter, the common name fragment "Aurora Unit" returns both.
	var unfiltered assetNodeItemsBody
	getJSON(t, searchURL(server.URL, "Aurora Unit", ""), &unfiltered)
	if len(unfiltered.Items) != 2 {
		t.Fatalf("unfiltered got %d items, want 2: %+v", len(unfiltered.Items), unfiltered.Items)
	}

	// The type filter narrows it to just the transformer, so a common
	// fragment does not bury the wanted result.
	var filtered assetNodeItemsBody
	resp := getJSON(t, searchURL(server.URL, "Aurora Unit", "TRANSFORMER"), &filtered)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if len(filtered.Items) != 1 || filtered.Items[0].AssetID != "TX-001" {
		t.Fatalf("filtered items = %+v, want exactly TX-001", filtered.Items)
	}
}

func TestAssetSearch_UnknownType_Returns400WithErrorEnvelope(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")

	resp, err := http.Get(searchURL(server.URL, "Aurora", "GENERATOR"))
	if err != nil {
		t.Fatalf("GET search with unknown type: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d — an unknown type must be a 400, not an empty result set", resp.StatusCode, http.StatusBadRequest)
	}

	var body errorBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body.Error.Code != "unknown_asset_type" {
		t.Errorf("Error.Code = %q, want %q", body.Error.Code, "unknown_asset_type")
	}
	if body.Error.Message == "" {
		t.Error("Error.Message is empty, want a message naming the unknown type")
	}
}

func TestAssetSearch_MissingQuery_Returns400WithErrorEnvelope(t *testing.T) {
	server, _ := testServer(t)

	resp, err := http.Get(server.URL + "/api/assets/search")
	if err != nil {
		t.Fatalf("GET /api/assets/search with no q: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d — a missing q is a 400, not an empty result set (see ticket report)", resp.StatusCode, http.StatusBadRequest)
	}

	var body errorBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body.Error.Code != "missing_query" {
		t.Errorf("Error.Code = %q, want %q", body.Error.Code, "missing_query")
	}
}

func TestAssetSearch_EmptyQuery_Returns400WithErrorEnvelope(t *testing.T) {
	server, _ := testServer(t)

	resp, err := http.Get(searchURL(server.URL, "", ""))
	if err != nil {
		t.Fatalf("GET /api/assets/search?q=: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestAssetSearch_NoMatch_ReturnsEmptyItemsNeverNull(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")

	var body assetNodeItemsBody
	resp := getJSON(t, searchURL(server.URL, "no-such-fragment-anywhere", ""), &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d — no match is a normal empty result, not an error", resp.StatusCode, http.StatusOK)
	}
	if body.Items == nil {
		t.Fatal("items decoded as null, want an empty array")
	}
	if len(body.Items) != 0 {
		t.Errorf("got %d items, want 0", len(body.Items))
	}
}

// TestAssetSearch_LimitCapsResults imports more matching rows than
// searchResultLimit (50, store/assets.go) and asserts the response is
// capped rather than returning every match — the ticket's "LIMIT actually
// caps results" requirement, proven by count rather than by inspecting the
// query plan.
func TestAssetSearch_LimitCapsResults(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")

	const seeded = 60 // > searchResultLimit (50)
	for i := 0; i < seeded; i++ {
		assetID := fmt.Sprintf("TX-CAP-%03d", i)
		insertAsset(t, pool, assetID, "SS-001", "SUBSTATION", "TRANSFORMER", "Capacity Test Unit")
	}

	var body assetNodeItemsBody
	resp := getJSON(t, searchURL(server.URL, "Capacity Test Unit", ""), &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if len(body.Items) != 50 {
		t.Fatalf("got %d items for %d matching rows, want exactly 50 (searchResultLimit) — the LIMIT did not cap the response", len(body.Items), seeded)
	}
}
