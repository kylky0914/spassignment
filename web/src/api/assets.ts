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

/** GET /api/assets/roots — every Substation, nothing below it. */
export async function fetchAssetRoots(): Promise<AssetNode[]> {
  const body = await apiFetch<ItemsEnvelope<AssetNode>>("/assets/roots");
  return body.items;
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
