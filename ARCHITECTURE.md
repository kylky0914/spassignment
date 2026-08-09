# Architecture and trade-offs

Required by §9. The full reasoning for each decision is in [`docs/adr/`](./docs/adr/); this is the
short version, plus the trade-offs worth stating plainly.

---

## Shape

```
browser ──▶ nginx ──▶ Go API ──▶ PostgreSQL 16
            (SPA +      │
             /api       └── migrations applied in-process at startup
             proxy)
```

Three Compose services. The frontend is its own service rather than assets embedded in the Go binary:
embedding is genuinely fewer moving parts, but it couples the builds, so a backend-only change would
rebuild Vite. A separate service also makes "the frontend talks only to the backend API" a boundary
visible in the Compose file rather than a claim in a README. — [ADR-0009](./docs/adr/0009-local-container-topology.md)

### Backend modules

Five, with a one-directional dependency chain — HTTP depends on import and store, import depends on
store, nothing depends upward.

| Module | Responsibility |
|---|---|
| `importcsv` | Bytes → positional records + physical line numbers. Owns the header check. **Emits no domain judgements.** |
| `importvalidate` | Pure over its inputs: decoded rows + what is already stored → Accepted Set + Rejections. **Does no I/O.** |
| `store` | All SQL, all scanning, all transaction control. Hand-written against `pgx/v5`. |
| `httpapi` | Routing, decoding, encoding, status codes, error envelopes. **Holds no domain logic.** |
| `migrations` | Embedded SQL, applied in-process at startup. |

Validation being pure and I/O-free is what lets the fixpoint (below) be an ordinary function over
its inputs, testable without a database.

---

## The decisions that shaped the most code

### Validation runs in two passes, and the second is a fixpoint

Per-row checks first — required fields, known Asset Type and Operational Status, numeric and date
parsing, non-negative `rating_kva`, self-parenting, and the Permitted Parent rule wherever both types
are readable from the file.

Then a **graph pass over everything that survived, repeated until the Accepted Set stops changing.**
A parent resolves against the Accepted Set plus what is already stored, never against the raw file —
a Rejected row is never persisted, so a row naming it cannot be either. Rejecting a row therefore
removes it, which can invalidate its descendants, which is why one sweep is not enough.

**This is not optional.** `PNL-CY-D` in the supplied fixture breaks no per-row rule at all: its
fields parse, its type is known, and its parent is exactly the type the rules require. Implementing
the validation bullets as independent row predicates accepts it and then fails on the foreign key.
— [ADR-0002](./docs/adr/0002-parent-must-be-present-and-accepted.md)

**Trade-off:** the whole file is held in memory and walked repeatedly, rather than streamed. The
2,000-row upload cap is what makes that affordable, and the two decisions support each other.

### Direct vs Cascade Rejection

Rejections are split by whether the row broke a rule itself or was only invalidated by an ancestor.
The distinction is the difference between telling someone they have nineteen rows to fix and telling
them they have eighteen, one of which takes the last with it. A Cascade Rejection names the ancestor
responsible, so it is clear which rows will clear on their own.

The supplied fixture **cannot** test this — `PNL-CY-D` fails either way — so it is proved by a
hand-written fixture: a valid panel beneath a switchboard rejected only for a negative `rating_kva`.

### Hierarchy rules live in the schema as well as in Go

`assets` carries a denormalised `parent_type`, a `UNIQUE (asset_id, asset_type)` shadow key, a
composite foreign key `(parent_asset_id, parent_type) → (asset_id, asset_type)`, and a `CHECK`
encoding the permitted-parent table. Making an invalid hierarchy structurally unrepresentable is the
strongest available answer to "how do you know the stored data is a forest".

The importer still implements every rule in Go, because each Rejection needs a human-readable message
and partial import must know what will be rejected *before* it commits. The schema is a backstop, not
the primary check. — [ADR-0003](./docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md)

**Trade-off, and it is a real one:** the permitted-parent matrix now exists twice. If the two drift,
the database wins silently. A test drives one table of thirty type/parent-type pairs through **both**
the Go validator and a raw `INSERT`, asserting they agree on every pair. The same pattern guards the
upload cap, which exists as a constant in both Go and TypeScript.

The foreign key is `DEFERRABLE INITIALLY DEFERRED` so a child may be written before its parent, which
CSV row order makes routine. That has a consequence for tests: the check fires at `COMMIT`, so import
tests must **commit and truncate**, never roll back. A rollback-per-test suite would pass whether or
not the deferral works.

### Adjacency list, not a closure table

`parent_asset_id` with an index, and `WITH RECURSIVE` for the two queries that need depth
(descendant counts, ancestor chains). A closure table would make those reads cheaper at the cost of
maintaining a second table on every write.

**Trade-off:** descendant counts are computed per request. They are scoped to one Asset's subtree, so
the cost is bounded by fan-out rather than by the size of the register — but they are not free, and a
much larger or much deeper hierarchy would be the point to revisit this.
— [ADR-0005](./docs/adr/0005-adjacency-list-for-the-hierarchy.md)

### Lazy tree loading

The explorer fetches Substations first and a node's children only when it is expanded. Every node
carries a `hasChildren` flag, which is load-bearing rather than a nicety: without it a client cannot
decide whether to draw an expand control without fetching the children it is trying to avoid
fetching. — [ADR-0006](./docs/adr/0006-lazy-tree-loading.md)

Data is held by TanStack Query keyed per Asset id, with the router doing routing only. This follows
from lazy loading rather than being an independent preference: router loaders re-run on every
navigation with no cache, so clicking between two panels in the same switchboard would refetch the
roots and the sibling list each time.

Tree expansion is **`ancestorIds ∪ userToggledIds`, derived on render rather than stored.** Keeping
one expanded set in state and merging ancestors in with an effect forces a choice about when to
re-seed, and every answer is wrong somewhere: re-seed on each selection and branches the user
deliberately closed spring open; re-seed once and a deep link followed later never expands. Deriving
it removes the moment where the two can disagree.

---

## Search: the honest version

Search is `ILIKE '%…%'` over `asset_id` and `asset_name`, backed by GIN trigram indexes.

**The indexes do nothing at this scale, and that is fine.** Measured on PostgreSQL 16
(`docs/research/postgres-hierarchy.md` §4.3):

| Rows | Unindexed | With trigram index | Planner uses the index? |
|---:|---:|---:|---|
| **220** (this fixture) | 0.08 ms | 0.08 ms | **No** — chose `Seq Scan` even with the index present |
| 20,000 | 6.4 ms | 0.6 ms (~10×) | Yes — `Bitmap Heap Scan` |
| 500,000 | 77.6 ms | 4.2 ms (~18×) | Yes — `Bitmap Heap Scan` |

At fixture scale PostgreSQL declines the index outright, correctly: scanning 220 rows is cheaper than
consulting an index. So the index is **insurance against growth, not a fix for a measured problem**.
It is included because the alternative — a `lower()` btree index — cannot serve a leading-wildcard
match at all, so there is no cheaper option that would still work at 500,000 rows.

The tests assert on **returned results, never on the query plan**, precisely because the planner
legitimately declines the index at small row counts and a plan assertion would fail for a correct
reason.

---

## Testing strategy

Four seams, chosen so each tests behaviour at the outermost boundary that can observe it.

1. **HTTP API against real PostgreSQL** — the primary seam. Most behaviour lands here: POST a CSV
   string, assert on the response body. One test exercises decoding, validation, the fixpoint, the
   transaction boundary, the SQL and the schema at once, and the assertion target *is* the
   requirement.
2. **Raw SQL against the migrated schema** — narrow and unavoidable. The schema backstop is
   unreachable through seam 1 by construction, because the Go validator rejects those rows first.
3. **Rendered React with MSW** — scoped to states: loading, empty, error and retry, not-found, the
   client-side oversized-file refusal.
4. **Playwright against the full Compose stack** — the only seam that proves the pieces connect,
   since seams 1–3 each mock the thing next to them.

Seam 4 earned its keep: it caught that TanStack Query's default retries a 404 three times with
backoff, so a stale deep link showed seconds of apparent hang before the not-found state. The
component tests could not have found it — they set `retry: false` to keep failure paths fast, so they
tested a client configuration production never used.

Two combinatorial pure functions get direct table-driven tests instead of going through HTTP: the
D/M/YY date parser and the line-number arithmetic. Exercising sixteen date shapes through a multipart
upload would be absurd.

### What the supplied fixture cannot test

Four decided behaviours have **no** fixture coverage, so passing on `grid_assets.csv` proves nothing
about any of them. Each has a hand-written fixture:

| Behaviour | Why the supplied file cannot reach it |
|---|---|
| Cascade vs Direct Rejection | `PNL-CY-D` is the only row whose classification turns on it, and it fails either way |
| Inserted / Updated / Unchanged | It is a first Import into an empty database |
| Refused Import | 222 rows against a 2,000-row cap |
| Embedded-newline line counting | The file contains no quoted multi-line values |

That last one is not hypothetical. A 1,999-row file whose names contain quoted line breaks carries
2,124 physical newlines — counting `\n` bytes would refuse a legal file, and nothing in the supplied
data would have caught it.

---

## Notable trade-offs, stated plainly

- **Natural primary key.** `asset_id` is the primary key, with no surrogate. It is the identifier the
  brief, the CSV and the URLs all use. The cost is that changing an Asset's identity later means a
  migration touching every foreign key. — [ADR-0004](./docs/adr/0004-asset-id-as-natural-primary-key.md)
- **Migrations on startup.** Removes a manual step, which is what the local-setup bar is scored on.
  It is a poor pattern under rolling deploys with multiple replicas.
- **A single multi-row `INSERT … ON CONFLICT`**, not `unnest` arrays. Bounded by the upload cap, and
  it keeps row data row-shaped rather than transposed into parallel column slices.
  — [ADR-0008](./docs/adr/0008-pgx-direct-for-data-access.md)
- **The root list is unpaginated.** It is the first thing that gives out as the register grows.
- **No import history table.** "Make it clear whether data was committed" is satisfied by the
  synchronous response.

---

## What I would build next, and why

In order. Each is chosen because it is the next thing that would actually bite, not the next thing
that would be interesting to build.

**1. Pagination on the root list.** It is the first thing that gives out as the register grows, and
the `items` envelope was shaped so this is additive rather than breaking. Everything else on this
list is speculative by comparison — this one has a known failure point.

**2. An import history table.** The synchronous response satisfies "make it clear whether data was
committed", but there is currently no way to answer "what did we load last Tuesday, and what did it
reject" once the browser tab is closed. The structured logs carry an import identifier on every line,
so the data exists; it just is not queryable. This is the largest gap between what an operator would
expect and what exists.

**3. Raising the upload cap by switching the write to `unnest` arrays.** The 2,000-row cap makes
multi-file loading the normal path, which in turn makes the "validity depends on database state"
subtlety something users hit routinely rather than rarely. Removing the parameter ceiling is a
contained change; `COPY` into a staging table is only worth it well beyond that.

**4. A preview-before-import mode.** Users currently learn what a file will do by doing it. A dry-run
that validates and reports without writing would be genuinely useful — it was deliberately excluded
because it would require the read path to serve unvalidated rows, breaking the assumption that
everything persisted is already accepted. Doing it properly means a separate response shape rather
than reusing the Import one.

**5. Case-insensitive `asset_id` uniqueness.** Currently `SS-001` and `ss-001` are two Assets. No
upstream system seen emits mixed-case identifiers, so this is recorded rather than fixed — but it is
the kind of thing that is cheap now (a `lower(asset_id)` unique index) and expensive after the
duplicates exist.

**Deliberately not next:** a closure table, virtualised tree rendering, and full-text search. All
three solve problems this application does not yet have, and the measured numbers say so — the
trigram indexes are already declined by the planner at fixture scale.
