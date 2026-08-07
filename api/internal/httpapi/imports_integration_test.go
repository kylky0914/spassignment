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

	server := httptest.NewServer(httpapi.NewRouter(pool))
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

	secondCSV := csvHeader + "\nSS-001,,SUBSTATION,Renamed,MAINTENANCE,22,,,,SUB-1,15/2/09\n"
	resp = postCSV(t, server.URL, secondCSV)
	secondResult := decodeImportBody(t, resp)
	if !secondResult.Committed || secondResult.ImportedCount != 1 {
		t.Fatalf("second upload result = %+v, want Committed=true ImportedCount=1", secondResult)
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
