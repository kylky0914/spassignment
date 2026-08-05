# Partial import with constrained upsert

§4.1 offers all-or-nothing or partial import. We chose **partial**: valid rows are committed and
invalid rows are reported, all within a single transaction. §1 frames dirty upstream extracts as the
normal input, so an importer that rejects an entire file because a fraction of its rows are bad
reproduces the problem it exists to solve — on the supplied fixture, all-or-nothing imports nothing.

A row whose `asset_id` already exists is **upserted, not rejected**, but only its Attribute Fields
may change. A row attempting to change a Structural Field (`asset_type`, `parent_asset_id`) is
Rejected. Upstream systems emit full snapshots rather than deltas, so rejecting every re-extract
would be its own version of the same failure.

## Considered options

- **Reject on conflict** — simplest, no mutability policy, and stays clear of §8's exclusion of asset
  editing. Rejected because a clean re-extract from the same upstream system would fail wholesale.
- **Full upsert** — rejected because it makes structural change an import side-effect. Re-parenting
  silently moves a subtree and rewrites every ancestor's §4.3 descendant counts, and changing
  `asset_type` is blocked in practice by the composite foreign key in [ADR-0003](0003-hierarchy-rules-enforced-in-the-schema.md).

## Consequences

Every row ends in exactly one of four outcomes — Inserted, Updated, Unchanged, Rejected — with the
invariant `total = imported + rejected` where `imported = inserted + updated + unchanged`. Unchanged
is reported separately from Updated: the per-row comparison is already required to detect Structural
Field changes, so the distinction is nearly free, and without it a re-uploaded file reports "203
updated" when nothing changed.
