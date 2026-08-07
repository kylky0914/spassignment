// Package importvalidate is the pure Validation module from ticket 04's
// module-boundary decision: it takes decoded CSV records and produces an
// Accepted Set plus a list of Rejections. It does no I/O.
//
// Ticket 04 implemented only the checks a row must pass to be writable at
// all: asset_id, asset_type and asset_name present, and
// commissioned_date/voltage_kv/rating_kva parseable into the types their
// Postgres columns require.
//
// Ticket 05 (this package's current scope) adds every §4.1 rule decidable
// from one row plus a lookup table built from the same file: asset_id
// uniqueness within the file, known Asset Type and Operational Status
// membership, non-negative rating_kva, a Substation carrying no parent and
// every other Asset Type carrying one, an Asset never naming itself as its
// own parent, and — only when both this row's and its parent's Asset Type
// are readable off the file — the Permitted Parent check from
// docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md. Every Rejection
// this package produces is a Direct Rejection (see Rejection.Kind).
//
// Deliberately out of scope here: whether a referenced parent exists
// anywhere at all (in the file or in PostgreSQL), cycle detection, and Root
// Resolution. Those need a full graph pass across the Accepted Set, not a
// single row plus a lookup table, and belong to ticket 06 — see
// CONTEXT.md's "Root Resolution" and "Cascade Rejection". A row like
// PNL-CY-D in docs/csv-findings.md — type-legal on its own, invalid only
// because its parent chain never reaches a Substation — passes every check
// in this package and is expected to.
package importvalidate

import (
	"strings"
	"time"

	"github.com/kylky0914/spassignment/api/internal/importcsv"
)

// AcceptedRow is one row of the Accepted Set: every required field
// present, every provided numeric/date field successfully parsed into the
// type its Postgres column needs. Optional fields are nil when the CSV
// left them blank.
type AcceptedRow struct {
	Line    int
	AssetID string
	// Raw is the row exactly as submitted. A row can survive the per-row
	// pass and still be Rejected by the graph pass, and CONTEXT.md requires
	// every Rejection to carry the raw row — so it has to be kept on the
	// candidate, not discarded once the per-row checks pass.
	Raw               map[string]string
	ParentAssetID     *string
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

// RejectionKind distinguishes a Direct Rejection from a Cascade Rejection —
// see CONTEXT.md. Every Rejection this package (ticket 05) produces is a
// Direct Rejection: it broke a rule on its own terms, decidable from the
// row plus a lookup table built from the file. Cascade Rejection — a row
// only invalid because an ancestor was Rejected — is ticket 06's addition;
// the field exists now so ticket 06 only has to start producing that value,
// not reshape this type.
type RejectionKind string

// The two Rejection kinds CONTEXT.md defines.
const (
	DirectRejection  RejectionKind = "direct"
	CascadeRejection RejectionKind = "cascade"
)

// Rejection reports why one row did not make the Accepted Set: its
// original CSV line, its asset_id where the row had one, the raw row as
// submitted, a human-readable message, and whether it is a Direct or
// Cascade Rejection. See CONTEXT.md's "Rejected".
type Rejection struct {
	Line    int
	AssetID string
	Raw     map[string]string
	Message string
	Kind    RejectionKind
}

// Validate checks every record and splits it into the Accepted Set or a
// Rejection. It never mutates records and performs no I/O.
//
// It runs in two passes over records: buildFileIndex first reads every
// record's asset_id/asset_type — regardless of that record's own
// validity — into a lookup table, so a rule like the Permitted Parent
// check can resolve a parent's Asset Type however far away in the file it
// appears. ASSIGNMENT.md §2 allows a child to appear before its parent in
// the same file, so this lookup has to see the whole file before judging
// any one row — a single streaming pass could not.
// storedTypes maps asset_id to Asset Type for Assets already in the
// database. Per docs/adr/0002-parent-must-be-present-and-accepted.md this is
// what makes validity a function of the file **plus current database
// state** rather than of the file alone: a parent already stored satisfies
// the parent rule for a row whose parent is absent from the upload, so the
// same file can behave differently on a second Import. Pass an empty map to
// validate against an empty database.
func Validate(records []importcsv.Record, storedTypes map[string]string) (accepted []AcceptedRow, rejections []Rejection) {
	index := buildFileIndex(records)

	candidates := make([]AcceptedRow, 0, len(records))
	rejections = make([]Rejection, 0)

	// Pass one: everything decidable from one row plus a lookup table.
	for _, rec := range records {
		row, problems := validateRecord(rec, index)
		if len(problems) > 0 {
			rejections = append(rejections, Rejection{
				Line:    rec.Line,
				AssetID: strings.TrimSpace(field(rec, importcsv.ColAssetID)),
				Raw:     rec.RawRow(),
				Message: strings.Join(problems, "; "),
				Kind:    DirectRejection,
			})
			continue
		}
		candidates = append(candidates, row)
	}

	// Pass two: the graph, repeated to a fixpoint. It needs to know which
	// asset_ids appeared anywhere in the file — including on rows pass one
	// already Rejected — to tell a Cascade Rejection from a Direct one.
	accepted, graphRejections := resolveGraph(candidates, storedTypes, fileAssetIDs(records))

	return accepted, append(rejections, graphRejections...)
}

// fileAssetIDs is every asset_id present anywhere in the file, whatever
// became of the row carrying it.
func fileAssetIDs(records []importcsv.Record) map[string]bool {
	ids := make(map[string]bool, len(records))
	for _, rec := range records {
		if assetID := strings.TrimSpace(field(rec, importcsv.ColAssetID)); assetID != "" {
			ids[assetID] = true
		}
	}
	return ids
}

// validateRecord runs every check against one record and collects every
// problem found, rather than stopping at the first — a row missing
// asset_id and carrying a bad date reports both in one Rejection instead of
// making the user fix one issue at a time.
func validateRecord(rec importcsv.Record, index fileIndex) (AcceptedRow, []string) {
	var problems []string

	assetID := strings.TrimSpace(field(rec, importcsv.ColAssetID))
	assetType := strings.TrimSpace(field(rec, importcsv.ColAssetType))
	assetName := strings.TrimSpace(field(rec, importcsv.ColAssetName))
	operationalStatus := strings.TrimSpace(field(rec, importcsv.ColOperationalStatus))
	parentAssetID := strings.TrimSpace(field(rec, importcsv.ColParentAssetID))

	problems = append(problems, checkRequiredFields(assetID, assetType, assetName)...)
	problems = append(problems, checkAssetType(assetType)...)
	problems = append(problems, checkOperationalStatus(operationalStatus)...)
	problems = append(problems, checkDuplicateAssetID(assetID, index)...)

	voltageKV, err := parseOptionalFloat("voltage_kv", field(rec, importcsv.ColVoltageKV))
	if err != nil {
		problems = append(problems, err.Error())
	}
	ratingKVA, err := parseOptionalFloat("rating_kva", field(rec, importcsv.ColRatingKVA))
	if err != nil {
		problems = append(problems, err.Error())
	}
	problems = append(problems, checkNonNegativeRatingKVA(ratingKVA)...)

	commissionedDate, err := parseOptionalDate(field(rec, importcsv.ColCommissionedDate))
	if err != nil {
		problems = append(problems, err.Error())
	}

	// Only decidable once asset_id/asset_type/parent presence are known,
	// which is why it runs last — see checkHierarchy's own doc comment for
	// exactly what it can and cannot decide.
	problems = append(problems, checkHierarchy(assetID, assetType, parentAssetID, index)...)

	row := AcceptedRow{
		Line:              rec.Line,
		AssetID:           assetID,
		Raw:               rec.RawRow(),
		ParentAssetID:     optionalString(field(rec, importcsv.ColParentAssetID)),
		AssetType:         assetType,
		AssetName:         assetName,
		OperationalStatus: operationalStatus,
		VoltageKV:         voltageKV,
		RatingKVA:         ratingKVA,
		Manufacturer:      optionalString(field(rec, importcsv.ColManufacturer)),
		Model:             optionalString(field(rec, importcsv.ColModel)),
		SerialNumber:      optionalString(field(rec, importcsv.ColSerialNumber)),
		CommissionedDate:  commissionedDate,
	}

	return row, problems
}

func field(rec importcsv.Record, col int) string {
	if col < len(rec.Fields) {
		return rec.Fields[col]
	}
	return ""
}
