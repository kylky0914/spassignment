# The explorer loads the hierarchy lazily, not eagerly

The §4.3 tree loads incrementally — the root level first, then a node's children when it is expanded
— rather than fetching the whole hierarchy in one call and deriving everything client-side.

The decision was first taken the other way, on the strength of the supplied fixture: 220 rows is
~26 KB of CSV, and a client holding every edge can derive children, ancestors and expansion state
without asking the server again. That reasoning was reopened because it anchors on the fixture rather
than on the domain the fixture stands for. A real asset register is not 220 rows, and §1 frames the
input as an ongoing feed from upstream systems rather than a one-off load.

**The argument that decided it does not depend on a row count.** Eager first paint costs O(total
assets) and nothing bounds that number. Lazy first paint costs O(roots) and stays flat as the
register grows. Every other read path in this design is already independent of total size:

| Read path | What bounds it |
|---|---|
| `/{id}/children` | **Fan-out**, a physical property — the fixture runs 127 panels across 29 switchboards (≈4.4 each, max 11), and that ratio does not move as the register grows |
| `/{id}/ancestors` | **Depth**, capped at 3 by §3. Three indexed lookups at any size |
| `/{id}` | Primary-key lookup |
| Search | Measured in `docs/research/postgres-hierarchy.md` §4.3: unindexed `ILIKE` seq scan is 6.4 ms at 20k rows and 77.6 ms at 500k |

So total asset count is **deliberately not a constraint of this design**, and no number is enforced
against it. The one bound that is real and enforced is on a single upload — see
[ADR-0007](0007-upload-size-limit.md).

## Endpoint surface

```
POST /api/imports
GET  /api/assets/roots
GET  /api/assets/{id}/children
GET  /api/assets/{id}/ancestors
GET  /api/assets/{id}
GET  /api/assets/search?q=
```

`/roots` is not in §6's example list, and §6's list cannot function without something like it:
`/{id}/children` and `/{id}/ancestors` both require an id, and **a cold tree has no id**. The list
has no bootstrap call. This is not a criticism of the brief — §6 states the examples are
illustrative — but it is the reason the surface here is a superset rather than a subset.

Under lazy loading the two traversal endpoints are not conveniences:

- **`/children` is structurally required.** An adjacency list stores parent pointers, which point
  *up*. A client holding a subset of the edge set cannot invert an edge it does not hold, so it
  cannot compute its own children. There is no client-side substitute.
- **`/ancestors` collapses a waterfall.** It could be emulated by walking `GET /assets/{parentId}`
  repeatedly, but each call reveals only the next id — a strictly sequential chain of unknown depth.
  One recursive CTE replaces it with one round trip. This is what makes §4.4's requirement (a search
  result must expand the tree to reveal its ancestors) a single request rather than a cascade.

Collection endpoints return `{ "items": [...] }`, never a bare array, so that adding pagination later
is additive rather than breaking. Taken from `docs/fetch-strategy-findings.md` §8, which identified it
as branch-independent and expensive to defer.

Search stays server-side. §6 names indexes and search as assessed, and client-side search is the
first thing to break under lazy loading — it can only match what the client has already fetched.

## Considered options

- **Eager — one call returns the whole forest.** Genuinely better on three counts, and they are worth
  recording because they are what lazy now has to pay for: §4.4's deep-link flow resolves in one
  parallel wave instead of two sequential ones; tree, breadcrumb, expansion set and highlight all read
  one in-memory structure, making the stale-breadcrumb bug class *unavailable* rather than merely
  unlikely; and post-import invalidation is a single refetch instead of a partially-loaded tree whose
  branches are variously fresh, stale, or referring to rows that were just rejected. It was rejected
  because its cost is the one cost in this design that has no ceiling.

## Consequences

- **Per-node loading, empty and error states.** §4.3 asks for these once; lazy loading multiplies
  them across every expandable node.
- **Post-import cache invalidation becomes a real decision.** After a CSV import, some branches are
  fetched, some are stale, and some refer to rows that were just inserted or rejected. Eager would
  have made this a single refetch.
- **The frontend needs a client-side cache, and that is a consequence of this decision rather than
  an independent one.** Router loaders re-run on every navigation with no cache, so clicking between
  two panels in the same switchboard would refetch the roots, the ancestor chain and the sibling
  list each time. TanStack Query holds children keyed by asset id, dedupes, and turns the
  invalidation above into one call at one place. Under eager none of this would have been needed —
  there was one fetch and nothing to re-fetch.
- **`CREATE INDEX ON assets (parent_asset_id)` moves from good practice to hot path.** Every expand is
  a query against it. PostgreSQL does not index foreign-key columns automatically.
- **The root list is unpaginated, and it is the first thing that gives out as the register grows.**
  Substations are a roughly fixed fraction of any register — 13 per 220 assets in the fixture, ≈17
  assets per substation — so root count grows linearly with total assets while fan-out does not. At
  50k assets that is ~3,000 roots in one response. Sibling pagination, virtualised rendering and a
  closure table are all deliberately not built; `docs/fetch-strategy-findings.md` §9 places them
  around 100k+. This belongs in `KNOWN_LIMITATIONS.md`.
- **Client-side derivation of roots would have carried a hidden assumption**, and it is worth
  recording that lazy loading avoids it: `rows.filter(r => !r.parentAssetId)` is correct only because
  the feed serves persisted — therefore already-accepted — rows. `TX-NO-PARENT` in the fixture has a
  blank parent but is a `TRANSFORMER`, so §3 rejects it and it never reaches the tree. **Root is a
  validated concept, not a null check.** Asking the server for roots makes that explicit instead of
  implicit.
