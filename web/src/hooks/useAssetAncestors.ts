import { useQuery } from "@tanstack/react-query";
import { fetchAssetAncestors } from "../api/assets";
import { queryKeys } from "../api/queryKeys";

/**
 * Reads GET /api/assets/{id}/ancestors — ticket 12.
 *
 * The result drives which branches the tree must show expanded to reveal
 * the selected Asset. Because expansion is derived from this on every
 * render rather than copied into state, there is no effect to run and no
 * seeded set to fall out of date when the selection changes.
 *
 * `enabled` gates on an Asset actually being selected: with nothing
 * selected there is no chain to reveal.
 */
export function useAssetAncestors(assetId: string | null) {
  return useQuery({
    queryKey: queryKeys.assets.ancestors(assetId ?? ""),
    queryFn: () => fetchAssetAncestors(assetId as string),
    enabled: assetId !== null,
  });
}
