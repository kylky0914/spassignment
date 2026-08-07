# 13 — Submission documentation

**What to build:** someone who has never seen this repository can clone it, run it, test it, and
understand what was decided and what was deliberately left undone.

Every command in this ticket must be **run before it is written down**. §9 asks for exact commands,
and a README that has not been executed is a guess.

**Blocked by:** 07 — Upsert and the four outcomes; 08 — Refused Import and the upload cap; 12 — Deep
links, ancestors and expansion state.

**Status:** ready-for-agent

- [ ] README with prerequisites and the exact commands to run the application and each test suite, each one verified by running it
- [ ] Migration and seed instructions, including the documented shortcut for loading the supplied file without going through the browser
- [ ] The README notes that the database starts empty on purpose, so the upload workflow is the intended first thing a reader does
- [ ] A paragraph explaining that validity depends on the file **plus current database state** — a parent already stored satisfies the rule, so a second Import of the same file can behave differently from the first, and the counts in the findings document assume an empty database
- [ ] `KNOWN_LIMITATIONS.md` covering: the natural-key migration cost; migrations-on-startup not surviving rolling deploys with replicas; the unpaginated root list as the first thing to give out as the register grows; the per-upload cap and its removal path; case-sensitive Asset ID uniqueness; and `serial_number` treated as an Attribute Field rather than a key
- [ ] A short architecture and trade-off note, including the measured search timings and the fact that PostgreSQL's planner declines the trigram index entirely at fixture scale — the honest framing for why the index is insurance rather than a fix
- [ ] `AI_JOURNAL.md` covering all seven items §7 requires, including at least one suggestion that was rejected or substantially revised
- [ ] The *Not yet defined* table in AGENTS.md is filled in: architecture conventions, development commands, test commands and a definition of done
- [ ] A statement of what would be implemented next and why, per §9
- [ ] Verification: a clean clone, followed only by what the README says, produces a working application and a passing test run

**Reference:** the AI journal entry has a strong candidate already — the eager-to-lazy reversal, where
the agent reasoned outward from the 220-row fixture and was corrected by a human who knew the domain.
The reasoning trail is in [`docs/fetch-strategy-findings.md`](../../../docs/fetch-strategy-findings.md).
