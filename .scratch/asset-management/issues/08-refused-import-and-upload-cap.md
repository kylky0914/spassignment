# 08 — Refused Import and the upload cap

**What to build:** an asset data manager knows the per-upload row limit before choosing a file, and
an oversized file is declined whole rather than partially loaded. The limit is enforced by the
server; the browser just saves the user a round trip.

**Blocked by:** 04 — Import a clean CSV end to end.

**Status:** ready-for-agent

- [ ] The upload screen states the row limit before a file is chosen
- [ ] The browser counts rows in the selected file and refuses an oversized one locally, without uploading it
- [ ] The server independently refuses an oversized upload — a client that skips its check is still refused
- [ ] The refusal happens **before validation runs**; nothing is parsed for meaning and nothing is written
- [ ] A Refused Import produces no row outcomes at all — it is not a file of Rejected rows, and the imported/rejected arithmetic is never evaluated for it
- [ ] The server responds with an HTTP error on the request rather than a success response carrying a rejection list, so the two failures are distinguishable by status alone
- [ ] The error message states the limit and the number of rows submitted
- [ ] Component tests cover both the client-side refusal and the server response, since the supplied file is far under the cap and cannot exercise either

**Reference:** [ADR-0007 — 2,000 rows per upload, oversized files refused whole](../../../docs/adr/0007-upload-size-limit.md).
The glossary term is **Refused Import**, defined against **Rejected** in
[`CONTEXT.md`](../../../CONTEXT.md) — keep the two distinct in messages and in code.
