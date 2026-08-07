# Harness

Two skill sets are in play, with a strict division of labour. **Do not mix them.** Process comes from
one, stack patterns from the other.

## Process — mattpocock, from the user-level plugin

All workflow, planning, and review process comes from here. The pipeline:

```
grill-with-docs  →  to-spec  →  to-tickets  →  implement (per ticket)
```

`implement` drives `tdd` internally for each red-green slice, then closes out with `code-review`.

Supporting skills:

| Skill | Use for |
|---|---|
| `diagnosing-bugs` | hard bugs and performance regressions |
| `prototype` | design questions that need runnable code to answer |
| `research` | primary-source investigation, captured as a repo file |
| `domain-modeling` | the glossary and ADRs |
| `ask-matt` | routing, when you can't remember which skill fits |

### Context hygiene

Keep `grill-with-docs` → `to-spec` → `to-tickets` in **one unbroken context window** — the grilling,
spec, and tickets need to build on the same thinking. Start each `implement` fresh from its ticket.

When a session fills up before `to-tickets`, use `handoff` to compact it to a file and continue in a
fresh session. Don't push on a degraded context.

### These are not vendored

They come from the `mattpocock-skills` plugin installed at **user scope**, so they are namespaced —
invoke them as `/mattpocock-skills:to-spec`, not `/to-spec`.

**Anyone cloning this repo needs that plugin installed to get the pipeline.** The repo does not carry
it. This was a deliberate trade: the plugin is shared across projects and stays on its own release
cadence, so vendoring it would have pinned a stale copy.

## Stack guidance — ECC, vendored at `.claude/skills/`

Language, framework, and database patterns only. Consult these while writing code; **they do not
define process.**

| Skill | Scope |
|---|---|
| `golang-patterns` | idiomatic Go |
| `golang-testing` | table-driven tests, subtests, benchmarks, coverage |
| `react-patterns` | React 18/19 hooks discipline, Suspense, error boundaries |
| `react-testing` | React Testing Library, Vitest/Jest, MSW |
| `frontend-patterns` | React state management, performance, UI |
| `frontend-design-direction` | Visual judgment — hierarchy, typography, palette, motion, and what not to do |
| `postgres-patterns` | schema design, indexing, query optimization |
| `database-migrations` | schema/data migrations, rollbacks |
| `api-design` | REST resource naming, status codes, errors, pagination |
| `coding-standards` | naming, readability, immutability |

These are third-party content, not authored for this project. The first nine were extracted from the
[`ecc-universal`](https://www.npmjs.com/package/ecc-universal) package.
`frontend-design-direction` came later and by a different route — it carries `origin: community` and
its own header records it as an ECC salvage of a stale community PR, so it is ECC content but not
part of that same extraction.

`.claude/skills/` holds these ten and nothing else. Unlike the process skills, **ECC ships no
plugin**, so vendoring is the only way they travel with the clone — that is why they stay in-repo
while the mattpocock set does not.

`frontend-design-direction` earns its place by pointing *away* from decoration. §8 puts pixel-perfect
visual design out of scope and §4.3 ranks aesthetics **last**, behind correctness and readability, so
the value here is its restraint — "a SaaS operations tool should usually be dense, quiet, and
scannable", plus an anti-pattern list naming the generated-looking defaults to avoid (purple
gradients, cards inside cards, oversized hero text, marketing sections hiding the actual workflow).
Use it for layout and hierarchy judgment on the asset explorer, **not** as licence to spend time on
polish the brief has explicitly deprioritised.

The canonical Anthropic `frontend-design` skill is deliberately **not** vendored. It is the fuller
treatment and available from `anthropics/skills` if wanted; this one is a single 8 KB file, which is
the right weight for a UI the brief asks to be functional rather than beautiful.

`backend-patterns` was deliberately **removed**: it is Node/Express/Next.js-oriented and its advice
does not transfer to a Go backend. Use `golang-patterns` + `api-design` for backend work.

## ECC rules: standards apply, agent delegation does not

`~/.claude/rules/ecc/common/` loads globally every session. It is **not part of this repo** — a
grader cloning this project will not have it, which is why the conventions that matter are restated
in `docs/agents/`.

- **Applies** — `coding-style.md`, `testing.md`, `security.md`, and the review checklists in
  `code-review.md`. These are prose standards.
- **Superseded** — `git-workflow.md`. [`git-flow.md`](./git-flow.md) is authoritative for this repo.
- **Does not apply** — the agent-delegation instructions in `agents.md`, `development-workflow.md`,
  and `performance.md`. They name agents (`planner`, `tdd-guide`, `code-reviewer`,
  `security-reviewer`, `go-reviewer`, …) that are **not installed**; `~/.claude/agents/` does not
  exist. Process comes from the mattpocock pipeline above instead.
- **Does not apply** — `hooks.md`. No ECC hook runtime is installed. The only hook in this repo is
  the git guard described in [`git-flow.md`](./git-flow.md).
