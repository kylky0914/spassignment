# 04 — Import a clean CSV end to end

**What to build:** the tracer bullet. An asset data manager picks a CSV file in the browser, uploads
it, and sees how many rows were Imported and how many were Rejected — with the accepted rows actually
in the database.

Validation in this ticket is deliberately minimal: required fields only. Every other rule arrives in
05 and 06. The point is to make the whole path work end to end before making it thorough.

**Blocked by:** 02 — The `assets` schema and its constraints; 03 — Frontend skeleton.

**Status:** ready-for-agent

- [ ] The user selects a CSV file in the browser and uploads it; progress is visible while the request is in flight
- [ ] The backend decodes the file, checks that `asset_id`, `asset_type` and `asset_name` are present, and writes the Accepted Set
- [ ] The whole Import is one transaction — either the Accepted Set lands or nothing does
- [ ] The write is a single multi-row insert with `ON CONFLICT`, per ADR-0008
- [ ] The results screen shows total rows, Imported rows and Rejected rows, and states explicitly whether data was committed
- [ ] Each Rejection reports its original CSV line number, its `asset_id` where one exists, the raw row as submitted, and a message
- [ ] The physical line number is computed as one plus the number of newline characters inside the parsed record, so quoted multi-line values do not cause drift
- [ ] Table-driven test for line numbering, including a fixture that deliberately contains an embedded newline inside a quoted field
- [ ] `commissioned_date` parses as **D/M/YY**, day-first, with a table-driven test covering the shapes in the supplied data and the shapes that must fail
- [ ] A file that is not valid CSV fails with a clear message naming the line the parser itself reports
- [ ] A missing or wrong header row is reported clearly rather than producing hundreds of confusing row errors
- [ ] Structured JSON logging is established, with a child logger carrying an import identifier on every line produced by one Import
- [ ] Request logging middleware on every endpoint
- [ ] The API returns a consistent error envelope with a machine-readable code and a human-readable message

**Reference:** [ADR-0001 — partial Import with constrained upsert](../../../docs/adr/0001-partial-import-with-constrained-upsert.md),
[ADR-0008 — `pgx/v5` used directly](../../../docs/adr/0008-pgx-direct-for-data-access.md).
