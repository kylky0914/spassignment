package importcsv_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/kylky0914/spassignment/api/internal/importcsv"
)

const validHeader = "asset_id,parent_asset_id,asset_type,asset_name,operational_status,voltage_kv,rating_kva,manufacturer,model,serial_number,commissioned_date"

// TestDecode_LineNumbering is the table-driven test ticket 04 requires for
// the physical line-number arithmetic, including a fixture with an embedded
// newline inside a quoted field — the supplied grid_assets.csv contains
// none, so this behaviour cannot be exercised against it.
func TestDecode_LineNumbering(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantLines []int
	}{
		{
			name: "two ordinary rows",
			input: validHeader + "\n" +
				"SS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
				"TX-001,SS-001,TRANSFORMER,Aurora T1,IN_SERVICE,22,2000,,,TX-1,12/3/10\n",
			wantLines: []int{2, 3},
		},
		{
			name: "quoted field containing an embedded newline pushes the next record down",
			// Row 1 (line 2) has a quoted asset_name containing one
			// embedded newline, so it physically spans lines 2-3. Row 2
			// must therefore start at line 4, not line 3.
			input: validHeader + "\n" +
				"SS-001,,SUBSTATION,\"Aurora\nSubstation\",IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
				"TX-001,SS-001,TRANSFORMER,Aurora T1,IN_SERVICE,22,2000,,,TX-1,12/3/10\n",
			wantLines: []int{2, 4},
		},
		{
			name: "two consecutive quoted multi-line fields",
			// Row 1 spans lines 2-3 (one embedded newline). Row 2 must
			// start at line 4, and itself spans lines 4-6 (two embedded
			// newlines). Row 3 must start at line 7.
			input: validHeader + "\n" +
				"SS-001,,SUBSTATION,\"Aurora\nSubstation\",IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
				"TX-001,SS-001,TRANSFORMER,\"Line1\nLine2\nLine3\",IN_SERVICE,22,2000,,,TX-1,12/3/10\n" +
				"TX-002,SS-001,TRANSFORMER,Aurora T2,IN_SERVICE,22,1000,,,TX-2,12/4/11\n",
			wantLines: []int{2, 4, 7},
		},
		{
			name:      "single row, no header trailing newline quirk",
			input:     validHeader + "\nSS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09",
			wantLines: []int{2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			records, err := importcsv.Decode(strings.NewReader(tt.input))
			if err != nil {
				t.Fatalf("Decode() error = %v", err)
			}

			if len(records) != len(tt.wantLines) {
				t.Fatalf("got %d records, want %d", len(records), len(tt.wantLines))
			}
			for i, want := range tt.wantLines {
				if records[i].Line != want {
					t.Errorf("record[%d].Line = %d, want %d", i, records[i].Line, want)
				}
			}
		})
	}
}

func TestDecode_ValidFile_ReturnsFieldsInHeaderOrder(t *testing.T) {
	input := validHeader + "\nSS-001,,SUBSTATION,Aurora Substation,IN_SERVICE,22,,,,SUB-1,15/2/09\n"

	records, err := importcsv.Decode(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}

	rec := records[0]
	if got := rec.Fields[importcsv.ColAssetID]; got != "SS-001" {
		t.Errorf("ColAssetID = %q, want %q", got, "SS-001")
	}
	if got := rec.Fields[importcsv.ColAssetType]; got != "SUBSTATION" {
		t.Errorf("ColAssetType = %q, want %q", got, "SUBSTATION")
	}
	if got := rec.Fields[importcsv.ColCommissionedDate]; got != "15/2/09" {
		t.Errorf("ColCommissionedDate = %q, want %q", got, "15/2/09")
	}

	raw := rec.RawRow()
	if raw["asset_id"] != "SS-001" {
		t.Errorf(`RawRow()["asset_id"] = %q, want "SS-001"`, raw["asset_id"])
	}
	if raw["asset_type"] != "SUBSTATION" {
		t.Errorf(`RawRow()["asset_type"] = %q, want "SUBSTATION"`, raw["asset_type"])
	}
}

func TestDecode_HeaderProblems(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "empty file", input: ""},
		{name: "wrong column names", input: "id,parent,type,name\nSS-001,,SUBSTATION,Aurora\n"},
		{name: "right names wrong order", input: "parent_asset_id,asset_id,asset_type,asset_name,operational_status,voltage_kv,rating_kva,manufacturer,model,serial_number,commissioned_date\n"},
		{name: "missing a column", input: strings.TrimSuffix(validHeader, ",commissioned_date") + "\n"},
		{name: "only a blank line", input: "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := importcsv.Decode(strings.NewReader(tt.input))
			if err == nil {
				t.Fatal("Decode() error = nil, want a HeaderError")
			}

			var headerErr *importcsv.HeaderError
			if !errors.As(err, &headerErr) {
				t.Fatalf("Decode() error = %T (%v), want *importcsv.HeaderError", err, err)
			}
			if headerErr.Error() == "" {
				t.Error("HeaderError.Error() is empty")
			}
		})
	}
}

// TestDecode_SyntaxError_ReportsParserLine proves a file that is not valid
// CSV fails with the line number the parser itself reports, per ticket 04.
func TestDecode_SyntaxError_ReportsParserLine(t *testing.T) {
	// Row 2 has one field fewer than the header declares, which
	// encoding/csv rejects once FieldsPerRecord is fixed by the header.
	input := validHeader + "\n" +
		"SS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09\n" +
		"TX-001,SS-001,TRANSFORMER,Aurora T1,IN_SERVICE,22,2000,,,TX-1\n"

	_, err := importcsv.Decode(strings.NewReader(input))
	if err == nil {
		t.Fatal("Decode() error = nil, want a parse error")
	}
	if !strings.Contains(err.Error(), "line 3") {
		t.Errorf("Decode() error = %q, want it to name line 3 (the parser's own line report)", err.Error())
	}
}

func TestDecode_NoDataRows_ReturnsEmptySlice(t *testing.T) {
	records, err := importcsv.Decode(strings.NewReader(validHeader + "\n"))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("got %d records, want 0", len(records))
	}
}
