/**
 * Display labels for the domain enums (CONTEXT.md).
 *
 * One place, so the tree, search results and the details panel cannot label
 * the same Asset differently — the details panel used to print the raw
 * `SWITCHBOARD_PANEL` beside a tree row calling the same Asset a "Panel".
 *
 * These live in `lib/` rather than in whichever component happened to need
 * them first: components importing formatters from sibling components makes
 * the import graph depend on which feature was built first, and this pair
 * was previously exported from AssetTreeNode.
 *
 * The enum values themselves are never rewritten — they are the API's
 * vocabulary and appear verbatim in query params and error messages. This
 * only affects what a human reads.
 */
const ASSET_TYPE_LABELS: Record<string, string> = {
  SUBSTATION: "Substation",
  TRANSFORMER: "Transformer",
  LV_BOARD: "LV board",
  SWITCHBOARD: "Switchboard",
  SWITCHBOARD_PANEL: "Panel",
};

export function formatAssetType(assetType: string): string {
  return ASSET_TYPE_LABELS[assetType] ?? assetType;
}

export function formatOperationalStatus(status: string): string {
  return status.replaceAll("_", " ").toLowerCase();
}
