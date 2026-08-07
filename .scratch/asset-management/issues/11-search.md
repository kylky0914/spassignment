# 11 — Search

**What to build:** an asset data manager finds an Asset by typing part of its ID or its name, without
knowing where it sits in the hierarchy.

**Blocked by:** 09 — Lazy tree explorer.

**Status:** ready-for-agent

- [ ] Searching an exact Asset ID returns that Asset
- [ ] Searching a fragment of an Asset ID or Asset Name returns every Asset matching it
- [ ] Matching is case-insensitive, so the upstream system's capitalisation does not have to be reproduced
- [ ] An optional Asset Type filter narrows results, so a common name fragment does not bury the wanted result
- [ ] Results come back in an `items` envelope with a server-side limit, since the register is not bounded in size
- [ ] Results carry enough to display and select — identity, name, type and status — rather than full Asset records, since selecting one loads its own details
- [ ] A search returning nothing shows a clear empty message, distinguishable from an error
- [ ] Search runs on the server, never in the client — under lazy loading a client can only match what it has already fetched
- [ ] Searching is backed by the trigram indexes from ticket 02; assert on returned results rather than on the query plan, since the planner legitimately declines the index at small row counts

**Reference:** the measured numbers behind the index decision are in
[`docs/research/postgres-hierarchy.md`](../../../docs/research/postgres-hierarchy.md) §4.3 and belong
in the §9 architecture note. A `lower()` btree index cannot serve a leading-wildcard match, which is
why trigram is the only indexed option here.
