// rules_graph.go holds the second Validation pass: the one that cannot be
// done row by row.
//
// docs/csv-findings.md makes the case concretely. PNL-CY-D breaks no per-row
// rule — its fields parse, its Asset Type is known, and its parent is
// exactly the Asset Type the Permitted Parent table requires. It is invalid
// only because walking its parent chain never reaches a Substation.
// Implementing ASSIGNMENT.md §4.1's bullets as independent row predicates
// accepts that row and then fails on the foreign key.
//
// So this pass runs over everything the per-row pass left standing, and it
// repeats. Per docs/adr/0002-parent-must-be-present-and-accepted.md a parent
// reference resolves against the Accepted Set plus what is already stored,
// never against the raw file — a Rejected row is never persisted, so a row
// naming it as a parent cannot be persisted either. Rejecting a row removes
// it from the Accepted Set, which can invalidate its descendants, so the
// pass repeats until the set stops changing.
package importvalidate

import (
	"fmt"

	"github.com/kylky0914/spassignment/api/internal/domain"
)

// resolveGraph runs the fixpoint over candidates and returns the survivors
// plus every Rejection the graph pass produced.
//
// fileAssetIDs is every asset_id that appeared anywhere in the file,
// including on rows the per-row pass already Rejected. It is what
// distinguishes the two reasons a parent can fail to resolve, and therefore
// the two Rejection kinds:
//
//   - the parent appeared in this file but is not in the Accepted Set — the
//     row is only invalid because an ancestor was Rejected, so it is a
//     Cascade Rejection and clears on its own once the ancestor is fixed
//   - the parent appears nowhere at all, neither in the file nor in the
//     database — nothing will clear it but the user adding the parent, so it
//     is a Direct Rejection
//
// Collapsing those two into one message would tell an asset data manager
// they have N problems to fix when some number of them are symptoms.
func resolveGraph(
	candidates []AcceptedRow,
	storedTypes map[string]string,
	fileAssetIDs map[string]bool,
) ([]AcceptedRow, []Rejection) {
	surviving := candidates
	var rejections []Rejection

	// Each iteration removes at least one row or stops, so this terminates
	// in at most len(candidates) passes.
	for {
		byID := indexByID(surviving)
		var kept []AcceptedRow
		var removed []Rejection

		for _, row := range surviving {
			if problem := checkParentResolves(row, byID, storedTypes, fileAssetIDs); problem != nil {
				removed = append(removed, *problem)
				continue
			}
			kept = append(kept, row)
		}

		rejections = append(rejections, removed...)
		surviving = kept

		if len(removed) == 0 {
			break
		}
	}

	// Root Resolution runs once the parent set is stable. Everything still
	// standing has a parent that resolves; what is not yet proven is that
	// following those parents actually terminates at a Substation rather
	// than going round forever.
	kept, rootRejections := checkRootResolution(surviving, storedTypes)
	return kept, append(rejections, rootRejections...)
}

// checkParentResolves decides whether one row's parent is in the Accepted
// Set or already stored, and returns the Rejection if it is not.
//
// A Substation has no parent to resolve — the per-row pass already rejected
// any Substation carrying one.
func checkParentResolves(
	row AcceptedRow,
	byID map[string]AcceptedRow,
	storedTypes map[string]string,
	fileAssetIDs map[string]bool,
) *Rejection {
	if row.AssetType == string(domain.AssetTypeSubstation) {
		return nil
	}
	if row.ParentAssetID == nil {
		// Unreachable via Validate: the per-row pass rejects a
		// non-Substation with no parent. Guarded rather than assumed.
		return nil
	}
	parentID := *row.ParentAssetID

	if parent, inAcceptedSet := byID[parentID]; inAcceptedSet {
		return permittedParentProblem(row, parent.AssetType, parentID)
	}

	if storedType, stored := storedTypes[parentID]; stored {
		// The per-row pass could not check this pair: the parent is not in
		// the file, so its Asset Type was not readable there. It is
		// readable now.
		return permittedParentProblem(row, storedType, parentID)
	}

	if fileAssetIDs[parentID] {
		return &Rejection{
			Line:    row.Line,
			AssetID: row.AssetID,
			Raw:     row.Raw,
			Kind:    CascadeRejection,
			Message: fmt.Sprintf(
				"parent_asset_id %q was itself Rejected, so this row has no parent to attach to; "+
					"fixing %q will clear this row too",
				parentID, parentID,
			),
		}
	}

	return &Rejection{
		Line:    row.Line,
		AssetID: row.AssetID,
		Raw:     row.Raw,
		Kind:    DirectRejection,
		Message: fmt.Sprintf(
			"parent_asset_id %q is not in this file and is not already stored",
			parentID,
		),
	}
}

// permittedParentProblem applies the Permitted Parent table to a pair whose
// parent Asset Type has only just become knowable — because the parent is
// stored rather than in the file, or because it was ambiguous earlier. The
// per-row pass checks the same rule whenever the file alone can answer it;
// this catches the cases it had to defer.
func permittedParentProblem(row AcceptedRow, parentType, parentID string) *Rejection {
	permitted, known := domain.PermittedParentOf(domain.AssetType(row.AssetType))
	if !known || string(permitted) == parentType {
		return nil
	}
	return &Rejection{
		Line:    row.Line,
		AssetID: row.AssetID,
		Raw:     row.Raw,
		Kind:    DirectRejection,
		Message: fmt.Sprintf(
			"%s requires a parent of type %s, but parent_asset_id %q is a %s",
			row.AssetType, permitted, parentID, parentType,
		),
	}
}

// checkRootResolution walks each surviving row's parent chain and rejects
// any row whose chain does not terminate at a Substation — CONTEXT.md's
// Root Resolution, and the last bullet of ASSIGNMENT.md §4.1.
//
// A chain that reaches an already-stored Asset terminates there. That is
// not a shortcut: nothing is ever persisted without passing this same
// check, so every stored Asset already resolves to a Substation. Re-walking
// it would re-derive a guarantee the database already holds, and would need
// a query per ancestor to do it.
//
// A chain that revisits a row it has already seen is a cycle. Cycles are
// Direct Rejections: every row in one is equally implicated, and unlike a
// Cascade there is no single ancestor whose repair clears the rest.
func checkRootResolution(rows []AcceptedRow, storedTypes map[string]string) ([]AcceptedRow, []Rejection) {
	byID := indexByID(rows)

	var kept []AcceptedRow
	var rejections []Rejection

	for _, row := range rows {
		if cycle, ok := walkToRoot(row, byID, storedTypes); !ok {
			rejections = append(rejections, Rejection{
				Line:    row.Line,
				AssetID: row.AssetID,
				Raw:     row.Raw,
				Kind:    DirectRejection,
				Message: cycle,
			})
			continue
		}
		kept = append(kept, row)
	}
	return kept, rejections
}

// walkToRoot follows a row's parent chain. It returns ok when the chain
// terminates at a Substation or at an already-stored Asset, and otherwise a
// message describing why it did not.
func walkToRoot(row AcceptedRow, byID map[string]AcceptedRow, storedTypes map[string]string) (string, bool) {
	seen := map[string]bool{}
	current := row

	for {
		if current.AssetType == string(domain.AssetTypeSubstation) {
			return "", true
		}
		if seen[current.AssetID] {
			return fmt.Sprintf(
				"parent chain never reaches a %s: it forms a cycle through %q",
				domain.AssetTypeSubstation, current.AssetID,
			), false
		}
		seen[current.AssetID] = true

		if current.ParentAssetID == nil {
			return fmt.Sprintf(
				"parent chain never reaches a %s", domain.AssetTypeSubstation,
			), false
		}
		parentID := *current.ParentAssetID

		if _, stored := storedTypes[parentID]; stored {
			// Already persisted, therefore already known to resolve.
			return "", true
		}

		next, inAcceptedSet := byID[parentID]
		if !inAcceptedSet {
			// resolveGraph reached a fixpoint before this ran, so every
			// surviving row's parent is present. Guarded rather than
			// assumed.
			return fmt.Sprintf(
				"parent chain never reaches a %s: %q is missing",
				domain.AssetTypeSubstation, parentID,
			), false
		}
		current = next
	}
}

func indexByID(rows []AcceptedRow) map[string]AcceptedRow {
	byID := make(map[string]AcceptedRow, len(rows))
	for _, row := range rows {
		byID[row.AssetID] = row
	}
	return byID
}
