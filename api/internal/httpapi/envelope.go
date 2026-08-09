package httpapi

// itemsEnvelope wraps every collection this API returns — "{"items": [...]}",
// never a bare array — so pagination stays additive later without a
// breaking response-shape change. Decision recorded in ticket 04, reused by
// every endpoint that returns a list from ticket 04 onward.
type itemsEnvelope[T any] struct {
	Items []T `json:"items"`
}
