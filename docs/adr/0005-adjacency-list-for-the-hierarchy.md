# Adjacency list with `WITH RECURSIVE`, not a closure table or `ltree`

The hierarchy is stored as a plain adjacency list — `parent_asset_id` referencing `asset_id` — and
traversed with recursive CTEs. Closure tables, materialised paths and `ltree` all buy cheaper reads
on **deep** trees at the cost of maintenance on write. §3's hierarchy is at most three levels deep,
so the deepest walk any of them could shortcut is two joins. There is no read cost to buy down.

The depth cap is a **domain invariant, not a property of the dataset**: §3's permitted-parent table
is strictly levelled — `SUBSTATION` → `TRANSFORMER`/`LV_BOARD`/`SWITCHBOARD` → `SWITCHBOARD_PANEL` —
so no legal tree can be deeper regardless of how many assets exist. This argument holds at 220 rows
and at 500,000.

That distinction is load-bearing and this ADR originally got it wrong. The first version argued from
the fixture's ~220 rows, which made the decision look contingent on a dataset size that
[ADR-0006](0006-lazy-tree-loading.md) has since declined to bound. The row-count argument has been
removed deliberately; it was never the real reason.

[ADR-0006](0006-lazy-tree-loading.md) reinforces this from the read side. Lazy loading makes every
traversal either one hop (`/children`) or a bounded three-hop walk (`/ancestors`). Neither is the
subtree-scan workload a closure table exists to accelerate.

`WITH RECURSIVE` also gives us `CYCLE` detection natively (PostgreSQL 14+), which §4.1 requires.

## Considered options

- **Closure table** — an extra row per ancestor-descendant pair, maintained on every insert. Worth it
  when deep subtree queries dominate; here it triples the write path to avoid a three-level walk.
- **`ltree`** — an extension dependency and a path column to keep in sync, for the same reason.
- **Materialised path** — cheapest of the three to read, but re-parenting rewrites whole subtrees.

Recorded because a reviewer looking at a hierarchy will reasonably ask why a closure table wasn't
used. The answer is **depth**, not scale, and it should not have to be rediscovered.
