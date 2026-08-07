# 06 — Graph validation: fixpoint, Cascade Rejection and Root Resolution

**What to build:** the second validation pass. An asset data manager can now upload a file where a
child appears before its parent and have it accepted, and can see the difference between rows that
are broken and rows that are only broken because something above them was.

This is the pass that catches `PNL-CY-D` — a row that breaks no per-row rule at all and is invalid
only because its parent chain never reaches a Substation.

**Blocked by:** 05 — Per-row validation rules.

**Status:** ready-for-agent

- [ ] A parent reference resolves against the **Accepted Set plus what is already stored** — never against the raw file, since a Rejected row is never persisted
- [ ] Rejecting a row removes it from the Accepted Set, and validation repeats until the set is stable
- [ ] A child appearing **before** its parent in the file is accepted — CSV row order never determines validity
- [ ] Cycles of any length are Rejected, including the two-node and three-node cycles in the supplied file
- [ ] `PNL-CY-D` is Rejected by Root Resolution despite passing every per-row check, and the message says so rather than reporting a generic parent error
- [ ] Direct Rejections and Cascade Rejections are counted separately and both appear on the results screen
- [ ] Each Cascade Rejection names the ancestor whose Rejection caused it, so fixing one row makes clear which others will clear
- [ ] A hand-written fixture proves the Cascade rule discriminates: a valid panel beneath a valid switchboard, where the switchboard is Rejected for a **non-structural** reason such as a negative `rating_kva`, and the panel is counted as a Cascade Rejection. The supplied file cannot test this — `PNL-CY-D` fails either way
- [ ] A hand-written fixture proves order independence beyond the single case the supplied file contains
- [ ] Uploading the supplied file into an empty database yields 203 accepted and 19 Rejected

**Reference:** [ADR-0002 — a parent must be present *and accepted*](../../../docs/adr/0002-parent-must-be-present-and-accepted.md).
