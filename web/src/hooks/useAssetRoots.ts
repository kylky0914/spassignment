import { useQuery } from "@tanstack/react-query";
import { fetchAssetRoots } from "../api/assets";
import { queryKeys } from "../api/queryKeys";

/**
 * Reads GET /api/assets/roots — the explorer's first paint (ticket 09,
 * docs/adr/0006): every Substation, nothing below it. Held under
 * queryKeys.assets.roots() so an import (useImportMutation) can invalidate
 * it via queryKeys.assets.all without knowing this hook exists.
 *
 * staleTime: Infinity for the same reason as useAssetChildren — the root
 * list only changes on a new Import, which already invalidates it
 * explicitly, so there is no value in treating it as stale in between.
 */
export function useAssetRoots() {
  return useQuery({
    queryKey: queryKeys.assets.roots(),
    queryFn: fetchAssetRoots,
    staleTime: Infinity,
  });
}
