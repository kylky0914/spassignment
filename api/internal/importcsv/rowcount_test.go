package importcsv_test

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/kylky0914/spassignment/api/internal/importcsv"
)

// csvWithNDataRows builds a syntactically valid CSV with n plain data rows
// under validHeader (decode_test.go), reused here rather than redefined —
// same package, same fixture shape.
func csvWithNDataRows(n int) string {
	var b strings.Builder
	b.WriteString(validHeader)
	b.WriteString("\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "SS-%05d,,SUBSTATION,Aurora %d,IN_SERVICE,22,,,,SUB-%05d,15/2/09\n", i, i, i)
	}
	return b.String()
}

func TestCountDataRows_UnderAndAtLimit_NotExceeded(t *testing.T) {
	tests := []struct {
		name  string
		rows  int
		limit int
	}{
		{"zero data rows", 0, importcsv.MaxImportRows},
		{"well under the limit", 5, importcsv.MaxImportRows},
		{"exactly at the limit", importcsv.MaxImportRows, importcsv.MaxImportRows},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			count, exceeded := importcsv.CountDataRows(strings.NewReader(csvWithNDataRows(tt.rows)), tt.limit)
			if exceeded {
				t.Errorf("exceeded = true, want false for %d rows against limit %d", tt.rows, tt.limit)
			}
			if count != tt.rows {
				t.Errorf("count = %d, want %d", count, tt.rows)
			}
		})
	}
}

// TestCountDataRows_OverLimit_ExceededAndCountIsTheShortCircuitPoint proves
// the count reported on refusal is exactly limit+1 — the point at which the
// function already knows the answer and stops, not the file's true total
// (5,000). Claiming a bigger, more "accurate" number would require reading
// the rest of the file, exactly what short-circuiting avoids.
func TestCountDataRows_OverLimit_ExceededAndCountIsTheShortCircuitPoint(t *testing.T) {
	input := csvWithNDataRows(5000)
	count, exceeded := importcsv.CountDataRows(strings.NewReader(input), importcsv.MaxImportRows)
	if !exceeded {
		t.Fatal("exceeded = false, want true")
	}
	if count != importcsv.MaxImportRows+1 {
		t.Errorf("count = %d, want %d (limit+1, the short-circuit point)", count, importcsv.MaxImportRows+1)
	}
}

// countingReader wraps an io.Reader and records how many bytes it handed
// out, so a test can prove CountDataRows never reads anywhere near the
// whole underlying stream for a grossly oversized file.
type countingReader struct {
	r         io.Reader
	bytesRead int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.bytesRead += n
	return n, err
}

// TestCountDataRows_HugeFile_StopsFarShortOfReadingItInFull is the direct
// proof for docs/adr/0007's "cheap to refuse" claim: a file whose full text
// is tens of megabytes should be refused after reading a small, bounded
// fraction of it, not after being read (let alone decoded) in full.
func TestCountDataRows_HugeFile_StopsFarShortOfReadingItInFull(t *testing.T) {
	input := csvWithNDataRows(200_000) // roughly 8-9MB of CSV text
	cr := &countingReader{r: strings.NewReader(input)}

	count, exceeded := importcsv.CountDataRows(cr, importcsv.MaxImportRows)
	if !exceeded {
		t.Fatal("exceeded = false, want true")
	}
	if count != importcsv.MaxImportRows+1 {
		t.Errorf("count = %d, want %d", count, importcsv.MaxImportRows+1)
	}
	if cr.bytesRead > len(input)/10 {
		t.Errorf("bytesRead = %d out of %d total input bytes — CountDataRows read far more than the "+
			"short-circuit point should require", cr.bytesRead, len(input))
	}
}

// TestCountDataRows_QuotedMultilineField_DoesNotInflateCount is the test
// the ticket calls out by name: a legal 1,999-row file where one row has a
// quoted, multi-line asset_name must not be refused. A naive count of "\n"
// bytes would see (1,999 row-terminating newlines) + (this field's embedded
// newlines) and wrongly conclude the file is over the 2,000-row cap, even
// though it is one row short of it.
func TestCountDataRows_QuotedMultilineField_DoesNotInflateCount(t *testing.T) {
	const totalRows = 1999
	const multilineRow = 500
	// Five embedded newlines is enough on its own to push a naive
	// byte-count over the 2,000 cap for a file that is really 1,999 rows —
	// asserted explicitly below so the test fails loudly if it ever stops
	// exercising the trap it is named for.
	multilineValue := "Aurora\nSubstation\nWith\nSeveral\nEmbedded\nLines"

	var b strings.Builder
	b.WriteString(validHeader)
	b.WriteString("\n")
	for i := 0; i < totalRows; i++ {
		if i == multilineRow {
			fmt.Fprintf(&b, "SS-%05d,,SUBSTATION,\"%s\",IN_SERVICE,22,,,,SUB-%05d,15/2/09\n",
				i, multilineValue, i)
			continue
		}
		fmt.Fprintf(&b, "SS-%05d,,SUBSTATION,Aurora %d,IN_SERVICE,22,,,,SUB-%05d,15/2/09\n", i, i, i)
	}
	input := b.String()

	naiveNewlineCount := strings.Count(input, "\n")
	if naiveNewlineCount <= importcsv.MaxImportRows {
		t.Fatalf("test fixture does not exercise the trap: naive newline count = %d, want > %d "+
			"(the whole point is that byte-counting \\n wrongly refuses this legal file)",
			naiveNewlineCount, importcsv.MaxImportRows)
	}

	count, exceeded := importcsv.CountDataRows(strings.NewReader(input), importcsv.MaxImportRows)
	if exceeded {
		t.Errorf("exceeded = true, want false — %d is a legal row count under the %d cap",
			totalRows, importcsv.MaxImportRows)
	}
	if count != totalRows {
		t.Errorf("count = %d, want %d", count, totalRows)
	}
}

func TestCountDataRows_NoTrailingNewlineOnFinalRow_StillCounted(t *testing.T) {
	input := validHeader + "\nSS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09"

	count, exceeded := importcsv.CountDataRows(strings.NewReader(input), importcsv.MaxImportRows)
	if exceeded {
		t.Error("exceeded = true, want false")
	}
	if count != 1 {
		t.Errorf("count = %d, want 1", count)
	}
}

func TestCountDataRows_HeaderOnly_ZeroDataRows(t *testing.T) {
	count, exceeded := importcsv.CountDataRows(strings.NewReader(validHeader+"\n"), importcsv.MaxImportRows)
	if exceeded {
		t.Error("exceeded = true, want false")
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
}

func TestCountDataRows_EmptyFile_ZeroDataRowsNotExceeded(t *testing.T) {
	count, exceeded := importcsv.CountDataRows(strings.NewReader(""), importcsv.MaxImportRows)
	if exceeded {
		t.Error("exceeded = true, want false")
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
}
