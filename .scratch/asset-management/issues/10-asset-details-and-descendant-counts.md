# 10 — Asset details and descendant counts

**What to build:** selecting an Asset shows everything known about it. Selecting a Substation also
shows what is installed beneath it — its immediate children grouped by Asset Type, and counts of
every descendant by type, without the user having to expand a single branch.

**Blocked by:** 09 — Lazy tree explorer.

**Status:** ready-for-agent

- [ ] Selecting an Asset in the tree shows its full details, including the Attribute Fields the tree nodes omit
- [ ] A selected Substation shows its immediate children grouped by Asset Type
- [ ] A selected Asset shows counts of **all** descendants beneath it, broken down by Asset Type
- [ ] All four non-Substation Asset Types are always present in the counts, including zeros — the UI must not have to hardcode the type list to render a missing one
- [ ] Counts arrive with the Asset's own details in one response, not from a separate call
- [ ] Counts are computed per request by a recursive query scoped to that Asset's subtree, so the work is bounded by fan-out rather than by the total number of Assets
- [ ] Counts are returned for every Asset, not only Substations — a switchboard reports its panels, a panel reports zeros
- [ ] `SUBSTATION` never appears in a descendant count, since the hierarchy rules make a Substation child unrepresentable
- [ ] The selected Asset is visibly highlighted in the tree
- [ ] Loading and error states for the details panel are distinct from the tree's own

**Reference:** [ADR-0005 — adjacency list with `WITH RECURSIVE`](../../../docs/adr/0005-adjacency-list-for-the-hierarchy.md).
Maintaining counts on write was considered and declined; the spec records why.
