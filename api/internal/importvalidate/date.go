package importvalidate

import (
	"fmt"
	"time"
)

// commissionedDateLayout is Go's reference-time spelling of D/M/YY,
// day-first: "2" (day, no leading zero required), "1" (month, no leading
// zero required), "06" (two-digit year). ASSIGNMENT.md's supplied data
// proves day-first rather than assuming it — 122 rows have a first
// component above 12, which is only valid as a day.
//
// Century rule: verified empirically against this repo's Go toolchain
// (go1.26) — time.Parse with a "06" year component maps two-digit years
// 00-68 to 2000-2068 and 69-99 to 1969-1999 (Go's documented pivot,
// inherited from the classic Unix two-digit-year convention). We adopt
// that rule as-is rather than inventing a different pivot:
//
//	time.Parse("2/1/06", "1/1/00") -> 2000-01-01
//	time.Parse("2/1/06", "1/1/68") -> 2068-01-01
//	time.Parse("2/1/06", "1/1/69") -> 1969-01-01
//	time.Parse("2/1/06", "1/1/99") -> 1999-01-01
//
// Every commissioning date in the supplied fixture falls in the 2000s, so
// the pivot is untested by real data either way — it is a documented
// assumption, not a derived one. See date_test.go for the table-driven
// coverage this file's doc comment describes.
const commissionedDateLayout = "2/1/06"

// ParseCommissionedDate parses s as D/M/YY, day-first. An empty string is
// not a valid date — callers decide what a blank commissioned_date means
// (nothing to store); this function only ever returns a definite date or
// an error naming the offending value.
func ParseCommissionedDate(s string) (time.Time, error) {
	t, err := time.Parse(commissionedDateLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("commissioned_date: invalid value %q, want D/M/YY: %w", s, err)
	}
	return t, nil
}
