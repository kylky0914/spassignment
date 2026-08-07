package domain

// OperationalStatus is the service state of an Asset.
type OperationalStatus string

// The three Operational Statuses from ASSIGNMENT.md §3.
const (
	OperationalStatusInService    OperationalStatus = "IN_SERVICE"
	OperationalStatusMaintenance  OperationalStatus = "MAINTENANCE"
	OperationalStatusOutOfService OperationalStatus = "OUT_OF_SERVICE"
)

// OperationalStatuses returns every known Operational Status, in the order
// ASSIGNMENT.md §3 lists them. Callers must not mutate the returned slice;
// each call returns a fresh copy so they are free to if they choose.
func OperationalStatuses() []OperationalStatus {
	return []OperationalStatus{
		OperationalStatusInService,
		OperationalStatusMaintenance,
		OperationalStatusOutOfService,
	}
}

// knownOperationalStatuses backs IsKnown. Unexported so it cannot be
// mutated by callers, matching the pattern used for the Permitted Parent
// table in permitted_parent.go.
var knownOperationalStatuses = map[OperationalStatus]struct{}{
	OperationalStatusInService:    {},
	OperationalStatusMaintenance:  {},
	OperationalStatusOutOfService: {},
}

// IsKnown reports whether s is one of the three Operational Statuses
// ASSIGNMENT.md §3 defines. The schema's assets_operational_status_check
// CHECK constraint encodes this same membership test independently, in
// SQL.
func (s OperationalStatus) IsKnown() bool {
	_, known := knownOperationalStatuses[s]
	return known
}
