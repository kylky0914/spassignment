import { useQuery } from "@tanstack/react-query";
import { fetchAssetSearch } from "../api/assets";
import { queryKeys } from "../api/queryKeys";

/**
 * Reads GET /api/assets/search — ticket 11. Callers pass the already
 * debounced query (AssetSearch owns the debounce via useDebouncedValue);
 * this hook only decides whether a debounced value is worth sending.
 *
 * queryKeys.assets.search(query) takes a single string, but a result set
 * depends on *both* q and the Asset Type filter — two searches for the same
 * q with a different assetType are different requests and must not share a
 * cache entry, or switching the filter with the text box untouched would
 * show stale results from the previous filter instead of refetching. The
 * key packs both into the one string the existing convention accepts
 * (`"<q>::<assetType>"`) rather than widening queryKeys.assets.search's
 * signature — ticket 12, if it ever keys off search too, should keep this
 * packing in mind rather than assuming the key is q alone.
 *
 * `enabled` gates the request on a non-empty, trimmed query — the server
 * 400s on an empty q (see handleAssetSearch's doc comment), and a query the
 * user has not started typing has nothing to search for.
 */
export function useAssetSearch(query: string, assetType: string) {
  const trimmed = query.trim();

  return useQuery({
    queryKey: queryKeys.assets.search(`${trimmed}::${assetType}`),
    queryFn: () => fetchAssetSearch(trimmed, assetType || undefined),
    enabled: trimmed.length > 0,
  });
}
