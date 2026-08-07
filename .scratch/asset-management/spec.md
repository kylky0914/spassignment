# Spec: Smart Grid Asset Management

Status: ready-for-agent

Covers the whole application: CSV Import, validation, persistence, and the Asset explorer with
search. Vocabulary is [`CONTEXT.md`](../../CONTEXT.md) — capitalised terms below are glossary terms
and are used exactly. Decisions already taken are in [`docs/adr/`](../../docs/adr/) and are not
reopened here; this spec says what to build, the ADRs say why.

Assignment: [`docs/take-home_assignment_kang_yang/ASSIGNMENT.md`](../../docs/take-home_assignment_kang_yang/ASSIGNMENT.md).
Section references (§) point at it.

---

## Problem Statement

An asset data manager receives master asset extracts as CSV from upstream source systems. The files
describe Substations and the equipment installed beneath them, linked by parent asset ID.

Three things make the files hard to work with today:

1. **They contain data-quality defects, and always will.** §1 states this as the standing condition,
   not an exception. The supplied file carries eighteen rows that break a per-row rule and one more
   that is only detectable by walking the parent graph.
2. **There is no way to find out what is wrong with a file except by loading it and seeing what
   breaks.** The manager needs to know which rows failed, on which line, and why — before deciding
   whether to fix the file upstream or accept a partial load.
3. **Once loaded, there is no way to explore the result.** The hierarchy exists only as parent
   pointers in a spreadsheet. Answering "what is installed at this substation" means sorting and
   filtering by hand.

The manager also cannot tell, after a load, whether anything was actually written.

## Solution

A web application with one workflow and one explorer.

**Upload.** The manager selects a CSV in the browser and uploads it. The backend validates every row
before writing anything, then commits the Accepted Set in a single transaction. The response reports
every row's fate: how many were Inserted, Updated, Unchanged or Rejected, with each Rejection
carrying its original CSV line, its `asset_id` where one exists, the raw row as submitted, and a
message saying what rule it broke. Rejections are split into Direct and Cascade, so the manager knows
how many problems they actually have to fix rather than how many symptoms exist.

**Explore.** The stored hierarchy renders as an expandable tree, loaded lazily — Substations first,
children fetched when a node is expanded. Selecting any Asset shows its details, its immediate
children grouped by Asset Type, and counts of all descendants beneath it by type. Search matches
Asset ID or Asset Name, exactly or partially; selecting a result navigates to that Asset, expands the
tree to reveal its ancestors, and highlights it. The route is `/assets/{assetId}`, so a refresh or a
pasted link restores the same view.

---

## User Stories

### Uploading

1. As an asset data manager, I want to select a CSV file from my machine and upload it, so that I do not have to use a database client to load data.
2. As an asset data manager, I want to see the per-upload row limit stated before I choose a file, so that I size my extract correctly rather than discovering the limit after a failed upload.
3. As an asset data manager, I want an oversized file to be rejected before anything is uploaded or parsed, so that I get an immediate answer instead of waiting on a doomed request.
4. As an asset data manager, I want a file that exceeds the limit to be refused whole rather than partially loaded, so that I never end up with a database whose contents depend on where my file happened to be truncated.
5. As an asset data manager, I want to see that an upload is in progress, so that I do not submit the same file twice.
6. As an asset data manager, I want a file that is not valid CSV at all to fail with a clear message naming the line the parser choked on, so that I can find the malformed row.
7. As an asset data manager, I want to upload the same file twice and get a meaningful result the second time, so that re-running a load is safe.

### Validation

8. As an asset data manager, I want rows missing `asset_id`, `asset_type` or `asset_name` to be Rejected with a message naming the missing field, so that I know exactly what to add.
9. As an asset data manager, I want duplicate `asset_id` values within one file to be Rejected, so that I do not silently persist whichever row happened to come last.
10. As an asset data manager, I want an unrecognised Asset Type to be Rejected and named in the message, so that I can see the value my upstream system emitted.
11. As an asset data manager, I want an unrecognised Operational Status to be Rejected the same way, for the same reason.
12. As an asset data manager, I want an unparseable `commissioned_date` to be Rejected with the offending value quoted, so that I can tell a bad date from a bad format.
13. As an asset data manager, I want a negative `rating_kva` to be Rejected, so that impossible equipment ratings never reach the database.
14. As an asset data manager, I want a non-numeric value in a numeric field to be Rejected, so that type errors surface at import rather than at query time.
15. As an asset data manager, I want a Substation carrying a parent to be Rejected, so that the roots of my trees stay roots.
16. As an asset data manager, I want a non-Substation Asset with no parent to be Rejected, so that nothing floats unattached.
17. As an asset data manager, I want an Asset whose parent is not its Permitted Parent type to be Rejected with both types named, so that I can see the violation without consulting the rules table.
18. As an asset data manager, I want an Asset that names itself as its parent to be Rejected, so that trivial cycles are caught.
19. As an asset data manager, I want Assets forming a cycle of any length to be Rejected, so that the stored hierarchy is always a forest.
20. As an asset data manager, I want an Asset whose parent chain never reaches a Substation to be Rejected even when every individual edge is type-legal, so that Root Resolution is genuinely enforced and not merely approximated by per-row checks.
21. As an asset data manager, I want a child that appears **before** its parent in the file to be accepted, so that CSV row order never determines validity.
22. As an asset data manager, I want a parent that already exists in the database to satisfy the parent rule, so that I can load an extract in several files.
23. As an asset data manager, I want a row whose parent was itself Rejected to be Rejected too, so that I never get children of Assets that were never stored.
24. As an asset data manager, I want a row that tries to change an existing Asset's Structural Fields to be Rejected, so that re-parenting and retyping cannot happen as a side effect of an import.

### Import results

25. As an asset data manager, I want to see total rows, Imported rows and Rejected rows after every Import, so that the numbers reconcile against the file I submitted.
26. As an asset data manager, I want Imported broken down into Inserted, Updated and Unchanged, so that re-uploading an unchanged file does not report hundreds of updates that did not happen.
27. As an asset data manager, I want Rejections split into Direct and Cascade with separate counts, so that I know how many rows I actually have to fix.
28. As an asset data manager, I want each Rejection to show its original CSV line number, so that I can go straight to the row in my file.
29. As an asset data manager, I want each Rejection to show its `asset_id` where one exists, so that I can find the row by identity as well as by position.
30. As an asset data manager, I want each Rejection to show the raw row as I submitted it, so that I can see the offending value without reopening the file.
31. As an asset data manager, I want each Cascade Rejection to name the ancestor that caused it, so that I can fix one row and understand which others will clear.
32. As an asset data manager, I want to be told explicitly whether data was committed, so that I never have to guess at the state of the database.
33. As an asset data manager, I want a long list of Rejections to stay readable, so that a file with a hundred bad rows is still usable output.
34. As an operator, I want each Rejection written to the server log as a structured record carrying the import identifier, so that I can investigate a load after the browser tab is closed.

### The explorer

35. As an asset data manager, I want to see all Substations when I open the explorer, so that I have an entry point into every tree.
36. As an asset data manager, I want to expand a node and see its immediate children, so that I can walk the hierarchy without loading everything at once.
37. As an asset data manager, I want a node with no children to show no expand control, so that I do not click into empty branches.
38. As an asset data manager, I want to collapse a node I have expanded, so that I can control how much of the tree is on screen.
39. As an asset data manager, I want to see that a branch is loading when I expand it, so that a slow response does not look like a broken control.
40. As an asset data manager, I want a clear empty state when no Assets have been imported yet, so that an empty explorer does not look like a failure.
41. As an asset data manager, I want a clear error state with a way to retry when the backend is unreachable, so that a transient failure does not require a page reload.

### Asset details

42. As an asset data manager, I want to select an Asset and see its full details, so that I can inspect its attributes without a database query.
43. As an asset data manager, I want a selected Substation to show its immediate children grouped by Asset Type, so that I can see its composition at a glance.
44. As an asset data manager, I want a selected Substation to show counts of all descendants beneath it by type, so that I can size a site without expanding every branch.
45. As an asset data manager, I want types with no descendants to show a count of zero rather than being omitted, so that the four counts are always comparable across Substations.
46. As an asset data manager, I want the selected Asset highlighted in the tree, so that I never lose my place.

### Search and navigation

47. As an asset data manager, I want to search by exact Asset ID, so that I can jump straight to an Asset I already know.
48. As an asset data manager, I want to search by partial Asset ID or Asset Name, so that I can find an Asset I only half remember.
49. As an asset data manager, I want search to be case-insensitive, so that I do not have to match the upstream system's capitalisation.
50. As an asset data manager, I want to optionally narrow a search by Asset Type, so that a common name fragment does not bury the result I want.
51. As an asset data manager, I want a clear message when a search returns nothing, so that I can tell an empty result from a broken one.
52. As an asset data manager, I want selecting a search result to navigate to that Asset, expand the tree to reveal its ancestors, highlight it and show its details, so that a search leaves me oriented rather than teleported.
53. As an asset data manager, I want the URL to change to `/assets/{assetId}` when I select an Asset, so that I can copy the link.
54. As an asset data manager, I want refreshing the browser on `/assets/{assetId}` to restore the selection **and** the expanded ancestor chain, so that a reload does not cost me my place.
55. As an asset data manager, I want pasting an `/assets/{assetId}` link into a fresh tab to work, so that I can share a specific Asset with a colleague.
56. As an asset data manager, I want a link to an Asset that does not exist to show a clear not-found state rather than an empty tree, so that a stale link is diagnosable.
57. As an asset data manager, I want branches I expanded manually to stay expanded as I click between Assets, so that navigating does not collapse my exploration.
58. As an asset data manager, I want the tree to reflect a completed Import without a manual page reload, so that upload and explore feel like one application.

### Setup and operation

59. As a reviewer, I want the whole stack to start with a single documented command on a clean machine, so that I can evaluate the application without assembling it.
60. As a reviewer, I want the database to start empty, so that I can watch the Import workflow do its job rather than inheriting seeded data.
61. As a reviewer, I want the schema to apply itself on startup, so that there is no separate migration step to remember.
62. As a reviewer, I want to run the whole test suite from documented commands, so that I can verify the behaviour rather than take it on trust.
63. As an operator, I want structured request logs, so that I can see what the API was asked to do.

---

## Implementation Decisions

### Backend modules

Five, with a one-directional dependency chain — HTTP depends on import and store, import depends on
store, nothing depends upward.

- **CSV decoding.** Turns an uploaded file into positional records plus a physical line number. Owns
  the header check and the line-number arithmetic. Emits no domain judgements.
- **Validation.** Pure over its inputs: a set of decoded rows plus a lookup of what is already
  stored, producing an Accepted Set and a list of Rejections. Contains both passes (below). Does no
  I/O.
- **Store.** All SQL, all scanning, all transaction control. Per
  [ADR-0008 (`pgx/v5` used directly)](../../docs/adr/0008-pgx-direct-for-data-access.md) this is
  hand-written SQL against `pgx/v5` — no ORM, no generated code.
- **HTTP.** Routing, request decoding, response encoding, status codes, error envelopes. Holds no
  domain logic.
- **Migrations.** Embedded SQL migrations applied in-process at startup, per
  [ADR-0009 (three Compose services, migrations at API startup)](../../docs/adr/0009-local-container-topology.md).

### Validation runs in two passes, and the second is a fixpoint

Per-row checks first — required fields, known Asset Type, known Operational Status, numeric and date
parsing, non-negative `rating_kva`, self-parenting, the Substation-has-no-parent and
non-Substation-has-a-parent rules, and the Permitted Parent type rule where both types are known from
the file.

Then a graph pass over everything that survived. Per
[ADR-0002 (a parent must be present *and accepted*)](../../docs/adr/0002-parent-must-be-present-and-accepted.md),
a parent reference resolves against the **Accepted Set plus what is already stored**, never against
the raw file. Rejecting a row removes it from the Accepted Set, which can invalidate its descendants,
so the pass repeats until stable. Root Resolution and cycle detection fall out of the same walk.

**This ordering is not optional.** Validation cannot be done row by row: `PNL-CY-D` in the supplied
fixture breaks no per-row rule and is only Rejected because its parent chain never reaches a
Substation. Implementing §4.1's bullets as independent row predicates accepts it and then fails on
the foreign key.

Every Rejection records whether it is a **Direct Rejection** (broke a rule on its own terms) or a
**Cascade Rejection** (only invalid because an ancestor was Rejected), and a Cascade Rejection names
the ancestor responsible.

### Import outcomes and the write

Per [ADR-0001 (partial Import with constrained upsert)](../../docs/adr/0001-partial-import-with-constrained-upsert.md),
the Accepted Set is written and Rejections are reported, all inside one transaction. Every row ends
in exactly one of four outcomes, with `total = imported + rejected` where
`imported = inserted + updated + unchanged`.

A row whose `asset_id` already exists is upserted, but only Attribute Fields may change. A row
attempting to change a Structural Field (`asset_type`, `parent_asset_id`) is a Direct Rejection. The
per-row comparison needed to detect that also distinguishes Updated from Unchanged, so both are
reported.

The write is a **single multi-row `INSERT ... VALUES ... ON CONFLICT (asset_id) DO UPDATE`**, bounded
by the upload cap. `unnest` arrays were considered and declined — see
[ADR-0008](../../docs/adr/0008-pgx-direct-for-data-access.md).

### The upload cap and Refused Import

Per [ADR-0007 (2,000 rows per upload)](../../docs/adr/0007-upload-size-limit.md), an upload carries at
most 2,000 data rows. A larger file is a **Refused Import**: declined whole, before validation,
nothing written, no row outcomes produced. It is an HTTP error on the request, not a `200` carrying a
rejection list — an Import with Rejections succeeded, an oversized one never started.

The limit is stated in the upload UI before a file is chosen, and the client counts rows and refuses
locally so the user gets the answer without a round trip. **The server check remains authoritative;
the client check is UX, not enforcement.**

### CSV decoding details

`asset_id` uniqueness is checked within the file: when the same `asset_id` appears on two rows, both
are Direct Rejections. Which one is authoritative cannot be determined, so neither is chosen.

`commissioned_date` is parsed as **D/M/YY**, day-first. This is not an assumption — 122 rows in the
supplied file have a first component above 12, so day-first is proven by the data. Anything that does
not parse under that convention is a Direct Rejection quoting the value.

The physical line number of a successfully-parsed record is maintained by the decoder, incremented by
`1 + the number of newline characters inside the parsed record`. That is exactly correct including
for quoted multi-line values, not merely correct for the supplied fixture. Syntax-level parse
failures use the line number the CSV parser reports for itself.

### Schema

One table, `assets`, per [ADR-0004 (`asset_id` is the primary key)](../../docs/adr/0004-asset-id-as-natural-primary-key.md)
and [ADR-0005 (adjacency list)](../../docs/adr/0005-adjacency-list-for-the-hierarchy.md):

- `asset_id text PRIMARY KEY` — no surrogate key
- `parent_asset_id text NULL`, self-referencing
- `asset_type text NOT NULL`, `parent_type text NULL` — `parent_type` is denormalised and exists
  solely to support the composite foreign key
- `asset_name text NOT NULL`, `operational_status text NOT NULL`
- `voltage_kv`, `rating_kva` numeric and nullable; `manufacturer`, `model`, `serial_number` text and
  nullable; `commissioned_date date` nullable

Constraints, per [ADR-0003 (hierarchy rules in the schema)](../../docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md):

- `UNIQUE (asset_id, asset_type)` — the shadow key the composite FK targets
- `FOREIGN KEY (parent_asset_id, parent_type) REFERENCES assets (asset_id, asset_type)`,
  **`DEFERRABLE INITIALLY DEFERRED`** so a child may be written before its parent
- `CHECK` encoding the Permitted Parent table, including that a `SUBSTATION` has no parent and every
  other Asset Type has one
- `CHECK` constraining `asset_type` and `operational_status` to their known value sets
- `CHECK (rating_kva >= 0)`

Indexes:

- `parent_asset_id` — every tree expansion queries it, so it is a hot path rather than a nicety
- GIN trigram indexes on `asset_id` and `asset_name`, with `CREATE EXTENSION pg_trgm`. A `lower()`
  btree index cannot serve a leading-wildcard `ILIKE`, so there is no cheaper option that works

The permitted-parent matrix now exists in two places — Go for messages, `CHECK` for enforcement. A
test driving the same table of type/parent-type pairs through both paths is **required, not
optional**.

### API contract

Per [ADR-0006 (lazy tree loading)](../../docs/adr/0006-lazy-tree-loading.md):

```
POST /api/imports                  multipart CSV upload
GET  /api/assets/roots
GET  /api/assets/{id}
GET  /api/assets/{id}/children
GET  /api/assets/{id}/ancestors
GET  /api/assets/search?q=&type=
```

**Every collection endpoint returns `{ "items": [...] }`, never a bare array**, so that adding
pagination later is additive rather than breaking.

**The tree node shape** carries `assetId`, `assetType`, `assetName`, `operationalStatus`, and
**`hasChildren`**. `hasChildren` is load-bearing under lazy loading: without it the client cannot
decide whether to render an expand control without fetching the children it is trying to avoid
fetching.

**`GET /api/assets/{id}`** returns the full Asset plus `descendantCounts` — an object with all four
non-Substation Asset Types always present, zeros included. Counts are computed per request by a
recursive CTE scoped to that Asset's subtree, so the work is bounded by fan-out rather than by total
Assets. They are returned for every Asset, not only Substations: uniform beats polymorphic, and it is
less code than branching on type.

**`GET /api/assets/{id}/ancestors`** returns the chain root-first, excluding the Asset itself.

**`GET /api/assets/search`** matches `asset_id` or `asset_name`, case-insensitively, exact or
partial, with an optional `type` filter. It returns tree nodes rather than full Assets — selecting a
result navigates to the Asset, which loads its own details. Results carry a server-side `LIMIT`.

**Errors** use one envelope with a machine-readable code and a human-readable message. A Refused
Import returns `413`. An unknown `asset_id` returns `404`. A malformed request returns `400`.

### Frontend

React with TypeScript, built by Vite. Routing is `/assets/{assetId}`; data is held by **TanStack
Query**, keyed per Asset id, with the router doing routing only. This is a consequence of lazy
loading rather than an independent choice: router loaders re-run on every navigation with no cache,
so clicking between two panels in the same switchboard would refetch the roots, the ancestor chain
and the sibling list each time.

**Tree expansion state is `ancestorIds ∪ userToggledIds`.** Ancestors come from the server and are
always expanded — an ancestor of the selected node cannot be collapsed, because that would hide the
selection. The user-toggled set is component state held above the route, so manual exploration
survives navigation between Assets and is discarded on refresh. §4.4 requires only that ancestors be
revealed, never that arbitrary exploration persist. There is no effect and no seeding step, so
expansion cannot go stale.

A completed Import invalidates the Asset queries, so the tree reflects the new data without a reload.

The tree is a hand-rolled recursive component with correct ARIA tree semantics. At depth 3 and this
node count there is nothing to virtualise.

### Logging

Structured JSON via `log/slog`. A child logger carrying the import identifier tags every line
produced by one Import, so a load can be reconstructed from the log alone. One line per Rejection
with the CSV line, `asset_id` where known, and the reason. Request logging on every endpoint.

Server logs and the HTTP response are complementary, not redundant: the response is for the person
uploading, the log is for whoever operates the service.

---

## Testing Decisions

### What makes a good test here

Test the behaviour the brief describes, at the outermost boundary that can observe it. Assert on
what a user or a caller would see — response bodies, rendered output, rows in the database — never on
how a function arrived there. A test that would survive rewriting the internals is a good test; one
that breaks when a helper is renamed is testing the wrong thing.

There is **no prior art in this repository** — it contains no application code yet. The first tests
written in each seam set the pattern for the rest, so they deserve more care than their size
suggests.

### Four seams

**1. HTTP API against a real PostgreSQL.** The primary seam; most behaviour lands here. Start the
router against a migrated `assets_test` database, `POST` an inline CSV string, assert on the response
body. This exercises decoding, validation, the fixpoint, the transaction boundary, the SQL and the
schema in one pass — and the assertion target *is* §4.2's contract, so the test and the requirement
are the same object. Traversal and search test the same way: import a known CSV, read it back.

**2. Raw SQL against the migrated schema.** Narrow and unavoidable. The schema backstop is
unreachable through seam 1 by construction, because the Go validator rejects the row before
PostgreSQL sees it. A small set of tests `INSERT` directly to prove the `CHECK` fires on each illegal
type/parent-type pair, and to prove the deferred foreign key still fails at `COMMIT` when a parent
never arrives.

**3. Rendered React with MSW.** The component tree with the network mocked, scoped to **states**:
loading, empty, error and retry, the not-found route, a long Rejection list, and the client-side
oversized-file refusal. These are awkward or slow to produce against a real backend. No tests on
individual components in isolation — every behaviour the brief names spans several.

**4. Playwright against the full Compose stack.** The wired-together flows, and the only seam that
proves the pieces actually connect — seams 1 through 3 each mock the thing next to them. Scope it
tightly: upload the supplied fixture, see the results with Rejections, explore the tree, search,
select a result, and refresh the browser on `/assets/{assetId}`. That last one is where §4.4 gets
tested literally, since "browser refresh should retain the selected asset" means a real refresh
rather than a simulated remount. Requires a database reset between runs.

**One exception that is not an architectural seam:** genuinely combinatorial pure functions get
direct table-driven tests — the D/M/YY date parser and the line-number arithmetic. Exercising sixteen
date shapes through an HTTP upload would be absurd.

### Import tests must commit

Per [ADR-0009](../../docs/adr/0009-local-container-topology.md), the usual
wrap-each-test-in-a-transaction-and-roll-back hygiene **would silently void the most important
guarantee in the schema**. The composite foreign key is `DEFERRABLE INITIALLY DEFERRED`, so its check
fires at `COMMIT` — a test that never commits never exercises it. The fixture's forward reference at
line 85 would pass such a suite whether or not the deferral works, and so would a parent that never
arrives, which is supposed to fail.

Import tests **commit and then `TRUNCATE`**. Rollback-per-test remains fine for read-path tests.

### The supplied fixture is an acceptance test, but only for the rules

`grid_assets.csv` carries a planted block of eighteen rows, one per §4.1 rule, plus `PNL-CY-D` which
is only catchable by graph walk. Those are ready-made fixtures and should be used as such.

**Four decided behaviours have no fixture coverage at all**, and passing on the supplied file proves
nothing about any of them. Each needs a hand-written fixture:

| Behaviour | Why the fixture cannot reach it |
|---|---|
| Cascade vs Direct Rejection | `PNL-CY-D` is the only row whose validity turns on it, and it fails either way. Needs a valid panel under a switchboard rejected for a non-structural reason, such as a negative `rating_kva`. |
| Upsert on an existing `asset_id` | The fixture is a first Import into an empty database. Inserted, Updated and Unchanged cannot be distinguished by it. |
| Refused Import | 222 rows against a 2,000 cap. |
| Embedded-newline line counting | The file contains none. |

### Coverage expectations

§10 scores "Logging & Unit Tests" at 10% on "appropriate logs and sufficient unit test coverage". The
validation rules, the fixpoint, the four outcomes and the traversal queries are the behaviours that
matter; exhaustive coverage of HTTP plumbing is not the point.

---

## Out of Scope

From §8, explicitly excluded by the brief:

- Authentication, user accounts, and role-based access control
- Editing or deleting individual Assets through the UI or API
- GIS maps, telemetry, time-series data, power-flow calculations
- Kubernetes
- Pixel-perfect visual design

Excluded by decisions taken here, with the reasoning recorded rather than merely omitted:

- **Cloud deployment.** Phase 2, intent only — see
  [`docs/agents/deploy-flow.md`](../../docs/agents/deploy-flow.md). Nothing in this spec depends on
  it. CORS and a build-time API base URL exist only on that path.
- **Sibling pagination, virtualised tree rendering, and a closure table.** All deliberately not
  built. The root list is unpaginated and is the first thing that gives out as the register grows.
- **`COPY`-based bulk ingestion.** §6 states it is not required. The upload cap makes it unnecessary.
- **Full-text search.** §6 states it is not required. Substring matching via trigram is not the same
  thing and stays in scope.
- **An import-history table.** §4.2's "make it clear whether data was committed" is satisfied by the
  synchronous response.
- **Preview-before-import.** Would require the feed to serve unvalidated rows, which breaks the
  assumption that everything persisted is already accepted.

---

## Further Notes

**`AGENTS.md` still has gaps that this spec unblocks.** Its *Not yet defined* table lists architecture
conventions, development commands, test commands and a definition of done as pending "until after
`to-spec`". They can now be written, and §7 requires them.

**`KNOWN_LIMITATIONS.md` has a known payload already.** The natural-key migration cost from ADR-0004;
migrations-on-startup not surviving rolling deploys with replicas; the unpaginated root list; the
2,000-row cap and its removal path (switch the statement to `unnest` arrays, and only beyond that
reach for `COPY` into a staging table); case-sensitive `asset_id` uniqueness; and `serial_number`
treated as an attribute rather than a key.

**The second-Import case deserves a README paragraph.** `docs/csv-findings.md` computes its counts
against an empty database. §4.1 lets a parent resolve from PostgreSQL rather than the upload, so on a
second Import into a populated database some rows that fail today would pass — `PNL-MISSING` resolves
if `SWB-404` landed earlier. Validity is a function of the file **plus current database state**, not
of the file alone. The 2,000-row cap makes this the normal path rather than a curiosity, since
reaching a large register takes several uploads.

**`GENERATOR` is not in §3's table at all.** ADR-0003's `CHECK` and the Go enum need defined
behaviour for an **unknown Asset Type**, not merely for an unknown type/parent-type combination.
Verify this is covered rather than assuming it falls out.

**§9 wants a short architecture and trade-off note.** The measured search numbers belong there:
unindexed `ILIKE` runs 0.08 ms at 220 rows, 6.4 ms at 20,000 and 77.6 ms at 500,000, and PostgreSQL's
planner declines a trigram index entirely at fixture scale. That is the honest framing for why the
index is insurance rather than a fix.

**§7 requires `AI_JOURNAL.md`**, including at least one suggestion that was rejected or substantially
revised. The eager-to-lazy reversal is the strongest candidate: the agent recommended eager by
reasoning outward from the 220-row fixture, the human challenged that the fixture is not the domain
it represents, and on re-checking, the rubric turned out to be neutral between the designs and the
original recommendation had been stated more strongly than the evidence supported. ADR-0005's
rationale was rewritten as a consequence, since it had been argued from the same row count.
