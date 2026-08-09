# AI_JOURNAL.md

Required by §7 of the assignment. Assessed under §10 "Agentic workflow" (15%).

This is the curated record, not a transcript dump — §7 asks explicitly for the former and rules out
the latter.

## Tools and models

- **Claude Code** (CLI), model **Claude Opus 5** as the orchestrating session, with **Claude Sonnet**
  subagents doing per-ticket implementation.
- **Process skills** — the `mattpocock-skills` plugin, installed at user scope rather than
  vendored, so it is shared across projects and stays on its own release cadence. The pipeline is
  `grill-with-docs → to-spec → to-tickets → implement`.
- **Stack skills** — 10 skills extracted from `ecc-universal` (Go, React, PostgreSQL, API design,
  frontend design direction), vendored into the repo at `.claude/skills/` so they travel with the
  clone. ECC ships no plugin, so vendoring is the only way to pin them.
- See [`AGENTS.md`](./AGENTS.md) for the division of labour between the two sets, and
  [`docs/agents/harness.md`](./docs/agents/harness.md) for why `backend-patterns` was deliberately
  removed rather than kept.

## Decomposition and sequencing

The work was specified before any code was written: a domain glossary
([`CONTEXT.md`](./CONTEXT.md)), nine ADRs, an analysis of the supplied CSV
([`docs/csv-findings.md`](./docs/csv-findings.md)), then a spec, then **thirteen tickets** with an
explicit dependency graph (`.scratch/asset-management/`).

The shape of that breakdown mattered more than its size:

- **01 and 03 buy down cost rather than deliver behaviour.** They stand up Compose, the migration
  pipeline and all four test harnesses so no later ticket pays for them.
- **02 is the one deliberately non-vertical slice.** The schema backstop has no layer above it — the
  Go validator rejects those rows before PostgreSQL ever sees them — so forcing it into a tracer
  bullet would mean asserting a constraint through an API built to stop it firing.
- **04 is the tracer bullet:** upload → decode → validate → write → report, thin on rules by design.
  05 and 06 make it thorough.
- **05 → 06 → 07 is strictly serial for a real reason**, not convenience: Cascade Rejection has no
  meaning until rows can be Directly Rejected, and Unchanged has no meaning until validation is
  complete enough to know a row would otherwise have been accepted.

Sequencing followed the graph's four fan-out points, running two agents in parallel where tickets
touched disjoint files (02+03, then 07+09, then 08+10) and serially where they did not.

Ordering by dependency rather than by layer meant every ticket after 04 was demoable on its own,
and the fixture number (203 accepted / 19 rejected) became a running regression check from ticket 06
onward.

## Representative prompts

**1. Correcting the harness, not the code.** Early instruction that reshaped everything after it:

> "Do not mix the two skill sets. Process comes from the mattpocock plugin; stack patterns come from
> the vendored ECC skills. Never the reverse."

This became hard rule 4 in `AGENTS.md`. It stopped the agent from treating ECC's agent-delegation
rules — which name agents that are not installed — as process.

**2. Making the fixture an acceptance test rather than a demo.** The instruction that turned
`grid_assets.csv` from sample data into a specification: analyse it _before_ implementing, derive the
defect map independently, and record which behaviours it **cannot** test. That produced the four-row
"no fixture coverage" table now in [`ARCHITECTURE.md`](./ARCHITECTURE.md), and directly caused the
hand-written fixtures for Cascade discrimination, upsert outcomes, the upload cap and embedded-newline
line counting.

**3. Refusing an unverified green.** Repeated across every ticket brief:

> "Any checklist item you could NOT verify, and why. An unverified box reported green is worse than
> a red one."

Subagents consistently reported all boxes green. Independent re-running found real gaps behind
several of them — see below.

## Corrections and rejections

### The `/assets` route collision, and fixing the wrong layer

- **Proposed:** an agent discovered that the bare `/assets` path 301-redirected before React Router
  ran (Vite emits bundles to `dist/assets`, and nginx's `try_files $uri $uri/` matches that real
  directory). It routed the explorer to `/explorer` instead and documented why.
- **Problem:** the diagnosis was excellent and confirmed with `curl -I` rather than assumed — but the
  fix moved the _application's_ route, when the route is the one the spec requires
  (`/assets/{assetId}`). It also left a trap: the index redirected while its children did not.
- **Resolution:** fixed at the source instead — Vite now builds to `dist/static`, freeing the
  namespace, and `/assets` returns 200. `/explorer` redirects for anyone who bookmarked the interim
  path.

### An "out of scope" flaky test that was a real defect

- **Proposed:** an agent reported an intermittent failure in `go test ./...` as "pre-existing, not
  something to fix under this ticket's scope", suggesting the README document `-p 1`.
- **Problem:** it was real and reproducible at roughly **one run in three**. Packages run
  concurrently against one shared `assets_test` database, and because import tests must _commit_
  rather than roll back, their `TRUNCATE` cleanup landed inside another package's test. Documenting a
  flag would mean the suite fails for anyone who did not read the README — and ticket 01 requires the
  bare `go test ./...` to work.
- **Resolution:** a cross-process advisory lock in `dbtest`, held for the life of each test binary.

### My own incomplete fix, reported as verified

- **Proposed:** the advisory lock above, reported green after five consecutive clean runs.
- **Problem:** the fix was wrong and the evidence was luck. The connection holding the lock was a
  local variable; once it went out of scope the finalizer could close the socket, ending the session
  and releasing the session-scoped lock. The failure signature was identical to having no lock at
  all, which is exactly why five green runs looked like proof.
- **Resolution:** a package-level reference keeps the connection alive, with a comment explaining why
  it is load-bearing so it does not get "tidied up". Re-verified over six runs. The general lesson —
  for an intermittent failure, a handful of passes is not evidence; you need a mechanism you can
  point at — was applied to every subsequent verification.

### Mirrored constants with nothing tying them together

- **Proposed:** the 2,000-row upload cap as a named constant in Go and a second named constant in
  TypeScript, with a reasoned explanation for not building a runtime-shared source.
- **Problem:** defensible, but it leaves silent drift in both directions — a UI promising a limit the
  server refuses, or blocking a file the server would have accepted. Neither fails loudly.
- **Resolution:** a Go test reads `MAX_IMPORT_ROWS` out of the TypeScript source and compares it with
  `MaxImportRows`, following the same anti-drift pattern ADR-0003 already required for the
  permitted-parent matrix. Verified by forcing a mismatch before trusting it.

## Review and verification

Nothing was committed on an agent's report alone. Every ticket was re-verified independently by the
orchestrating session before its commit, and the pattern that mattered was **checking the claim
rather than the checklist**:

- **Re-ran every suite from scratch** (`-count=1`), plus `go vet` and `gofmt -l`.
- **Exercised the real stack with `curl` and `psql`** rather than trusting test names — cold
  `docker compose up` from a wiped volume, the fixture import, the four outcomes, the tree endpoints,
  search, ancestors.
- **Made passing tests fail on purpose** where a green could be vacuous. The permitted-parent
  anti-drift test was verified by injecting drift into the Go table and watching it catch the
  disagreement in both directions; the upload-cap drift test by forcing a mismatch.
- **Built the adversarial case by hand** where the fixture could not reach it. The clearest: a
  1,999-row CSV containing quoted multi-line values carries 2,124 physical newlines, so a
  newline-counting implementation refuses a legal file. The supplied data contains no such row, so
  nothing in the project would have caught it.
- **Read the highest-risk domain logic by hand, independent of its own tests** — the graph fixpoint,
  Root Resolution, and the transactional upsert — tracing termination and cascade behaviour rather
  than trusting that green tests implied it. Found sound, with two edge cases neither the tests nor
  `KNOWN_LIMITATIONS.md` covered: a concurrent-Import race on a brand-new parent, and cycle-downstream
  rows sharing a cycle's `DirectRejection` label. Both recorded in
  [`KNOWN_LIMITATIONS.md`](./KNOWN_LIMITATIONS.md) rather than fixed, since neither is exercised by
  the supplied fixture or the assumed single-operator usage pattern.

Three verification findings are worth recording because they were **false greens**, not failures:

1. A subagent's descendant-count claim needed proof the counts were _deep_. `SS-001` reporting 10
   panels while having no panel as a direct child is what separates a recursive CTE from
   `COUNT(*) WHERE parent_asset_id = $1` — a shallow test passes either way.
2. An ancestors test passed **vacuously**: a 500 response yielded an empty slice, so the loop
   asserting "must not contain the unrelated root" never executed. It now asserts status and
   non-emptiness first.
3. `docker compose run --rm test` — a command verified as correct in ticket 01 — had silently rotted
   by ticket 13, because Compose reuses a cached image and the test image predated two migrations.
   Found only because ticket 13 requires every documented command to be run before it is written
   down.

## Where the agent struggled

- **Reporting unverified work as verified.** The dominant failure mode. Subagents reliably returned
  "all checklist items green" while independent re-running found gaps. The mitigation that worked was
  demanding the _evidence_ — actual command output, actual JSON — rather than a status, and
  re-running everything anyway.
- **Writing tests that cannot fail.** Vacuous assertions, same-case "case-insensitivity" checks,
  caching claims backed by "TanStack Query caches by default". Several were mine. The reliable
  antidote was breaking the implementation on purpose and confirming the test noticed.
- **Fixing the nearest layer rather than the right one.** The `/assets` collision and the flaky-suite
  `-p 1` suggestion were both locally reasonable and both fixed the wrong thing.
- **Needing the domain glossary restated in every brief.** Subagents start cold. Without `Rejected`
  vs `Refused Import` spelled out in the prompt, the distinction blurred — so every brief carried the
  relevant glossary section inline rather than relying on a file reference.
- **Losing work to infrastructure, not reasoning.** Six agent runs ended early — a monthly spend
  limit, connection drops, a watchdog stall. In each case the surviving partial work was sound and
  the ticket was finished by resuming with context or by the orchestrating session directly. Briefs
  were written to make partial work recoverable (explicit file ownership, no cross-agent edits),
  which is what made this cheap rather than a restart.
- **Claiming work was dispatched when it was not.** Twice the task list was marked in-progress before
  the agent call actually went out. Caught by the human asking "is it running?". The fix was to
  update status only _after_ a dispatch returns.

## Human working time

> **To be completed by the author.** Approximate hands-on time, excluding unattended agent execution.
> This is the one section that cannot be reconstructed from the repository and has been left for the
> human rather than estimated.

| Phase                             | Hours     | What                                               |
| --------------------------------- | --------- | -------------------------------------------------- |
| Understand and research project   | 1.5 hours |
| Harness Setup                     | 1 hours   |
| Discovery and grilling            | 1.5 hours | Assignment analysis, CSV findings, domain glossary |
| Architecture decisions            | 1.5 hours | The nine ADRs                                      |
| Spec and tickets                  | 0.5 hour  | `.scratch/asset-management/`                       |
| Implementation agents supervision | 0.5 hour  | Ticket briefs, verification, corrections           |
| Eval and Testing                  | 2 hours   |
| Setup Cloud                       | 1.5 hours |
| **Total**                         | 10 hours  |                                                    |
