// Package importcsv turns an uploaded CSV file into positional records plus
// each record's physical line number. It owns the header check and the
// line-number arithmetic and emits no domain judgements — required fields,
// known Asset Types, parseable dates and everything else belongs to
// internal/importvalidate. See ticket 04's module-boundary decision.
package importcsv

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Header is the exact, ordered column set every uploaded CSV must declare.
// Order matters — a row with the right column names in the wrong order is
// still a wrong header, since Validate reads fields positionally.
var Header = []string{
	"asset_id", "parent_asset_id", "asset_type", "asset_name",
	"operational_status", "voltage_kv", "rating_kva", "manufacturer",
	"model", "serial_number", "commissioned_date",
}

// Column indexes into Record.Fields, in Header's order.
const (
	ColAssetID = iota
	ColParentAssetID
	ColAssetType
	ColAssetName
	ColOperationalStatus
	ColVoltageKV
	ColRatingKVA
	ColManufacturer
	ColModel
	ColSerialNumber
	ColCommissionedDate
)

// HeaderError reports a missing or incorrect header row. It is a distinct
// error type — not a generic parse error — so the HTTP layer can report it
// as one clear message instead of the hundreds of confusing per-row errors
// a misaligned header would otherwise produce (every data row would then be
// read against the wrong column positions).
type HeaderError struct {
	// Got is the header row actually read. Nil when the file had no rows
	// at all.
	Got []string
}

func (e *HeaderError) Error() string {
	want := strings.Join(Header, ",")
	if len(e.Got) == 0 {
		return fmt.Sprintf("missing header row: expected %q", want)
	}
	return fmt.Sprintf("wrong header row: expected %q, got %q", want, strings.Join(e.Got, ","))
}

// Record is one decoded data row: its fields in Header order, and the
// physical line of the CSV file it starts on.
type Record struct {
	// Line is 1-indexed and counts physical newlines, including ones
	// embedded inside a quoted multi-line field — see nextRecordLine.
	Line int
	// Fields holds exactly len(Header) values, in Header's order.
	Fields []string
}

// RawRow returns the record's fields keyed by their CSV column name, for
// reporting "the raw row as submitted" on a Rejection. Deliberately keyed
// by the original snake_case CSV header — not the API's usual camelCase —
// since this is the file's own vocabulary, not a domain response shape.
func (r Record) RawRow() map[string]string {
	raw := make(map[string]string, len(Header))
	for i, name := range Header {
		if i < len(r.Fields) {
			raw[name] = r.Fields[i]
		}
	}
	return raw
}

// Decode reads r as CSV, checks the header against Header exactly, and
// returns every data record with its physical line number. It performs no
// domain validation of field values — see internal/importvalidate.
//
// Field-count mismatches on data rows (a common way real CSVs break) are
// caught by encoding/csv itself once the header fixes the expected column
// count, and surface as a *csv.ParseError carrying the parser's own line
// number, which the caller can surface directly.
func Decode(r io.Reader) ([]Record, error) {
	csvReader := csv.NewReader(r)

	headerFields, err := csvReader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, &HeaderError{}
		}
		return nil, fmt.Errorf("importcsv: read header: %w", err)
	}
	if !equalHeader(headerFields) {
		return nil, &HeaderError{Got: headerFields}
	}

	var records []Record

	// line and newlinesInLastRecord describe the most recently emitted
	// record (the header, initially — occupies line 1 with no embedded
	// newlines of its own, since a header is never expected to be a
	// quoted multi-line value). Each new record's own line is the
	// previous record's line, plus one for the newline that ends it,
	// plus however many additional newlines were embedded inside the
	// previous record — exactly the "1 + embedded newlines" rule ticket
	// 04 specifies, applied one record at a time so a quoted multi-line
	// value cannot throw off any later record's count.
	line := 1
	newlinesInLastRecord := 0

	for {
		fields, err := csvReader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// Syntax-level failures (bad quoting, wrong field count,
			// …) use the line number encoding/csv reports for itself
			// via *csv.ParseError, not our own arithmetic.
			return nil, fmt.Errorf("importcsv: %w", err)
		}

		line = line + 1 + newlinesInLastRecord
		newlinesInLastRecord = embeddedNewlines(fields)

		records = append(records, Record{Line: line, Fields: fields})
	}

	return records, nil
}

// embeddedNewlines counts the newline characters inside a record's
// fields — i.e. how many additional physical lines the record occupies
// beyond its first. encoding/csv normalises a quoted field's internal
// line endings ("\r\n" or "\r") to a bare "\n" (verified empirically
// against the installed toolchain), so counting "\n" alone is exactly
// correct regardless of the file's original line-ending style.
func embeddedNewlines(fields []string) int {
	n := 0
	for _, f := range fields {
		n += strings.Count(f, "\n")
	}
	return n
}

func equalHeader(got []string) bool {
	if len(got) != len(Header) {
		return false
	}
	for i, name := range Header {
		if got[i] != name {
			return false
		}
	}
	return true
}
