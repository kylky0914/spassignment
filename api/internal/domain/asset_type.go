package domain

// AssetType is one of the five kinds an Asset can be. It determines what
// may parent it — see PermittedParentOf.
type AssetType string

// The five Asset Types from ASSIGNMENT.md §3. Substation is the root of an
// Asset tree; the rest are equipment installed within one.
const (
	AssetTypeSubstation       AssetType = "SUBSTATION"
	AssetTypeTransformer      AssetType = "TRANSFORMER"
	AssetTypeLVBoard          AssetType = "LV_BOARD"
	AssetTypeSwitchboard      AssetType = "SWITCHBOARD"
	AssetTypeSwitchboardPanel AssetType = "SWITCHBOARD_PANEL"
)

// AssetTypes returns every known Asset Type, in the order ASSIGNMENT.md §3
// lists them. Callers must not mutate the returned slice; each call
// returns a fresh copy so they are free to if they choose.
func AssetTypes() []AssetType {
	return []AssetType{
		AssetTypeSubstation,
		AssetTypeTransformer,
		AssetTypeLVBoard,
		AssetTypeSwitchboard,
		AssetTypeSwitchboardPanel,
	}
}

// IsKnown reports whether t is one of the five Asset Types ASSIGNMENT.md §3
// defines. An asset_type such as "GENERATOR" — not in that table at all —
// reports false; the schema's assets_asset_type_check CHECK constraint
// encodes this same membership test independently, in SQL.
func (t AssetType) IsKnown() bool {
	_, known := permittedParent[t]
	return known
}
