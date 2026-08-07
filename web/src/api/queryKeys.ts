// Query-key convention for TanStack Query (per docs/adr/0006-lazy-tree-loading.md).
//
// Every key is an array whose first element names the resource, mirroring
// the endpoint surface in the ADR. Nest under a namespace object per
// resource so keys stay colocated with the params that produce them, and so
// invalidating a whole resource (e.g. `queryClient.invalidateQueries({
// queryKey: queryKeys.assets.all })`) is one call after an import lands new
// rows.
//
// `assets` is a shape only — no fetch functions exist yet. Tickets 04 and
// 08-12 add `src/api/assets.ts` (fetch functions) and the matching entries
// below stay the contract both sides code against.
export const queryKeys = {
  health: ["health"] as const,
  assets: {
    all: ["assets"] as const,
    roots: () => [...queryKeys.assets.all, "roots"] as const,
    detail: (assetId: string) => [...queryKeys.assets.all, assetId] as const,
    children: (assetId: string) =>
      [...queryKeys.assets.all, assetId, "children"] as const,
    ancestors: (assetId: string) =>
      [...queryKeys.assets.all, assetId, "ancestors"] as const,
    search: (query: string) =>
      [...queryKeys.assets.all, "search", query] as const,
  },
};
