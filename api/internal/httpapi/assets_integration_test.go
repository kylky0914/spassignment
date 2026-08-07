// Seam 1 for ticket 09 (docs/adr/0006-lazy-tree-loading.md): the lazy tree
// explorer's read endpoints against a real, migrated PostgreSQL. Reuses the
// testServer helper from imports_integration_test.go — same package, same
// httptest.Server-around-a-real-pool pattern, same TRUNCATE-on-cleanup
// contract.
//
// Fixture rows are written with plain pool.Exec calls in parent-before-child
// order, not through POST /api/imports: these tests are about the read
// path, so they seed state the shortest way that still commits it, and
// parent-first order means the deferred composite FK is never even
// exercised here (that guarantee is pinned in migrations/assets_schema_test.go
// and store/import_test.go instead). Data must be committed rather than
// left in an open transaction, because the HTTP handlers read through pool,
// which may hand out a different connection than any transaction a test
// held open — an uncommitted row would simply not be visible to them.
package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// assetNodeBody mirrors httpapi's unexported assetNodeResponse for decoding
// test assertions.
type assetNodeBody struct {
	AssetID           string `json:"assetId"`
	AssetType         string `json:"assetType"`
	AssetName         string `json:"assetName"`
	OperationalStatus string `json:"operationalStatus"`
	HasChildren       bool   `json:"hasChildren"`
}

type assetNodeItemsBody struct {
	Items []assetNodeBody `json:"items"`
}

func insertAsset(t *testing.T, pool *pgxpool.Pool, assetID, parentAssetID, parentType, assetType, assetName string) {
	t.Helper()

	var parentIDArg, parentTypeArg any
	if parentAssetID != "" {
		parentIDArg = parentAssetID
		parentTypeArg = parentType
	}

	_, err := pool.Exec(context.Background(), `
		INSERT INTO assets (asset_id, parent_asset_id, parent_type, asset_type, asset_name, operational_status)
		VALUES ($1, $2, $3, $4, $5, 'IN_SERVICE')
	`, assetID, parentIDArg, parentTypeArg, assetType, assetName)
	if err != nil {
		t.Fatalf("seed insert asset %q: %v", assetID, err)
	}
}

func getJSON(t *testing.T, url string, out any) *http.Response {
	t.Helper()

	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("decode response body from %s: %v", url, err)
	}
	return resp
}

func TestAssetRoots_EmptyDatabase_ReturnsEmptyItemsNeverNull(t *testing.T) {
	server, _ := testServer(t)

	var body assetNodeItemsBody
	resp, err := http.Get(server.URL + "/api/assets/roots")
	if err != nil {
		t.Fatalf("GET /api/assets/roots: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	// Decode into a type whose Items field starts nil, so a `null` in the
	// wire body would leave it nil and a `[]` would leave it non-nil-empty
	// — this test is specifically about telling those two apart.
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Items == nil {
		t.Fatal("items decoded as null, want an empty array")
	}
	if len(body.Items) != 0 {
		t.Errorf("got %d items, want 0", len(body.Items))
	}
}

func TestAssetRoots_ReturnsOnlySubstationsOrderedByName(t *testing.T) {
	server, pool := testServer(t)

	// Inserted out of name order, to prove the ORDER BY does the work
	// rather than insertion order coincidentally matching.
	insertAsset(t, pool, "SS-BETA", "", "", "SUBSTATION", "Beta Substation")
	insertAsset(t, pool, "SS-AURORA", "", "", "SUBSTATION", "Aurora Substation")
	// A non-substation at top level (parent NULL would be illegal for it
	// anyway per the schema's CHECK) — give it a real substation parent so
	// this row is legal, and assert it is excluded from /roots.
	insertAsset(t, pool, "TX-001", "SS-AURORA", "SUBSTATION", "TRANSFORMER", "Aurora T1")

	var body assetNodeItemsBody
	resp := getJSON(t, server.URL+"/api/assets/roots", &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if len(body.Items) != 2 {
		t.Fatalf("got %d items, want 2 (only Substations): %+v", len(body.Items), body.Items)
	}
	if body.Items[0].AssetID != "SS-AURORA" || body.Items[1].AssetID != "SS-BETA" {
		t.Errorf("order = [%s, %s], want [SS-AURORA, SS-BETA] (name order)",
			body.Items[0].AssetID, body.Items[1].AssetID)
	}
	for _, item := range body.Items {
		if item.AssetType != "SUBSTATION" {
			t.Errorf("asset %s has type %q, want SUBSTATION only in /roots", item.AssetID, item.AssetType)
		}
	}
}

func TestAssetRoots_HasChildrenReflectsWhetherEquipmentExists(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-WITH-KIDS", "", "", "SUBSTATION", "Populated Substation")
	insertAsset(t, pool, "TX-001", "SS-WITH-KIDS", "SUBSTATION", "TRANSFORMER", "T1")
	insertAsset(t, pool, "SS-EMPTY", "", "", "SUBSTATION", "Empty Substation")

	var body assetNodeItemsBody
	getJSON(t, server.URL+"/api/assets/roots", &body)

	byID := make(map[string]assetNodeBody)
	for _, item := range body.Items {
		byID[item.AssetID] = item
	}

	if !byID["SS-WITH-KIDS"].HasChildren {
		t.Error("SS-WITH-KIDS.HasChildren = false, want true (it has a transformer)")
	}
	if byID["SS-EMPTY"].HasChildren {
		t.Error("SS-EMPTY.HasChildren = true, want false (it has no equipment)")
	}
}

func TestAssetChildren_ReturnsImmediateChildrenOnly_NotWholeSubtree(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "TX-001", "SS-001", "SUBSTATION", "TRANSFORMER", "Aurora T1")
	insertAsset(t, pool, "SWB-001", "SS-001", "SUBSTATION", "SWITCHBOARD", "Switchboard A")
	insertAsset(t, pool, "PNL-001", "SWB-001", "SWITCHBOARD", "SWITCHBOARD_PANEL", "Panel A1")

	var body assetNodeItemsBody
	resp := getJSON(t, server.URL+"/api/assets/SS-001/children", &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if len(body.Items) != 2 {
		t.Fatalf("got %d children of SS-001, want 2 (TX-001, SWB-001) — not the grandchild PNL-001: %+v",
			len(body.Items), body.Items)
	}

	byID := make(map[string]assetNodeBody)
	for _, item := range body.Items {
		byID[item.AssetID] = item
	}
	if _, ok := byID["PNL-001"]; ok {
		t.Error("PNL-001 (a grandchild) appeared in SS-001's immediate children")
	}
	if byID["TX-001"].HasChildren {
		t.Error("TX-001.HasChildren = true, want false — it is a leaf")
	}
	if !byID["SWB-001"].HasChildren {
		t.Error("SWB-001.HasChildren = false, want true — it parents PNL-001")
	}
}

func TestAssetChildren_LeafAsset_ReturnsEmptyItemsNot404(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "SWB-001", "SS-001", "SUBSTATION", "SWITCHBOARD", "Switchboard A")
	insertAsset(t, pool, "PNL-001", "SWB-001", "SWITCHBOARD", "SWITCHBOARD_PANEL", "Panel A1")

	var body assetNodeItemsBody
	resp := getJSON(t, server.URL+"/api/assets/PNL-001/children", &body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d — a leaf's children is an empty list, not an error", resp.StatusCode, http.StatusOK)
	}
	if body.Items == nil || len(body.Items) != 0 {
		t.Errorf("items = %+v, want a non-nil empty list", body.Items)
	}
}

func TestAssetChildren_UnknownAssetID_Returns404WithErrorEnvelope(t *testing.T) {
	server, _ := testServer(t)

	resp, err := http.Get(server.URL + "/api/assets/DOES-NOT-EXIST/children")
	if err != nil {
		t.Fatalf("GET /api/assets/DOES-NOT-EXIST/children: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}

	var body errorBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body.Error.Code != "asset_not_found" {
		t.Errorf("Error.Code = %q, want %q", body.Error.Code, "asset_not_found")
	}
	if body.Error.Message == "" {
		t.Error("Error.Message is empty, want a message naming the missing asset")
	}
}
