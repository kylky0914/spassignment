# Fetch strategy — findings and handoff

**Status: RESOLVED — lazy.** Recorded as [ADR-0006](adr/0006-lazy-tree-loading.md) (fetch strategy
and endpoint surface) and [ADR-0007](adr/0007-upload-size-limit.md) (the per-upload cap that came out
of the same conversation). **The ADRs are the decision record; this file is only the reasoning trail
behind it** — read it for §7's consistency rule, §9's thresholds and §13's `AI_JOURNAL.md` material,
none of which belong in an ADR.

`docs/adr/0006-DRAFT-eager-tree-feed-and-endpoint-surface.md` has been deleted as this document
instructed.

Two things below were **corrected during the decision** and are left in place rather than edited, so
the correction is visible:

- **§7's premise.** The scale justification was taken, but "designed for 10k rows" turned out not to
  survive checking: children are bounded by fan-out, ancestors by §3's depth cap, and search measures
  77.6 ms unindexed at 500k rows. Total asset count is **not** bounded by this design. Lazy rests on
  eager's O(N) first paint instead, which needs no figure. ADR-0005's rationale was rewritten anyway,
  since its row-count argument was wrong independently of this.
- **§9's threshold table.** It names fan-out as the first casualty of growth. It isn't — **the
  unpaginated root list is**, because substation count grows linearly with total assets (≈17 assets
  per substation in the fixture) while fan-out does not.

---

## 1. The fork

**Framing matters: this is a fetch-strategy decision. The endpoint list is its consequence.** The
reverse framing invites a reader to think we trimmed §6's list for its own sake.

| | Eager | Lazy |
|---|---|---|
| Client loads | Whole hierarchy, once | Root level, then children on expand |
| `/children` | Dropped — derivable | **Load-bearing** — the expansion mechanism |
| `/ancestors` | Dropped — derivable | Strongly justified — collapses a waterfall |
| Collection feed | **Load-bearing** | Not needed |
| Roots bootstrap | Derived client-side | **New endpoint required — see §5** |

The decision was initially taken as **eager**. It was then reopened on the grounds that a real asset
register is 10k–1M rows and the 220-row fixture may be anchoring the analysis. That challenge is
partly valid — see §3.

---

## 2. The mechanical logic (verified reasoning, not opinion)

A hierarchy is completely described by its **edge set** — every node's parent pointer, nothing more.
This is why ADR-0005 chose an adjacency list.

Under **eager**, the feed transmits the complete edge set. Therefore:

- `children(X)` = `rows.filter(r => r.parentAssetId === X)` — a **filter**
- `ancestors(X)` = follow `parentAssetId` upward until null — a **walk**, not a filter

Both are *total* functions over the edge set. A request for either **cannot return information the
client is missing** — only a different arrangement of information it already holds. An endpoint that
cannot add information can still add divergence (ordering, self-inclusion, root-inclusion, staleness
after import, a filter added to one path and not the other). Nonzero cost, zero benefit.

Under **lazy**, the client holds a *subset* of the edge set, so both functions become **partial**:

- `children(X)` cannot be answered at all — parent pointers point *up*, and you cannot invert an
  edge you do not hold. **Structurally required.**
- `ancestors(X)` *could* be walked via repeated `GET /assets/{parentId}`, but each call only reveals
  the next id, so it is a strictly sequential waterfall of unknown depth. The endpoint collapses it
  to one recursive CTE. **An optimisation, but an obvious one.**

`GET /assets/{id}` survives in **both** designs and is the useful control case: it returns
attributes the feed omits (`rating_kva`, `serial_number`, `manufacturer`, `commissioned_date`). It
proves the objection to the other two is **redundancy, not read-versus-compute**, and not hostility
to GET endpoints.

---

## 3. What the brief actually says — all 11 sections checked

### Supports designing for scale

| Evidence | Ref |
|---|---|
| Indexes explicitly assessed — pointless at 220 rows, so the ask implies a larger system | §6 |
| The example endpoint list is lazy-shaped (`/children` + `/ancestors` are a matched pair) | §6 |
| Framed as an ongoing feed from upstream systems, not a one-off load | §1 |
| Decisions are discussed in a follow-up interview | §10 |

### Cuts against it

| Evidence | Ref |
|---|---|
| "A valid dataset of 220 fictional assets across **13 substations**" — described as complete, not sampled. **Verified: the file contains exactly 13 rootable substations.** | §2 |
| "You are not required to implement … production-scale bulk ingestion" — same paragraph as the endpoint list | §6 |
| Priority order: correctness → readability → **optimisation last** | §4.3 |
| **The marking table allocates 100% and contains no performance or scalability row** | §10 |

### The decisive reading

§10 is where this resolves, and it does not pick a winner:

- Scale thinking scores in exactly one place — **Documentation, 5%, "assumptions and trade-offs."**
  It earns marks for being *written down*, not for being built.
- But lazy is not penalised either. **Frontend 15%** is marked on "states and navigation" (lazy has
  more states to demonstrate); **Backend/API 10%** on "clear contracts" (lazy has more contracts).

**Conclusion: rubric-neutral.** Both designs are defensible. The only choice that definitely loses
marks is picking either one *without documenting the trade-off*.

### §6's example list cannot actually run

Worth a sentence in the ADR regardless of which branch wins, because noticing it is stronger than
merely choosing differently:

- `/{id}/children` needs an id. `/{id}/ancestors` needs an id. **A cold tree has no id.** The list
  has no bootstrap call.
- It also has no sibling pagination, which a genuinely large system would need.

Plausible read (inference, not fact): the authors sketched endpoints for a production-sized system
and then supplied a 220-row fixture.

---

## 4. Fixture facts — verified against `grid_assets.csv`

Computed directly from the file. These are measurements, not estimates.

| Fact | Value |
|---|---|
| Data rows | 222 |
| Distinct `asset_id` | 220 (1 blank id, `TX-DUP` appears twice) — matches §2 exactly |
| Rows with blank `parent_asset_id` | 14 |
| **Actual roots** | **13** |
| Max direct fan-out | 11 (`SS-T01`) — others are 5–6 |
| Type counts | SWITCHBOARD_PANEL 127, TRANSFORMER 35, SWITCHBOARD 29, LV_BOARD 16, SUBSTATION 14, **GENERATOR 1** |

### The 14-vs-13 trap

`TX-NO-PARENT` ("Rootless Transformer") has a blank parent but is a `TRANSFORMER`. §3 permits only
substations to be rootless, so it is rejected and never reaches the tree.

**"Root" is a validated concept, not a null check.**

Consequence for the eager client-side derivation: `rows.filter(r => !r.parentAssetId)` is correct
**only because the feed serves persisted — therefore already-accepted — rows.** Rejection happened
at import; the FK guarantees nothing rootless-but-illegal landed. If a "preview before import"
feature is ever added and the feed serves raw file contents, that filter produces a phantom root.
**This assumption is invisible until someone adds that feature. Record it.**

### Landing page under eager

13 collapsed substations. Max fan-out 11 puts sibling pagination firmly out of scope at this size.

### `SS-T01` is the fixture's defect nursery

11 raw children including `SS-HAS-PARENT` (a substation nested under a substation) and `GEN-001`
(type `GENERATOR`). Its count drops after validation, so post-import counts will not match raw ones.

All defects above were already documented in `docs/csv-findings.md` — treat this as **independent
confirmation**, not new discovery. The two analyses agree.

### One finding that touches ADR-0003

`GENERATOR` is **not in §3's permitted-parent table at all**. ADR-0003's `CHECK` constraint and the
Go enum therefore need defined behaviour for an **unknown asset type**, not merely an unknown
type/parent-type *combination*. Verify this is covered.

---

## 5. Endpoint surface under each branch

### Eager

```
POST /api/imports
GET  /api/assets                 ← load-bearing; not in §6's list
GET  /api/assets/{id}
GET  /api/assets/search?q=
```

### Lazy

```
POST /api/imports
GET  /api/assets/roots           ← NEW; §6's list cannot bootstrap without it
GET  /api/assets/{id}/children   ← load-bearing
GET  /api/assets/{id}/ancestors
GET  /api/assets/{id}
GET  /api/assets/search?q=
```

### Search stays server-side in **both**

This reverses an earlier position that left it open. Two reasons that do not apply to the dropped
pair:

1. §6 names indexes and search as assessed. `/ancestors` appeared only in an illustrative list the
   brief explicitly invited us to change.
2. Client-side search is the **first** thing to break on scale-up — it can only match what the
   client holds.

---

## 6. Impact on existing ADRs

### If **eager** is chosen

- ADR-0001 – 0005: unaffected.
- `docs/research/react-asset-explorer.md` needs three edits: the stack-table row on tree expansion
  state, §2 Option A, and the open question at ~line 214 (`is /ancestors guaranteed to exist`),
  which becomes **resolved**.

### If **lazy** is chosen

| ADR | Impact |
|---|---|
| 0001 partial import | Unaffected — import doesn't care how you read |
| 0002 parent present + accepted | Unaffected |
| 0003 hierarchy in schema | Unaffected by fetch strategy (but see the `GENERATOR` note in §4) |
| 0004 `asset_id` natural key | **Reinforced** — lazy performs many per-id lookups, and a surrogate would add a resolution step to each |
| **0005 adjacency list** | **Must be reopened — conditionally. See §7.** |
| `react-asset-explorer.md` | **Restored**, not contradicted. §2 Option A becomes valid again and the line-214 open question resolves to "yes." Less doc churn than eager. |

New decisions lazy forces, none of which currently exist:

- Roots endpoint contract
- **Response envelope on `/children` and `/roots`** — see §8, this one is urgent
- Per-node loading / empty / error states (§4.3, now multiplied)
- Post-import cache invalidation — which expanded branches get refetched
- Index on `parent_asset_id` becomes hot path (every expand is a query), not nice-to-have

---

## 7. The consistency rule — most important item in this document

**The blast radius depends on the justification used, not on the choice itself.**

- If lazy is justified as *"it matches §6's list and exercises traversal"* → **ADR-0005 stands
  untouched.** The dataset is still 220 rows; adjacency-list reasoning is unaffected by client
  fetch strategy.
- If lazy is justified as *"we are designing for a real 10k+ system"* → **ADR-0005 cannot be left
  saying "~220 rows, so there is no read cost to buy down."** The scale premise must apply
  everywhere or nowhere. A reviewer reading both will catch the contradiction, and an inconsistent
  submission is worse than either choice made cleanly.

The second path is more work but more coherent: reopen 0005 (closure table becomes arguable), write
the indexes ADR, and the whole submission reads as one design at one scale.

**Do not let the frontend argue "design for scale" while the storage layer argues "only 220 rows."**

---

## 8. Decisions that are the same either way — safe to action now

1. **Response envelope.** Return `{ items: [...] }`, never a bare array, from any collection
   endpoint (`/assets`, `/roots`, `/children`). Adding a cursor later is then additive; adding it to
   a bare array is breaking. This is the one new decision sitting in the **expensive-to-reverse**
   column, so get it right before either branch is built.
2. **Search is server-side and index-backed.** See §5.
3. **`GET /assets/{id}` exists.** Both designs need it.
4. **Prefetch the detail panel** on hover or tree-node focus. Cheap, costs no source of truth, and
   is the one optimisation worth reaching for in either design.
5. **Index on `parent_asset_id`.** Required under lazy, harmless under eager.

### The reversibility test that generated this list

- **Design for scale now** (expensive to reverse, cheap today): schema shape and keys, indexes,
  transaction boundaries, API contract envelopes, server-side search.
- **Defer with a recorded trigger** (cheap to reverse, costly to build early): eager vs lazy
  fetching, sibling pagination, virtualised rendering, closure table / `ltree`.

Note the fork itself sits in the *deferrable* column — which is why it stayed open this long without
blocking other work.

---

## 9. Scale thresholds

**Order-of-magnitude judgement, not measured. State it as such in the ADR.** This table was derived
outward from N=220, which is itself a form of anchoring — treat with appropriate suspicion.

| Nodes | Design | What gives out first |
|---|---|---|
| ~220 | Eager, derive everything | Nothing. This is the fixture. |
| ~1–2k | Eager still holds | Rendering, once many branches sit expanded — virtualise the list, not the fetch |
| ~10k | Lazy children, `/ancestors` returns, search must be server-side | First paint blocks on a multi-MB payload; client-side search stops seeing everything |
| 100k+ | Sibling pagination, indexed search, reconsider closure table | Fan-out — at depth 3, one substation with thousands of children breaks a single `/children` call |

Two corrections to the naive reading:

- **At depth 3, fan-out is the limit, not depth.** Sibling pagination is the scale technique that
  eventually matters, not deeper traversal.
- **A collapsed depth-3 tree renders few nodes regardless of N**, so rendering is *not* the first
  casualty. Search coverage and first-paint cost are.

---

## 10. Arguments on record

### For eager

- §4.4's deep-link flow (direct nav + refresh must restore selection *and* expand to reveal
  ancestors) resolves in **one parallel wave**. Lazy needs two sequential waves.
- Sync becomes **structural rather than maintained** — tree, breadcrumb, expansion set and highlight
  read one in-memory structure, so the stale-breadcrumb class of bug is unavailable, not merely
  unlikely.
- **Import invalidation is trivial.** This app's centre of gravity is CSV upload. Eager refetches one
  endpoint. Lazy holds a partially-loaded tree with some branches fetched, some stale, some
  referring to rows just rejected or re-parented, and must decide what to invalidate.
- Precedent: ADR-0003 shows what forced duplication costs — the permitted-parent matrix exists twice
  and needed a dedicated cross-checking test. That duplication was unavoidable. This one isn't.
- Traversal is still demonstrated: §4.1 requires cycle detection at import, so
  `WITH RECURSIVE … CYCLE` lives on the import path exactly as ADR-0005 recorded.

### For lazy

- Matches §6's sketch, so a reviewer recognises it without reading our reasoning. Real cost avoided.
- Exercises traversal endpoints visibly; §10 marks "PostgreSQL and hierarchy" on "sound relational
  model and traversal."
- It is the shape that survives scale-up, and a real asset register is 10k–1M rows.
- More per-node states to demonstrate under Frontend (15%, "states and navigation") and more
  contracts under Backend/API (10%, "clear contracts").

### Neither design will feel slow at 13 roots with max fan-out 11

**This is not a performance decision.** It is a decision about which set of moving parts to build,
test, and defend.

---

## 11. Open questions

- [ ] Measure the actual gzipped payload of a 220-row feed against `grid_assets.csv`. Replace the
      estimate ("tens of KB raw, single-digit KB gzipped") with a number.
- [ ] Flat array (client builds the tree) or nested structure? Flat is smaller and makes the id-index
      trivial; nested is more obviously a tree to a reader. **Affects how the ADR reads.**
- [ ] Collection route name — `GET /api/assets` vs `GET /api/assets/tree`. Prefer the plain
      collection root unless the response is genuinely nested.
- [ ] Does §4.4 search return full assets or just id/name/type? If the latter, the result-click path
      needs the tree anyway, which reinforces eager.
- [ ] **Indexes have no ADR and §6 names them explicitly. Larger gap than this decision — queue as
      ADR-0007.**
- [ ] Confirm ADR-0003 handles an **unknown asset type** (`GENERATOR`), not just an unknown
      type/parent combination.

---

## 12. Recommended next actions

1. **Decide the fork**, and record *which justification* it rests on — §7 explains why the
   justification matters more than the choice.
2. Action §8 immediately; it is branch-independent and the envelope decision is expensive to defer.
3. Write ADR-0006 from this document. Delete
   `docs/adr/0006-DRAFT-eager-tree-feed-and-endpoint-surface.md`.
4. If lazy: reopen ADR-0005 **only if** the justification is scale-based, and queue ADR-0007
   (indexes).
5. Update `docs/research/react-asset-explorer.md` per §6.
6. Verify the ADR-0003 `GENERATOR` gap.

---

## 13. Note for `AI_JOURNAL.md`

§7 requires "at least one suggestion or change you rejected, corrected or substantially revised."

This decision is a candidate. The agent initially recommended eager, reasoning outward from the
220-row fixture. The human challenged that the fixture is unrepresentative of a real asset register
(10k–1M rows) and that anchoring on it was a failure mode. On re-checking all 11 sections, the
agent's position moved: §10 allocates no marks to performance, so the rubric is neutral between the
designs, and the earlier recommendation had been stated more strongly than the evidence supported.
The agent also conceded it had under-weighted §6's request to consider indexes, which only makes
sense above a few thousand rows.

**What this illustrates:** an agent reasoning from the supplied artefact rather than the domain the
artefact represents, corrected by a human who knew the domain. That is a more useful journal entry
than one written retrospectively.
