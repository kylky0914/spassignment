import { apiFetch } from "./client";

/**
 * One node of the substation/equipment hierarchy as the lazy tree explorer
 * needs it (ticket 09, docs/adr/0006-lazy-tree-loading.md), mirroring
 * api/internal/httpapi/assets.go's assetNodeResponse. hasChildren lets a
 * leaf render with no expand control without fetching the children it is
 * trying to avoid fetching.
 */
export interface AssetNode {
  assetId: string;
  assetType: string;
  assetName: string;
  operationalStatus: string;
  hasChildren: boolean;
}

interface ItemsEnvelope<T> {
  items: T[];
}

/**
 * DescendantCounts (ticket 10): every non-Substation Asset Type
 * (CONTEXT.md) as a key, always present, zeros included — mirroring
 * api/internal/store/assets.go's nonSubstationAssetTypes(). SUBSTATION
 * never appears: a Substation can never be a descendant, since it is "the
 * only Asset Type with no parent". Typed as a partial record rather than
 * requiring all four keys, so the type still compiles against a
 * hand-built MSW fixture that only sets the ones a test cares about —
 * AssetDetailPanel is the one place that must render every key, missing
 * or not, via ASSET_TYPES_FOR_COUNTS below.
 */
export type DescendantCounts = Partial<Record<string, number>>;

/**
 * The four Asset Types a descendant count can report, in the order the
 * panel renders them. Mirrors nonSubstationAssetTypes() in
 * api/internal/store/assets.go.
 *
 * SUBSTATION is absent by construction, not by filtering: it is "the root
 * of an Asset tree, the only Asset Type with no parent" (CONTEXT.md), so it
 * can never be anything's descendant.
 *
 * This exists so the panel renders all four rows from a fixed list rather
 * than from whatever keys a response happens to carry. The server already
 * guarantees all four including zeros; iterating the response's own keys
 * would make the UI silently drop a row if that guarantee ever regressed,
 * and a missing row reads as "no data" rather than "zero".
 */
export const ASSET_TYPES_FOR_COUNTS = [
  "TRANSFORMER",
  "LV_BOARD",
  "SWITCHBOARD",
  "SWITCHBOARD_PANEL",
] as const;

/**
 * One Asset's full detail (CONTEXT.md), ticket 10's GET /api/assets/{id}:
 * every Attribute Field the tree's AssetNode omits, plus descendantCounts.
 * Mirrors api/internal/httpapi/assets.go's assetDetailResponse.
 */
export interface AssetDetail {
  assetId: string;
  assetType: string;
  assetName: string;
  operationalStatus: string;
  parentAssetId?: string;

  voltageKv?: number;
  ratingKva?: number;
  manufacturer?: string;
  model?: string;
  serialNumber?: string;
  commissionedDate?: string;

  descendantCounts: DescendantCounts;
}

/** GET /api/assets/roots — every Substation, nothing below it. */
export async function fetchAssetRoots(): Promise<AssetNode[]> {
  const body = await apiFetch<ItemsEnvelope<AssetNode>>("/assets/roots");
  return body.items;
}

/**
 * GET /api/assets/{id} — one Asset's full detail plus descendant counts,
 * ticket 10. Counts arrive with the details in this one response, computed
 * per request by a recursive query scoped to the Asset's subtree
 * (docs/adr/0005-adjacency-list-for-the-hierarchy.md) — never a second
 * call, never a client-side aggregation over children the tree already
 * fetched (the tree may not have fetched them at all — that is the entire
 * premise of lazy loading, docs/adr/0006).
 */
export async function fetchAssetDetail(assetId: string): Promise<AssetDetail> {
  return apiFetch<AssetDetail>(`/assets/${encodeURIComponent(assetId)}`);
}

/**
 * GET /api/assets/{id}/children — one node's immediate children, one
 * level, never the whole subtree. Structurally required rather than a
 * convenience: an adjacency list's parent pointers point up, so a client
 * holding part of the tree cannot compute its own children from what it
 * already has.
 */
export async function fetchAssetChildren(assetId: string): Promise<AssetNode[]> {
  const body = await apiFetch<ItemsEnvelope<AssetNode>>(
    `/assets/${encodeURIComponent(assetId)}/children`,
  );
  return body.items;
}
