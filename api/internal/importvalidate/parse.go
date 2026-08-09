package importvalidate

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// optionalString trims s and returns nil for a blank value, so a blank CSV
// cell becomes SQL NULL rather than an empty string.
func optionalString(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// parseOptionalFloat parses a numeric CSV cell. A blank cell is not an
// error — it becomes SQL NULL. A non-blank cell that fails to parse is,
// since the target column is `numeric` and cannot store it as text.
func parseOptionalFloat(fieldName, s string) (*float64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid number %q", fieldName, trimmed)
	}
	return &v, nil
}

// parseOptionalDate parses commissioned_date. A blank cell becomes SQL
// NULL; a non-blank cell that fails ParseCommissionedDate is a Rejection,
// since the target column is `date` and an unparseable value cannot be
// stored at all — see ParseCommissionedDate's doc comment for the D/M/YY,
// day-first rule and its century pivot.
func parseOptionalDate(s string) (*time.Time, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, nil
	}
	t, err := ParseCommissionedDate(trimmed)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
