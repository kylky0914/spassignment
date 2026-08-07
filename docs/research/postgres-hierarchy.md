# PostgreSQL hierarchy modelling for the grid asset explorer — research notes

Scope: how to represent and query the self-referencing asset hierarchy in PostgreSQL. This is
**research to support a decision, not the decision itself** — no application code was written for
this task, and nothing below is final. Claims about PostgreSQL behaviour are sourced against the
official docs, with URLs and the version each feature requires. Where the docs don't state a
number (e.g. "what row count justifies an index"), that gap is called out explicitly and, where
practical, filled with a small empirical benchmark run in this session (PostgreSQL 16.14, via
Docker) — labelled as a measurement, not a documented guarantee.

Context assumed from the brief (`docs/take-home_assignment_kang_yang/ASSIGNMENT.md` §2–§3) and
`docs/csv-findings.md`: **~220 assets, 13 substations, hierarchy strictly levelled at depth ≤ 3**
(`SUBSTATION → TRANSFORMER|LV_BOARD|SWITCHBOARD → SWITCHBOARD_PANEL`), 5 asset types, 3 operational
statuses, CSV row order not guaranteed (a child may appear before its parent), and the hierarchy
must reject cycles. Editing/deleting individual assets is explicitly out of scope (§8), so nothing
here optimises for re-parenting or moving subtrees after import.

---

## Summary table

| Option | Ancestors query | Children by type | Per-substation descendant counts | Insert-time cost | Verdict at 220 rows / depth ≤ 3 |
|---|---|---|---|---|---|
| **Adjacency list** (`parent_id` self-FK) + `WITH RECURSIVE` | Recursive CTE, ≤3 loop iterations | Plain `WHERE parent_id = $1 GROUP BY asset_type` — no recursion | Recursive CTE (≤3 iterations) + `GROUP BY` | One row, one FK check, O(1) | **Recommended.** Only one source of truth for the tree; zero extra tables or columns to keep in sync |
| **Closure table** (ancestor/descendant pairs table) | Single indexed lookup, no recursion | Needs `depth = 1` filter or still needs `parent_id` anyway | Single indexed lookup + `JOIN` | O(depth) extra rows per insert (≤4 here), app or trigger logic to derive them | **Overkill.** Buys O(1) lookups that a ≤3-hop CTE over 220 rows already delivers in fractions of a millisecond, at the cost of a second table that must never drift from `parent_id` |
| **Materialized path** (text/array path column) | Read straight off the row's own path string | Needs `parent_id` anyway, or parse the last path segment | `path LIKE 'root.%'` + `GROUP BY` | Extra column to assemble from parent's path at insert time; second representation of the same fact as `parent_id` | **Overkill.** The thing it avoids — recursion — never gets deep enough here to cost anything |
| **`ltree` extension** | `path @> 'x'` operator, GiST-indexed | Same caveat as materialized path | `path <@ 'root'` + `GROUP BY` | Same path-maintenance cost as above, plus an extension dependency in every environment | **Overkill.** Same problem as materialized path, better tooling around it, but still solving a large/deep-tree problem this dataset doesn't have |

**Bottom line for Q1:** with 220 rows and a hierarchy that can never exceed 3 levels, the adjacency
list is not "the simple option we settle for" — it is the correct one. The three alternatives each
pay a real, non-zero tax (a second table, a redundant column, or an extension) to solve a problem —
efficient traversal of *deep or large* trees — that literally cannot occur here, because the domain
rule in §3 of the brief caps depth at 3 by construction. See [§1](#1-modelling-options) for what
scale would flip this recommendation.

---

## 1. Modelling options

### 1.1 Adjacency list + `WITH RECURSIVE`

The standard PostgreSQL example for this exact shape is in the docs themselves:

```sql
CREATE TABLE tree (
    node_id   integer PRIMARY KEY,
    parent_id integer REFERENCES tree,
    name      text
);
```

> "Sometimes it is useful for the 'other table' of a foreign key constraint to be the same table;
> this is called a *self-referential* foreign key... A top-level node would have NULL `parent_id`,
> while non-NULL `parent_id` entries would be constrained to reference valid rows of the table."
> — [PostgreSQL 18 docs, 5.5.3. Foreign Keys](https://www.postgresql.org/docs/current/ddl-constraints.html)

Applied to the domain (`assets.parent_id → assets.asset_id`), the four required queries:

**Ancestors** (tested against a live PostgreSQL 16 instance in this session):

```sql
WITH RECURSIVE ancestors AS (
    SELECT id, asset_type, name, parent_id, 0 AS depth
    FROM assets WHERE id = 'PNL-1'
  UNION ALL
    SELECT a.id, a.asset_type, a.name, a.parent_id, anc.depth + 1
    FROM assets a
    JOIN ancestors anc ON a.id = anc.parent_id
)
SELECT id, asset_type, name, depth FROM ancestors ORDER BY depth DESC;
```

Result (verified): 3 rows for a panel — the substation, its switchboard, itself — confirming the
recursion terminates after exactly `depth` iterations, never more than 3 here.

**Immediate children grouped by type** — no recursion needed at all, since "immediate children" is
one hop:

```sql
SELECT asset_type, count(*) AS n, array_agg(id ORDER BY id) AS ids
FROM assets
WHERE parent_id = 'SS-1'
GROUP BY asset_type
ORDER BY asset_type;
```

**Per-substation counts of all descendants by type** — walk down from every substation, tag each
descendant with its root, aggregate:

```sql
WITH RECURSIVE descendants AS (
    SELECT id, asset_type, id AS root_substation
    FROM assets WHERE asset_type = 'SUBSTATION'
  UNION ALL
    SELECT a.id, a.asset_type, d.root_substation
    FROM assets a
    JOIN descendants d ON a.parent_id = d.id
)
SELECT root_substation, asset_type, count(*) AS n
FROM descendants
WHERE asset_type <> 'SUBSTATION'
GROUP BY root_substation, asset_type
ORDER BY root_substation, asset_type;
```

Verified against a seeded tree — produces exactly the per-substation, per-type counts §4.3 of the
brief asks for, in one query over all 13 substations at once (no per-substation round trip needed).

**Indexes needed:** PostgreSQL does **not** automatically index foreign-key columns (only the
referenced side, via its unique/PK constraint, is indexed automatically). `parent_id` needs an
explicit `CREATE INDEX ON assets (parent_id);` or the "children of X" and "descendants of X"
queries degrade to sequential scans on every recursive step. At 220 rows this costs nothing either
way (see [§4.3](#43-benchmark-220-vs-20000-vs-500000-rows) for what "costs nothing at this size"
looks like empirically), but it's a correctness-adjacent habit worth having regardless of scale.

**Insert cost:** one row, one FK existence check. No auxiliary structure to update, no fan-out.

### 1.2 Closure table

Not a PostgreSQL feature — a general relational modelling pattern, most commonly attributed to
Vadim Tropashko's *SQL Design Patterns* (2006) and popularised by Bill Karwin. Canonical shape,
from Karwin's own writeup:

```sql
CREATE TABLE closure (
  ancestor   int NOT NULL,
  descendant int NOT NULL,
  PRIMARY KEY (ancestor, descendant),
  FOREIGN KEY (ancestor)   REFERENCES nodes(node),
  FOREIGN KEY (descendant) REFERENCES nodes(node)
);
```
— [Karwin, "Rendering Trees with Closure Tables" (2010)](https://karwin.com/blog/index.php/2010/03/24/rendering-trees-with-closure-tables/)

Every node also gets a self-row (`ancestor = descendant`), which is what makes "ancestors of X"
and "descendants of X" both single indexed lookups with no recursion:

```sql
-- ancestors of PNL-1 (excluding itself)
SELECT n.* FROM closure c JOIN assets n ON n.id = c.ancestor
WHERE c.descendant = 'PNL-1' AND c.ancestor <> 'PNL-1';

-- all descendants of SS-1, by type
SELECT n.asset_type, count(*)
FROM closure c JOIN assets n ON n.id = c.descendant
WHERE c.ancestor = 'SS-1' AND c.descendant <> 'SS-1'
GROUP BY n.asset_type;
```

**Maintenance cost:** on insert, you must add one closure row for every ancestor of the new row's
parent (plus the self-row) — at depth ≤ 3 that's at most 4 rows per insert, computed either in
application code or a trigger. That's cheap in absolute terms, but it is a second, denormalised
representation of the same fact `parent_id` already encodes — something-that-must-not-drift, for a
tree three levels deep. The closure table's actual selling point (O(1) lookups regardless of tree
depth or size) is not a problem this dataset has: a depth-≤3 recursive CTE over 220 rows is already
sub-millisecond (see benchmark, §4.3). **Overkill here** — it earns its cost when depth is
unbounded/deep or the descendant-count query needs to be O(1) at high QPS over a large tree.
Neither applies.

### 1.3 Materialized path

Store the ancestor chain as a denormalised string or array on each row, e.g.
`path = 'SS-1.SWB-1.PNL-1'`. Descendant queries become prefix matches:

```sql
ALTER TABLE assets ADD COLUMN path text;
-- descendants of SS-1:
SELECT * FROM assets WHERE path LIKE 'SS-1.%';
```

This is not a PostgreSQL-specific feature either — it's the same general pattern `ltree` (below)
formalises with a dedicated type and index support. Two costs make it a poor fit here:

1. **The thing it buys — avoiding recursion for descendant queries — isn't a real cost at depth
   ≤ 3.** A `WITH RECURSIVE` walk over this tree never exceeds 3 iterations regardless of table
   size.
2. **It's a second representation of `parent_id`.** The path must be assembled from the parent's
   path at insert time (an extra read), and if `parent_id` is also kept (which it should be, for
   the FK-based type-permission rule in [§6](#6-enforcing-the-permitted-parent-type-rule)), the two
   must never disagree. That's an invariant to test and maintain for no query benefit at this
   scale.

**Overkill here.**

### 1.4 `ltree` extension

Same idea as materialized path, with a purpose-built type, operators, and index support instead of
hand-rolled string parsing:

- **Type:** `ltree` stores a dot-separated label path (e.g. `Top.Countries.Europe.Russia`); up to
  65535 labels, 1000 chars per label.
- **Ancestor/descendant operators:** `ltree @> ltree` ("is ancestor of"), `ltree <@ ltree` ("is
  descendant of").
- **Index support:** B-tree (`<,<=,=,>=,>`), Hash (`=`), and GiST via `gist_ltree_ops` (adds
  `@>`, `<@`, `~`, `?`, configurable signature length, default 8 bytes).

```sql
CREATE EXTENSION ltree;
ALTER TABLE assets ADD COLUMN path ltree;
CREATE INDEX assets_path_gist_idx ON assets USING GIST (path);

-- descendants of SS-1:
SELECT * FROM assets WHERE path <@ 'SS_1'::ltree;
-- ancestors of PNL-1 (given its own path):
SELECT * FROM assets WHERE path @> 'SS_1.SWB_1.PNL_1'::ltree;
```
— [PostgreSQL 18 docs, F.34. ltree](https://www.postgresql.org/docs/current/ltree.html) (ltree
labels may not contain `-`, which matters if asset IDs like `SS-1` are embedded directly in the
path — another small tax: IDs would need sanitising into label-safe form, or `path` would carry a
different key than `id`).

**Overkill here**, for the same reason as materialized path, plus:
- Requires `CREATE EXTENSION ltree` in every environment (dev, CI, prod) — a schema/migration
  dependency to remember, for capability this dataset doesn't exercise.
- Still needs `parent_id` maintained in parallel if the composite-FK type-safety approach in §6 is
  used, so it doesn't even remove the "two representations" problem — it adds a third.

### 1.5 What would change this answer

- **Unbounded or much deeper hierarchies** (parent-of-parent-of-parent... with no fixed cap): the
  adjacency list's recursive CTE degrades gracefully but linearly with depth; closure table or
  `ltree` would start to matter once "ancestors of X" needed to walk dozens of levels on a hot
  path.
- **Orders of magnitude more rows with the descendant-count query on a hot path** (e.g. called on
  every keystroke, over tens of thousands of assets per substation): that's the scenario where a
  precomputed closure table or `ltree`'s indexed `<@` genuinely outperforms a live recursive
  aggregate. See the search benchmark in §4.3 for a concrete sense of where PostgreSQL's planner
  actually starts to prefer an index over a scan — the same intuition applies to hierarchy
  traversal.
- **Frequent re-parenting** (moving a subtree to a new parent): out of scope per brief §8, but
  would be the strongest argument for a closure table, since re-parenting under an adjacency list
  is O(1) (one `UPDATE`) while a closure table needs a subtree rewrite either way — actually a wash
  or a point *against* closure tables unless the read pattern dominates.

---

## 2. `WITH RECURSIVE` specifics

Primary source: [PostgreSQL 18 docs, 7.8. WITH Queries (Common Table Expressions)](https://www.postgresql.org/docs/current/queries-with.html),
grammar cross-checked against [7.8 / SELECT reference](https://www.postgresql.org/docs/current/sql-select.html).

### 2.1 Basic form and evaluation

```sql
WITH RECURSIVE cte_name AS (
    non_recursive_term
    UNION [ALL]
    recursive_term
)
SELECT ...
```

Evaluation algorithm, per the docs:

1. Evaluate the non-recursive term. For `UNION` (not `UNION ALL`), discard duplicate rows. Put the
   result in a **working table**.
2. While the working table is non-empty: evaluate the recursive term substituting the working
   table for the self-reference; discard duplicates for `UNION`; put the result in an
   **intermediate table**; replace the working table with it; repeat.

> "While `RECURSIVE` allows queries to be specified recursively, internally such queries are
> evaluated iteratively." — same page.

This matters for the domain directly: because depth is capped at 3, the loop above runs **at most
3 times** for any ancestor or descendant walk, regardless of how many of the 220 rows exist. There
is no scenario in this dataset where the iterative evaluation becomes expensive.

### 2.2 `SEARCH BREADTH FIRST` / `DEPTH FIRST`

Formal grammar (from the `with_query` production in the SELECT reference):

```
[ SEARCH { BREADTH | DEPTH } FIRST BY column_name [, ...] SET search_seq_col_name ]
```

Example from the docs:

```sql
WITH RECURSIVE search_tree(id, link, data) AS (
    SELECT t.id, t.link, t.data
    FROM tree t
  UNION ALL
    SELECT t.id, t.link, t.data
    FROM tree t, search_tree st
    WHERE t.id = st.link
) SEARCH DEPTH FIRST BY id SET ordercol
SELECT * FROM search_tree ORDER BY ordercol;
```

The `SET ordercol` column is implicitly added to the CTE's output and holds sortable
depth/breadth-ordering data — you `ORDER BY` it to get a properly nested or level-by-level result.
**Not obviously needed here**: with depth ≤ 3, the ancestors/descendants queries above already
return everything in one shot without needing a specific traversal order; `SEARCH` earns its keep
when you need to *render* a deep tree in traversal order directly from SQL. Worth knowing about,
not worth reaching for at this depth.

### 2.3 `CYCLE` clause

Formal grammar:

```
[ CYCLE column_name [, ...] SET cycle_mark_col_name [ TO cycle_mark_value DEFAULT cycle_mark_default ] USING cycle_path_col_name ]
```

Example from the docs:

```sql
WITH RECURSIVE search_graph(id, link, data, depth) AS (
    SELECT g.id, g.link, g.data, 1
    FROM graph g
  UNION ALL
    SELECT g.id, g.link, g.data, sg.depth + 1
    FROM graph g, search_graph sg
    WHERE g.id = sg.link
) CYCLE id SET is_cycle USING path
SELECT * FROM search_graph;
```

> "The `CYCLE` clause specifies first the list of columns to track for cycle detection, then a
> column name that will show whether a cycle has been detected, and finally the name of another
> column that will track the path. The cycle and path columns will implicitly be added to the
> output rows of the CTE." — [queries-with.html](https://www.postgresql.org/docs/current/queries-with.html)

**Version:** introduced in **PostgreSQL 14.0**. Exact changelog line:

> "Add SQL-standard `SEARCH` and `CYCLE` clauses for common table expressions (Peter Eisentraut)...
> The same results could be accomplished using existing syntax, but much less conveniently."
> — [PostgreSQL 14.0 Release Notes](https://www.postgresql.org/docs/release/14.0/)

Both `SEARCH` and `CYCLE` shipped together in 14.0.

**Tested in this session** (PostgreSQL 16.14) against a staging table modelling a 2-node cycle plus
one clean edge:

```sql
CREATE TABLE staging_import (id text, parent_id text);
INSERT INTO staging_import VALUES
  ('SWB-CY-A', 'SWB-CY-B'), ('SWB-CY-B', 'SWB-CY-A'),
  ('SS-1', NULL), ('TX-1', 'SS-1');

WITH RECURSIVE walk (id, parent_id) AS (
    SELECT id, parent_id FROM staging_import
  UNION ALL
    SELECT s.id, s.parent_id
    FROM staging_import s
    JOIN walk w ON s.parent_id = w.id
) CYCLE id SET is_cycle USING path
SELECT id, parent_id, is_cycle, path FROM walk ORDER BY id;
```

Result: `SWB-CY-A`/`SWB-CY-B` each produced a row with `is_cycle = t` once the walk revisited a
starting id, and the recursion stopped there — it did **not** loop forever, confirming the docs'
claim that "the recursion will automatically stop for any detected loop" without needing a manual
`WHERE NOT is_cycle` guard in the recursive term (I verified this by writing the same query by hand
with an explicit `path @ id = ANY(path)` guard first — both versions produced the identical 9-row
result set). `is_cycle` came back as a plain boolean (`t`/`f`) with no `TO`/`DEFAULT` specified;
the docs don't spell out the implicit default type in the prose I could retrieve, so treat the
boolean default as empirically confirmed for 14–18 rather than documented — worth a second glance
if pinning specific behaviour matters.

**Relevance to the CSV importer:** `csv-findings.md` documents two planted cycles in the supplied
data (`SWB-CY-A ↔ SWB-CY-B`, and a 3-node cycle through `SWB-CY-C → PNL-CY-C → PNL-CY-D →
SWB-CY-C`) and notes the hierarchy's strict leveling means "a cycle... cannot survive full type
enforcement — at least one edge in any cycle must break the type rule," except for `PNL-CY-D`,
which passes every per-row check and is only rejectable by walking the graph. `CYCLE` (or an
equivalent Go-side graph walk — see [§6](#6-enforcing-the-permitted-parent-type-rule) for how the
schema constraints interact with this) is the mechanism for exactly that walk, on the **uploaded
CSV before insert**, where rows don't yet have the schema's constraints protecting them.

### 2.4 Depth ≤ 3: does any of this matter?

Honestly, `SEARCH`/`CYCLE` are convenience syntax over a *general* graph-walking problem. For a
domain hierarchy that is capped at depth 3 by its own rules, a hand-written recursive CTE with a
manual depth counter (`WHERE depth < 4`) is an equally valid and arguably more transparent guard
against runaway recursion than relying on `CYCLE`'s automatic stop — both were tested above and
produce identical results. Where `CYCLE` genuinely earns its place is **CSV import validation**:
before any type/level constraints have been applied to a batch of untrusted rows, a naive recursive
walk over malformed input *can* loop forever, and `CYCLE` (PG ≥ 14) is the standard, documented way
to guarantee termination without hand-rolling path-tracking logic.

---

## 3. Self-referencing foreign keys and deferred constraints

### 3.1 The FK itself

Already covered in §1.1 — `parent_id integer REFERENCES tree` (or the composite form in §6) is a
directly-documented pattern:
[5.5.3. Foreign Keys](https://www.postgresql.org/docs/current/ddl-constraints.html).

### 3.2 `DEFERRABLE` / `INITIALLY DEFERRED` semantics

From [`CREATE TABLE`](https://www.postgresql.org/docs/current/sql-createtable.html):

```
[ DEFERRABLE | NOT DEFERRABLE ] [ INITIALLY DEFERRED | INITIALLY IMMEDIATE ]
```

- `NOT DEFERRABLE` is the default.
- Only `UNIQUE`, `PRIMARY KEY`, `EXCLUDE`, and `REFERENCES` (foreign key) constraints accept these
  clauses — `CHECK` and `NOT NULL` cannot be deferred.
- `INITIALLY IMMEDIATE` (default for deferrable constraints): checked after each statement.
- `INITIALLY DEFERRED`: checked only at transaction `COMMIT` (or when explicitly requested earlier
  via `SET CONSTRAINTS`).

[`SET CONSTRAINTS`](https://www.postgresql.org/docs/current/sql-set-constraints.html):

```sql
SET CONSTRAINTS { ALL | name [, ...] } { DEFERRED | IMMEDIATE }
```

Switching a deferred constraint back to `IMMEDIATE` mid-transaction retroactively validates all
outstanding modifications at that point, not at commit.

### 3.3 Empirically tested: does order matter, and does deferral help?

The docs describe the rule ("checked after each command" for immediate constraints) but don't spell
out exactly what "command" means for a **single multi-row `INSERT`** where a child row is listed
before its parent in the same `VALUES` list — which is precisely the CSV order-independence case
in brief §2 ("a child may appear before its parent in the same file"). I tested this directly
against PostgreSQL 16.14:

| Test | Constraint mode | Statement shape | Result |
|---|---|---|---|
| 1 | `NOT DEFERRABLE` (default) | **One** multi-row `INSERT`, child listed before parent in the `VALUES` list | **Succeeds** |
| 2 | `NOT DEFERRABLE` (default) | **Two separate** `INSERT` statements in one transaction, child first | **Fails** — `insert or update ... violates foreign key constraint`, on the child's own `INSERT` |
| 3 | `DEFERRABLE INITIALLY DEFERRED` | Two separate `INSERT` statements, child first | **Succeeds** — check runs at `COMMIT` |
| 4 | `NOT DEFERRABLE` (default) | Two separate `INSERT` statements, **parent first** (topologically sorted) | **Succeeds** |
| 5 | `DEFERRABLE INITIALLY DEFERRED` | One `INSERT` referencing a parent that never gets inserted | **Fails at `COMMIT`** — deferral doesn't waive the check, only postpones it |

Exact DDL and script used (kept for reproducibility, not part of the application):

```sql
CREATE TABLE t (
    id text PRIMARY KEY,
    parent_id text REFERENCES t(id)   -- NOT DEFERRABLE, default
);
BEGIN;
INSERT INTO t (id, parent_id) VALUES ('child', 'parent'), ('parent', NULL);  -- one statement
COMMIT;  -- succeeds regardless of VALUES-list order
```

vs.

```sql
BEGIN;
INSERT INTO t (id, parent_id) VALUES ('child', 'parent');   -- fails here immediately
INSERT INTO t (id, parent_id) VALUES ('parent', NULL);
COMMIT;
```

**Conclusion for the importer:**

- **A single batch statement (or `COPY`) sidesteps the ordering problem entirely**, because
  PostgreSQL's default (non-deferred) FK check for a multi-row `INSERT` runs against the table
  state *after all rows in that statement are written*, not row-by-row as they're written. Row
  order inside the `VALUES` list is irrelevant.
- **Deferral (`DEFERRABLE INITIALLY DEFERRED`) is necessary only if inserting row-by-row across
  separate statements without first sorting them** — e.g. a naive loop in Go that issues one
  `INSERT` per CSV row in file order. Since the brief explicitly allows children before parents in
  the file, a row-by-row inserter that doesn't pre-sort **needs** either deferral or a topological
  sort; a row-by-row inserter that **does** pre-sort needs neither.
- Because `docs/csv-findings.md` already establishes that the importer must do a full **graph pass**
  before persistence anyway (to catch the root-resolution failure `PNL-CY-D`, which no per-row
  check catches), a topological ordering of the accepted rows is close to a free byproduct of that
  same pass (Kahn's algorithm produces one directly; a cycle-detecting DFS can too). Given that, the
  pragmatic reading is: **deferral is not strictly necessary** if the app already assembles a
  validated, ordered row set before touching the database, but it is a **cheap, one-line insurance
  policy** (`DEFERRABLE INITIALLY DEFERRED` on the FK) against future insert-path changes that stop
  guaranteeing that order — costs nothing at 220 rows, and removes a class of bug if the insert path
  is later refactored to something less careful about ordering. Also note: deferring on
  `INITIALLY DEFERRED` disables using that FK as an [`ON CONFLICT`](https://www.postgresql.org/docs/current/sql-createtable.html)
  arbiter, per the docs — not relevant here since the PK conflict target (`asset_id`) is a separate
  constraint, but worth knowing if the design changes.

---

## 4. Search

### 4.1 Plain `ILIKE`

`ILIKE '%term%'` is a case-insensitive pattern match. With no supporting index, PostgreSQL performs
a sequential scan and evaluates the pattern against every row.

### 4.2 `pg_trgm` + GIN/GiST

[PostgreSQL 18 docs, F.36. pg_trgm](https://www.postgresql.org/docs/current/pgtrgm.html):
`pg_trgm` breaks text into trigrams (3-character substrings) and can index them so that `LIKE`,
`ILIKE`, and POSIX regex queries use the index instead of a full scan:

> Trigram-based index support for `LIKE`/`ILIKE` is available **since PostgreSQL 9.1**; regular
> expression support **since PostgreSQL 9.3** (per the module's documented history).

```sql
CREATE EXTENSION pg_trgm;
CREATE INDEX assets_name_trgm_idx ON assets USING GIN (name gin_trgm_ops);
-- now usable by:
SELECT * FROM assets WHERE name ILIKE '%panel%';
```

**GIN vs GiST**, per the docs: GIN indexes are faster to search but slower to build/update and
larger on disk; GiST indexes are smaller and support the `<->` similarity-distance operator (for
"closest match" ranking) but are slower for plain containment search. For a search box doing
`ILIKE`/substring matching (not fuzzy ranking), **GIN is the documented default choice**. One
documented caveat: "patterns with no extractable trigrams" (e.g. a single-character search term
like `%a%`) degenerate to a full index scan — worth knowing if the UI allows very short search
terms.

### 4.3 Benchmark: 220 vs 20,000 vs 500,000 rows

The PostgreSQL docs do not state a row-count threshold for when trigram indexing starts to help —
that's a planner cost-model question, not a documented guarantee, so I measured it directly
(PostgreSQL 16.14, single Docker container, `EXPLAIN (ANALYZE, BUFFERS)`, uncached between runs;
treat as directional, not authoritative — real numbers depend on hardware and cache state):

| Row count | Match selectivity | Seq scan time | With `gin_trgm_ops` index | Index actually used by planner? |
|---|---|---|---|---|
| **220** (this project's actual scale) | ~3% (7/220 rows) | 0.08 ms | 0.08 ms | **No** — planner chose `Seq Scan` even with the index present |
| 20,000 | ~1% (207/20,000 rows) | 6.4 ms | 0.6 ms (~10×) | Yes — `Bitmap Heap Scan` |
| 500,000 | ~1% (4,927/500,000 rows) | 77.6 ms | 4.2 ms (~18×) | Yes — `Bitmap Heap Scan` |

The 220-row result is the important one: **PostgreSQL's own query planner, given a GIN trigram
index on the table, chose not to use it** — its cost estimator determined a sequential scan over 2
disk pages is cheaper than an index probe. This isn't a subjective "it's probably not worth it"
argument; it's the database's own cost-based optimiser confirming that trigram indexing has no
effect at all at this row count. Somewhere between 220 and ~20,000 rows the crossover happens (not
pinned precisely here — diminishing returns on narrowing it further for a 220-row dataset).

**Conclusion:** `pg_trgm` is real, well-documented, and cheap to add later — but at 220 rows it is
not solving a performance problem that exists. A plain `ILIKE '%term%'` with **no index at all**
already returns in a fraction of a millisecond. If it's added anyway, do it as a "no-regret, near
zero incremental cost" choice, not because it's load-bearing — and say so, rather than justifying it
with a performance argument the data doesn't support. The brief also explicitly rules out needing a
full-text search engine (§6), which `pg_trgm` is not — it's substring/similarity matching, not
`tsvector`/`tsquery` ranked search, so it stays in scope either way.

### 4.4 Case-insensitive matching: `citext` vs functional `lower()` index

Search must match "asset ID or name" case-insensitively (reasonable UX default; not explicitly
required by the brief, but implied by "partial/exact search").

**Option A — functional index on `lower()`:**

```sql
CREATE INDEX assets_name_lower_idx ON assets (lower(name));
SELECT * FROM assets WHERE lower(name) = lower($1);
```
Every query site must remember to call `lower()` on both sides, or it silently falls back to a
sequential scan (won't use the index).

**Option B — [`citext`](https://www.postgresql.org/docs/current/citext.html):**

```sql
CREATE EXTENSION citext;
ALTER TABLE assets ALTER COLUMN name TYPE citext;
SELECT * FROM assets WHERE name = $1;  -- case-insensitive by default, no lower() anywhere
```

Documented trade-offs:
- `citext` comparisons copy and lowercase the value on every comparison — "not as efficient as
  `text`", and `text` alone gets B-tree deduplication `citext` doesn't.
- Case-folding is driven by the database's `LC_CTYPE` locale setting, not true Unicode
  case-folding — the docs explicitly recommend **nondeterministic collations** as the more correct
  mechanism for proper Unicode handling, if that matters.
- The schema owning the `citext` operators must be on `search_path`, or plain case-sensitive
  operators silently take over.

At 220 rows, neither option's *performance* characteristics matter — the choice is really about
**query-site ergonomics and correctness** (won't-forget-`lower()` vs a small efficiency and locale
caveat). Both are legitimate; `ILIKE` (used for the partial-match search anyway, per §4.2) is
already case-insensitive without needing either mechanism, which narrows the real question to just
the **exact-match / uniqueness** use case (e.g. is `asset_id` uniqueness case-insensitive?) — the
CSV data uses fixed-format IDs (`SS-1`, `PNL-CY-D`), so this may be moot in practice; worth
confirming against the actual ID format rather than assumed.

---

## 5. Enum vs check constraint vs lookup table

Three ways to constrain `asset_type` (5 values) and `operational_status` (3 values):

### Option A — PostgreSQL native `ENUM`

```sql
CREATE TYPE asset_type_t AS ENUM
  ('SUBSTATION', 'TRANSFORMER', 'LV_BOARD', 'SWITCHBOARD', 'SWITCHBOARD_PANEL');
CREATE TYPE operational_status_t AS ENUM
  ('IN_SERVICE', 'MAINTENANCE', 'OUT_OF_SERVICE');
```
— [PostgreSQL 18 docs, 8.7. Enumerated Types](https://www.postgresql.org/docs/current/datatype-enum.html)

- 4 bytes on disk per value; comparisons use the type's internal creation-order ranking, so
  `ORDER BY`/`<`/`>` work "for free" (e.g. sorting statuses in a meaningful order).
- **Adding a value later:**
  ```sql
  ALTER TYPE asset_type_t ADD VALUE 'GENERATOR' AFTER 'SWITCHBOARD_PANEL';
  ```
  — [`ALTER TYPE`](https://www.postgresql.org/docs/current/sql-altertype.html). Since
  **PostgreSQL 12**, this can run inside a transaction block; before 12 it could not
  ([PG 12 release notes](https://www.postgresql.org/docs/12/release-12.html)). Even on 12+, the
  new value **cannot be used in the same transaction that added it** — verbatim from the docs:
  > "If `ALTER TYPE ... ADD VALUE` ... is executed inside a transaction block, the new value cannot
  > be used until after the transaction has been committed."
- **Cannot remove a value** once added (no `DROP VALUE`) — only rename, or drop and recreate the
  whole type (which fails if any table still references it, and requires touching every dependent
  column/function).
- Values inserted via `BEFORE`/`AFTER` (not appended at the end) may compare more slowly than
  original members until the type is dumped/restored or recreated — a documented, minor
  performance footnote, not a correctness issue.

### Option B — `text` + `CHECK` constraint

```sql
asset_type text NOT NULL CHECK (asset_type IN
  ('SUBSTATION','TRANSFORMER','LV_BOARD','SWITCHBOARD','SWITCHBOARD_PANEL'))
```
- Adding a value is a plain `ALTER TABLE ... DROP CONSTRAINT ... ADD CONSTRAINT ...` — no
  irreversibility, no "can't remove a value" limitation, no cross-transaction quirk.
- No enforced ordering (a `CASE` expression is needed anywhere ordering matters, e.g. sorting
  statuses by severity).
- Slightly more storage than the enum's 4 bytes (`text` overhead), irrelevant at 220 rows.

### Option C — Lookup table (`asset_types(code text PRIMARY KEY)`, FK from `assets.asset_type`)

- Most flexible for adding values (`INSERT` a row, no DDL/migration at all) and the only option
  that can carry **metadata about the type itself** (e.g. a display label, an icon, a sort-order
  column) without overloading the constraint.
- Costs a join wherever the type is displayed with metadata, and an extra table + FK + index for a
  domain that the brief itself fixes at exactly 5 values (§3) and 3 values (§3) — these are not
  expected to grow at the rate that would justify data-driven configuration.

### Trade-off summary

| | Add a value later | Remove a value | Built-in ordering | Storage | Extra table |
|---|---|---|---|---|---|
| `ENUM` | `ALTER TYPE ADD VALUE`, new value unusable until commit; PG ≥ 12 for in-transaction | **Not possible** without drop/recreate | Yes (creation order) | 4 bytes | No |
| `CHECK` | Trivial `DROP`/`ADD CONSTRAINT` | Trivial | No (needs `CASE`) | `text` overhead | No |
| Lookup table | Trivial `INSERT` | Trivial `DELETE` (if unreferenced) | Only if you add a sort column | `text`/`int` + join | Yes |

Given the brief fixes both sets of values explicitly (§3) and the assignment is not asking for a
configurable type system, the practical difference between `ENUM` and `CHECK` is mostly about how
painful it is if a value needs to change later — and the enum's one real wart (values can't be
removed, and a newly added value can't be used until the adding transaction commits) is a real,
if narrow, constraint worth weighing against its self-documenting type safety and free ordering. A
lookup table is the only one of the three that avoids a migration entirely for a new value, at the
cost of a join and a table that, for a fixed 5/3-value domain, has nothing to look up beyond the
code itself. **This is presented as a trade-off, not a recommendation** — see
[Open questions](#open-questions-for-the-human).

---

## 6. Enforcing the permitted-parent-type rule

The domain rule (brief §3): `TRANSFORMER`/`LV_BOARD`/`SWITCHBOARD` must have a `SUBSTATION` parent;
`SWITCHBOARD_PANEL` must have a `SWITCHBOARD` parent; `SUBSTATION` must have no parent. A plain
self-referencing FK (`parent_id REFERENCES assets(id)`) only guarantees the referenced row
*exists* — it says nothing about that row's `asset_type`.

### 6.1 Composite foreign key (tested, works)

The multi-column FK form is directly documented:

```
FOREIGN KEY ( column_name [, ... ] ) REFERENCES reftable ( refcolumn [, ... ] )
```
— [`CREATE TABLE`](https://www.postgresql.org/docs/current/sql-createtable.html)

Applied here: add a `UNIQUE (id, asset_type)` "shadow key" on `assets`, store the parent's type
alongside its id (`parent_type`), and let a composite FK guarantee that `parent_type` cannot lie
about the real type of the row `parent_id` points to. A `CHECK` constraint then encodes the
permitted-parent-type table itself. **This DDL was written and tested against PostgreSQL 16.14 in
this session — every case below is a verified result, not a hypothetical:**

```sql
CREATE TYPE asset_type_t AS ENUM
  ('SUBSTATION','TRANSFORMER','LV_BOARD','SWITCHBOARD','SWITCHBOARD_PANEL');

CREATE TABLE assets (
    id           text PRIMARY KEY,
    asset_type   asset_type_t NOT NULL,
    name         text NOT NULL,
    parent_id    text,
    parent_type  asset_type_t,

    UNIQUE (id, asset_type),

    CONSTRAINT parent_matches_actual_row
        FOREIGN KEY (parent_id, parent_type)
        REFERENCES assets (id, asset_type)
        DEFERRABLE INITIALLY DEFERRED,

    CONSTRAINT no_self_parent
        CHECK (id IS DISTINCT FROM parent_id),

    CONSTRAINT permitted_parent_type
        CHECK (
          (asset_type = 'SUBSTATION' AND parent_id IS NULL AND parent_type IS NULL)
          OR (asset_type IN ('TRANSFORMER','LV_BOARD','SWITCHBOARD') AND parent_type = 'SUBSTATION')
          OR (asset_type = 'SWITCHBOARD_PANEL' AND parent_type = 'SWITCHBOARD')
        )
);
```

Verified behaviour:

| Case | Attempted insert | Result |
|---|---|---|
| Substation, no parent | `('SS-1','SUBSTATION',...,NULL,NULL)` | Succeeds |
| Transformer under a substation | `('TX-1','TRANSFORMER',...,'SS-1','SUBSTATION')` | Succeeds |
| Panel under its switchboard | `('PNL-1','SWITCHBOARD_PANEL',...,'SWB-1','SWITCHBOARD')` | Succeeds |
| Panel directly under a substation (wrong level) | `parent_type='SUBSTATION'` on a panel | **Rejected** — `permitted_parent_type` CHECK |
| Transformer under a switchboard (wrong permitted parent) | `parent_type='SWITCHBOARD'` on a transformer | **Rejected** — `permitted_parent_type` CHECK |
| Substation claiming a parent | non-null `parent_id` on a substation | **Rejected** — `permitted_parent_type` CHECK |
| `parent_type` lies about the real row (claims a switchboard is a substation) | `parent_id='SWB-1', parent_type='SUBSTATION'` where `SWB-1` is actually a `SWITCHBOARD` | **Rejected** — composite FK, `Key (parent_id, parent_type)=(SWB-1, SUBSTATION) is not present` |
| 2-node cycle attempt (`SWB-CY-A` → `SWB-CY-B` → `SWB-CY-A`, both `SWITCHBOARD`) | `parent_type='SWITCHBOARD'` on a switchboard | **Rejected** — `permitted_parent_type` CHECK (a switchboard's parent must be a substation) |

**The cycle result is the interesting one.** Because the hierarchy is strictly levelled
(`SUBSTATION` = level 0, its three child types = level 1, panel = level 2), every *legal* edge
strictly increases level by exactly one, and `SUBSTATION` can never have a parent. A chain of legal
edges therefore can never return to a previously visited node — **a cycle cannot exist without also
violating `permitted_parent_type`.** This matches the independent conclusion in
`docs/csv-findings.md`: "a cycle... cannot survive full type enforcement." The schema constraints
above, once satisfied, make it structurally impossible to persist a cycle — which matters for the
app layer too: any recursive CTE run against **already-committed** data can never loop forever,
regardless of whether `CYCLE` (§2.3) is used.

**One caveat**, also from `csv-findings.md`: the 3-node cycle in the sample data (`SWB-CY-C →
PNL-CY-C → PNL-CY-D → SWB-CY-C`) has one row (`PNL-CY-D`) whose own `parent_type` claim is
type-legal — it only becomes invalid because its parent (`SWB-CY-C`) is itself invalid. The schema
constraints **do** ultimately reject the whole cycle (since `SWB-CY-C`'s own row fails
`permitted_parent_type`, and `PNL-CY-D` would then fail the composite FK because `SWB-CY-C` was
never successfully inserted) — but the resulting error is a generic FK-violation message, not "this
row is part of a cycle." Producing the **CSV-row-attributed, human-readable rejection message** §4.2
of the brief requires (report the original row and a meaningful reason) still needs an
application-level graph pass; the schema constraints are a correctness backstop, not a substitute
for that pass.

### 6.2 Trigger-based alternative

The docs' own example of a `BEFORE INSERT OR UPDATE` validation trigger:

```sql
CREATE FUNCTION emp_stamp() RETURNS trigger AS $$
BEGIN
    IF NEW.salary < 0 THEN
        RAISE EXCEPTION '% cannot have a negative salary', NEW.empname;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER emp_stamp BEFORE INSERT OR UPDATE ON emp
    FOR EACH ROW EXECUTE FUNCTION emp_stamp();
```
— [PostgreSQL 18 docs, 43.9. Trigger Functions](https://www.postgresql.org/docs/current/plpgsql-trigger.html)

Adapted to this rule, a trigger could look up the parent's actual type via a subquery and raise a
custom, precisely-worded exception — removing the need for the denormalised `parent_type` column
entirely (it can derive the parent's type at insert time instead of trusting the client to supply
it correctly):

```sql
CREATE FUNCTION check_permitted_parent() RETURNS trigger AS $$
DECLARE
    parent_type asset_type_t;
BEGIN
    IF NEW.asset_type = 'SUBSTATION' THEN
        IF NEW.parent_id IS NOT NULL THEN
            RAISE EXCEPTION 'SUBSTATION % cannot have a parent', NEW.id;
        END IF;
        RETURN NEW;
    END IF;

    SELECT asset_type INTO parent_type FROM assets WHERE id = NEW.parent_id;
    IF parent_type IS NULL THEN
        RAISE EXCEPTION 'asset % references missing parent %', NEW.id, NEW.parent_id;
    END IF;

    IF NEW.asset_type IN ('TRANSFORMER','LV_BOARD','SWITCHBOARD') AND parent_type <> 'SUBSTATION' THEN
        RAISE EXCEPTION '% must have a SUBSTATION parent, got %', NEW.id, parent_type;
    ELSIF NEW.asset_type = 'SWITCHBOARD_PANEL' AND parent_type <> 'SWITCHBOARD' THEN
        RAISE EXCEPTION '% must have a SWITCHBOARD parent, got %', NEW.id, parent_type;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER assets_check_parent BEFORE INSERT OR UPDATE ON assets
    FOR EACH ROW EXECUTE FUNCTION check_permitted_parent();
```

(Written against the documented trigger pattern above; not independently executed in this session
the way §6.1's DDL was — flagged in [Open questions](#open-questions-for-the-human).)

### 6.3 Application-level only

Skip both, and validate the rule entirely in the Go import path (which the brief already requires
to build a full in-memory graph anyway, per `csv-findings.md`'s "collect first, resolve second"
finding for order-independence and cycle detection). The rule then exists in exactly one place —
the validator — rather than being duplicated between application code and schema.

### 6.4 Trade-offs (not a recommendation)

| | Composite FK + CHECK | Trigger | Application-only |
|---|---|---|---|
| Enforced even if data is written outside the Go app (`psql`, a script, a future service) | Yes | Yes | **No** |
| Error message quality | Generic constraint-violation text (`DETAIL: Key (...) is not present`) | Fully custom (`RAISE EXCEPTION` with any wording) | Fully custom |
| Extra schema surface | A denormalised `parent_type` column + a `UNIQUE(id, asset_type)` shadow key | Procedural code living in the database, harder to unit-test from Go, invisible to `sqlc`/`gorm`-style tooling that reads the schema statically | None |
| Duplicates logic already required in the app validator | Partially — the app must still do a full graph pass for cycles and CSV-row attribution regardless (§6.1 caveat) | Same | No duplication — single source of truth |
| Verified working in this session | **Yes** (table above) | No (pattern only) | N/A |

Given the brief's own emphasis on "reasonable separation of concerns without unnecessary
abstraction" (§5) and that a full application-level graph validator is already mandatory for cycle
detection and CSV-row attribution regardless of what the schema does, a reasonable question for the
human to settle is **whether a schema-level backstop earns its keep here, or is enforcing the same
rule twice** — this document intentionally stops short of recommending one.

---

## Open questions for the human

1. **Exact crossover row count for `pg_trgm` becoming worthwhile** was not found in the official
   docs (they don't state one) and was only bounded empirically to "somewhere between 220 and
   ~20,000 rows, on one Docker container, on one day" — not narrowed further, and not guaranteed to
   transfer to production hardware.
2. **The implicit default type/value of `CYCLE`'s `SET is_cycle` column** when `TO`/`DEFAULT` is
   omitted was confirmed empirically (boolean `t`/`f`) but I could not locate the specific prose in
   the docs that states this as a documented default rather than an implementation detail — worth a
   second pass if the exact contract matters (e.g. if code ever relies on it being specifically
   `boolean` rather than some other 2-valued type).
3. **§6.2's trigger DDL was written from the documented pattern but not executed** in this
   session, unlike every other DDL block in this document, which was run against a live
   PostgreSQL 16.14 instance. If the trigger route is chosen, it should be tested before relying on
   it.
4. **Enum vs CHECK vs lookup table (§5) is left open on purpose** — the brief fixes both value sets
   explicitly, so the "will this grow" question that usually decides this can't be answered from
   the brief alone; it depends on how confident the team is that no 6th asset type or 4th status
   will appear post-submission.
5. **Whether a schema-level permitted-parent-type backstop (§6.1) is worth the extra
   `parent_type` column, given the app-level validator is mandatory anyway** — presented as a
   trade-off in §6.4, not resolved here.
6. **`citext` vs functional `lower()` index (§4.4)** was evaluated on ergonomics/correctness
   grounds since performance doesn't differentiate them at this scale — whether asset-ID uniqueness
   should be case-insensitive at all depends on the real ID format in the full 220-row dataset,
   which this research did not re-derive (see `docs/csv-findings.md` for that analysis).
7. **PostgreSQL version to target**: this document cites the "current" (18) docs throughout, since
   that's what a new project would reasonably start on, but the only version-*sensitive* features
   used are `CYCLE`/`SEARCH` (≥ 14) and in-transaction `ALTER TYPE ... ADD VALUE` (≥ 12) — worth
   confirming against whatever PostgreSQL version the deployment target (e.g. the Docker Compose
   base image) actually pins.
