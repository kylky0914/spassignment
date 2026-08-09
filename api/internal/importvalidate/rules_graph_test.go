package importvalidate_test

import (
	"strings"
	"testing"

	"github.com/kylky0914/spassignment/api/internal/importvalidate"
)

// findRejection returns the Rejection for assetID, or fails the test.
func findRejection(t *testing.T, rejections []importvalidate.Rejection, assetID string) importvalidate.Rejection {
	t.Helper()
	for _, rej := range rejections {
		if rej.AssetID == assetID {
			return rej
		}
	}
	t.Fatalf("no Rejection for %q; got %d Rejections: %s", assetID, len(rejections), summarise(rejections))
	return importvalidate.Rejection{}
}

func summarise(rejections []importvalidate.Rejection) string {
	parts := make([]string, len(rejections))
	for i, rej := range rejections {
		parts[i] = rej.AssetID + "(" + string(rej.Kind) + ")"
	}
	return strings.Join(parts, ", ")
}

func acceptedIDs(rows []importvalidate.AcceptedRow) []string {
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.AssetID
	}
	return ids
}

// TestGraph_CascadeRejectionDiscriminatesFromDirect is the fixture
// docs/csv-findings.md says the supplied file cannot provide.
//
// PNL-CY-D — the only row in grid_assets.csv whose classification turns on
// this — fails either way, so a green run on the supplied file proves
// nothing about whether Cascade Rejection is actually implemented or merely
// asserted. This builds the discriminating case by hand: a panel that is
// valid in every respect, beneath a switchboard that is valid in every
// structural respect and Rejected only for a negative rating_kva.
//
// If cascade were not implemented, the panel would be Accepted and then
// fail the foreign key at COMMIT. If cascade were implemented but not
// classified, the panel would be counted as a Direct Rejection and the
// user would be told they have two rows to fix when they have one.
func TestGraph_CascadeRejectionDiscriminatesFromDirect(t *testing.T) {
	csv := strings.Join([]string{
		"SS-1,,SUBSTATION,Root Substation,IN_SERVICE,22,,,,,15/2/09",
		// Structurally perfect, Rejected for a non-structural reason.
		"SWB-1,SS-1,SWITCHBOARD,Negative Rating Switchboard,IN_SERVICE,11,-500,,,,15/2/09",
		// Breaks no rule of its own. Its only problem is its ancestor.
		"PNL-1,SWB-1,SWITCHBOARD_PANEL,Innocent Panel,IN_SERVICE,,,,,,15/2/09",
	}, "\n")

	accepted, rejections := importvalidate.Validate(decodeRecords(t, strings.Split(csv, "\n")), nil)

	if got := acceptedIDs(accepted); len(got) != 1 || got[0] != "SS-1" {
		t.Errorf("accepted = %v, want only [SS-1]", got)
	}

	swb := findRejection(t, rejections, "SWB-1")
	if swb.Kind != importvalidate.DirectRejection {
		t.Errorf("SWB-1 Kind = %q, want %q — it broke a rule on its own terms",
			swb.Kind, importvalidate.DirectRejection)
	}

	pnl := findRejection(t, rejections, "PNL-1")
	if pnl.Kind != importvalidate.CascadeRejection {
		t.Fatalf("PNL-1 Kind = %q, want %q — it breaks no rule of its own",
			pnl.Kind, importvalidate.CascadeRejection)
	}
	// CONTEXT.md: a Cascade Rejection names the ancestor responsible, so
	// fixing one row makes clear which others will clear.
	if !strings.Contains(pnl.Message, "SWB-1") {
		t.Errorf("PNL-1 message = %q, want it to name the ancestor SWB-1", pnl.Message)
	}
}

// TestGraph_CascadeRejectionReachesGrandchildren proves the pass really is
// a fixpoint rather than a single sweep. A one-pass implementation would
// reject the panel whose parent is the bad switchboard, but Accept the
// panel's own child, because at the moment it looked, that parent was still
// in the Accepted Set.
func TestGraph_CascadeRejectionReachesGrandchildren(t *testing.T) {
	// SWITCHBOARD_PANEL is the deepest Asset Type, so a three-generation
	// chain below the bad row is not expressible. Instead the removal has to
	// propagate SS-1 -> SWB-1 -> PNL-1 with SS-1 Rejected, which forces two
	// iterations: PNL-1 only becomes rejectable after SWB-1 is removed.
	csv := strings.Join([]string{
		"SS-1,,SUBSTATION,Bad Status Substation,BROKEN,22,,,,,15/2/09",
		"SWB-1,SS-1,SWITCHBOARD,Innocent Switchboard,IN_SERVICE,11,,,,,15/2/09",
		"PNL-1,SWB-1,SWITCHBOARD_PANEL,Innocent Panel,IN_SERVICE,,,,,,15/2/09",
	}, "\n")

	accepted, rejections := importvalidate.Validate(decodeRecords(t, strings.Split(csv, "\n")), nil)

	if len(accepted) != 0 {
		t.Errorf("accepted = %v, want none", acceptedIDs(accepted))
	}
	if findRejection(t, rejections, "SS-1").Kind != importvalidate.DirectRejection {
		t.Error("SS-1 should be a Direct Rejection")
	}
	for _, id := range []string{"SWB-1", "PNL-1"} {
		if got := findRejection(t, rejections, id).Kind; got != importvalidate.CascadeRejection {
			t.Errorf("%s Kind = %q, want %q", id, got, importvalidate.CascadeRejection)
		}
	}
}

// TestGraph_OrderIndependence proves CSV row order never determines
// validity. docs/csv-findings.md notes the supplied file contains exactly
// one forward reference (PNL-T01 at line 85), which is enough to break a
// single-pass streaming validator but not enough to prove the general case.
func TestGraph_OrderIndependence(t *testing.T) {
	// Deepest-first: every row references something defined later.
	reversed := []string{
		"PNL-1,SWB-1,SWITCHBOARD_PANEL,Panel,IN_SERVICE,,,,,,15/2/09",
		"SWB-1,SS-1,SWITCHBOARD,Switchboard,IN_SERVICE,11,,,,,15/2/09",
		"SS-1,,SUBSTATION,Substation,IN_SERVICE,22,,,,,15/2/09",
	}
	forward := []string{reversed[2], reversed[1], reversed[0]}

	for _, tt := range []struct {
		name string
		rows []string
	}{
		{"child before parent", reversed},
		{"parent before child", forward},
	} {
		t.Run(tt.name, func(t *testing.T) {
			accepted, rejections := importvalidate.Validate(decodeRecords(t, tt.rows), nil)
			if len(rejections) != 0 {
				t.Fatalf("rejections = %s, want none", summarise(rejections))
			}
			if len(accepted) != 3 {
				t.Errorf("accepted = %v, want all three", acceptedIDs(accepted))
			}
		})
	}
}

// TestGraph_StoredParentSatisfiesTheParentRule pins ADR-0002's consequence
// that validity is a function of the file plus current database state. The
// same one-row file is invalid against an empty database and valid against
// one that already holds the parent — which is the normal path here, since
// the upload cap means a large register is reached over several Imports.
func TestGraph_StoredParentSatisfiesTheParentRule(t *testing.T) {
	rows := []string{"SWB-1,SS-STORED,SWITCHBOARD,Switchboard,IN_SERVICE,11,,,,,15/2/09"}

	_, rejections := importvalidate.Validate(decodeRecords(t, rows), nil)
	if len(rejections) != 1 {
		t.Fatalf("against an empty database: rejections = %s, want 1", summarise(rejections))
	}
	if got := rejections[0].Kind; got != importvalidate.DirectRejection {
		t.Errorf("Kind = %q, want %q — the parent is nowhere, so nothing else clears it",
			got, importvalidate.DirectRejection)
	}

	stored := map[string]importvalidate.StoredAsset{"SS-STORED": {AssetType: "SUBSTATION"}}
	accepted, rejections := importvalidate.Validate(decodeRecords(t, rows), stored)
	if len(rejections) != 0 {
		t.Fatalf("against a populated database: rejections = %s, want none", summarise(rejections))
	}
	if len(accepted) != 1 {
		t.Errorf("accepted = %v, want [SWB-1]", acceptedIDs(accepted))
	}
}

// TestGraph_StoredParentOfTheWrongTypeIsStillRejected guards the case the
// per-row pass structurally cannot see: when a parent is not in the file at
// all, its Asset Type is unreadable there, so the Permitted Parent check
// has to run again in the graph pass against what is stored.
func TestGraph_StoredParentOfTheWrongTypeIsStillRejected(t *testing.T) {
	rows := []string{"TX-1,SWB-STORED,TRANSFORMER,Transformer,IN_SERVICE,22,,,,,15/2/09"}
	stored := map[string]importvalidate.StoredAsset{"SWB-STORED": {AssetType: "SWITCHBOARD"}}

	_, rejections := importvalidate.Validate(decodeRecords(t, rows), stored)
	if len(rejections) != 1 {
		t.Fatalf("rejections = %s, want 1", summarise(rejections))
	}
	if !strings.Contains(rejections[0].Message, "SWITCHBOARD") ||
		!strings.Contains(rejections[0].Message, "SUBSTATION") {
		t.Errorf("message = %q, want both Asset Types named", rejections[0].Message)
	}
}
