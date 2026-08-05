# Adjacency list with `WITH RECURSIVE`, not a closure table or `ltree`

The hierarchy is stored as a plain adjacency list — `parent_asset_id` referencing `asset_id` — and
traversed with recursive CTEs. Closure tables, materialised paths and `ltree` all buy cheaper reads
on deep or large trees at the cost of maintenance on write. §3's hierarchy is at most three levels
deep and the dataset is ~220 rows, so there is no read cost to buy down.

`WITH RECURSIVE` also gives us `CYCLE` detection natively (PostgreSQL 14+), which §4.1 requires.

## Considered options

- **Closure table** — an extra row per ancestor-descendant pair, maintained on every insert. Worth it
  when subtree queries dominate at scale; here it triples the write path to avoid a three-level walk.
- **`ltree`** — an extension dependency and a path column to keep in sync, for the same reason.
- **Materialised path** — cheapest of the three to read, but re-parenting rewrites whole subtrees.

Recorded because a reviewer looking at a hierarchy will reasonably ask why a closure table wasn't
used. The answer is scale, and it should not have to be rediscovered.
