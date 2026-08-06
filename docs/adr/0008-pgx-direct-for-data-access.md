# `pgx/v5` used directly — no ORM, no query generator

Database access is `pgx/v5` called directly: SQL written by hand, results scanned by hand,
transactions managed explicitly. No ORM, and no `sqlc` code-generation step.

A reviewer will reasonably ask why a Go project with a self-referencing table isn't using an ORM, so
the short answer first: **every query that matters here is a recursive CTE, and no Go ORM turns a
recursive CTE into a chained method call.** Ancestors, and the per-substation descendant counts §4.3
asks for, are `WITH RECURSIVE` regardless of the layer above them. That collapses the usual
ORM-versus-SQL argument down to a narrower one — how much machinery do you want wrapped around a SQL
string you were always going to write by hand?

## Considered options

- **`gorm`** — its query builder has no representation for a recursive CTE, so the traversal queries
  fall through to `Raw().Scan()` and bypass the ORM entirely. Its self-referencing `belongs to`
  association models one hop, and none of the required queries is one hop. It would also sit awkwardly
  against [ADR-0003](0003-hierarchy-rules-enforced-in-the-schema.md)'s composite foreign key and
  denormalised `parent_type`. Buying an ORM whose two main features go unused is the "unnecessary
  abstraction" §5 warns against by name.

- **`sqlc`** — the closer call, and the one worth recording, because on the read path it is genuinely
  good: it generates typed scan code from SQL you write yourself, recursive CTEs included (it never
  interprets the query, only infers its result columns), and it catches column and type mismatches at
  generate time. Given [ADR-0003](0003-hierarchy-rules-enforced-in-the-schema.md)'s denormalised
  `parent_type` — which must be written on every insert, and whose omission is a runtime foreign-key
  failure rather than a compile error — that checking has real value here.

  **It was declined on the write path.** `sqlc` generates from *static* SQL, and the import writes a
  variable number of rows, which a `VALUES` list cannot express statically. That leaves `:copyfrom`
  (ruled out — `pgx.CopyFrom` cannot express the `ON CONFLICT` that
  [ADR-0001](0001-partial-import-with-constrained-upsert.md) requires), `:batchexec`, or `unnest`
  arrays. All are workable, but each means **choosing the insert mechanism to satisfy the code
  generator** — and the import is the most consequential write in this application: it carries
  ADR-0001's transaction boundary, ADR-0002's fixpoint validation, and the largest single share of
  the assessment. That is a bad place to be constrained by a build step.

  The compile-time checking it would have bought is largely recovered elsewhere: the composite foreign
  key catches a mis-specified `parent_type` on the first integration-test run, and
  [ADR-0003](0003-hierarchy-rules-enforced-in-the-schema.md) already mandates a test that drives the
  permitted-parent matrix through both the Go and schema paths.

## The import statement

The import is a single multi-row `INSERT ... VALUES (...), (...) ... ON CONFLICT (asset_id) DO UPDATE`,
with the row count bounded by [ADR-0007](0007-upload-size-limit.md).

`INSERT ... SELECT * FROM unnest($1::text[], …)` was the alternative. It is a static statement with
12 array parameters and no row ceiling, and it is the better choice at volume — recorded in
ADR-0007 as the path to lifting the cap. It was declined *now* for a correctness reason rather than
a stylistic one:

> `unnest` requires transposing row-shaped records into 12 parallel column-shaped slices. A slice
> that drifts out of alignment with the others produces rows assembled from mixed-up field values —
> **silently, with no error from Postgres and no failing constraint.** A `VALUES` list keeps row data
> row-shaped, so that failure mode does not exist.

§4.3 states the priority order as correctness → readability → optimisation. Unbounded row count is
the optimisation tier, and it is optimising against a limit ADR-0007 imposes deliberately.

## Consequences

- **Scan code is written by hand for roughly seven query shapes** — roots, children, ancestors,
  asset detail with descendant counts, search, parent-existence lookup, and the import insert. Bounded
  and small, but it is real code that has to be tested rather than trusted to a generator.
- **Column-list mistakes are runtime errors, not compile errors.** The composite FK and the
  ADR-0003 cross-check test are what catch them. Integration tests against a real PostgreSQL are
  therefore not optional here.
- **Transactions are explicit and visible.** `Begin`/`Commit`/`Rollback` (or `pgx.BeginTxFunc`) sit in
  the same file as the SQL they wrap, which is what §10's "clear contracts, validation and
  transactions" is asking to be able to read.
- **`pgx/v5` requires Go 1.25+**, which the installed toolchain satisfies.
