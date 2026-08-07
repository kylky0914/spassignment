// rules_upsert.go holds the two per-row rules that only matter once a
// row's asset_id is already in the database: the Structural Field check
// docs/adr/0001-partial-import-with-constrained-upsert.md requires, and
// classifying an Accepted row as Inserted, Updated or Unchanged
// (CONTEXT.md). Both compare the same candidate row against the same
// StoredAsset, so they live together.
package importvalidate

import (
	"fmt"
	"time"
)

// checkStructuralFieldsUnchanged rejects a row that already exists in the
// database and attempts to change a Structural Field. Per ADR-0001 this is
// the one case an existing asset_id does not simply upsert: asset_type and
// parent_asset_id may never move once written, so an attempt is a Direct
// Rejection naming the field and both values — what is stored, what was
// submitted — rather than a silent no-op that would otherwise let a bad
// upstream extract quietly re-parent a subtree.
//
// A blank assetType is not compared here: checkRequiredFields already
// reports a missing asset_type, and every blank value would otherwise
// trivially "differ" from whatever is stored, duplicating that message
// under a more confusing one.
func checkStructuralFieldsUnchanged(assetID, assetType, parentAssetID string, stored map[string]StoredAsset) []string {
	existing, ok := stored[assetID]
	if !ok {
		return nil
	}

	var problems []string
	if assetType != "" && assetType != existing.AssetType {
		problems = append(problems, fmt.Sprintf(
			"asset_type is a Structural Field and cannot change on an existing Asset: stored %s, submitted %s",
			quoted(existing.AssetType), quoted(assetType),
		))
	}

	submittedParent := optionalString(parentAssetID)
	if !stringPtrEqual(existing.ParentAssetID, submittedParent) {
		problems = append(problems, fmt.Sprintf(
			"parent_asset_id is a Structural Field and cannot change on an existing Asset: stored %s, submitted %s",
			formatParentRef(existing.ParentAssetID), formatParentRef(submittedParent),
		))
	}

	return problems
}

// quoted renders a non-optional stored/submitted value for
// checkStructuralFieldsUnchanged's message.
func quoted(s string) string {
	return fmt.Sprintf("%q", s)
}

// formatParentRef renders an optional parent_asset_id, spelling out the
// no-parent case explicitly rather than printing an empty %q — a Substation
// stored with no parent should read as "no parent", not `""`.
func formatParentRef(id *string) string {
	if id == nil {
		return "no parent"
	}
	return quoted(*id)
}

// classifyOutcome reports which of Inserted, Updated or Unchanged an
// Accepted row is. It is only meaningful for a candidate that has already
// passed checkStructuralFieldsUnchanged — by this point asset_type and
// parent_asset_id are known to match whatever is stored, or the row is
// new — so only Attribute Fields (CONTEXT.md) are left to compare.
func classifyOutcome(row AcceptedRow, stored map[string]StoredAsset) Outcome {
	existing, ok := stored[row.AssetID]
	if !ok {
		return Inserted
	}
	if attributeFieldsEqual(row, existing) {
		return Unchanged
	}
	return Updated
}

// attributeFieldsEqual compares every Attribute Field (CONTEXT.md) between
// a candidate row and what is stored, in Go rather than SQL, specifically
// to avoid the trap plain SQL falls into: NULL != NULL. A field left blank
// on this Import and already NULL in the database must compare equal, or
// every re-upload of a file with any optional column blank would report
// "updated" instead of "unchanged" — see rules_upsert_test.go's pinning
// test for exactly this case.
func attributeFieldsEqual(row AcceptedRow, existing StoredAsset) bool {
	return row.AssetName == existing.AssetName &&
		row.OperationalStatus == existing.OperationalStatus &&
		floatPtrEqual(row.VoltageKV, existing.VoltageKV) &&
		floatPtrEqual(row.RatingKVA, existing.RatingKVA) &&
		stringPtrEqual(row.Manufacturer, existing.Manufacturer) &&
		stringPtrEqual(row.Model, existing.Model) &&
		stringPtrEqual(row.SerialNumber, existing.SerialNumber) &&
		timePtrEqual(row.CommissionedDate, existing.CommissionedDate)
}

// stringPtrEqual, floatPtrEqual and timePtrEqual treat two nil pointers as
// equal and two non-nil pointers as equal exactly when their pointees are —
// the nil-safe comparison a bare == on the pointers themselves cannot give.
func stringPtrEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func floatPtrEqual(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func timePtrEqual(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}
