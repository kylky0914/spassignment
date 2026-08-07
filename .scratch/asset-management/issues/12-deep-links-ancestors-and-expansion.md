# 12 — Deep links, ancestors and expansion state

**What to build:** selecting a search result leaves the asset data manager oriented rather than
teleported — the tree opens to reveal where the Asset sits, it is highlighted, and its details are
shown. The URL follows, so a refresh or a pasted link restores exactly the same view.

**Blocked by:** 10 — Asset details and descendant counts; 11 — Search.

**Status:** ready-for-agent

- [ ] Selecting an Asset changes the URL to a stable route containing its identity
- [ ] The ancestor chain is fetched from the server, root-first and excluding the Asset itself
- [ ] Selecting a search result navigates to the Asset, expands the tree to reveal its ancestors, highlights it, and shows its details
- [ ] Expanded nodes are the union of the selected Asset's ancestors and the nodes the user expanded by hand
- [ ] Branches the user expanded manually stay expanded when navigating between Assets
- [ ] An ancestor of the selected Asset cannot be collapsed — collapsing it would hide the selection
- [ ] Expansion is derived on render rather than stored and synchronised, so it cannot go stale after navigating
- [ ] Refreshing the browser on an Asset route restores both the selection and the expanded ancestor chain
- [ ] Pasting an Asset route into a fresh tab produces the same view
- [ ] A route naming an Asset that does not exist shows a clear not-found state rather than an empty tree
- [ ] Completing an Import refreshes the explorer without a manual page reload
- [ ] A Playwright test performs a **real browser refresh** on an Asset route and asserts the selection and expanded chain survive — the requirement says browser refresh, so a simulated remount does not discharge it

**Reference:** [ADR-0006 — lazy tree loading](../../../docs/adr/0006-lazy-tree-loading.md).
`/ancestors` earns its place here by collapsing a strictly sequential walk of unknown depth into one
request.
