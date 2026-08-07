# Hierarchy rules are enforced in the schema, not only in Go

§3's permitted-parent table is enforced by the database as well as by the importer. `assets` carries
a denormalised `parent_type` column, a `UNIQUE (id, asset_type)` shadow key, a composite foreign key
`(parent_id, parent_type) → (id, asset_type)` that prevents `parent_type` from lying about the row it
points at, and a `CHECK` encoding the permitted-parent table itself. §6 asks us to reason about
self-referencing relationships; making an invalid hierarchy structurally unrepresentable is the
strongest available answer.

The importer still implements every rule in Go — §4.2 requires a per-row message for each rejection,
and partial import must know what will be rejected *before* it commits. The schema is a backstop, not
the primary check.

## Consequences

The permitted-parent matrix now exists twice: once in Go for error messages, once in a `CHECK`
constraint. If they drift, the database wins silently. A test that drives the same table of
type/parent-type pairs through both paths is required, not optional.

`parent_type` is denormalised data maintained solely to support the constraint. It must be written on
every insert and kept consistent with the parent's actual type — which the composite FK guarantees,
at the cost of a column that carries no independent information.

A consequence worth knowing: this constraint makes `asset_type` genuinely immutable for any asset
that has children, since changing it would orphan every child's `parent_type`. That reinforces the
Structural Field rule in [ADR-0001](0001-partial-import-with-constrained-upsert.md) at the storage
layer rather than relying on application logic alone.

The composite FK is declared `DEFERRABLE INITIALLY DEFERRED`, and that is load-bearing rather than
decorative. §2 allows a child to appear before its parent in the same file, so an import writing
rows in file order would otherwise fail the FK on the forward reference at line 85. Deferring the
check to `COMMIT` makes insert order irrelevant. Verified against PostgreSQL 16.14: deferral
postpones the check, it does not waive it — a parent that never arrives still fails, at commit
rather than at insert.
