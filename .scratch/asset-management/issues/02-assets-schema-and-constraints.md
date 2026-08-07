# 02 — The `assets` schema and its constraints

**What to build:** the database itself refuses to hold an invalid hierarchy, independent of any
application code. An Asset cannot be parented by the wrong Asset Type, a Substation cannot have a
parent, and a parent that never arrives fails the transaction.

This is the one ticket in this set that is not a vertical slice, and deliberately so: the schema
backstop has no layer above it. The Go validator rejects these rows before PostgreSQL ever sees them,
which is precisely why ADR-0003 requires it to be tested directly.

**Blocked by:** 01 — Walking skeleton.

**Status:** ready-for-agent

- [ ] `assets` table with `asset_id` as a text primary key and no surrogate key
- [ ] Self-referencing `parent_asset_id`, nullable
- [ ] Denormalised `parent_type` column, maintained solely to support the composite foreign key
- [ ] Attribute Field columns present with correct nullability — `asset_name` and `operational_status` required, the rest optional
- [ ] `UNIQUE (asset_id, asset_type)` shadow key for the composite foreign key to target
- [ ] Composite foreign key `(parent_asset_id, parent_type) → (asset_id, asset_type)`, declared `DEFERRABLE INITIALLY DEFERRED`
- [ ] `CHECK` encoding the Permitted Parent table, including that a `SUBSTATION` has no parent and every other Asset Type has one
- [ ] `CHECK` constraining `asset_type` and `operational_status` to their known value sets
- [ ] `CHECK (rating_kva >= 0)`
- [ ] Index on `parent_asset_id` — every tree expansion queries it
- [ ] GIN trigram indexes on `asset_id` and `asset_name`
- [ ] Test: every illegal Asset Type / parent type pair is rejected by the `CHECK`, driven from a table of pairs
- [ ] Test: an **unknown** Asset Type such as `GENERATOR` is rejected — not merely an unknown type/parent combination
- [ ] Test: a child written before its parent inside one transaction commits successfully
- [ ] Test: a parent that never arrives fails at `COMMIT`, not at `INSERT`, proving the deferral postpones the check rather than waiving it

**Reference:** [ADR-0003 — hierarchy rules in the schema](../../../docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md),
[ADR-0004 — `asset_id` as natural primary key](../../../docs/adr/0004-asset-id-as-natural-primary-key.md),
[ADR-0005 — adjacency list](../../../docs/adr/0005-adjacency-list-for-the-hierarchy.md).
