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
	"time"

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

// fullAssetFixture seeds a row with every Attribute Field set — insertAsset
// above only sets the fields the tree explorer's tests care about, but
// ticket 10's detail endpoint reports the rest (voltage_kv, rating_kva,
// manufacturer, model, serial_number, commissioned_date), so those tests
// need a row that actually has them.
type fullAssetFixture struct {
	AssetID           string
	ParentAssetID     string
	ParentType        string
	AssetType         string
	AssetName         string
	OperationalStatus string
	VoltageKV         *float64
	RatingKVA         *float64
	Manufacturer      *string
	Model             *string
	SerialNumber      *string
	CommissionedDate  *time.Time
}

func insertFullAsset(t *testing.T, pool *pgxpool.Pool, f fullAssetFixture) {
	t.Helper()

	var parentIDArg, parentTypeArg any
	if f.ParentAssetID != "" {
		parentIDArg = f.ParentAssetID
		parentTypeArg = f.ParentType
	}
	status := f.OperationalStatus
	if status == "" {
		status = "IN_SERVICE"
	}

	_, err := pool.Exec(context.Background(), `
		INSERT INTO assets (
			asset_id, parent_asset_id, parent_type, asset_type, asset_name, operational_status,
			voltage_kv, rating_kva, manufacturer, model, serial_number, commissioned_date
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`, f.AssetID, parentIDArg, parentTypeArg, f.AssetType, f.AssetName, status,
		f.VoltageKV, f.RatingKVA, f.Manufacturer, f.Model, f.SerialNumber, f.CommissionedDate)
	if err != nil {
		t.Fatalf("seed insert full asset %q: %v", f.AssetID, err)
	}
}

func strPtr(s string) *string       { return &s }
func float64Ptr(f float64) *float64 { return &f }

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

// assetDetailBody mirrors httpapi's unexported assetDetailResponse
// (ticket 10) for decoding test assertions.
type assetDetailBody struct {
	AssetID           string  `json:"assetId"`
	AssetType         string  `json:"assetType"`
	AssetName         string  `json:"assetName"`
	OperationalStatus string  `json:"operationalStatus"`
	ParentAssetID     *string `json:"parentAssetId"`

	VoltageKV        *float64 `json:"voltageKv"`
	RatingKVA        *float64 `json:"ratingKva"`
	Manufacturer     *string  `json:"manufacturer"`
	Model            *string  `json:"model"`
	SerialNumber     *string  `json:"serialNumber"`
	CommissionedDate *string  `json:"commissionedDate"`

	DescendantCounts map[string]int `json:"descendantCounts"`
}

// wantFourNonSubstationKeysZeroExceptGiven asserts DescendantCounts has
// exactly the four non-Substation Asset Types as keys — SUBSTATION never
// among them — with the values in want and every other key at zero. It is
// the one assertion shared by every descendant-count test below, since the
// "all four types present, zeros included, SUBSTATION absent" shape is the
// same claim regardless of which Asset the counts are about.
func wantFourNonSubstationKeysZeroExceptGiven(t *testing.T, counts map[string]int, want map[string]int) {
	t.Helper()

	allTypes := []string{"TRANSFORMER", "LV_BOARD", "SWITCHBOARD", "SWITCHBOARD_PANEL"}

	if len(counts) != len(allTypes) {
		t.Errorf("descendantCounts has %d keys, want %d: %+v", len(counts), len(allTypes), counts)
	}
	if _, ok := counts["SUBSTATION"]; ok {
		t.Errorf("descendantCounts contains SUBSTATION = %d, want it absent — a Substation can never be a descendant", counts["SUBSTATION"])
	}
	for _, assetType := range allTypes {
		gotCount, present := counts[assetType]
		if !present {
			t.Errorf("descendantCounts is missing key %q, want it present even at zero", assetType)
			continue
		}
		wantCount := want[assetType] // zero value if not specified in want
		if gotCount != wantCount {
			t.Errorf("descendantCounts[%q] = %d, want %d", assetType, gotCount, wantCount)
		}
	}
}

func TestAssetDetail_ReturnsFullDetailsIncludingAttributeFieldsTheTreeOmits(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	commissioned := time.Date(2010, time.March, 12, 0, 0, 0, 0, time.UTC)
	insertFullAsset(t, pool, fullAssetFixture{
		AssetID:           "TX-001-1",
		ParentAssetID:     "SS-001",
		ParentType:        "SUBSTATION",
		AssetType:         "TRANSFORMER",
		AssetName:         "Aurora Transformer T1",
		OperationalStatus: "MAINTENANCE",
		VoltageKV:         float64Ptr(22),
		RatingKVA:         float64Ptr(2000),
		Manufacturer:      strPtr("Arcwell Industries"),
		Model:             strPtr("TXR-2000"),
		SerialNumber:      strPtr("TX00101A"),
		CommissionedDate:  &commissioned,
	})

	var body assetDetailBody
	resp := getJSON(t, server.URL+"/api/assets/TX-001-1", &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if body.AssetID != "TX-001-1" || body.AssetType != "TRANSFORMER" ||
		body.AssetName != "Aurora Transformer T1" || body.OperationalStatus != "MAINTENANCE" {
		t.Errorf("identity/display fields = %+v, want the seeded TX-001-1 values", body)
	}
	if body.ParentAssetID == nil || *body.ParentAssetID != "SS-001" {
		t.Errorf("ParentAssetID = %v, want SS-001", body.ParentAssetID)
	}

	// The fields AssetNode (the tree's shape) omits entirely — this is
	// what distinguishes the detail endpoint from the tree endpoints.
	if body.VoltageKV == nil || *body.VoltageKV != 22 {
		t.Errorf("VoltageKV = %v, want 22", body.VoltageKV)
	}
	if body.RatingKVA == nil || *body.RatingKVA != 2000 {
		t.Errorf("RatingKVA = %v, want 2000", body.RatingKVA)
	}
	if body.Manufacturer == nil || *body.Manufacturer != "Arcwell Industries" {
		t.Errorf("Manufacturer = %v, want Arcwell Industries", body.Manufacturer)
	}
	if body.Model == nil || *body.Model != "TXR-2000" {
		t.Errorf("Model = %v, want TXR-2000", body.Model)
	}
	if body.SerialNumber == nil || *body.SerialNumber != "TX00101A" {
		t.Errorf("SerialNumber = %v, want TX00101A", body.SerialNumber)
	}
	if body.CommissionedDate == nil || *body.CommissionedDate != "2010-03-12" {
		t.Errorf("CommissionedDate = %v, want 2010-03-12", body.CommissionedDate)
	}

	// TX-001-1 is a leaf: counts arrive with the details in this one
	// response and are all zero.
	wantFourNonSubstationKeysZeroExceptGiven(t, body.DescendantCounts, nil)
}

// TestAssetDetail_SubstationDescendantCounts_AreDeepNotJustImmediateChildren
// is the test this ticket calls out by name: a naive
// `count(*) WHERE parent_asset_id = $1` would see SS-001's two immediate
// children (TX-001-1 and SWB-001-1) and report zero panels, since every
// panel here is a grandchild reached through SWB-001-1. Only a recursive
// walk sees all three panels — proving the query is WITH RECURSIVE and not
// a one-hop COUNT is exactly what this test's SWITCHBOARD_PANEL assertion
// demonstrates.
func TestAssetDetail_SubstationDescendantCounts_AreDeepNotJustImmediateChildren(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "TX-001-1", "SS-001", "SUBSTATION", "TRANSFORMER", "Aurora T1")
	insertAsset(t, pool, "SWB-001-1", "SS-001", "SUBSTATION", "SWITCHBOARD", "Switchboard A")
	insertAsset(t, pool, "PNL-001-1-01", "SWB-001-1", "SWITCHBOARD", "SWITCHBOARD_PANEL", "Panel A1")
	insertAsset(t, pool, "PNL-001-1-02", "SWB-001-1", "SWITCHBOARD", "SWITCHBOARD_PANEL", "Panel A2")
	insertAsset(t, pool, "PNL-001-1-03", "SWB-001-1", "SWITCHBOARD", "SWITCHBOARD_PANEL", "Panel A3")

	var body assetDetailBody
	resp := getJSON(t, server.URL+"/api/assets/SS-001", &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	wantFourNonSubstationKeysZeroExceptGiven(t, body.DescendantCounts, map[string]int{
		"TRANSFORMER":       1,
		"SWITCHBOARD":       1,
		"SWITCHBOARD_PANEL": 3, // two levels down — the point of this test
	})
}

// TestAssetDetail_SwitchboardReportsItsPanels covers the ticket's other
// named case: "a switchboard reports its panels" — descendant counts are
// not Substation-only, a mid-level Asset gets them too.
func TestAssetDetail_SwitchboardReportsItsPanels(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "SWB-001-1", "SS-001", "SUBSTATION", "SWITCHBOARD", "Switchboard A")
	insertAsset(t, pool, "PNL-001-1-01", "SWB-001-1", "SWITCHBOARD", "SWITCHBOARD_PANEL", "Panel A1")
	insertAsset(t, pool, "PNL-001-1-02", "SWB-001-1", "SWITCHBOARD", "SWITCHBOARD_PANEL", "Panel A2")

	var body assetDetailBody
	resp := getJSON(t, server.URL+"/api/assets/SWB-001-1", &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	wantFourNonSubstationKeysZeroExceptGiven(t, body.DescendantCounts, map[string]int{
		"SWITCHBOARD_PANEL": 2,
	})
}

// TestAssetDetail_LeafPanel_ReportsAllFourTypesAsZero is the ticket's third
// named case: "a panel reports zeros" — not an omitted counts field, not a
// missing type key, actual zeros for all four.
func TestAssetDetail_LeafPanel_ReportsAllFourTypesAsZero(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")
	insertAsset(t, pool, "SWB-001-1", "SS-001", "SUBSTATION", "SWITCHBOARD", "Switchboard A")
	insertAsset(t, pool, "PNL-001-1-01", "SWB-001-1", "SWITCHBOARD", "SWITCHBOARD_PANEL", "Panel A1")

	var body assetDetailBody
	resp := getJSON(t, server.URL+"/api/assets/PNL-001-1-01", &body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	wantFourNonSubstationKeysZeroExceptGiven(t, body.DescendantCounts, nil)
}

func TestAssetDetail_UnknownAssetID_Returns404WithErrorEnvelope(t *testing.T) {
	server, _ := testServer(t)

	resp, err := http.Get(server.URL + "/api/assets/DOES-NOT-EXIST")
	if err != nil {
		t.Fatalf("GET /api/assets/DOES-NOT-EXIST: %v", err)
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

// TestAssetDetail_RootSubstation_ParentAssetIDIsAbsent confirms a
// Substation's parentAssetId is omitted, per CONTEXT.md: "the only Asset
// Type with no parent" — the JSON should not carry a stray null where the
// tree's own hierarchy already tells the client this is a root.
func TestAssetDetail_RootSubstation_ParentAssetIDIsAbsent(t *testing.T) {
	server, pool := testServer(t)

	insertAsset(t, pool, "SS-001", "", "", "SUBSTATION", "Aurora Substation")

	resp, err := http.Get(server.URL + "/api/assets/SS-001")
	if err != nil {
		t.Fatalf("GET /api/assets/SS-001: %v", err)
	}
	defer resp.Body.Close()

	raw, err := decodeRawJSONObject(t, resp)
	if err != nil {
		t.Fatalf("decode raw response: %v", err)
	}
	if _, present := raw["parentAssetId"]; present {
		t.Errorf("response has a parentAssetId key for a Substation, want it omitted entirely: %v", raw["parentAssetId"])
	}
}

func decodeRawJSONObject(t *testing.T, resp *http.Response) (map[string]any, error) {
	t.Helper()
	var raw map[string]any
	err := json.NewDecoder(resp.Body).Decode(&raw)
	return raw, err
}
