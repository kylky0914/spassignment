// rules_hierarchy.go holds the §4.1 rules that need a lookup table built
// from the whole file rather than just the one row: asset_id uniqueness,
// and the Permitted Parent check (docs/adr/0003) when both an Asset's own
// and its parent's Asset Type can be read off the file. Root Resolution,
// cycle detection and "does this parent exist anywhere at all" are a
// different, graph-shaped problem — ticket 06, not here; see the package
// doc comment in validate.go.
package importvalidate

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/kylky0914/spassignment/api/internal/domain"
	"github.com/kylky0914/spassignment/api/internal/importcsv"
)

// fileIndex is the lookup table Validate builds once, up front, from every
// record in the file — regardless of whether that record itself turns out
// to be valid. A row's asset_id/asset_type pair still tells another row
// what its parent's Asset Type is even if the row itself is later
// Rejected for an unrelated reason (TX-DUP is a case in point: both its
// rows are Rejected as duplicates, but neither is any other row's parent
// here).
type fileIndex struct {
	// typeByID maps an asset_id to its asset_type, but only when that
	// asset_id appears exactly once in the file. A duplicated asset_id
	// resolves to nothing here — CONTEXT.md's Accepted Set language
	// applies just as much to this lookup: neither of two rows sharing an
	// ID can be shown to be authoritative, so a row naming it as a parent
	// cannot have its Permitted Parent check decided from this file.
	typeByID map[string]string

	// duplicateLines maps an asset_id that appears more than once to
	// every physical line it appears on, so checkDuplicateAssetID can
	// name them.
	duplicateLines map[string][]int
}

// buildFileIndex reads every record's asset_id/asset_type once, before any
// row is judged, so a rule can resolve a parent's Asset Type however far
// away in the file it appears — ASSIGNMENT.md §2's "a child may appear
// before its parent" requirement. Blank asset_ids are excluded entirely:
// they are already reported by checkRequiredFields, and grouping every
// blank-ID row together as "duplicates of each other" would be a false
// and confusing rejection reason.
func buildFileIndex(records []importcsv.Record) fileIndex {
	linesByID := make(map[string][]int)
	typeByIDRaw := make(map[string]string)

	for _, rec := range records {
		assetID := strings.TrimSpace(field(rec, importcsv.ColAssetID))
		if assetID == "" {
			continue
		}
		linesByID[assetID] = append(linesByID[assetID], rec.Line)
		typeByIDRaw[assetID] = strings.TrimSpace(field(rec, importcsv.ColAssetType))
	}

	typeByID := make(map[string]string, len(linesByID))
	duplicateLines := make(map[string][]int)
	for assetID, lines := range linesByID {
		if len(lines) > 1 {
			duplicateLines[assetID] = lines
			continue
		}
		typeByID[assetID] = typeByIDRaw[assetID]
	}

	return fileIndex{typeByID: typeByID, duplicateLines: duplicateLines}
}

// checkDuplicateAssetID rejects every row sharing an asset_id with at
// least one other row in the file — CONTEXT.md is explicit that BOTH (or
// all) rows are Rejected, since neither can be shown to be authoritative
// over the other.
func checkDuplicateAssetID(assetID string, index fileIndex) []string {
	lines, duplicated := index.duplicateLines[assetID]
	if !duplicated {
		return nil
	}
	return []string{fmt.Sprintf(
		"asset_id %q is not unique in this file (also appears on line(s) %s); neither row can be treated as authoritative",
		assetID, joinLines(lines),
	)}
}

// checkHierarchy applies every hierarchy rule from ASSIGNMENT.md §4.1 that
// this ticket can decide from one row plus fileIndex: an Asset naming
// itself as its own parent, a Substation carrying a parent, a
// non-Substation carrying none, and — only when both this row's and its
// parent's Asset Type are known — the Permitted Parent check from
// docs/adr/0003. It deliberately stops deciding the moment it would need
// more than that: an unknown asset_type defers entirely to
// checkAssetType's message, and a parent whose Asset Type cannot be read
// off the file (absent, or itself duplicated) is left for ticket 06.
func checkHierarchy(assetID, assetType, parentAssetID string, index fileIndex) []string {
	if parentAssetID != "" && parentAssetID == assetID {
		return []string{fmt.Sprintf("asset_id %q cannot be its own parent_asset_id", assetID)}
	}

	if !domain.AssetType(assetType).IsKnown() {
		// checkAssetType already reports the unsupported value; the
		// Permitted Parent table has no entry to check this row against.
		return nil
	}
	permitted, _ := domain.PermittedParentOf(domain.AssetType(assetType))

	if permitted == domain.NoParent {
		if parentAssetID != "" {
			return []string{fmt.Sprintf(
				"%s must not have a parent_asset_id (got %q)", assetType, parentAssetID,
			)}
		}
		return nil
	}

	if parentAssetID == "" {
		return []string{fmt.Sprintf(
			"%s requires a parent_asset_id (permitted parent type: %s)", assetType, permitted,
		)}
	}

	parentType, known := index.typeByID[parentAssetID]
	if !known {
		// Not decidable from this file alone — either parentAssetID
		// appears nowhere in it, or it is itself duplicated. Either way
		// this is "does the parent exist" territory: ticket 06, not
		// this rule.
		return nil
	}

	if parentType != string(permitted) {
		return []string{fmt.Sprintf(
			"%s requires a parent of type %s, but parent_asset_id %q is a %s",
			assetType, permitted, parentAssetID, parentType,
		)}
	}

	return nil
}

// joinLines formats a slice of physical line numbers as "89, 90".
func joinLines(lines []int) string {
	parts := make([]string, len(lines))
	for i, line := range lines {
		parts[i] = strconv.Itoa(line)
	}
	return strings.Join(parts, ", ")
}
