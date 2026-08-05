# Findings: `grid_assets.csv`

Analysis of the supplied dataset, performed before any implementation work.

Source: `docs/take-home_assignment_kang_yang/grid_assets.csv`
Rules applied: `ASSIGNMENT.md` §3 (permitted hierarchy) and §4.1 (validation rules).

## Headline

**The malformed rows are the point of the exercise, not a defect in the fixture.**

§1 sets the scenario explicitly — _"Data-quality problems currently make the files difficult to
import and navigate."_ Dirty upstream data is the premise of the whole assignment. The file
delivers exactly that: a contiguous block of malformed rows, one per validation rule in §4.1, with
self-documenting IDs and names (`Two-node Cycle A`, `Panel before its parent`, `Missing Asset ID`).
Nothing about that block looks accidental.

§2's phrase "a valid dataset of 220 fictional assets" is therefore best read as *a well-formed CSV*
— parseable, correct columns, 220-ish assets — rather than *every row passes §4.1*. Read against
§1, there is no contradiction to resolve, and no reason to query it with the interviewer.

**Treat the planted rows as the acceptance test for the importer.** They are a rule-by-rule
checklist someone built deliberately, and the §10 weighting agrees: CSV validation is 15%, the
joint-largest criterion, and it names _"correct rules, useful errors, order independence"_ — the
three things this block exercises.

The design consequence follows from §1 rather than from row counts: if dirty files are the normal
input from upstream systems, an importer that only succeeds on a clean file does not solve the
stated problem. That is the strongest argument in the all-or-nothing vs partial decision, and it is
an argument from the brief's own scenario, not from arithmetic about this one file.

## Counts

| Measure | Value |
|---|---|
| Data rows (excluding header) | 222 |
| Rows failing a per-row field or edge check | 18 |
| Rows failing **only** the root-resolution rule | 1 (`PNL-CY-D`) |
| **Total invalid** | **19** |
| Surviving | 203 |
| `SUBSTATION` rows | 14 total, 13 valid |

The split matters: **validation cannot be done row-by-row.** 18 rows are rejectable by looking at
one row plus a lookup table. `PNL-CY-D` is not — it passes every per-row check and is only
rejectable after walking the graph. See [Cycles](#cycles).

The 13 valid substations match §2 exactly. The asset total does not — 203 survive, not 220 — which
is treated as approximate scene-setting rather than a discrepancy to chase. See
[Open assumptions](#open-assumptions).

## The planted block

Lines 89–107 of the file (1-indexed, header is line 1). Every row below maps to a bullet in §4.1.

| Line | `asset_id` | Defect | §4.1 rule violated |
|---|---|---|---|
| 89, 90 | `TX-DUP` | same ID on two rows | Asset IDs must be unique |
| 91 | `PNL-MISSING` | parent `SWB-404` exists nowhere | Parent must exist in DB or file |
| 92 | `SWB-SELF` | parent is itself | An asset cannot parent itself |
| 93 | `SWB-CY-A` | parent `SWB-CY-B` — a `SWITCHBOARD` (also a 2-cycle) | Must conform to permitted hierarchy |
| 94 | `SWB-CY-B` | parent `SWB-CY-A` — a `SWITCHBOARD` (also a 2-cycle) | Must conform to permitted hierarchy |
| 95 | `SWB-CY-C` | parent `PNL-CY-C` — a `SWITCHBOARD_PANEL` (also a 3-cycle) | Must conform to permitted hierarchy |
| 96 | `PNL-CY-C` | parent `PNL-CY-D` — a `SWITCHBOARD_PANEL` (also a 3-cycle) | Must conform to permitted hierarchy |
| **97** | **`PNL-CY-D`** | **parent `SWB-CY-C` is type-legal — caught only by graph walk** | **Must resolve to a substation root** |
| 98 | `PNL-BAD-PARENT` | panel under a `SUBSTATION` | Must conform to permitted hierarchy |
| 99 | `TX-BAD-PARENT` | transformer under a `SWITCHBOARD` | Must conform to permitted hierarchy |
| 100 | `GEN-001` | `asset_type` = `GENERATOR` | Asset type must be supported |
| 101 | `TX-BAD-DATE` | `commissioned_date` = `2026-13-41` | Dates must be valid |
| 102 | `TX-NEG` | `rating_kva` = `-500` | `rating_kva` cannot be negative |
| 103 | `PNL-BAD-STATUS` | `operational_status` = `BROKEN` | Status must be supported |
| 104 | _(blank)_ | `asset_id` empty, named "Missing Asset ID" | `asset_id` is required |
| 105 | `PNL-NAMELESS` | `asset_name` empty | `asset_name` is required |
| 106 | `SS-HAS-PARENT` | substation with parent `SS-T01` | A substation cannot have a parent |
| 107 | `TX-NO-PARENT` | transformer with no parent | Every non-substation requires one |

Each of these is a ready-made unit-test fixture.

### Cycles

Two, of different shapes:

- **2-node** — `SWB-CY-A` → `SWB-CY-B` → `SWB-CY-A`
- **3-node** — `SWB-CY-C` → `PNL-CY-C` → `PNL-CY-D` → `SWB-CY-C`

The permitted hierarchy in §3 is strictly levelled: `SUBSTATION` (root) → `TRANSFORMER` /
`LV_BOARD` / `SWITCHBOARD` → `SWITCHBOARD_PANEL`. Every legal edge steps up exactly one level, so a
chain always terminates at a substation. **A cycle therefore cannot survive full type enforcement —
at least one edge in any cycle must break the type rule.**

**But that does not mean per-row type checks catch every row in a cycle.** `PNL-CY-D` is the
counter-example, and it is almost certainly planted for this purpose:

```
PNL-CY-D  (SWITCHBOARD_PANEL)  →  parent SWB-CY-C  (SWITCHBOARD)     ← type-legal
SWB-CY-C  (SWITCHBOARD)        →  parent PNL-CY-C  (SWITCHBOARD_PANEL) ← illegal
PNL-CY-C  (SWITCHBOARD_PANEL)  →  parent PNL-CY-D  (SWITCHBOARD_PANEL) ← illegal
```

`PNL-CY-D` breaks no per-row rule. Its `asset_id`, name, type, status, dates and numbers are all
fine, and its parent is exactly the type §3 requires. It is invalid only because walking its parent
chain never reaches a `SUBSTATION` — the last bullet of §4.1.

**Consequences for the importer:**

1. **The root-resolution rule is not redundant with the type rule.** It is the only thing that
   catches `PNL-CY-D`. Implementing §4.1's bullets as eight independent row predicates will
   silently accept this row and then fail on the foreign key, or worse, insert an orphan.
2. **Validation needs a graph pass, not just a row pass.** Collect every row, build the parent map,
   then walk. This is the same pass that handles the forward reference at line 85.
3. `PNL-CY-D` is also the cleanest test of the **cascade-on-reject** decision: it is a row whose own
   fields are all valid, whose parent is rejected. Whatever rule you choose has to give a defensible
   answer for it.

## Order independence

§2 warns that "a child may appear before its parent in the same file". There is exactly one such
case in the valid data:

- **Line 85** — `PNL-T01` (named _"Panel before its parent"_) references `SWB-T01`, which appears
  later in the file.

One row is enough to break any single-pass streaming validator. Parent resolution must happen
after the whole file is read — collect first, resolve second.

## Open assumptions

Per §11, these are ambiguities to decide and document rather than resolve by guesswork.

**Date format.** Valid rows use `15/2/09`, `12/3/10` — ambiguous `D/M/YY` with a two-digit year and
no zero padding. The planted bad row uses ISO-shaped `2026-13-41`. So the column mixes formats, and
`D/M` vs `M/D` cannot be settled from the data alone in every row. A parsing convention has to be
chosen and stated.

**~~The 220 figure.~~ Resolved — it is exact.** 222 rows; one has a blank `asset_id`, leaving 221
non-empty; `TX-DUP` occupies two of them. That gives **220 distinct `asset_id` values**, precisely
§2's "220 fictional assets". Substations reconcile the same way: 13 valid.

So §2 counts *distinct asset identities*, not valid rows. This is a small but useful confirmation
that `asset_id` is the identity the brief has in mind — which bears on the primary-key decision.

**Cascade on reject.** Not an ambiguity in the brief so much as a gap: §4.1 says nothing about what
happens to the descendants of a rejected row. Rejecting `SWB-CY-C` leaves its children parentless.
This choice materially changes the final import count and needs deciding before the importer is
designed.

## Reproducing

Every number and table row above comes from [`verify-csv-findings.py`](./verify-csv-findings.py):

```bash
cd docs/take-home_assignment_kang_yang
python3 ../verify-csv-findings.py
```

It runs the same two passes the importer will need — per-row checks first, then a graph walk for
root resolution — and prints the 19 rejections with the reason for each.

This is throwaway analysis tooling, not part of the application. It exists so the findings can be
re-derived rather than taken on trust, and so the eventual Go implementation has something to be
checked against. Delete it if it ever starts to look like a second implementation.

### One caveat on the numbers

The script assumes an **empty database**. §4.1 allows a parent to satisfy the rule by already
existing in PostgreSQL rather than appearing in the file, so on a second import into a populated
database some of these rows could become valid — `PNL-MISSING` would resolve if `SWB-404` were
already stored. On a first import into an empty schema, which is the scenario the supplied file
describes, the counts above hold.

That distinction is itself worth designing for: **validity is a function of the file plus current
database state**, not of the file alone.
