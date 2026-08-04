# Findings: `grid_assets.csv`

Analysis of the supplied dataset, performed before any implementation work.

Source: `docs/take-home_assignment_kang_yang/grid_assets.csv`
Rules applied: `ASSIGNMENT.md` §3 (permitted hierarchy) and §4.1 (validation rules).

## Headline

**§2 of the brief describes the file as "a valid dataset of 220 fictional assets across 13
substations". It is not valid.** The file carries a contiguous block of deliberately malformed
rows — one per validation rule in §4.1 — with self-documenting IDs and names (`Two-node Cycle A`,
`Panel before its parent`, `Missing Asset ID`).

Treat the planted rows as the actual acceptance test for the importer.

## Counts

| Measure | Value |
|---|---|
| Data rows (excluding header) | 222 |
| Rows failing a §4.1 rule directly | 18 |
| Rows surviving direct checks | 204 |
| `SUBSTATION` rows | 14 total, 13 valid |

The 13 valid substations match §2 exactly. The asset total does not: 204 survive, not 220.
See [Open assumptions](#open-assumptions).

## The planted block

Lines 89–107 of the file (1-indexed, header is line 1). Every row below maps to a bullet in §4.1.

| Line | `asset_id` | Defect | §4.1 rule violated |
|---|---|---|---|
| 89, 90 | `TX-DUP` | same ID on two rows | Asset IDs must be unique |
| 91 | `PNL-MISSING` | parent `SWB-404` exists nowhere | Parent must exist in DB or file |
| 92 | `SWB-SELF` | parent is itself | An asset cannot parent itself |
| 93 | `SWB-CY-A` | parent `SWB-CY-B` (cycle) | Hierarchy cannot contain cycles |
| 94 | `SWB-CY-B` | parent `SWB-CY-A` (cycle) | Hierarchy cannot contain cycles |
| 95 | `SWB-CY-C` | parent `PNL-CY-C` (cycle) | Hierarchy cannot contain cycles |
| 96 | `PNL-CY-C` | parent `PNL-CY-D` (cycle) | Hierarchy cannot contain cycles |
| 97 | `PNL-CY-D` | parent `SWB-CY-C` (cycle) | Hierarchy cannot contain cycles |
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

**Worth noting:** the permitted hierarchy in §3 is a strictly levelled structure —
`SUBSTATION` (root) → `TRANSFORMER` / `LV_BOARD` / `SWITCHBOARD` → `SWITCHBOARD_PANEL`. A cycle
requires a node to be its own ancestor, which that structure makes unreachable. So **every cycle
row here is already caught by the parent-type rule** before any cycle detection runs.

Cycle detection is still required — §4.1 asks for it explicitly, the parent may already exist in
PostgreSQL rather than in the file, and it is cheap insurance against a type rule being relaxed
later. But it is a second line of defence, not the primary one. Do not build the importer as if
cycle detection were doing the work.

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

**The 220 discrepancy.** §2 claims 220 assets. 222 rows are present; 204 survive direct validation.
Substations reconcile exactly (13), assets do not. Not resolvable from the file — record the
interpretation used and move on.

**Cascade on reject.** Not an ambiguity in the brief so much as a gap: §4.1 says nothing about what
happens to the descendants of a rejected row. Rejecting `SWB-CY-C` leaves its children parentless.
This choice materially changes the final import count and needs deciding before the importer is
designed.

## Reproducing

```bash
cd docs/take-home_assignment_kang_yang
python3 - <<'EOF'
import csv
rows = list(csv.DictReader(open('grid_assets.csv')))
print(len(rows), 'data rows')
print(sum(1 for r in rows if r['asset_type'] == 'SUBSTATION'), 'substation rows')
EOF
```
