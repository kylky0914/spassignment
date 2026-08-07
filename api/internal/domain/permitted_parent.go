package domain

// NoParent is the permittedParent value for an Asset Type that must have
// no parent at all. Only AssetTypeSubstation uses it — it is the root of
// an Asset tree, per ASSIGNMENT.md §3.
const NoParent AssetType = ""

// permittedParent is the Permitted Parent table from ASSIGNMENT.md §3: for
// each Asset Type, the single Asset Type allowed to parent it. A value of
// NoParent means the Asset Type must have no parent.
//
// It is unexported and reached only through PermittedParentOf and
// PermittedParents so callers can never mutate the table in place — a
// package-level exported map would let any caller silently corrupt the
// table that ADR-0003's anti-drift test depends on.
//
// docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md requires this
// exact table to also be encoded in the assets_permitted_parent_check
// CHECK constraint (see internal/migrations/sql/000002_create_assets_table.up.sql).
// The two must never drift; ticket 05's validator test drives both from
// this table.
var permittedParent = map[AssetType]AssetType{
	AssetTypeSubstation:       NoParent,
	AssetTypeTransformer:      AssetTypeSubstation,
	AssetTypeLVBoard:          AssetTypeSubstation,
	AssetTypeSwitchboard:      AssetTypeSubstation,
	AssetTypeSwitchboardPanel: AssetTypeSwitchboard,
}

// PermittedParentOf returns the single Asset Type allowed to parent t, and
// whether t is a known Asset Type at all. When t is known but must have no
// parent (AssetTypeSubstation), it returns (NoParent, true).
func PermittedParentOf(t AssetType) (parent AssetType, known bool) {
	parent, known = permittedParent[t]
	return parent, known
}

// PermittedParents returns a fresh copy of the full Permitted Parent
// table, keyed by Asset Type. Callers are free to mutate the returned map
// — it shares no state with the package's internal table.
func PermittedParents() map[AssetType]AssetType {
	out := make(map[AssetType]AssetType, len(permittedParent))
	for assetType, parent := range permittedParent {
		out[assetType] = parent
	}
	return out
}
