package importcsv

import (
	"encoding/csv"
	"io"
)

// MaxImportRows is the per-upload data-row cap docs/adr/0007 sets: an
// Import may contain at most this many data rows, not counting the header.
// A file exceeding it is a Refused Import (CONTEXT.md) — declined whole,
// before validation runs, producing no row outcomes at all.
//
// This constant is the single Go-side source of truth: httpapi's handler
// enforces the cap by calling CountDataRows with it, and every message that
// names the limit derives it from here rather than repeating 2000 as a
// literal. Go and the browser cannot share one physical constant across the
// language boundary — see web/src/api/imports.ts's MAX_IMPORT_ROWS for how
// the frontend copy of this number is kept from silently drifting.
const MaxImportRows = 2000

// CountDataRows reports how many CSV data rows r holds — not counting the
// header — and whether that count exceeds limit. It stops reading the
// moment the answer is known, i.e. the instant count exceeds limit, so an
// oversized upload is never read in full: for a multi-gigabyte file this is
// the difference between refusing it after a couple thousand rows' worth of
// bytes and reading (or decoding) the whole thing first. See
// docs/adr/0007-upload-size-limit.md and the ticket 08 report for why that
// distinction matters even though ParseMultipartForm may already have
// spilled the upload to a temp file by the time this runs.
//
// It deliberately shares encoding/csv with Decode rather than a byte-level
// newline count: encoding/csv treats a quoted field's embedded newlines as
// part of that field, not a row boundary, so a legal row with a multi-line
// value still counts as exactly one row. A naive strings.Count(data, "\n")
// would over-count such a file and refuse it wrongly — precisely the trap
// docs/adr/0007 calls out, and rowcount_test.go proves against directly.
//
// CountDataRows performs no other validation. A file that is not valid CSV
// syntax simply stops the count wherever the syntax breaks, without
// reporting exceeded — Decode remains the single place that classifies a
// syntax error (see decode.go's module-boundary comment), so a caller that
// gets exceeded=false here must still call Decode to learn whether the file
// was actually well-formed.
func CountDataRows(r io.Reader, limit int) (count int, exceeded bool) {
	csvReader := csv.NewReader(r)
	// Row counting cares only about row boundaries, not about whether every
	// row has the right number of fields — that judgment belongs to
	// Decode. Leaving the field count unconstrained means a column
	// mismatch later in the file can't make an oversized file undercounted
	// before the cap is reached, and can't abort counting early on a row
	// Decode would reject anyway for an unrelated reason.
	csvReader.FieldsPerRecord = -1
	// The returned slice is discarded immediately below, so let csv.Reader
	// reuse its backing array across calls instead of allocating one per
	// row — counting is meant to be cheap.
	csvReader.ReuseRecord = true

	// The header row is never a data row, whatever it contains — Decode is
	// the single place that judges whether it is the *right* header.
	if _, err := csvReader.Read(); err != nil {
		return 0, false
	}

	for {
		if _, err := csvReader.Read(); err != nil {
			return count, false
		}
		count++
		if count > limit {
			return count, true
		}
	}
}
