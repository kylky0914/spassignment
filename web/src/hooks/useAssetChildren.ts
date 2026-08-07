import { useQuery } from "@tanstack/react-query";
import { fetchAssetChildren } from "../api/assets";
import { queryKeys } from "../api/queryKeys";

/**
 * Reads GET /api/assets/{id}/children, keyed per Asset id
 * (queryKeys.assets.children) so TanStack Query caches each branch
 * independently — this is what makes "re-expanding a previously opened
 * node does not refetch" true (docs/adr/0006's "frontend needs a
 * client-side cache" consequence).
 *
 * `enabled` gates the fetch on the node actually being expanded — children
 * are fetched when a branch opens, not before, per the ADR's whole
 * premise. Collapsing sets enabled back to false, which pauses the query
 * but does not evict its cached data.
 *
 * `staleTime: Infinity` is the other half of "does not refetch": without
 * it, TanStack Query's default staleTime of 0 would treat the cached data
 * as stale the instant `enabled` flips back to true on re-expansion, and
 * fire a background refetch even while showing the cached page instantly —
 * a real network call the ADR's caching claim says should not happen. A
 * completed Import is the one thing that actually changes this data, and
 * useImportMutation already invalidates queryKeys.assets.all on success,
 * so treating cached children as permanently fresh until that explicit
 * invalidation is correct, not stale-by-omission.
 */
export function useAssetChildren(assetId: string, enabled: boolean) {
  return useQuery({
    queryKey: queryKeys.assets.children(assetId),
    queryFn: () => fetchAssetChildren(assetId),
    enabled,
    staleTime: Infinity,
  });
}
