package importcsv_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/kylky0914/spassignment/api/internal/importcsv"
)

// TestMaxImportRows_MatchesTheLimitStatedInTheUI guards the one number that
// exists twice in this project and cannot be shared by a type system.
//
// ADR-0007's cap is enforced in Go (importcsv.MaxImportRows, authoritative)
// and stated in the browser before a file is chosen, where the frontend also
// refuses an oversized file locally to save a round trip. The client check is
// UX and the server check is enforcement, so they are allowed to be separate
// implementations — but they are NOT allowed to disagree about the number.
//
// If they drift, nothing fails loudly. The UI would either promise a limit
// the server refuses (the user is told 5,000 rows are fine and gets a 413),
// or refuse files the server would have accepted (the user is blocked from
// a legal upload and never reaches the server to find out). Both read as a
// bug in the application rather than a mismatched constant.
//
// Same reasoning as the Permitted Parent anti-drift test in
// internal/importvalidate: a rule encoded in two places needs a test that
// compares the two encodings, not two tests that each check one.
func TestMaxImportRows_MatchesTheLimitStatedInTheUI(t *testing.T) {
	const relativePath = "../../../web/src/api/imports.ts"

	source, err := os.ReadFile(filepath.Clean(relativePath))
	if err != nil {
		t.Fatalf("read the frontend's limit from %s: %v", relativePath, err)
	}

	// Matches: export const MAX_IMPORT_ROWS = 2000;
	pattern := regexp.MustCompile(`MAX_IMPORT_ROWS\s*(?::\s*number\s*)?=\s*(\d+)`)
	match := pattern.FindSubmatch(source)
	if match == nil {
		t.Fatalf("no MAX_IMPORT_ROWS assignment found in %s — if it was renamed, "+
			"rename it here too rather than deleting this test", relativePath)
	}

	stated, err := strconv.Atoi(string(match[1]))
	if err != nil {
		t.Fatalf("parse MAX_IMPORT_ROWS: %v", err)
	}

	if stated != importcsv.MaxImportRows {
		t.Errorf(
			"the UI states a limit of %d rows but the server enforces %d — "+
				"they must agree, or users are told one thing and refused by another",
			stated, importcsv.MaxImportRows,
		)
	}
}
