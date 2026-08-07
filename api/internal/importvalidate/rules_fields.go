// rules_fields.go holds every §4.1 rule decidable from one field of one
// row, with no lookup table at all — required-field presence, known Asset
// Type / Operational Status membership, and rating_kva's sign. Rules that
// need a lookup built from the whole file (asset_id uniqueness, the
// Permitted Parent check) live in rules_hierarchy.go.
package importvalidate

import (
	"fmt"

	"github.com/kylky0914/spassignment/api/internal/domain"
)

// checkRequiredFields is ticket 04's rule, unchanged: asset_id, asset_type
// and asset_name must all be present.
func checkRequiredFields(assetID, assetType, assetName string) []string {
	var problems []string
	if assetID == "" {
		problems = append(problems, "asset_id is required")
	}
	if assetType == "" {
		problems = append(problems, "asset_type is required")
	}
	if assetName == "" {
		problems = append(problems, "asset_name is required")
	}
	return problems
}

// checkAssetType rejects an asset_type outside ASSIGNMENT.md §3's table —
// "GENERATOR" is the planted example — naming the submitted value. A blank
// value is reported by checkRequiredFields instead, so this stays silent
// on it rather than reporting the same field twice.
func checkAssetType(assetType string) []string {
	if assetType == "" {
		return nil
	}
	if !domain.AssetType(assetType).IsKnown() {
		return []string{fmt.Sprintf("unsupported asset_type %q", assetType)}
	}
	return nil
}

// checkOperationalStatus rejects an operational_status outside
// ASSIGNMENT.md §3's three-value set, naming the submitted value. A blank
// value is reported as missing rather than "unsupported \"\"", since that
// is the clearer message for a user fixing the CSV — the column is
// NOT NULL, so a blank cell is exactly as broken as an absent one.
func checkOperationalStatus(operationalStatus string) []string {
	if operationalStatus == "" {
		return []string{"operational_status is required"}
	}
	if !domain.OperationalStatus(operationalStatus).IsKnown() {
		return []string{fmt.Sprintf("unsupported operational_status %q", operationalStatus)}
	}
	return nil
}

// checkNonNegativeRatingKVA rejects a rating_kva below zero.
// ratingKVA is nil for a blank cell, which is not an error.
func checkNonNegativeRatingKVA(ratingKVA *float64) []string {
	if ratingKVA != nil && *ratingKVA < 0 {
		return []string{fmt.Sprintf("rating_kva cannot be negative: %v", *ratingKVA)}
	}
	return nil
}
