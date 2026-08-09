import { useQuery } from "@tanstack/react-query";
import { fetchAssetDetail } from "../api/assets";
import { queryKeys } from "../api/queryKeys";

/**
 * Reads GET /api/assets/{id} — the details panel's one call (ticket 10):
 * full Asset fields plus descendantCounts arrive together, so there is
 * nothing to compose here beyond the fetch itself.
 *
 * Keyed per Asset id via queryKeys.assets.detail(assetId), the same
 * per-resource-id convention useAssetChildren already established, so
 * selecting between two previously-viewed Assets in the same session does
 * not refetch either.
 *
 * `enabled` gates the fetch on an Asset actually being selected — this
 * hook is meant to be called with AssetTree's selectedId, which starts
 * `null` before anything is clicked, and `null` is not a valid path
 * segment to fetch.
 *
 * No `staleTime: Infinity` here, unlike useAssetRoots/useAssetChildren:
 * those two are read once per Import and explicitly invalidated by
 * useImportMutation, but nothing currently invalidates a single Asset's
 * detail after an Import — see this ticket's report for why that gap is
 * left to a later ticket rather than papered over with an cache
 * assumption that does not hold. TanStack Query's default staleTime (0)
 * is the honest default until that invalidation exists.
 */
export function useAssetDetail(assetId: string | null) {
  return useQuery({
    queryKey: queryKeys.assets.detail(assetId ?? ""),
    queryFn: () => fetchAssetDetail(assetId as string),
    enabled: assetId !== null,
  });
}
