# Opening prompt for `/grill-with-docs`

Paste into a fresh session on branch `docs/research-findings`. The grill, `/to-spec` and
`/to-tickets` all have to run in that one window.

---

```
/grill-with-docs

Read these before asking me anything:
- docs/take-home_assignment_kang_yang/ASSIGNMENT.md — the brief (authoritative; the .docx
  beside it is the original, and the delivery timeline was deliberately cut)
- docs/csv-findings.md — my analysis of the supplied dataset, reproducible via
  docs/verify-csv-findings.py
- docs/research/postgres-hierarchy.md — modelling, recursive CTEs, search, schema constraints
- docs/research/go-backend-stack.md — DB access, batch insert, migrations, routing, CSV parsing
- docs/research/react-asset-explorer.md — routing, tree state, data fetching, upload, testing
- important we need to decide the trade-off and the implementation decision for this system Architecture.

The three research docs present options with evidence. They deliberately make no decisions —
that is this session's job.

Greenfield: no application code yet, only harness setup and those docs. The brief prefers
React+TS / Go / PostgreSQL, containerized. Nothing is chosen yet.

Already settled — don't reopen:
- issue tracker is local markdown under .scratch/ (docs/agents/issue-tracker.md)
- single-context domain docs: CONTEXT.md + docs/adr/ at the repo root
- working on branch docs/research-findings, off staging

## Part 1 — research answered these. Check the reasoning, then record as ADRs.

Don't re-derive them; do push on whether I actually understand why, because I have to
defend each one in an interview.

A. Hierarchy representation: adjacency list + WITH RECURSIVE. Closure table, materialised
   path and ltree all pay for depth and scale this dataset (220 rows, depth 3) doesn't have.
B. Search: plain ILIKE, no pg_trgm. At 220 rows the query planner refuses a trigram index
   even when one exists — measured, not assumed. Ask me what row count changes this.
C. Batch insert: one multi-row INSERT, not pgx.CopyFrom. PostgreSQL runs FK checks as
   per-row triggers even under COPY, so CopyFrom would make row order matter — which is
   exactly what §2 forbids and §10 grades. CopyFrom buys nothing at this size.

## Part 2 — genuinely open. Grill me hardest here, in this order.

1. All-or-nothing vs partial import. §4.1 makes me choose and defend it. The argument is
   §1's scenario, not this one file: dirty data from upstream systems is the stated normal
   input, so an importer that only succeeds on a clean file doesn't solve the stated
   problem. Make me answer what happens on the second upload of the same file.
2. Cascade on reject. The brief is silent on what happens to descendants of a rejected row.
   The concrete case is PNL-CY-D (line 97): every one of its own fields is valid and its
   parent is exactly the type §3 requires — it is invalid only because its parent chain
   never reaches a substation. Any rule I pick has to give a defensible answer for it.
3. Where validation lives: schema or application. postgres-hierarchy.md has tested DDL for
   a composite FK + CHECK that enforces the permitted-parent rule in the schema. That
   duplicates rules the importer must implement anyway to produce §4.2's error messages.
   Belt-and-braces, or one source of truth?
4. Error reporting for defects that belong to a subgraph, not a row. §4.2 demands the
   original CSV row for every rejection, but a cycle and a root-resolution failure are
   properties of a chain. What does the user see for PNL-CY-D?
5. The API contract for tree expansion. §4.4 requires that selecting a search result
   expands the tree to reveal ancestors, but §6 says the example endpoints are illustrative
   only — /ancestors is not guaranteed. Deriving expansion from an /ancestors call is the
   clean design; that means committing to the endpoint. Decide the contract.
6. Where the §4.3 descendant counts come from — computed per request, or maintained.
7. DB access layer: pgx direct vs sqlc. Both keep the SQL visible; go-backend-stack.md lays
   out the trade-off but makes no call. gorm is not in the running — the traversal queries
   are recursive CTEs it can't abstract.
8. URL ↔ tree expansion state, so refresh on /assets/{id} restores both the selection and
   the expanded ancestor chain.
9. Containerisation. §5 requires clear containerized setup, run and test instructions; §10
   scores Infra at 5%. Nothing has researched or decided this. How do migrations run at
   startup, and how do integration tests get a database?

## Assumptions to force out into the open

Per §11, these need a documented decision rather than a stall:

- Date format. Valid rows use ambiguous D/M/YY (15/2/09); the planted bad row is ISO-shaped.
  Mixed formats in one column.
- CSV line numbers. encoding/csv exposes no line number for a successfully parsed record.
  A per-Read() counter is exactly correct for this file because no field contains an
  embedded newline — verified — but that silently breaks on a CSV with quoted multi-line
  values. Decide whether to rely on it or detect the case.
- Validity depends on database state, not the file alone: §4.1 lets a parent resolve from
  PostgreSQL rather than the upload. The findings assume an empty database. Second-import
  behaviour needs stating.

Weight how hard you push by §10's grading: CSV validation 15%, frontend 15%,
PostgreSQL/hierarchy 10%, backend/API 10%, search 10%, logging and unit tests 10%.

Push back on my answers — don't accept the first one. §11 says ambiguity should be resolved
by a documented assumption rather than by stalling, so when something can't be settled from
the brief, make me commit to an assumption and record it.

Output: CONTEXT.md as a clean glossary (the five asset types, the status values, and whatever
we end up naming the import concepts), plus an ADR per hard-to-reverse decision — including
the three in Part 1. No code this session — decisions only. I'll run /to-spec in this same
window when we're done.
```

---

## Why it's shaped this way

The grill interrogates _you_, so the prompt's job is to aim it, not to answer for you. It does that
by pointing at the source docs, fencing off what's already settled, and listing the open decisions
so the session starts at the expensive end.

**Part 1 exists because research moved three items from open to answered.** Left in the open list
they would burn turns re-deriving conclusions that already have measurements behind them. Left out
entirely they would never become ADRs, and §9 requires the trade-off note. So they sit in a
"confirm and record" bucket, with an instruction to test whether you can defend them — which is
what the follow-up interview will actually do.

**Part 2 is ordered by blast radius.** Items 1 and 2 come first because everything downstream of
the importer depends on them, and item 2 appears nowhere in the brief — nothing will surface it if
you don't. Item 9 is last because it's the least entangled, but it's on the list because no
research covered it and `docs/agents/deploy-flow.md` still records it as undecided.

**The assumptions block is separate on purpose.** These aren't decisions with alternatives to weigh;
they're places where the brief is silent and §11 explicitly rewards stating a position. Keeping
them apart stops them competing with the design questions for airtime.

## What to expect

It will look for `CONTEXT.md` and `docs/adr/` and find neither. That's correct — `docs/agents/domain.md`
tells it to proceed silently and create them lazily.

It may want to settle item 8 by seeing a UI, which is the `/prototype` detour. On a build this size,
push to settle it on paper first.
