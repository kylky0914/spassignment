# 05 — Per-row validation rules

**What to build:** every §4.1 rule that can be decided by looking at one row plus a lookup table. An
asset data manager uploading the supplied file now sees eighteen of its nineteen bad rows Rejected,
each with a message that names what is actually wrong.

The nineteenth (`PNL-CY-D`) is not reachable this way and arrives in 06.

**Blocked by:** 04 — Import a clean CSV end to end.

**Status:** ready-for-agent

- [ ] A missing `asset_id`, `asset_type` or `asset_name` is Rejected with the missing field named
- [ ] The same `asset_id` on two rows Rejects **both** rows — neither can be shown to be authoritative
- [ ] An unrecognised Asset Type is Rejected with the submitted value quoted in the message
- [ ] An unrecognised Operational Status is Rejected the same way
- [ ] An unparseable `commissioned_date` is Rejected with the value quoted
- [ ] A non-numeric value in a numeric field is Rejected
- [ ] A negative `rating_kva` is Rejected
- [ ] A Substation carrying a parent is Rejected
- [ ] A non-Substation with no parent is Rejected
- [ ] An Asset naming itself as its parent is Rejected
- [ ] An Asset whose parent is not its Permitted Parent type is Rejected, with both Asset Types named in the message
- [ ] Every Rejection produced at this stage is a Direct Rejection
- [ ] A test drives the same table of Asset Type / parent type pairs through **both** the Go validator and the schema `CHECK`, so the two cannot drift silently — required by ADR-0003, not optional
- [ ] Each Rejection is written to the log as a structured record carrying the import identifier, the CSV line, the `asset_id` where known, and the reason
- [ ] All eighteen per-row defects planted in the supplied file are caught, each by the rule it was planted to exercise

**Reference:** [ADR-0003 — hierarchy rules in the schema](../../../docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md).
The per-row defect map is in [`docs/csv-findings.md`](../../../docs/csv-findings.md) and is a
ready-made fixture list.
