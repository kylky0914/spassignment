// Seam 1: the HTTP API against a real, migrated PostgreSQL. Per ticket 04
// this is the primary test seam for the import path — it exercises
// decoding, validation, the transaction boundary, the SQL and the schema in
// one pass, and the assertion target *is* the requirement.
//
// Per docs/adr/0009-local-container-topology.md, these tests commit and
// then TRUNCATE rather than wrapping in a rolled-back transaction: the
// composite foreign key is DEFERRABLE INITIALLY DEFERRED, so its check
// fires at COMMIT, and a rollback-per-test suite would never reach it.
//
// Tests here are deliberately run against small, hand-written CLEAN CSV
// fixtures, not the supplied grid_assets.csv — with only ticket 04's
// required-field validation, that fixture's planted malformed rows reach
// PostgreSQL and fail the schema's CHECK/foreign-key constraints, which is
// expected at this stage (tickets 05/06 add the Go-side rules that catch
// them first) but makes it useless as a fixture for a test that expects a
// commit.
package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kylky0914/spassignment/api/internal/dbtest"
	"github.com/kylky0914/spassignment/api/internal/httpapi"
	"github.com/kylky0914/spassignment/api/internal/importcsv"
	"github.com/kylky0914/spassignment/api/internal/migrations"
)

const csvHeader = "asset_id,parent_asset_id,asset_type,asset_name,operational_status,voltage_kv,rating_kva,manufacturer,model,serial_number,commissioned_date"

// rejectionBody mirrors httpapi's unexported rejectionResponse for
// decoding test assertions.
type rejectionBody struct {
	Line    int               `json:"line"`
	AssetID string            `json:"assetId"`
	Raw     map[string]string `json:"raw"`
	Message string            `json:"message"`
	Kind    string            `json:"kind"`
}

// importBody mirrors httpapi's unexported importResponse.
type importBody struct {
	ImportID      string `json:"importId"`
	TotalRows     int    `json:"totalRows"`
	ImportedCount int    `json:"importedCount"`
	RejectedCount int    `json:"rejectedCount"`

	InsertedCount  int `json:"insertedCount"`
	UpdatedCount   int `json:"updatedCount"`
	UnchangedCount int `json:"unchangedCount"`

	DirectRejectedCount  int  `json:"directRejectedCount"`
	CascadeRejectedCount int  `json:"cascadeRejectedCount"`
	Committed            bool `json:"committed"`

	Message    string `json:"message"`
	Rejections struct {
		Items []rejectionBody `json:"items"`
	} `json:"rejections"`
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func testServer(t *testing.T) (*httptest.Server, *pgxpool.Pool) {
	t.Helper()

	databaseURL := dbtest.RequireDatabaseURL(t)
	if err := migrations.Up(databaseURL); err != nil {
		t.Fatalf("migrations.Up(): %v", err)
	}
	pool := dbtest.Pool(t)

	server := httptest.NewServer(httpapi.NewRouter(pool, ""))
	t.Cleanup(server.Close)

	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "TRUNCATE assets"); err != nil {
			t.Errorf("cleanup TRUNCATE assets: %v", err)
		}
	})

	return server, pool
}

// postCSV uploads csvContent as a multipart/form-data request to
// POST /api/imports, mirroring the frontend's <input type="file"> +
// FormData upload.
func postCSV(t *testing.T, serverURL, csvContent string) *http.Response {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "assets.csv")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write([]byte(csvContent)); err != nil {
		t.Fatalf("write csv content: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, serverURL+"/api/imports", &body)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/imports: %v", err)
	}
	return resp
}

func decodeImportBody(t *testing.T, resp *http.Response) importBody {
	t.Helper()
	defer resp.Body.Close()
	var body importBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	return body
}

func decodeErrorBody(t *testing.T, resp *http.Response) errorBody {
	t.Helper()
	defer resp.Body.Close()
	var body errorBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	return body
}

func TestHandleImports_CleanFile_ImportsAllRowsAndCommits(t *testing.T) {
	server, pool := testServer(t)

	// Child (TX-001) before its parent (SS-001) in the file — proves order
	// independence works even with only ticket 04's write mechanism.
	csv := csvHeader + "\n" +
		"TX-001,SS-001,TRANSFORMER,Aurora Transformer T1,IN_SERVICE,22,2000,Arcwell Industries,TXR-2000,TX00101A,12/3/10\n" +
		"SS-001,,SUBSTATION,Aurora Substation (North),IN_SERVICE,22,,,,SUB-7001,15/2/09\n"

	resp := postCSV(t, server.URL, csv)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	body := decodeImportBody(t, resp)

	if body.TotalRows != 2 {
		t.Errorf("TotalRows = %d, want 2", body.TotalRows)
	}
	if body.ImportedCount != 2 {
		t.Errorf("ImportedCount = %d, want 2", body.ImportedCount)
	}
	if body.RejectedCount != 0 {
		t.Errorf("RejectedCount = %d, want 0", body.RejectedCount)
	}
	if !body.Committed {
		t.Error("Committed = false, want true")
	}
	if body.ImportID == "" {
		t.Error("ImportID is empty, want a non-empty import identifier")
	}

	var count int
	err := pool.QueryRow(context.Background(), "SELECT count(*) FROM assets").Scan(&count)
	if err != nil {
		t.Fatalf("verify rows persisted: %v", err)
	}
	if count != 2 {
		t.Errorf("assets table has %d rows, want 2", count)
	}

	var parentType string
	err = pool.QueryRow(context.Background(),
		"SELECT parent_type FROM assets WHERE asset_id = 'TX-001'").Scan(&parentType)
	if err != nil {
		t.Fatalf("query TX-001: %v", err)
	}
	if parentType != "SUBSTATION" {
		t.Errorf("TX-001.parent_type = %q, want %q", parentType, "SUBSTATION")
	}
}

func TestHandleImports_MissingRequiredField_RejectsRowButImportsTheRest(t *testing.T) {
	server, pool := testServer(t)

	csv := csvHeader + "\n" +
		"SS-001,,SUBSTATION,Aurora Substation,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		",,SUBSTATION,Missing Asset ID,IN_SERVICE,22,,,,SUB-2,15/2/09\n" +
		"SS-003,,SUBSTATION,,IN_SERVICE,22,,,,SUB-3,15/2/09\n"

	resp := postCSV(t, server.URL, csv)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	body := decodeImportBody(t, resp)

	if body.TotalRows != 3 {
		t.Errorf("TotalRows = %d, want 3", body.TotalRows)
	}
	if body.ImportedCount != 1 {
		t.Errorf("ImportedCount = %d, want 1", body.ImportedCount)
	}
	if body.RejectedCount != 2 {
		t.Errorf("RejectedCount = %d, want 2", body.RejectedCount)
	}
	if !body.Committed {
		t.Error("Committed = false, want true")
	}
	if len(body.Rejections.Items) != 2 {
		t.Fatalf("got %d rejection items, want 2", len(body.Rejections.Items))
	}

	blankID := body.Rejections.Items[0]
	if blankID.Line != 3 {
		t.Errorf("first rejection Line = %d, want 3", blankID.Line)
	}
	if blankID.AssetID != "" {
		t.Errorf("first rejection AssetID = %q, want empty", blankID.AssetID)
	}
	if !strings.Contains(blankID.Message, "asset_id is required") {
		t.Errorf("first rejection Message = %q, want it to mention asset_id", blankID.Message)
	}
	if blankID.Raw["asset_name"] != "Missing Asset ID" {
		t.Errorf(`first rejection Raw["asset_name"] = %q, want %q`, blankID.Raw["asset_name"], "Missing Asset ID")
	}

	blankName := body.Rejections.Items[1]
	if blankName.AssetID != "SS-003" {
		t.Errorf("second rejection AssetID = %q, want %q", blankName.AssetID, "SS-003")
	}
	if !strings.Contains(blankName.Message, "asset_name is required") {
		t.Errorf("second rejection Message = %q, want it to mention asset_name", blankName.Message)
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM assets").Scan(&count); err != nil {
		t.Fatalf("verify rows persisted: %v", err)
	}
	if count != 1 {
		t.Errorf("assets table has %d rows, want 1", count)
	}
}

func TestHandleImports_InvalidDate_RejectsRowQuotingValue(t *testing.T) {
	server, _ := testServer(t)

	csv := csvHeader + "\n" +
		"SS-001,,SUBSTATION,Aurora Substation,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		"TX-001,SS-001,TRANSFORMER,Bad Date Transformer,IN_SERVICE,22,1000,,,TX-1,2026-13-41\n"

	resp := postCSV(t, server.URL, csv)
	body := decodeImportBody(t, resp)

	if body.RejectedCount != 1 {
		t.Fatalf("RejectedCount = %d, want 1", body.RejectedCount)
	}
	rej := body.Rejections.Items[0]
	if rej.AssetID != "TX-001" {
		t.Errorf("AssetID = %q, want %q", rej.AssetID, "TX-001")
	}
	if !strings.Contains(rej.Message, `"2026-13-41"`) {
		t.Errorf("Message = %q, want it to quote the offending value", rej.Message)
	}
}

// TestHandleImports_BadRowIsRejectedInGoAndTheGoodRowStillCommits pins
// ADR-0001's partial Import at the HTTP seam: a row breaking a §4.1 rule is
// Rejected by the Go validator and the rest of the upload still lands.
//
// This test previously asserted the opposite — that an unknown
// operational_status reached PostgreSQL, tripped assets_operational_status_check
// and rolled the whole upload back. That was true when ticket 04 validated
// required fields only. Ticket 05 moved the status rule into Go, so the row
// no longer reaches the database at all, which is the intended design:
// docs/adr/0003 makes the schema a backstop, not the primary check.
//
// The whole-transaction guarantee it used to cover has NOT been dropped. It
// lives at the store seam instead, in
// TestImport_ConstraintViolation_RollsBackTheWholeTransaction, which calls
// store.Import directly with a row the validator would never pass. That is
// the seam where it stays reachable: as the Go validator approaches the
// schema's own rules, the set of rows that pass Go and fail PostgreSQL
// shrinks toward empty by construction, so an HTTP-level test of it would
// have to be rewritten every time a rule moved into Go.
func TestHandleImports_BadRowIsRejectedInGoAndTheGoodRowStillCommits(t *testing.T) {
	server, pool := testServer(t)

	csv := csvHeader + "\n" +
		"SS-GOOD,,SUBSTATION,Good Substation,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		"SS-BAD,,SUBSTATION,Bad Status Substation,BROKEN,22,,,,SUB-2,15/2/09\n"

	resp := postCSV(t, server.URL, csv)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	body := decodeImportBody(t, resp)

	if !body.Committed {
		t.Error("Committed = false, want true — the Accepted Set should have landed")
	}
	if body.ImportedCount != 1 {
		t.Errorf("ImportedCount = %d, want 1", body.ImportedCount)
	}
	if body.RejectedCount != 1 {
		t.Fatalf("RejectedCount = %d, want 1", body.RejectedCount)
	}

	rej := body.Rejections.Items[0]
	if rej.AssetID != "SS-BAD" {
		t.Errorf("AssetID = %q, want %q", rej.AssetID, "SS-BAD")
	}
	if !strings.Contains(rej.Message, `"BROKEN"`) {
		t.Errorf("Message = %q, want it to quote the submitted value", rej.Message)
	}
	// Everything ticket 05 produces broke a rule on its own terms.
	if rej.Kind != "direct" {
		t.Errorf("Kind = %q, want %q", rej.Kind, "direct")
	}

	var landed string
	if err := pool.QueryRow(context.Background(),
		"SELECT string_agg(asset_id, ',' ORDER BY asset_id) FROM assets").Scan(&landed); err != nil {
		t.Fatalf("verify partial import: %v", err)
	}
	if landed != "SS-GOOD" {
		t.Errorf("assets contains %q, want only SS-GOOD", landed)
	}
}

func TestHandleImports_ReUpload_UpdatesAttributeFieldsOnly(t *testing.T) {
	server, pool := testServer(t)

	firstCSV := csvHeader + "\nSS-001,,SUBSTATION,Original Name,IN_SERVICE,22,,,,SUB-1,15/2/09\n"
	resp := postCSV(t, server.URL, firstCSV)
	firstResult := decodeImportBody(t, resp)
	if !firstResult.Committed || firstResult.ImportedCount != 1 {
		t.Fatalf("first upload result = %+v, want Committed=true ImportedCount=1", firstResult)
	}
	if firstResult.InsertedCount != 1 || firstResult.UpdatedCount != 0 || firstResult.UnchangedCount != 0 {
		t.Errorf("first upload outcome = inserted=%d updated=%d unchanged=%d, want 1/0/0",
			firstResult.InsertedCount, firstResult.UpdatedCount, firstResult.UnchangedCount)
	}

	secondCSV := csvHeader + "\nSS-001,,SUBSTATION,Renamed,MAINTENANCE,22,,,,SUB-1,15/2/09\n"
	resp = postCSV(t, server.URL, secondCSV)
	secondResult := decodeImportBody(t, resp)
	if !secondResult.Committed || secondResult.ImportedCount != 1 {
		t.Fatalf("second upload result = %+v, want Committed=true ImportedCount=1", secondResult)
	}
	if secondResult.InsertedCount != 0 || secondResult.UpdatedCount != 1 || secondResult.UnchangedCount != 0 {
		t.Errorf("second upload outcome = inserted=%d updated=%d unchanged=%d, want 0/1/0",
			secondResult.InsertedCount, secondResult.UpdatedCount, secondResult.UnchangedCount)
	}

	var name, status string
	err := pool.QueryRow(context.Background(),
		"SELECT asset_name, operational_status FROM assets WHERE asset_id = 'SS-001'").Scan(&name, &status)
	if err != nil {
		t.Fatalf("query SS-001: %v", err)
	}
	if name != "Renamed" {
		t.Errorf("asset_name = %q, want %q", name, "Renamed")
	}
	if status != "MAINTENANCE" {
		t.Errorf("operational_status = %q, want %q", status, "MAINTENANCE")
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM assets").Scan(&count); err != nil {
		t.Fatalf("verify row count: %v", err)
	}
	if count != 1 {
		t.Errorf("assets table has %d rows, want 1 (an upsert, not a second insert)", count)
	}
}

// TestHandleImports_ReUpload_ByteIdenticalFile_ReportsEveryRowUnchanged is
// ADR-0001's whole point at the HTTP seam: re-uploading the exact same file
// must not report hundreds of phantom updates.
func TestHandleImports_ReUpload_ByteIdenticalFile_ReportsEveryRowUnchanged(t *testing.T) {
	server, _ := testServer(t)

	csv := csvHeader + "\n" +
		"SS-001,,SUBSTATION,Aurora Substation,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		"TX-001,SS-001,TRANSFORMER,Aurora T1,IN_SERVICE,22,2000,Arcwell,TXR-2000,TX1,12/3/10\n"

	first := decodeImportBody(t, postCSV(t, server.URL, csv))
	if !first.Committed || first.ImportedCount != 2 {
		t.Fatalf("first upload = %+v, want Committed=true ImportedCount=2", first)
	}
	if first.InsertedCount != 2 || first.UpdatedCount != 0 || first.UnchangedCount != 0 {
		t.Errorf("first upload outcome = inserted=%d updated=%d unchanged=%d, want 2/0/0",
			first.InsertedCount, first.UpdatedCount, first.UnchangedCount)
	}

	second := decodeImportBody(t, postCSV(t, server.URL, csv))
	if !second.Committed || second.ImportedCount != 2 {
		t.Fatalf("second upload = %+v, want Committed=true ImportedCount=2", second)
	}
	if second.InsertedCount != 0 || second.UpdatedCount != 0 || second.UnchangedCount != 2 {
		t.Errorf("second upload outcome = inserted=%d updated=%d unchanged=%d, want 0/0/2 — a byte-identical re-upload must report Unchanged, not Updated",
			second.InsertedCount, second.UpdatedCount, second.UnchangedCount)
	}
}

// TestHandleImports_ReUpload_BlankOptionalFields_ReimportedIdentically_ReportsUnchanged
// pins the trap the ticket calls out explicitly: an Attribute Field left
// blank is NULL in Postgres, and NULL != NULL in SQL. This asset has every
// optional column blank on both uploads, which is exactly the shape that
// breaks a NULL-unsafe comparison.
func TestHandleImports_ReUpload_BlankOptionalFields_ReimportedIdentically_ReportsUnchanged(t *testing.T) {
	server, _ := testServer(t)

	// voltage_kv, rating_kva, manufacturer, model, serial_number and
	// commissioned_date are all blank.
	csv := csvHeader + "\nSS-001,,SUBSTATION,Aurora Substation,IN_SERVICE,,,,,,\n"

	first := decodeImportBody(t, postCSV(t, server.URL, csv))
	if !first.Committed || first.InsertedCount != 1 {
		t.Fatalf("first upload = %+v, want Committed=true InsertedCount=1", first)
	}

	second := decodeImportBody(t, postCSV(t, server.URL, csv))
	if !second.Committed {
		t.Fatalf("second upload = %+v, want Committed=true", second)
	}
	if second.UnchangedCount != 1 || second.UpdatedCount != 0 {
		t.Errorf("second upload outcome = updated=%d unchanged=%d, want 0/1 — blank optional fields on both sides must compare equal",
			second.UpdatedCount, second.UnchangedCount)
	}
}

// TestHandleImports_ReUpload_OneAttributeFieldChanged_ReportsOneUpdatedRestUnchanged
// is the acceptance criterion by name: changing one Attribute Field on one
// row of a multi-row re-upload reports exactly one Updated and the rest
// Unchanged.
func TestHandleImports_ReUpload_OneAttributeFieldChanged_ReportsOneUpdatedRestUnchanged(t *testing.T) {
	server, _ := testServer(t)

	firstCSV := csvHeader + "\n" +
		"SS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		"TX-001,SS-001,TRANSFORMER,Aurora T1,IN_SERVICE,22,2000,Arcwell,TXR-2000,TX1,12/3/10\n" +
		"TX-002,SS-001,TRANSFORMER,Aurora T2,IN_SERVICE,22,1000,Helios,TXR-1000,TX2,12/4/11\n"
	first := decodeImportBody(t, postCSV(t, server.URL, firstCSV))
	if !first.Committed || first.InsertedCount != 3 {
		t.Fatalf("first upload = %+v, want Committed=true InsertedCount=3", first)
	}

	// Only TX-001's operational_status (an Attribute Field) changes.
	secondCSV := csvHeader + "\n" +
		"SS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		"TX-001,SS-001,TRANSFORMER,Aurora T1,MAINTENANCE,22,2000,Arcwell,TXR-2000,TX1,12/3/10\n" +
		"TX-002,SS-001,TRANSFORMER,Aurora T2,IN_SERVICE,22,1000,Helios,TXR-1000,TX2,12/4/11\n"
	second := decodeImportBody(t, postCSV(t, server.URL, secondCSV))
	if !second.Committed {
		t.Fatalf("second upload = %+v, want Committed=true", second)
	}
	if second.UpdatedCount != 1 {
		t.Errorf("UpdatedCount = %d, want 1", second.UpdatedCount)
	}
	if second.UnchangedCount != 2 {
		t.Errorf("UnchangedCount = %d, want 2", second.UnchangedCount)
	}
	if second.InsertedCount != 0 {
		t.Errorf("InsertedCount = %d, want 0", second.InsertedCount)
	}
}

// TestHandleImports_ReUpload_StructuralFieldChange_IsDirectRejectionNamingBothValues
// pins ADR-0001's constraint at the HTTP seam: an existing Asset's
// asset_type or parent_asset_id can never move via a re-import, and the
// attempt is a Direct Rejection naming both the stored and submitted value
// — not a silent no-op, and not a structural change that quietly lands.
func TestHandleImports_ReUpload_StructuralFieldChange_IsDirectRejectionNamingBothValues(t *testing.T) {
	server, pool := testServer(t)

	firstCSV := csvHeader + "\n" +
		"SS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		"SS-002,,SUBSTATION,Boreal,IN_SERVICE,22,,,,SUB-2,15/2/09\n" +
		"TX-001,SS-001,TRANSFORMER,Aurora T1,IN_SERVICE,22,2000,,,TX1,12/3/10\n"
	first := decodeImportBody(t, postCSV(t, server.URL, firstCSV))
	if !first.Committed || first.InsertedCount != 3 {
		t.Fatalf("first upload = %+v, want Committed=true InsertedCount=3", first)
	}

	// TX-001 attempts to move from SS-001 to SS-002 — a Structural Field
	// change, not a normal Attribute Field update.
	secondCSV := csvHeader + "\n" +
		"SS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		"SS-002,,SUBSTATION,Boreal,IN_SERVICE,22,,,,SUB-2,15/2/09\n" +
		"TX-001,SS-002,TRANSFORMER,Aurora T1,IN_SERVICE,22,2000,,,TX1,12/3/10\n"
	second := decodeImportBody(t, postCSV(t, server.URL, secondCSV))
	if !second.Committed {
		t.Fatalf("second upload = %+v, want Committed=true (the two good rows should still land)", second)
	}
	if second.RejectedCount != 1 {
		t.Fatalf("RejectedCount = %d, want 1", second.RejectedCount)
	}
	if second.DirectRejectedCount != 1 {
		t.Errorf("DirectRejectedCount = %d, want 1", second.DirectRejectedCount)
	}

	rej := second.Rejections.Items[0]
	if rej.AssetID != "TX-001" {
		t.Fatalf("rejected AssetID = %q, want %q", rej.AssetID, "TX-001")
	}
	if rej.Kind != "direct" {
		t.Errorf("Kind = %q, want %q", rej.Kind, "direct")
	}
	if !strings.Contains(rej.Message, "parent_asset_id") {
		t.Errorf("Message = %q, want it to name parent_asset_id", rej.Message)
	}
	if !strings.Contains(rej.Message, `"SS-001"`) || !strings.Contains(rej.Message, `"SS-002"`) {
		t.Errorf("Message = %q, want both the stored (%q) and submitted (%q) value", rej.Message, "SS-001", "SS-002")
	}

	// TX-001 must still be parented under SS-001 — the attempted move
	// never took effect.
	var parentID string
	if err := pool.QueryRow(context.Background(),
		"SELECT parent_asset_id FROM assets WHERE asset_id = 'TX-001'").Scan(&parentID); err != nil {
		t.Fatalf("query TX-001: %v", err)
	}
	if parentID != "SS-001" {
		t.Errorf("TX-001.parent_asset_id = %q, want it to remain %q", parentID, "SS-001")
	}
}

// TestHandleImports_LaterImport_StoredParentSatisfiesParentRule pins
// ticket 06's ADR-0002 consequence at the HTTP seam: a parent already
// stored (from an earlier Import) satisfies the parent rule for a row in a
// later Import whose file does not itself contain that parent.
func TestHandleImports_LaterImport_StoredParentSatisfiesParentRule(t *testing.T) {
	server, pool := testServer(t)

	firstCSV := csvHeader + "\nSS-001,,SUBSTATION,Aurora Substation,IN_SERVICE,22,,,,SUB-1,15/2/09\n"
	first := decodeImportBody(t, postCSV(t, server.URL, firstCSV))
	if !first.Committed || first.InsertedCount != 1 {
		t.Fatalf("first upload = %+v, want Committed=true InsertedCount=1", first)
	}

	// This file never mentions SS-001's own row — only a child naming it as
	// parent_asset_id. Against ticket 05 alone this would be unresolvable;
	// ADR-0002 makes it resolve against the database.
	secondCSV := csvHeader + "\nTX-001,SS-001,TRANSFORMER,Aurora T1,IN_SERVICE,22,2000,,,TX1,12/3/10\n"
	second := decodeImportBody(t, postCSV(t, server.URL, secondCSV))
	if !second.Committed {
		t.Fatalf("second upload = %+v, want Committed=true", second)
	}
	if second.RejectedCount != 0 {
		t.Fatalf("second upload Rejections = %+v, want none", second.Rejections.Items)
	}
	if second.InsertedCount != 1 {
		t.Errorf("InsertedCount = %d, want 1", second.InsertedCount)
	}

	var parentType string
	if err := pool.QueryRow(context.Background(),
		"SELECT parent_type FROM assets WHERE asset_id = 'TX-001'").Scan(&parentType); err != nil {
		t.Fatalf("query TX-001: %v", err)
	}
	if parentType != "SUBSTATION" {
		t.Errorf("TX-001.parent_type = %q, want %q (resolved against the already-stored parent)", parentType, "SUBSTATION")
	}
}

func TestHandleImports_NotValidCSV_ReturnsErrorNamingParserLine(t *testing.T) {
	server, _ := testServer(t)

	// Row 2 declares fewer fields than the header, which encoding/csv
	// rejects once the header fixes the expected field count.
	csv := csvHeader + "\n" +
		"SS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		"TX-001,SS-001,TRANSFORMER,Aurora T1,IN_SERVICE,22,2000,,,TX-1\n"

	resp := postCSV(t, server.URL, csv)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
	body := decodeErrorBody(t, resp)
	if body.Error.Code != "invalid_csv" {
		t.Errorf("Error.Code = %q, want %q", body.Error.Code, "invalid_csv")
	}
	if !strings.Contains(body.Error.Message, "line 3") {
		t.Errorf("Error.Message = %q, want it to name line 3", body.Error.Message)
	}
}

func TestHandleImports_WrongHeader_ReturnsClearError(t *testing.T) {
	server, _ := testServer(t)

	csv := "id,name\nSS-001,Aurora\n"

	resp := postCSV(t, server.URL, csv)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
	body := decodeErrorBody(t, resp)
	if body.Error.Code != "invalid_header" {
		t.Errorf("Error.Code = %q, want %q", body.Error.Code, "invalid_header")
	}
	if !strings.Contains(body.Error.Message, "asset_id") {
		t.Errorf("Error.Message = %q, want it to describe the expected header", body.Error.Message)
	}
}

func TestHandleImports_NoFileInRequest_ReturnsClearError(t *testing.T) {
	server, _ := testServer(t)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	// A field the handler is not looking for, so no "file" part exists.
	_ = writer.WriteField("not_the_file_field", "irrelevant")
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/imports", &body)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/imports: %v", err)
	}

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
	errBody := decodeErrorBody(t, resp)
	if errBody.Error.Code != "missing_file" {
		t.Errorf("Error.Code = %q, want %q", errBody.Error.Code, "missing_file")
	}
}

// TestHandleImports_SuppliedFixture_203AcceptedAnd19Rejected is ticket 06's
// acceptance test, and the only one that exercises decode, both validation
// passes, the fixpoint, the transaction boundary, the SQL and the schema
// against the real supplied data in one go.
//
// The counts come from docs/csv-findings.md, which derives them
// independently of this implementation (a throwaway Python script runs the
// same two passes). They hold for a first Import into an empty database;
// §4.1 lets a parent resolve from PostgreSQL rather than the upload, so the
// same file against a populated database can legitimately differ.
func TestHandleImports_SuppliedFixture_203AcceptedAnd19Rejected(t *testing.T) {
	server, pool := testServer(t)

	fixture, err := os.ReadFile(
		filepath.Join("..", "..", "..", "docs", "take-home_assignment_kang_yang", "grid_assets.csv"))
	if err != nil {
		t.Fatalf("read supplied fixture: %v", err)
	}

	resp := postCSV(t, server.URL, string(fixture))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	body := decodeImportBody(t, resp)

	if !body.Committed {
		t.Fatalf("Committed = false, want true — message: %s", body.Message)
	}
	if body.TotalRows != 222 {
		t.Errorf("TotalRows = %d, want 222", body.TotalRows)
	}
	if body.ImportedCount != 203 {
		t.Errorf("ImportedCount = %d, want 203", body.ImportedCount)
	}
	if body.RejectedCount != 19 {
		t.Errorf("RejectedCount = %d, want 19", body.RejectedCount)
	}
	// total = imported + rejected, the invariant CONTEXT.md states.
	if body.ImportedCount+body.RejectedCount != body.TotalRows {
		t.Errorf("imported(%d) + rejected(%d) != total(%d)",
			body.ImportedCount, body.RejectedCount, body.TotalRows)
	}
	if body.DirectRejectedCount+body.CascadeRejectedCount != body.RejectedCount {
		t.Errorf("direct(%d) + cascade(%d) != rejected(%d)",
			body.DirectRejectedCount, body.CascadeRejectedCount, body.RejectedCount)
	}
	// A first Import into an empty database: every accepted row is new, so
	// imported = inserted, with nothing Updated or Unchanged yet.
	if body.InsertedCount != 203 {
		t.Errorf("InsertedCount = %d, want 203", body.InsertedCount)
	}
	if body.UpdatedCount != 0 || body.UnchangedCount != 0 {
		t.Errorf("UpdatedCount = %d, UnchangedCount = %d, want 0/0 on a first Import",
			body.UpdatedCount, body.UnchangedCount)
	}
	if body.InsertedCount+body.UpdatedCount+body.UnchangedCount != body.ImportedCount {
		t.Errorf("inserted(%d) + updated(%d) + unchanged(%d) != imported(%d)",
			body.InsertedCount, body.UpdatedCount, body.UnchangedCount, body.ImportedCount)
	}

	// PNL-CY-D is the row docs/csv-findings.md singles out: it breaks no
	// per-row rule and is caught only by walking the parent graph. Its
	// message must say something specific about the chain rather than
	// reporting a generic parent error.
	var pnlCYD *rejectionBody
	for i := range body.Rejections.Items {
		if body.Rejections.Items[i].AssetID == "PNL-CY-D" {
			pnlCYD = &body.Rejections.Items[i]
		}
	}
	if pnlCYD == nil {
		t.Fatal("PNL-CY-D was not Rejected — the graph pass did not run")
	}
	if !strings.Contains(pnlCYD.Message, "SWB-CY-C") {
		t.Errorf("PNL-CY-D message = %q, want it to name the ancestor responsible", pnlCYD.Message)
	}

	var stored int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM assets").Scan(&stored); err != nil {
		t.Fatalf("count stored: %v", err)
	}
	if stored != 203 {
		t.Errorf("assets table has %d rows, want 203", stored)
	}
}

// TestHandleImports_SuppliedFixtureUploadedTwice_SecondUploadIsAllUnchanged
// is ticket 07's version of the same acceptance test: upload the supplied
// fixture, then upload the byte-identical file again. The second response
// must report the same 203 imported / 19 rejected split, but now as
// 0 inserted / 0 updated / 203 unchanged — this is the concrete case
// ADR-0001 exists to make honest: an asset data manager re-uploading the
// same extract should see "nothing changed", not 203 phantom updates.
func TestHandleImports_SuppliedFixtureUploadedTwice_SecondUploadIsAllUnchanged(t *testing.T) {
	server, pool := testServer(t)

	fixture, err := os.ReadFile(
		filepath.Join("..", "..", "..", "docs", "take-home_assignment_kang_yang", "grid_assets.csv"))
	if err != nil {
		t.Fatalf("read supplied fixture: %v", err)
	}

	first := decodeImportBody(t, postCSV(t, server.URL, string(fixture)))
	if !first.Committed || first.ImportedCount != 203 || first.RejectedCount != 19 {
		t.Fatalf("first upload = %+v, want Committed=true ImportedCount=203 RejectedCount=19", first)
	}
	if first.InsertedCount != 203 {
		t.Fatalf("first upload InsertedCount = %d, want 203", first.InsertedCount)
	}

	second := decodeImportBody(t, postCSV(t, server.URL, string(fixture)))
	if !second.Committed {
		t.Fatalf("second upload Committed = false, want true — message: %s", second.Message)
	}
	if second.TotalRows != 222 {
		t.Errorf("second upload TotalRows = %d, want 222", second.TotalRows)
	}
	if second.ImportedCount != 203 {
		t.Errorf("second upload ImportedCount = %d, want 203", second.ImportedCount)
	}
	if second.RejectedCount != 19 {
		t.Errorf("second upload RejectedCount = %d, want 19", second.RejectedCount)
	}
	if second.InsertedCount != 0 {
		t.Errorf("second upload InsertedCount = %d, want 0", second.InsertedCount)
	}
	if second.UpdatedCount != 0 {
		t.Errorf("second upload UpdatedCount = %d, want 0", second.UpdatedCount)
	}
	if second.UnchangedCount != 203 {
		t.Errorf("second upload UnchangedCount = %d, want 203", second.UnchangedCount)
	}

	var stored int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM assets").Scan(&stored); err != nil {
		t.Fatalf("count stored: %v", err)
	}
	if stored != 203 {
		t.Errorf("assets table has %d rows, want 203 — the second upload must not have inserted duplicates", stored)
	}
}

// buildValidSubstationCSV builds a CSV with n independent, valid SUBSTATION
// rows — no parent references, so every row passes validation on its own
// and each is Inserted. That isolates ticket 08's row-cap behavior in the
// tests below from any other validation rule.
func buildValidSubstationCSV(n int) string {
	var b strings.Builder
	b.WriteString(csvHeader)
	b.WriteString("\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "SS-%05d,,SUBSTATION,Aurora Substation %d,IN_SERVICE,22,,,,SUB-%05d,15/2/09\n", i, i, i)
	}
	return b.String()
}

// TestHandleImports_OverRowCap_ReturnsRefusedImportAndWritesNothing is
// ticket 08's core acceptance test at the HTTP seam: a file over
// docs/adr/0007-upload-size-limit.md's 2,000-row cap is a Refused Import
// (CONTEXT.md) — an HTTP 413 distinguishable by status alone from a 200
// carrying a rejection list, produced before validation runs, with nothing
// written and the imported/rejected arithmetic never evaluated for it.
func TestHandleImports_OverRowCap_ReturnsRefusedImportAndWritesNothing(t *testing.T) {
	server, pool := testServer(t)

	csv := buildValidSubstationCSV(importcsv.MaxImportRows + 1)

	resp := postCSV(t, server.URL, csv)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusRequestEntityTooLarge)
	}
	body := decodeErrorBody(t, resp)
	if body.Error.Code != "import_refused" {
		t.Errorf("Error.Code = %q, want %q", body.Error.Code, "import_refused")
	}
	// The message must state both the limit and the number of rows
	// submitted — the ticket's acceptance criterion, verbatim.
	if !strings.Contains(body.Error.Message, fmt.Sprintf("%d", importcsv.MaxImportRows)) {
		t.Errorf("Error.Message = %q, want it to name the %d-row limit", body.Error.Message, importcsv.MaxImportRows)
	}
	if !strings.Contains(body.Error.Message, fmt.Sprintf("%d", importcsv.MaxImportRows+1)) {
		t.Errorf("Error.Message = %q, want it to name the number of rows submitted (at least %d)",
			body.Error.Message, importcsv.MaxImportRows+1)
	}

	// A Refused Import "produces no row outcomes at all" (CONTEXT.md) —
	// nothing was written, and this response is an error envelope, not the
	// importResponse shape a 200 would carry.
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM assets").Scan(&count); err != nil {
		t.Fatalf("verify nothing was written: %v", err)
	}
	if count != 0 {
		t.Errorf("assets table has %d rows, want 0 — a Refused Import must write nothing", count)
	}
}

// TestHandleImports_ExactlyAtRowCap_IsNotRefused pins the boundary
// docs/adr/0007-upload-size-limit.md sets explicitly: exactly 2,000 data
// rows is allowed, not refused, and the request proceeds through the
// normal decode/validate/store pipeline rather than being short-circuited.
func TestHandleImports_ExactlyAtRowCap_IsNotRefused(t *testing.T) {
	server, pool := testServer(t)

	csv := buildValidSubstationCSV(importcsv.MaxImportRows)

	resp := postCSV(t, server.URL, csv)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	body := decodeImportBody(t, resp)
	if body.TotalRows != importcsv.MaxImportRows {
		t.Errorf("TotalRows = %d, want %d", body.TotalRows, importcsv.MaxImportRows)
	}
	if !body.Committed {
		t.Fatalf("Committed = false, want true — message: %s", body.Message)
	}
	if body.ImportedCount != importcsv.MaxImportRows {
		t.Errorf("ImportedCount = %d, want %d", body.ImportedCount, importcsv.MaxImportRows)
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM assets").Scan(&count); err != nil {
		t.Fatalf("verify rows persisted: %v", err)
	}
	if count != importcsv.MaxImportRows {
		t.Errorf("assets table has %d rows, want %d", count, importcsv.MaxImportRows)
	}
}

// TestHandleImports_QuotedMultilineValueUnderCap_IsNotRefused proves the
// row-cap check's quoting-safety at the real HTTP seam, over an actual
// multipart.File rather than the in-memory io.Reader importcsv's own unit
// tests use — including that refuseIfOverRowCap's Seek back to the start
// leaves the stream exactly where Decode expects it, so the same
// multi-line row decodes correctly afterward instead of being skipped or
// duplicated.
func TestHandleImports_QuotedMultilineValueUnderCap_IsNotRefused(t *testing.T) {
	server, pool := testServer(t)

	const totalRows = 1999
	const multilineRow = 500
	var b strings.Builder
	b.WriteString(csvHeader)
	b.WriteString("\n")
	for i := 0; i < totalRows; i++ {
		if i == multilineRow {
			fmt.Fprintf(&b,
				"SS-%05d,,SUBSTATION,\"Aurora\nSubstation\nAcross\nSeveral\nLines\",IN_SERVICE,22,,,,SUB-%05d,15/2/09\n",
				i, i)
			continue
		}
		fmt.Fprintf(&b, "SS-%05d,,SUBSTATION,Aurora %d,IN_SERVICE,22,,,,SUB-%05d,15/2/09\n", i, i, i)
	}

	resp := postCSV(t, server.URL, b.String())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d — a naive \\n-based row count would wrongly refuse this legal file",
			resp.StatusCode, http.StatusOK)
	}
	body := decodeImportBody(t, resp)
	if body.TotalRows != totalRows {
		t.Errorf("TotalRows = %d, want %d", body.TotalRows, totalRows)
	}
	if !body.Committed {
		t.Fatalf("Committed = false, want true — message: %s", body.Message)
	}
	if body.ImportedCount != totalRows {
		t.Errorf("ImportedCount = %d, want %d", body.ImportedCount, totalRows)
	}

	var name string
	if err := pool.QueryRow(context.Background(),
		"SELECT asset_name FROM assets WHERE asset_id = 'SS-00500'").Scan(&name); err != nil {
		t.Fatalf("query SS-00500: %v", err)
	}
	if name != "Aurora\nSubstation\nAcross\nSeveral\nLines" {
		t.Errorf("asset_name = %q, want the multi-line value decoded intact", name)
	}
}
