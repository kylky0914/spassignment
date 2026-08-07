# 07 — Upsert, the four outcomes, and a second Import

**What to build:** re-uploading an extract is safe and honest. An asset data manager who uploads the
same file twice sees "nothing changed" rather than hundreds of phantom updates, and an asset data
manager loading a register across several files finds that parents already in the database satisfy
the parent rule.

**Blocked by:** 06 — Graph validation.

**Status:** ready-for-agent

- [ ] A row whose `asset_id` already exists is upserted rather than Rejected, but only its Attribute Fields may change
- [ ] A row attempting to change a Structural Field — `asset_type` or `parent_asset_id` — is a Direct Rejection, with a message naming the field and both values
- [ ] Every row ends in exactly one of Inserted, Updated, Unchanged or Rejected
- [ ] `total = imported + rejected`, where `imported = inserted + updated + unchanged`, and the results screen shows the breakdown
- [ ] Re-uploading an unchanged file reports every row as Unchanged, not Updated
- [ ] Changing one Attribute Field on one row reports exactly one Updated and the rest Unchanged
- [ ] A parent that is already stored satisfies the parent rule for a row in a later Import whose parent is absent from the file
- [ ] Hand-written fixtures cover Inserted, Updated and Unchanged — the supplied file is a first Import into an empty database and cannot distinguish them
- [ ] Import tests **commit and then truncate**; they must not wrap in a transaction and roll back, because the deferred foreign key check fires at `COMMIT` and a rolled-back test never reaches it
- [ ] `denormalised parent_type` is written correctly on every insert and update, and the composite foreign key confirms it

**Reference:** [ADR-0001 — partial Import with constrained upsert](../../../docs/adr/0001-partial-import-with-constrained-upsert.md),
[ADR-0009 — why import tests must commit](../../../docs/adr/0009-local-container-topology.md).
