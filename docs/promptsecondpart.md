# Opening prompt — session two

Session one settled the import and schema design and wrote it to disk. This session finishes the
query, API and delivery decisions, then runs `/to-spec` and `/to-tickets` in the same window.

Paste into a fresh session on branch `docs/research-findings`.

---

```
/grill-with-docs

Read these first — session one's decisions are already recorded, so start from them rather
than re-deriving them:
- CONTEXT.md — the glossary. Use these terms exactly; don't drift to synonyms.
- docs/adr/0001–0005 — the five decisions already made, with their reasoning
- docs/take-home_assignment_kang_yang/ASSIGNMENT.md — the brief (authoritative)
- docs/csv-findings.md — dataset analysis, reproducible via docs/verify-csv-findings.py
- docs/research/postgres-hierarchy.md — modelling, recursive CTEs, search, constraints
- docs/research/go-backend-stack.md — DB access, migrations, routing, CSV parsing, testing
- docs/research/react-asset-explorer.md — routing, tree state, data fetching, upload, testing

The research docs present options with evidence and make no decisions. Two of their
conclusions have since been contradicted or narrowed by testing — trust the ADRs over the
research where they disagree.

## Settled. Do not reopen.

- Partial import; constrained upsert on existing asset_id (ADR-0001)
- Four outcomes — inserted / updated / unchanged / rejected — with total = imported + rejected,
  and rejections split into direct vs cascade (ADR-0001, CONTEXT.md)
- Structural Fields (asset_id, asset_type, parent_asset_id) are immutable; every other field is
  an Attribute Field an import may overwrite (CONTEXT.md)
- A parent must be present AND accepted; validation is a fixpoint over the Accepted Set
  (ADR-0002)
- The schema enforces the permitted-parent rule via a composite FK plus CHECK; the FK is
  DEFERRABLE INITIALLY DEFERRED so file order cannot break it (ADR-0003)
- asset_id text PRIMARY KEY, no surrogate (ADR-0004)
- Adjacency list with WITH RECURSIVE (ADR-0005)
- Plain ILIKE, no pg_trgm — the planner refuses a trigram index at this row count. Decided but
  deliberately not an ADR, since adding a GIN index later is a one-line migration. The
  measurement belongs in §9's architecture note.
- Import writes with INSERT ... ON CONFLICT. No COPY — it cannot express ON CONFLICT.
- commissioned_date is D/M/YY. Not an assumption: 122 rows have a first component above 12,
  so day-first is proven by the data.

## Still open. Grill me on these, in this order.

1. The /ancestors contract. §4.4 requires that selecting a search result expands the tree to
   reveal the asset's ancestors, but §6 says the example endpoints are illustrative only, so
   /api/assets/{id}/ancestors is not guaranteed. Deriving expansion from an ancestors call is
   the clean frontend design and makes expansion a pure function of loader data — but it means
   committing to the endpoint. Decide the API contract before the frontend design depends on it.
2. Descendant counts. §4.3 wants per-substation counts of all descendants by type. Computed per
   request with a recursive CTE, or maintained on write? Note the tree is at most three levels
   deep and imports are the only writes.
3. DB access layer: pgx/v5 directly vs sqlc. Both keep SQL visible. gorm is already out — the
   traversal queries are recursive CTEs it cannot abstract, and ADR-0003's composite FK and
   denormalised parent_type do not fit its model well.
4. URL and tree expansion state. Refresh on /assets/{id} must restore the selected asset AND its
   expanded ancestor chain. Depends on decision 1.
5. Containerisation. §5 requires clear containerized setup, run and test instructions; §10 scores
   Infra at 5%. Nothing has researched or decided this. Cover: how migrations run at startup, how
   integration tests get a database, and whether the frontend is containerised or only proxied in
   dev. docs/agents/deploy-flow.md currently records this as undecided.

## Assumptions still to close, per §11

- CSV line numbers. encoding/csv exposes no line number for a successfully parsed record. A
  per-Read() counter is exactly correct for this file — verified, no field contains an embedded
  newline — but it breaks silently on a CSV with quoted multi-line values. Rely on it, or detect
  the case?
- Validity depends on database state, not the file alone. §4.1 lets a parent resolve from
  PostgreSQL rather than the upload, and csv-findings.md assumes an empty database. State what a
  second import into a populated database does.

Weight how hard you push by §10: CSV validation 15%, frontend 15%, PostgreSQL/hierarchy 10%,
backend/API 10%, search 10%, logging and unit tests 10%, infra 5%, documentation 5%.

Push back on my answers — don't accept the first one. Where the brief is silent, make me commit
to a documented assumption rather than stall; §11 says that ability is itself assessed.

Output: an ADR per hard-to-reverse decision, and CONTEXT.md updated with any new terms. No code
this session. When the five are closed, run /to-spec and then /to-tickets in this same window.
```

---

## Notes for whoever runs this

**Trust the ADRs over the research docs.** Two research conclusions were narrowed by later testing:
`CopyFrom`'s foreign-key behaviour turned out to be moot once the FK was declared deferrable, and the
Go and Postgres research disagreed on it — neither actually tested `COPY`. The ADRs record what
survived scrutiny.

**Decision 1 gates decision 4.** The frontend's expansion strategy is a consequence of the API
contract, so settling `/ancestors` first avoids designing the tree twice.

**Decision 5 has no research behind it.** The other four can lean on the research docs; containerisation
was never covered by any agent. Expect it to take longer, or spawn a research agent for it first.

**Context hygiene.** `/to-spec` and `/to-tickets` must run in the same window as the grilling. If the
session is filling up before then, `/handoff` rather than pushing on — `CONTEXT.md` and the ADRs are
already the durable surface, so a third window would lose very little.
