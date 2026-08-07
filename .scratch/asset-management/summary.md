# Asset Management — ticket map

Wayfinding for [`spec.md`](./spec.md) and the thirteen tickets in [`issues/`](./issues/).
Every ticket is `ready-for-agent`. Start each one in a **fresh session**, from its own file.

## The graph

```
                  ┌─ 05 ── 06 ── 07 ──────┐
                  │                       │
01 ─┬─ 02 ─┐      ├─ 08 ──────────────────┤
    │      ├─ 04 ─┤                       ├─ 13
    └─ 03 ─┘      │      ┌─ 10 ─┐         │
                  └─ 09 ─┤      ├─ 12 ────┘
                         └─ 11 ─┘
```

**The frontier is whatever ticket has all its blockers done.** Right now that is **01** and only 01.

## The tickets

| # | Title | Blocked by | Unblocks |
|---|---|---|---|
| 01 | [Walking skeleton: API, database and Compose](./issues/01-walking-skeleton.md) | — | 02, 03 |
| 02 | [The `assets` schema and its constraints](./issues/02-assets-schema-and-constraints.md) | 01 | 04 |
| 03 | [Frontend skeleton: SPA, web service and test harnesses](./issues/03-frontend-skeleton.md) | 01 | 04 |
| 04 | [Import a clean CSV end to end](./issues/04-import-a-clean-csv.md) | 02, 03 | 05, 08, 09 |
| 05 | [Per-row validation rules](./issues/05-per-row-validation-rules.md) | 04 | 06 |
| 06 | [Graph validation: fixpoint, Cascade Rejection, Root Resolution](./issues/06-graph-validation.md) | 05 | 07 |
| 07 | [Upsert, the four outcomes, and a second Import](./issues/07-upsert-and-the-four-outcomes.md) | 06 | 13 |
| 08 | [Refused Import and the upload cap](./issues/08-refused-import-and-upload-cap.md) | 04 | 13 |
| 09 | [Lazy tree explorer: roots and children](./issues/09-lazy-tree-explorer.md) | 04 | 10, 11 |
| 10 | [Asset details and descendant counts](./issues/10-asset-details-and-descendant-counts.md) | 09 | 12 |
| 11 | [Search](./issues/11-search.md) | 09 | 12 |
| 12 | [Deep links, ancestors and expansion state](./issues/12-deep-links-ancestors-and-expansion.md) | 10, 11 | 13 |
| 13 | [Submission documentation](./issues/13-submission-docs.md) | 07, 08, 12 | — |

## What can run in parallel

Four points where the graph fans out, and one place it does not.

- **02 and 03** — schema and frontend skeleton, both waiting only on 01. Different languages, no shared files.
- **05, 08 and 09** — validation, the upload cap, and the tree. All waiting only on 04.
- **10 and 11** — details and search, both waiting only on 09.
- **05 → 06 → 07 is strictly serial**, and for a real reason rather than convenience: Cascade Rejection has no meaning until rows can be Directly Rejected, and Unchanged has no meaning until validation is complete enough to know a row would otherwise have been accepted. This is the critical path — 01, 02/03, 04, 05, 06, 07, 13 is seven hops, and nothing else is longer.

## The shape of the breakdown

**01 and 03 buy down cost rather than deliver behaviour.** They stand up Compose, the migration
pipeline and all four test harnesses so that no later ticket has to. Everything from 04 onward is
demoable on its own.

**02 is the one non-vertical slice, and it is deliberate.** The schema backstop has no layer above
it — the Go validator rejects those rows before PostgreSQL ever sees them, which is exactly why
[ADR-0003](../../docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md) requires it to be tested
directly. Forcing it into a tracer bullet would mean asserting a constraint through an API built to
stop it firing.

**04 is the tracer bullet.** Upload, decode, validate the required fields, write, report. Thin on
rules by design — 05 and 06 make it thorough. Getting the whole path working before making any part
of it complete is the point.

## Four behaviours `grid_assets.csv` cannot test

A green run on the supplied file is not coverage of any of these. Each ticket that needs one says so.

| Behaviour | Ticket | Why the fixture cannot reach it |
|---|---|---|
| Cascade vs Direct Rejection | 06 | `PNL-CY-D` is the only row whose validity turns on it, and it fails either way |
| Inserted / Updated / Unchanged | 07 | The fixture is a first Import into an empty database |
| Refused Import | 08 | 222 rows against a 2,000-row cap |
| Embedded-newline line counting | 04 | The file contains no quoted multi-line values |

## Three constraints worth reading before writing code

They are in the tickets, but they are the ones most likely to be discovered the expensive way.

1. **Import tests must commit and truncate, never roll back** (ticket 07). The composite foreign key
   is `DEFERRABLE INITIALLY DEFERRED`, so its check fires at `COMMIT`. A rollback-per-test suite never
   reaches it, and would pass whether or not the deferral works.
2. **Validation cannot be done row by row** (ticket 06). `PNL-CY-D` breaks no per-row rule and is
   invalid only because its parent chain never reaches a Substation. Implementing §4.1's bullets as
   independent row predicates accepts it and then fails on the foreign key.
3. **Tree nodes must carry a has-children flag** (ticket 09). Without it a lazily loaded client cannot
   decide whether to draw an expand control without fetching the children it is trying to avoid
   fetching.

## Where the decisions live

- [`CONTEXT.md`](../../CONTEXT.md) — the glossary. Capitalised terms in the tickets are glossary terms; use them exactly.
- [`docs/adr/`](../../docs/adr/) — nine decisions with their reasoning. [`index.html`](../../docs/adr/index.html) is a readable summary of all nine.
- [`spec.md`](./spec.md) — what to build. The ADRs say why; the spec says what.
