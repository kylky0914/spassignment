// Package importvalidate is the pure Validation module from ticket 04's
// module-boundary decision: it takes decoded CSV records and produces an
// Accepted Set plus a list of Rejections. It does no I/O.
//
// Ticket 04 deliberately implements only the checks a row must pass to be
// writable at all: asset_id, asset_type and asset_name present, and
// commissioned_date/voltage_kv/rating_kva parseable into the types their
// Postgres columns require. Everything else CONTEXT.md and ASSIGNMENT.md
// §4.1 describe — known Asset Type and Operational Status membership,
// non-negative rating_kva, permitted-parent legality, cycles, Root
// Resolution — is out of scope here; those rows still reach PostgreSQL and
// fail the schema's CHECK/foreign-key constraints, which is expected at
// this stage (see the ticket's scoping note). Tickets 05 and 06 add the
// rest of the rules in Go, ahead of the database.
package importvalidate

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kylky0914/spassignment/api/internal/importcsv"
)

// AcceptedRow is one row of the Accepted Set: every required field
// present, every provided numeric/date field successfully parsed into the
// type its Postgres column needs. Optional fields are nil when the CSV
// left them blank.
type AcceptedRow struct {
	Line              int
	AssetID           string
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

// Rejection reports why one row did not make the Accepted Set: its
// original CSV line, its asset_id where the row had one, the raw row as
// submitted, and a human-readable message. See CONTEXT.md's "Rejected".
type Rejection struct {
	Line    int
	AssetID string
	Raw     map[string]string
	Message string
}

// Validate checks every record and splits it into the Accepted Set or a
// Rejection. It never mutates records and performs no I/O.
func Validate(records []importcsv.Record) (accepted []AcceptedRow, rejections []Rejection) {
	accepted = make([]AcceptedRow, 0, len(records))
	rejections = make([]Rejection, 0)

	for _, rec := range records {
		row, problems := validateRecord(rec)
		if len(problems) > 0 {
			rejections = append(rejections, Rejection{
				Line:    rec.Line,
				AssetID: strings.TrimSpace(field(rec, importcsv.ColAssetID)),
				Raw:     rec.RawRow(),
				Message: strings.Join(problems, "; "),
			})
			continue
		}
		accepted = append(accepted, row)
	}

	return accepted, rejections
}

// validateRecord runs every check against one record and collects every
// problem found, rather than stopping at the first — a row missing
// asset_id and carrying a bad date reports both in one Rejection instead of
// making the user fix one issue at a time.
func validateRecord(rec importcsv.Record) (AcceptedRow, []string) {
	var problems []string

	assetID := strings.TrimSpace(field(rec, importcsv.ColAssetID))
	assetType := strings.TrimSpace(field(rec, importcsv.ColAssetType))
	assetName := strings.TrimSpace(field(rec, importcsv.ColAssetName))

	if assetID == "" {
		problems = append(problems, "asset_id is required")
	}
	if assetType == "" {
		problems = append(problems, "asset_type is required")
	}
	if assetName == "" {
		problems = append(problems, "asset_name is required")
	}

	voltageKV, err := parseOptionalFloat("voltage_kv", field(rec, importcsv.ColVoltageKV))
	if err != nil {
		problems = append(problems, err.Error())
	}
	ratingKVA, err := parseOptionalFloat("rating_kva", field(rec, importcsv.ColRatingKVA))
	if err != nil {
		problems = append(problems, err.Error())
	}
	commissionedDate, err := parseOptionalDate(field(rec, importcsv.ColCommissionedDate))
	if err != nil {
		problems = append(problems, err.Error())
	}

	row := AcceptedRow{
		Line:              rec.Line,
		AssetID:           assetID,
		ParentAssetID:     optionalString(field(rec, importcsv.ColParentAssetID)),
		AssetType:         assetType,
		AssetName:         assetName,
		OperationalStatus: strings.TrimSpace(field(rec, importcsv.ColOperationalStatus)),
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

// optionalString trims s and returns nil for a blank value, so a blank CSV
// cell becomes SQL NULL rather than an empty string.
func optionalString(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// parseOptionalFloat parses a numeric CSV cell. A blank cell is not an
// error — it becomes SQL NULL. A non-blank cell that fails to parse is,
// since the target column is `numeric` and cannot store it as text.
func parseOptionalFloat(fieldName, s string) (*float64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid number %q", fieldName, trimmed)
	}
	return &v, nil
}

// parseOptionalDate parses commissioned_date. A blank cell becomes SQL
// NULL; a non-blank cell that fails ParseCommissionedDate is a Rejection,
// since the target column is `date` and an unparseable value cannot be
// stored at all — see ParseCommissionedDate's doc comment for the D/M/YY,
// day-first rule and its century pivot.
func parseOptionalDate(s string) (*time.Time, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
	t, err := ParseCommissionedDate(trimmed)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
