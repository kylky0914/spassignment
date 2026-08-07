package importvalidate_test

import (
	"testing"
	"time"

	"github.com/kylky0914/spassignment/api/internal/importvalidate"
)

// TestParseCommissionedDate is the table-driven test ticket 04 requires:
// the shapes present in the supplied data, the documented two-digit-year
// century pivot, and shapes that must fail — including the ISO-shaped
// value the fixture plants at TX-BAD-DATE.
func TestParseCommissionedDate(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    time.Time
		wantErr bool
	}{
		// Shapes present in the supplied data.
		{name: "supplied shape, no leading zeros", input: "15/2/09", want: date(2009, time.February, 15)},
		{name: "supplied shape, day and month distinct", input: "12/3/10", want: date(2010, time.March, 12)},
		{name: "day above 12 proves day-first", input: "20/6/11", want: date(2011, time.June, 20)},

		// Leading-zero variants must parse the same way.
		{name: "zero-padded day and month", input: "02/03/09", want: date(2009, time.March, 2)},

		// Century pivot, verified empirically (see date.go's doc comment):
		// 00-68 -> 2000s, 69-99 -> 1900s.
		{name: "year 00 is 2000", input: "1/1/00", want: date(2000, time.January, 1)},
		{name: "year 68 is 2068", input: "1/1/68", want: date(2068, time.January, 1)},
		{name: "year 69 is 1969", input: "1/1/69", want: date(1969, time.January, 1)},
		{name: "year 99 is 1999", input: "1/1/99", want: date(1999, time.January, 1)},

		// Must-fail shapes.
		{name: "ISO-shaped and internally invalid (the planted TX-BAD-DATE value)", input: "2026-13-41", wantErr: true},
		{name: "day out of range for the month", input: "31/2/09", wantErr: true},
		{name: "month out of range", input: "13/13/09", wantErr: true},
		{name: "four-digit year", input: "15/2/2009", wantErr: true},
		{name: "wrong separator", input: "15-2-09", wantErr: true},
		{name: "not a date at all", input: "abc", wantErr: true},
		{name: "empty string", input: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := importvalidate.ParseCommissionedDate(tt.input)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseCommissionedDate(%q) = %v, want an error", tt.input, got)
				}
				return
			}

			if err != nil {
				t.Fatalf("ParseCommissionedDate(%q) unexpected error: %v", tt.input, err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("ParseCommissionedDate(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
