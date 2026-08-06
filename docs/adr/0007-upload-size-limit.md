# An Import is capped at 2,000 rows, and an oversized file is refused whole

One upload may carry at most **2,000 data rows**. A file exceeding that is **Refused** — rejected in
its entirety, before validation runs, with nothing written and no per-row outcomes produced.

The cap keeps the import inside a single multi-row `INSERT ... VALUES ... ON CONFLICT` statement,
the shape chosen in [ADR-0008](0008-pgx-direct-for-data-access.md). PostgreSQL's wire protocol
allows 65,535 bind parameters per statement, and the `assets` row is 12 columns wide (the 11 CSV
fields plus the denormalised `parent_type` from
[ADR-0003](0003-hierarchy-rules-enforced-in-the-schema.md)), which puts that statement's ceiling at
5,461 rows. 2,000 rows is 24,000 parameters — **37% of the limit**, 2.7× headroom, and roughly 9×
the supplied fixture. The headroom is deliberate: the cap should not become fragile if a column is
added later.

**The ceiling is a property of the chosen statement shape, not a law of the database**, and saying
otherwise would be misleading. `INSERT ... SELECT * FROM unnest($1::text[], …)` passes 12 array
parameters regardless of row count and has no ceiling at all;
[ADR-0008](0008-pgx-direct-for-data-access.md) records why it was declined. Chunking across several
statements was also considered and rejected — constraining the input removes machinery rather than
adding it, and a demo importer that silently splits a large file into several statements is harder
to reason about transactionally than one that declines it.

So the cap rests on two legs, and the weaker one is named first: it is **a deliberate demo
constraint**, and it happens to sit comfortably inside the mechanical limit of the statement shape
we chose independently.

## Why the whole file, and not the first 2,000 rows

This looks like a contradiction of [ADR-0001](0001-partial-import-with-constrained-upsert.md)'s
partial-import stance and is not. **Partial import is about row-level defects; a size cap is a
file-level precondition.** A 2,001-row file is not 2,000 good rows plus one bad one.

Importing the first 2,000 and reporting the remainder as Rejected fails on two counts. It makes the
outcome depend on file order, which §2 forbids in the strongest terms the brief uses. And it puts
unexamined rows in the same bucket as `TX-NEG` on the §4.2 results screen — those trailing rows are
not invalid, they were never looked at, and calling them Rejected tells the user something untrue.

Hence a distinct outcome: a **Refused Import** produces no row outcomes at all, so `total = imported
+ rejected` is never evaluated for it. The four-outcome model in
[ADR-0001](0001-partial-import-with-constrained-upsert.md) is untouched.

## Consequences

- **The limit is stated in the upload UI**, before a file is selected, and the frontend counts rows
  and refuses locally so the user gets the answer without a round trip. The server check remains
  authoritative — the client check is UX, not enforcement.
- **The API distinguishes the two failures.** A Refused Import is an HTTP error on the request
  (413), not a 200 carrying a rejection list. An import with rejected rows succeeded; an oversized
  one never started.
- **Reaching a large register takes several uploads.** That makes the second-import case the normal
  path rather than a hypothetical, and it is exactly the case
  [ADR-0002](0002-parent-must-be-present-and-accepted.md) already covers: a parent resolves against
  the Accepted Set **plus what is already stored**. Worth stating explicitly in the README, since
  `docs/csv-findings.md` computes its counts against an empty database and several fixture rows —
  `PNL-MISSING` among them — would become valid on a second import if their parent had landed
  earlier.
- **The removal path is not "add chunking."** It is to switch the statement to `unnest` arrays — a
  contained change to one query that removes the parameter ceiling entirely. Only beyond that, at
  genuine bulk volumes, does `COPY` into a staging temporary table followed by
  `INSERT ... SELECT ... ON CONFLICT` become worth reaching for. That is not contradicted by the
  earlier finding that `COPY` cannot express `ON CONFLICT`, which concerns copying directly into
  `assets`; via a staging table it does not apply. Record both steps in `KNOWN_LIMITATIONS.md`.
- **2,000 is a demo constraint, not a domain rule.** Nothing about grid assets says an extract cannot
  exceed 2,000 rows. It is stated as a limit of this build.
