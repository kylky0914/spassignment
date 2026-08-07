// rules_upsert_test.go covers ticket 07: the Structural Field check and the
// Inserted/Updated/Unchanged classification rules_upsert.go adds. Both are
// exercised through Validate — the public entry point — rather than the
// unexported helpers directly, matching the rest of this package's tests.
package importvalidate_test

import (
	"strings"
	"testing"
	"time"

	"github.com/kylky0914/spassignment/api/internal/importcsv"
	"github.com/kylky0914/spassignment/api/internal/importvalidate"
)

func strPtr(s string) *string   { return &s }
func f64Ptr(f float64) *float64 { return &f }

func TestValidate_ExistingAssetTypeChange_IsDirectRejectionNamingBothValues(t *testing.T) {
	stored := map[string]importvalidate.StoredAsset{
		"TX-1": {AssetType: "TRANSFORMER", ParentAssetID: strPtr("SS-001"), AssetName: "T1", OperationalStatus: "IN_SERVICE"},
	}
	fields := []string{"TX-1", "SS-001", "LV_BOARD", "T1", "IN_SERVICE", "", "", "", "", "", ""}

	accepted, rejections := importvalidate.Validate([]importcsv.Record{recordAt(2, fields...)}, stored)

	if len(accepted) != 0 {
		t.Fatalf("accepted = %d rows, want 0", len(accepted))
	}
	if len(rejections) != 1 {
		t.Fatalf("rejections = %d, want 1", len(rejections))
	}
	rej := rejections[0]
	if rej.Kind != importvalidate.DirectRejection {
		t.Errorf("Kind = %q, want %q", rej.Kind, importvalidate.DirectRejection)
	}
	if !strings.Contains(rej.Message, "asset_type") {
		t.Errorf("Message = %q, want it to name asset_type", rej.Message)
	}
	if !strings.Contains(rej.Message, `"TRANSFORMER"`) || !strings.Contains(rej.Message, `"LV_BOARD"`) {
		t.Errorf("Message = %q, want both the stored (%q) and submitted (%q) value", rej.Message, "TRANSFORMER", "LV_BOARD")
	}
}

func TestValidate_ExistingAssetParentChange_IsDirectRejectionNamingBothValues(t *testing.T) {
	stored := map[string]importvalidate.StoredAsset{
		"TX-1": {AssetType: "TRANSFORMER", ParentAssetID: strPtr("SS-001"), AssetName: "T1", OperationalStatus: "IN_SERVICE"},
	}
	fields := []string{"TX-1", "SS-999", "TRANSFORMER", "T1", "IN_SERVICE", "", "", "", "", "", ""}

	_, rejections := importvalidate.Validate([]importcsv.Record{recordAt(2, fields...)}, stored)

	if len(rejections) != 1 {
		t.Fatalf("rejections = %d, want 1", len(rejections))
	}
	rej := rejections[0]
	if rej.Kind != importvalidate.DirectRejection {
		t.Errorf("Kind = %q, want %q", rej.Kind, importvalidate.DirectRejection)
	}
	if !strings.Contains(rej.Message, "parent_asset_id") {
		t.Errorf("Message = %q, want it to name parent_asset_id", rej.Message)
	}
	if !strings.Contains(rej.Message, `"SS-001"`) || !strings.Contains(rej.Message, `"SS-999"`) {
		t.Errorf("Message = %q, want both the stored (%q) and submitted (%q) value", rej.Message, "SS-001", "SS-999")
	}
}

func TestValidate_ExistingAssetParentBlanked_MessageNamesNoParent(t *testing.T) {
	stored := map[string]importvalidate.StoredAsset{
		"TX-1": {AssetType: "TRANSFORMER", ParentAssetID: strPtr("SS-001"), AssetName: "T1", OperationalStatus: "IN_SERVICE"},
	}
	fields := []string{"TX-1", "", "TRANSFORMER", "T1", "IN_SERVICE", "", "", "", "", "", ""}

	_, rejections := importvalidate.Validate([]importcsv.Record{recordAt(2, fields...)}, stored)

	var parentProblem *importvalidate.Rejection
	for i := range rejections {
		if strings.Contains(rejections[i].Message, "parent_asset_id is a Structural Field") {
			parentProblem = &rejections[i]
		}
	}
	if parentProblem == nil {
		t.Fatalf("no rejection named the parent_asset_id structural change; got: %+v", rejections)
	}
	if !strings.Contains(parentProblem.Message, "no parent") {
		t.Errorf("Message = %q, want it to spell out the submitted no-parent case", parentProblem.Message)
	}
	if !strings.Contains(parentProblem.Message, `"SS-001"`) {
		t.Errorf("Message = %q, want the stored value %q", parentProblem.Message, "SS-001")
	}
}

func TestValidate_UnknownAssetID_OutcomeIsInserted(t *testing.T) {
	fields := []string{"SS-NEW", "", "SUBSTATION", "New Substation", "IN_SERVICE", "", "", "", "", "", ""}

	accepted, rejections := importvalidate.Validate([]importcsv.Record{recordAt(2, fields...)}, nil)
	if len(rejections) != 0 {
		t.Fatalf("rejections = %d, want 0: %+v", len(rejections), rejections)
	}
	if len(accepted) != 1 {
		t.Fatalf("accepted = %d, want 1", len(accepted))
	}
	if accepted[0].Outcome != importvalidate.Inserted {
		t.Errorf("Outcome = %q, want %q", accepted[0].Outcome, importvalidate.Inserted)
	}
}

func TestValidate_ExistingAssetOneAttributeFieldDiffers_OutcomeIsUpdated(t *testing.T) {
	stored := map[string]importvalidate.StoredAsset{
		"SS-001": {
			AssetType: "SUBSTATION", AssetName: "Original Name", OperationalStatus: "IN_SERVICE",
		},
	}
	// Only asset_name differs from what is stored.
	fields := []string{"SS-001", "", "SUBSTATION", "Renamed", "IN_SERVICE", "", "", "", "", "", ""}

	accepted, rejections := importvalidate.Validate([]importcsv.Record{recordAt(2, fields...)}, stored)
	if len(rejections) != 0 {
		t.Fatalf("rejections = %d, want 0: %+v", len(rejections), rejections)
	}
	if len(accepted) != 1 {
		t.Fatalf("accepted = %d, want 1", len(accepted))
	}
	if accepted[0].Outcome != importvalidate.Updated {
		t.Errorf("Outcome = %q, want %q", accepted[0].Outcome, importvalidate.Updated)
	}
}

// TestValidate_ExistingAssetEveryFieldIdentical_OutcomeIsUnchanged pins the
// happy path: a byte-identical re-upload of a fully-populated row reports
// Unchanged.
func TestValidate_ExistingAssetEveryFieldIdentical_OutcomeIsUnchanged(t *testing.T) {
	commissioned := time.Date(2010, time.March, 12, 0, 0, 0, 0, time.UTC)
	stored := map[string]importvalidate.StoredAsset{
		"SS-001": {AssetType: "SUBSTATION", AssetName: "Aurora Substation", OperationalStatus: "IN_SERVICE"},
		"TX-1": {
			AssetType: "TRANSFORMER", ParentAssetID: strPtr("SS-001"),
			AssetName: "T1", OperationalStatus: "IN_SERVICE",
			VoltageKV: f64Ptr(22), RatingKVA: f64Ptr(2000),
			Manufacturer: strPtr("Acme"), Model: strPtr("M1"), SerialNumber: strPtr("SN1"),
			CommissionedDate: &commissioned,
		},
	}
	fields := []string{"TX-1", "SS-001", "TRANSFORMER", "T1", "IN_SERVICE", "22", "2000", "Acme", "M1", "SN1", "12/3/10"}

	accepted, rejections := importvalidate.Validate([]importcsv.Record{recordAt(2, fields...)}, stored)
	if len(rejections) != 0 {
		t.Fatalf("rejections = %d, want 0: %+v", len(rejections), rejections)
	}
	if len(accepted) != 1 {
		t.Fatalf("accepted = %d, want 1", len(accepted))
	}
	if accepted[0].Outcome != importvalidate.Unchanged {
		t.Errorf("Outcome = %q, want %q", accepted[0].Outcome, importvalidate.Unchanged)
	}
}

// TestValidate_ExistingAssetBlankOptionalFields_ReimportedIdentically_OutcomeIsUnchanged
// is the trap the ticket calls out by name: an Attribute Field absent from
// the CSV is nil in Go and NULL in Postgres, and NULL != NULL in SQL. If
// the comparison ever regresses to something NULL-unsafe, every row with
// any blank optional column would report Updated forever, on every
// re-upload, no matter how many times the same file is loaded.
func TestValidate_ExistingAssetBlankOptionalFields_ReimportedIdentically_OutcomeIsUnchanged(t *testing.T) {
	stored := map[string]importvalidate.StoredAsset{
		"SS-001": {
			AssetType: "SUBSTATION", AssetName: "Aurora Substation", OperationalStatus: "IN_SERVICE",
			// Every optional Attribute Field is nil/NULL, exactly as a row
			// with those CSV cells left blank produces.
			VoltageKV: nil, RatingKVA: nil, Manufacturer: nil, Model: nil,
			SerialNumber: nil, CommissionedDate: nil,
		},
	}
	fields := []string{"SS-001", "", "SUBSTATION", "Aurora Substation", "IN_SERVICE", "", "", "", "", "", ""}

	accepted, rejections := importvalidate.Validate([]importcsv.Record{recordAt(2, fields...)}, stored)
	if len(rejections) != 0 {
		t.Fatalf("rejections = %d, want 0: %+v", len(rejections), rejections)
	}
	if len(accepted) != 1 {
		t.Fatalf("accepted = %d, want 1", len(accepted))
	}
	if accepted[0].Outcome != importvalidate.Unchanged {
		t.Errorf("Outcome = %q, want %q — blank optional fields on both sides must compare equal, not as a phantom change", accepted[0].Outcome, importvalidate.Unchanged)
	}
}

// TestValidate_MixedFile_OneUpdatedRestUnchanged is the acceptance
// criterion "changing one Attribute Field on one row reports exactly one
// Updated and the rest Unchanged" — driven directly, without the HTTP
// layer, over three already-stored rows where only one's Attribute Field
// differs.
func TestValidate_MixedFile_OneUpdatedRestUnchanged(t *testing.T) {
	stored := map[string]importvalidate.StoredAsset{
		"SS-001": {AssetType: "SUBSTATION", AssetName: "Aurora", OperationalStatus: "IN_SERVICE"},
		"SS-002": {AssetType: "SUBSTATION", AssetName: "Boreal", OperationalStatus: "IN_SERVICE"},
		"SS-003": {AssetType: "SUBSTATION", AssetName: "Cascade", OperationalStatus: "IN_SERVICE"},
	}
	records := []importcsv.Record{
		recordAt(2, "SS-001", "", "SUBSTATION", "Aurora", "IN_SERVICE", "", "", "", "", "", ""),
		// The only row whose Attribute Field (asset_name) differs.
		recordAt(3, "SS-002", "", "SUBSTATION", "Boreal Renamed", "IN_SERVICE", "", "", "", "", "", ""),
		recordAt(4, "SS-003", "", "SUBSTATION", "Cascade", "IN_SERVICE", "", "", "", "", "", ""),
	}

	accepted, rejections := importvalidate.Validate(records, stored)
	if len(rejections) != 0 {
		t.Fatalf("rejections = %d, want 0: %+v", len(rejections), rejections)
	}
	if len(accepted) != 3 {
		t.Fatalf("accepted = %d, want 3", len(accepted))
	}

	var updated, unchanged int
	for _, row := range accepted {
		switch row.Outcome {
		case importvalidate.Updated:
			updated++
			if row.AssetID != "SS-002" {
				t.Errorf("Updated row = %q, want SS-002", row.AssetID)
			}
		case importvalidate.Unchanged:
			unchanged++
		}
	}
	if updated != 1 {
		t.Errorf("updated = %d, want 1", updated)
	}
	if unchanged != 2 {
		t.Errorf("unchanged = %d, want 2", unchanged)
	}
}
