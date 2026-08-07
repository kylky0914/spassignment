# 09 — Lazy tree explorer: roots and children

**What to build:** an asset data manager opens the explorer, sees every Substation, and walks down
the hierarchy by expanding nodes. Children are fetched when a branch is opened, not before.

**Blocked by:** 04 — Import a clean CSV end to end.

**Status:** ready-for-agent

- [ ] The explorer loads the Substations on open — nothing below them
- [ ] Expanding a node fetches and displays its immediate children
- [ ] Every node carries a flag saying whether it has children, so a leaf shows no expand control without the client having to fetch the children it is trying to avoid fetching
- [ ] Collapsing a node hides its children
- [ ] A branch being fetched shows a loading indicator on that node, so a slow response does not look like a dead control
- [ ] Every collection response uses an `items` envelope rather than a bare array, so pagination stays additive
- [ ] A clear empty state when no Assets have been imported, distinguishable from a failure
- [ ] A clear error state with a retry action when the API is unreachable, without requiring a page reload
- [ ] Fetched branches are cached per Asset id — re-expanding a previously opened node does not refetch, and navigating between siblings does not refetch the tree
- [ ] The tree carries correct ARIA tree semantics and is keyboard navigable
- [ ] The tree is a plain recursive component — no virtualisation, which at this depth and node count would add positioning and accessibility cost for no measurable benefit

**Reference:** [ADR-0006 — lazy tree loading](../../../docs/adr/0006-lazy-tree-loading.md).
`/children` is structurally required here rather than a convenience: an adjacency list stores parent
pointers, which point *up*, so a client holding part of the tree cannot compute its own children.
