package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kylky0914/spassignment/api/internal/importcsv"
	"github.com/kylky0914/spassignment/api/internal/importvalidate"
	"github.com/kylky0914/spassignment/api/internal/store"
)

// uploadFormField is the multipart form field name the frontend's upload
// form and this handler agree on.
const uploadFormField = "file"

// maxUploadMemory bounds how much of the multipart request ParseMultipartForm
// holds in memory before spilling to a temp file. This is a parsing
// parameter, not a business rule — the 2,000-row Refused Import cap
// (ADR-0007) is enforced separately, by refuseIfOverRowCap, using
// importcsv.CountDataRows against the file ParseMultipartForm hands back.
const maxUploadMemory = 10 << 20 // 10MB

// codeRefusedImport is the machine-readable error code for a Refused
// Import (CONTEXT.md): an upload declined whole, before validation runs,
// because it carries more than importcsv.MaxImportRows data rows.
const codeRefusedImport = "import_refused"

// rejectionResponse is one Rejection (CONTEXT.md) as the API reports it:
// original CSV line, asset_id where one exists, the raw row as submitted,
// and a human-readable message.
type rejectionResponse struct {
	Line    int               `json:"line"`
	AssetID string            `json:"assetId,omitempty"`
	Raw     map[string]string `json:"raw"`
	Message string            `json:"message"`
	// Kind separates a Direct Rejection from a Cascade Rejection —
	// CONTEXT.md. It is reported per row from ticket 05 onward, where every
	// Rejection is still Direct; ticket 06 starts producing Cascade ones and
	// adds the separate counts the results screen shows. Exposing it now
	// keeps that change additive.
	Kind string `json:"kind"`
}

// importResponse is the results screen ASSIGNMENT.md §4.2 and ticket 04
// ask for: total rows, Imported rows, Rejected rows, and an explicit
// statement of whether data was committed.
type importResponse struct {
	ImportID      string `json:"importId"`
	TotalRows     int    `json:"totalRows"`
	ImportedCount int    `json:"importedCount"`
	// InsertedCount, UpdatedCount and UnchangedCount split ImportedCount
	// into CONTEXT.md's three Import outcomes for an Accepted row —
	// insertedCount + updatedCount + unchangedCount == importedCount is
	// ADR-0001's other invariant, alongside total = imported + rejected.
	InsertedCount int `json:"insertedCount"`
	UpdatedCount  int `json:"updatedCount"`
	// UnchangedCount is what tells a re-uploaded, byte-identical file apart
	// from hundreds of phantom updates — ADR-0001's whole point.
	UnchangedCount int `json:"unchangedCount"`
	RejectedCount  int `json:"rejectedCount"`
	// DirectRejectedCount and CascadeRejectedCount split RejectedCount into
	// problems the user must fix and symptoms that clear on their own once
	// an ancestor is fixed — CONTEXT.md. The distinction is the difference
	// between "you have nineteen rows to repair" and "you have eighteen,
	// and one of those repairs takes the last one with it".
	DirectRejectedCount  int                              `json:"directRejectedCount"`
	CascadeRejectedCount int                              `json:"cascadeRejectedCount"`
	Committed            bool                             `json:"committed"`
	Message              string                           `json:"message,omitempty"`
	Rejections           itemsEnvelope[rejectionResponse] `json:"rejections"`
}

// countRejectionKinds splits Rejections into Direct and Cascade counts.
func countRejectionKinds(rejections []importvalidate.Rejection) (direct, cascade int) {
	for _, rej := range rejections {
		if rej.Kind == importvalidate.CascadeRejection {
			cascade++
			continue
		}
		direct++
	}
	return direct, cascade
}

// countOutcomes splits the Accepted Set into Inserted, Updated and
// Unchanged counts — CONTEXT.md's Import outcomes. imported =
// inserted + updated + unchanged is the other half of ADR-0001's
// total = imported + rejected invariant.
func countOutcomes(accepted []importvalidate.AcceptedRow) (inserted, updated, unchanged int) {
	for _, row := range accepted {
		switch row.Outcome {
		case importvalidate.Inserted:
			inserted++
		case importvalidate.Updated:
			updated++
		case importvalidate.Unchanged:
			unchanged++
		}
	}
	return inserted, updated, unchanged
}

// toValidateStoredAssets converts store's StoredAsset into
// importvalidate's own — the same shape, but a separate type per module
// (ticket 04's module-boundary decision), exactly as toAssetWrites converts
// the other direction.
func toValidateStoredAssets(stored map[string]store.StoredAsset) map[string]importvalidate.StoredAsset {
	out := make(map[string]importvalidate.StoredAsset, len(stored))
	for assetID, asset := range stored {
		out[assetID] = importvalidate.StoredAsset{
			AssetType:         asset.AssetType,
			ParentAssetID:     asset.ParentAssetID,
			AssetName:         asset.AssetName,
			OperationalStatus: asset.OperationalStatus,
			VoltageKV:         asset.VoltageKV,
			RatingKVA:         asset.RatingKVA,
			Manufacturer:      asset.Manufacturer,
			Model:             asset.Model,
			SerialNumber:      asset.SerialNumber,
			CommissionedDate:  asset.CommissionedDate,
		}
	}
	return out
}

// referencedAssetIDs collects every asset_id and parent_asset_id in the
// file, so one query can fetch everything already stored that this Import
// might resolve against.
func referencedAssetIDs(records []importcsv.Record) []string {
	seen := make(map[string]bool, len(records)*2)
	var ids []string
	for _, rec := range records {
		for _, col := range []int{importcsv.ColAssetID, importcsv.ColParentAssetID} {
			id := strings.TrimSpace(rec.Fields[col])
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

// handleImports serves POST /api/imports: a multipart CSV upload that
// decodes, validates and writes the Accepted Set, all inside one
// transaction. See ticket 04's module-boundary decision — this handler
// holds no domain logic of its own; it only orchestrates importcsv,
// importvalidate and store, and turns their results into an HTTP response.
func handleImports(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		importID := newImportID()
		// A child logger carrying the import identifier tags every line
		// this Import produces, so a load can be reconstructed from the
		// log alone — ticket 04's logging decision.
		logger := slog.With("import_id", importID)

		file, err := uploadedFile(r)
		if err != nil {
			logger.Warn("import: no file in request", "error", err)
			writeError(w, http.StatusBadRequest, "missing_file", err.Error())
			return
		}
		defer file.Close()

		// ADR-0007: a file over the row cap is a Refused Import — declined
		// whole, before anything is parsed for meaning, with no row
		// outcomes produced at all. This runs before Decode on purpose, so
		// an oversized file is never handed to the decode/validate
		// pipeline in the first place.
		if refuseIfOverRowCap(w, logger, file) {
			return
		}

		records, err := importcsv.Decode(file)
		if err != nil {
			status, code, message := classifyDecodeError(err)
			logger.Warn("import: csv decode failed", "error", err)
			writeError(w, status, code, message)
			return
		}

		// A parent already stored satisfies the parent rule for a row whose
		// parent is absent from this file, per ADR-0002 — so validation has
		// to be told what is already there before it can judge anything.
		// The same read also drives ADR-0001's Structural Field check and
		// Inserted/Updated/Unchanged classification, hence the fuller
		// StoredAsset rather than just an Asset Type.
		storedAssets, err := store.StoredAssets(r.Context(), pool, referencedAssetIDs(records))
		if err != nil {
			logger.Error("import: reading stored assets failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error",
				"could not read existing Assets to validate this Import against")
			return
		}

		accepted, rejections := importvalidate.Validate(records, toValidateStoredAssets(storedAssets))
		for _, rej := range rejections {
			logger.Info("import: row rejected",
				"line", rej.Line, "asset_id", rej.AssetID, "kind", string(rej.Kind), "message", rej.Message)
		}
		directCount, cascadeCount := countRejectionKinds(rejections)
		insertedCount, updatedCount, unchangedCount := countOutcomes(accepted)

		result, err := store.Import(r.Context(), pool, toAssetWrites(accepted))
		if err != nil {
			respondImportNotCommitted(w, logger, importID, len(records), rejections, err)
			return
		}

		logger.Info("import: committed",
			"total_rows", len(records), "imported", result.ImportedCount,
			"inserted", insertedCount, "updated", updatedCount, "unchanged", unchangedCount,
			"rejected", len(rejections), "direct", directCount, "cascade", cascadeCount)
		writeJSON(w, http.StatusOK, importResponse{
			ImportID:             importID,
			TotalRows:            len(records),
			ImportedCount:        result.ImportedCount,
			InsertedCount:        insertedCount,
			UpdatedCount:         updatedCount,
			UnchangedCount:       unchangedCount,
			RejectedCount:        len(rejections),
			DirectRejectedCount:  directCount,
			CascadeRejectedCount: cascadeCount,
			Committed:            result.Committed,
			Rejections:           itemsEnvelope[rejectionResponse]{Items: toRejectionResponses(rejections)},
		})
	}
}

// uploadedFile extracts the uploaded CSV from the multipart request.
func uploadedFile(r *http.Request) (multipart.File, error) {
	if err := r.ParseMultipartForm(maxUploadMemory); err != nil {
		return nil, fmt.Errorf("the request is not a valid multipart upload: %w", err)
	}
	file, _, err := r.FormFile(uploadFormField)
	if err != nil {
		return nil, fmt.Errorf("no CSV file found in form field %q: %w", uploadFormField, err)
	}
	return file, nil
}

// refuseIfOverRowCap enforces ADR-0007's cap independently of the browser:
// a client that skips its own check is still refused here. It counts data
// rows with importcsv.CountDataRows, which stops reading the moment the
// file is known to exceed the cap — see that function's doc comment for why
// that matters for a very large upload — and, if the file is within the
// cap, rewinds file so the caller's later Decode(file) sees the whole
// stream from the start.
//
// It writes a 413 response and returns true if the Import was refused, so
// the caller can `if refuseIfOverRowCap(...) { return }` and do nothing
// else — no row is parsed for meaning and nothing is written, per
// ADR-0007's "before validation runs" requirement.
func refuseIfOverRowCap(w http.ResponseWriter, logger *slog.Logger, file multipart.File) bool {
	count, exceeded := importcsv.CountDataRows(file, importcsv.MaxImportRows)
	if exceeded {
		logger.Warn("import: refused — over the row cap",
			"limit", importcsv.MaxImportRows, "rows_found_at_least", count)
		writeError(w, http.StatusRequestEntityTooLarge, codeRefusedImport, fmt.Sprintf(
			"an Import may contain at most %d data rows; this file has at least %d, "+
				"so it was refused before any row was read for validation",
			importcsv.MaxImportRows, count,
		))
		return true
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		logger.Error("import: rewind uploaded file after row count", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "could not read the uploaded file")
		return true
	}
	return false
}

// classifyDecodeError turns a decode-time error into an HTTP status, a
// machine-readable code, and a human-readable message. A missing or wrong
// header is reported as one clear message rather than as hundreds of
// confusing per-row errors; a CSV syntax error carries the line number the
// parser itself reported.
func classifyDecodeError(err error) (status int, code string, message string) {
	var headerErr *importcsv.HeaderError
	if errors.As(err, &headerErr) {
		return http.StatusBadRequest, "invalid_header", headerErr.Error()
	}
	return http.StatusBadRequest, "invalid_csv", fmt.Sprintf("the file is not valid CSV: %s", err.Error())
}

// respondImportNotCommitted handles a Store.Import failure. A
// *pgconn.PgError means the database itself refused a row that Go's
// deliberately minimal ticket-04 validation let through (an unknown
// asset_type, a duplicate asset_id colliding within one INSERT, a parent
// that never resolves, …) — see the ticket's scoping note. That is a
// legitimate, informative outcome of this Import, not a server fault, so
// it is reported through the same results-screen shape with committed:
// false, not the error envelope. Anything else (a lost connection, a
// context cancellation, …) is a genuine infrastructure failure and gets the
// 500 error envelope instead.
func respondImportNotCommitted(
	w http.ResponseWriter,
	logger *slog.Logger,
	importID string,
	totalRows int,
	rejections []importvalidate.Rejection,
	err error,
) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		logger.Warn("import: transaction did not commit",
			"reason", pgErr.Message, "constraint", pgErr.ConstraintName)
		writeJSON(w, http.StatusOK, importResponse{
			ImportID:      importID,
			TotalRows:     totalRows,
			ImportedCount: 0,
			RejectedCount: len(rejections),
			Committed:     false,
			Message: fmt.Sprintf(
				"the accepted rows were not committed: the database rejected the write (%s)",
				pgErr.Message,
			),
			Rejections: itemsEnvelope[rejectionResponse]{Items: toRejectionResponses(rejections)},
		})
		return
	}

	logger.Error("import: failed", "error", err)
	writeError(w, http.StatusInternalServerError, "import_failed", "the import could not be completed")
}

func toAssetWrites(rows []importvalidate.AcceptedRow) []store.AssetWrite {
	writes := make([]store.AssetWrite, len(rows))
	for i, row := range rows {
		writes[i] = store.AssetWrite{
			AssetID:           row.AssetID,
			ParentAssetID:     row.ParentAssetID,
			AssetType:         row.AssetType,
			AssetName:         row.AssetName,
			OperationalStatus: row.OperationalStatus,
			VoltageKV:         row.VoltageKV,
			RatingKVA:         row.RatingKVA,
			Manufacturer:      row.Manufacturer,
			Model:             row.Model,
			SerialNumber:      row.SerialNumber,
			CommissionedDate:  row.CommissionedDate,
		}
	}
	return writes
}

func toRejectionResponses(rejections []importvalidate.Rejection) []rejectionResponse {
	out := make([]rejectionResponse, len(rejections))
	for i, rej := range rejections {
		out[i] = rejectionResponse{
			Line:    rej.Line,
			AssetID: rej.AssetID,
			Raw:     rej.Raw,
			Message: rej.Message,
			Kind:    string(rej.Kind),
		}
	}
	return out
}

// newImportID generates the identifier that ties every log line produced
// by one Import together, and is returned to the caller in the response so
// a support conversation can reference it. Not a UUID — a demo-scale
// random identifier is sufficient and avoids a new dependency.
func newImportID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "imp_" + hex.EncodeToString(b[:])
}
