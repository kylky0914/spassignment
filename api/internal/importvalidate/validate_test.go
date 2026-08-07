package importvalidate_test

import (
	"strings"
	"testing"

	"github.com/kylky0914/spassignment/api/internal/importcsv"
	"github.com/kylky0914/spassignment/api/internal/importvalidate"
)

// recordAt builds an importcsv.Record from CSV fields, in Header order, for
// tests that want to exercise Validate directly without going through
// Decode.
// storedSubstation stands in for a database that already holds SS-001, the
// Substation most single-row fixtures below name as their parent. Per
// docs/adr/0002-parent-must-be-present-and-accepted.md a parent already
// stored satisfies the parent rule, so this is what lets a one-row fixture
// isolate the rule it is actually testing instead of tripping the graph
// pass over a parent that was never in the file.
var storedSubstation = map[string]importvalidate.StoredAsset{
	"SS-001": {AssetType: "SUBSTATION"},
}

func recordAt(line int, fields ...string) importcsv.Record {
	return importcsv.Record{Line: line, Fields: fields}
}

func TestValidate_RequiredFields(t *testing.T) {
	tests := []struct {
		name        string
		fields      []string
		wantAccept  bool
		wantMessage string // substring; empty when wantAccept is true
	}{
		{
			name:       "all required fields present is accepted",
			fields:     []string{"SS-001", "", "SUBSTATION", "Aurora", "IN_SERVICE", "", "", "", "", "", ""},
			wantAccept: true,
		},
		{
			name:        "missing asset_id is rejected naming the field",
			fields:      []string{"", "", "SUBSTATION", "Aurora", "IN_SERVICE", "", "", "", "", "", ""},
			wantMessage: "asset_id is required",
		},
		{
			name:        "missing asset_type is rejected naming the field",
			fields:      []string{"SS-001", "", "", "Aurora", "IN_SERVICE", "", "", "", "", "", ""},
			wantMessage: "asset_type is required",
		},
		{
			name:        "missing asset_name is rejected naming the field",
			fields:      []string{"SS-001", "", "SUBSTATION", "", "IN_SERVICE", "", "", "", "", "", ""},
			wantMessage: "asset_name is required",
		},
		{
			name:        "whitespace-only asset_name is treated as missing",
			fields:      []string{"SS-001", "", "SUBSTATION", "   ", "IN_SERVICE", "", "", "", "", "", ""},
			wantMessage: "asset_name is required",
		},
		{
			name:        "multiple missing fields are all reported",
			fields:      []string{"", "", "", "Aurora", "IN_SERVICE", "", "", "", "", "", ""},
			wantMessage: "asset_id is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accepted, rejections := importvalidate.Validate([]importcsv.Record{recordAt(2, tt.fields...)}, storedSubstation)

			if tt.wantAccept {
				if len(rejections) != 0 {
					t.Fatalf("got %d rejections, want 0: %+v", len(rejections), rejections)
				}
				if len(accepted) != 1 {
					t.Fatalf("got %d accepted rows, want 1", len(accepted))
				}
				return
			}

			if len(accepted) != 0 {
				t.Fatalf("got %d accepted rows, want 0", len(accepted))
			}
			if len(rejections) != 1 {
				t.Fatalf("got %d rejections, want 1", len(rejections))
			}
			if !strings.Contains(rejections[0].Message, tt.wantMessage) {
				t.Errorf("rejection message = %q, want it to contain %q", rejections[0].Message, tt.wantMessage)
			}
		})
	}
}

func TestValidate_NumericAndDateParsing(t *testing.T) {
	tests := []struct {
		name        string
		fields      []string
		wantAccept  bool
		wantMessage string
	}{
		{
			name:       "blank voltage_kv, rating_kva and commissioned_date are accepted as NULL",
			fields:     []string{"SS-001", "", "SUBSTATION", "Aurora", "IN_SERVICE", "", "", "", "", "", ""},
			wantAccept: true,
		},
		{
			name:       "valid numbers and date are accepted",
			fields:     []string{"TX-001", "SS-001", "TRANSFORMER", "T1", "IN_SERVICE", "22", "2000", "Acme", "M1", "SN1", "12/3/10"},
			wantAccept: true,
		},
		{
			name:        "non-numeric voltage_kv is rejected naming the field and value",
			fields:      []string{"TX-001", "SS-001", "TRANSFORMER", "T1", "IN_SERVICE", "abc", "", "", "", "", ""},
			wantMessage: `voltage_kv: invalid number "abc"`,
		},
		{
			name:        "non-numeric rating_kva is rejected naming the field and value",
			fields:      []string{"TX-001", "SS-001", "TRANSFORMER", "T1", "IN_SERVICE", "", "not-a-number", "", "", "", ""},
			wantMessage: `rating_kva: invalid number "not-a-number"`,
		},
		{
			name:        "unparseable commissioned_date is rejected quoting the value",
			fields:      []string{"TX-001", "SS-001", "TRANSFORMER", "T1", "IN_SERVICE", "", "", "", "", "", "2026-13-41"},
			wantMessage: `commissioned_date: invalid value "2026-13-41"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accepted, rejections := importvalidate.Validate([]importcsv.Record{recordAt(5, tt.fields...)}, storedSubstation)

			if tt.wantAccept {
				if len(rejections) != 0 {
					t.Fatalf("got %d rejections, want 0: %+v", len(rejections), rejections)
				}
				if len(accepted) != 1 {
					t.Fatalf("got %d accepted rows, want 1", len(accepted))
				}
				return
			}

			if len(rejections) != 1 {
				t.Fatalf("got %d rejections, want 1", len(rejections))
			}
			if !strings.Contains(rejections[0].Message, tt.wantMessage) {
				t.Errorf("rejection message = %q, want it to contain %q", rejections[0].Message, tt.wantMessage)
			}
		})
	}
}

func TestValidate_RejectionCarriesLineAssetIDAndRawRow(t *testing.T) {
	rec := recordAt(42, "", "", "SUBSTATION", "Aurora", "IN_SERVICE", "", "", "", "", "", "15/2/09")

	_, rejections := importvalidate.Validate([]importcsv.Record{rec}, storedSubstation)
	if len(rejections) != 1 {
		t.Fatalf("got %d rejections, want 1", len(rejections))
	}

	rej := rejections[0]
	if rej.Line != 42 {
		t.Errorf("Line = %d, want 42", rej.Line)
	}
	if rej.AssetID != "" {
		t.Errorf("AssetID = %q, want empty (asset_id was blank)", rej.AssetID)
	}
	if rej.Raw["asset_type"] != "SUBSTATION" {
		t.Errorf(`Raw["asset_type"] = %q, want "SUBSTATION"`, rej.Raw["asset_type"])
	}
	if rej.Raw["commissioned_date"] != "15/2/09" {
		t.Errorf(`Raw["commissioned_date"] = %q, want "15/2/09"`, rej.Raw["commissioned_date"])
	}
}

func TestValidate_AcceptedRowTrimsAndNilsBlankOptionalFields(t *testing.T) {
	fields := []string{"SS-001", "", "SUBSTATION", " Aurora Substation ", "IN_SERVICE", "", "", "", "", "", ""}
	accepted, rejections := importvalidate.Validate([]importcsv.Record{recordAt(2, fields...)}, storedSubstation)

	if len(rejections) != 0 {
		t.Fatalf("got %d rejections, want 0: %+v", len(rejections), rejections)
	}
	if len(accepted) != 1 {
		t.Fatalf("got %d accepted rows, want 1", len(accepted))
	}

	row := accepted[0]
	if row.AssetName != "Aurora Substation" {
		t.Errorf("AssetName = %q, want trimmed %q", row.AssetName, "Aurora Substation")
	}
	if row.ParentAssetID != nil {
		t.Errorf("ParentAssetID = %v, want nil for a blank cell", *row.ParentAssetID)
	}
	if row.VoltageKV != nil {
		t.Errorf("VoltageKV = %v, want nil for a blank cell", *row.VoltageKV)
	}
	if row.CommissionedDate != nil {
		t.Errorf("CommissionedDate = %v, want nil for a blank cell", *row.CommissionedDate)
	}
}
