# AGENTS.md

Instructions for AI agents working in this repo.

## Harness

Two skill sets are installed, with a strict division of labour. **Do not mix them.**

### Process — mattpocock, vendored at `.claude/skills/`

All workflow, planning, and review process comes from here. The pipeline:

```
/grill-with-docs  →  /to-spec  →  /to-tickets  →  /implement (per ticket)
```

`/implement` drives `/tdd` internally for each red-green slice, then closes out with `/code-review`. Supporting skills: `/diagnosing-bugs` for hard bugs, `/prototype` for design questions that need runnable code, `/research` for primary-source investigation, `/domain-modeling` for the glossary and ADRs.

Keep `/grill-with-docs` → `/to-spec` → `/to-tickets` in one unbroken context window. Start each `/implement` fresh from its ticket.

When a session fills up before `/to-tickets`, use `/handoff` to compact it to a file and continue in a fresh session — don't push on a degraded context.

All 20 are vendored from the `mattpocock-skills` plugin (engineering + productivity sets), so the full pipeline travels with the clone.

### Stack guidance — ECC, vendored at `.claude/skills/`

Language, framework, and database patterns only. Consult these while writing code; they do not define process.

These nine are **vendored into this repo** so they travel with the clone — anyone running an agent here gets the same guidance. They are third-party content extracted from the [`ecc-universal`](https://www.npmjs.com/package/ecc-universal) package, not authored for this project.

| Skill | Scope |
|---|---|
| `golang-patterns` | idiomatic Go |
| `golang-testing` | table-driven tests, subtests, benchmarks, coverage |
| `react-patterns` | React 18/19 hooks discipline, Suspense, error boundaries |
| `react-testing` | React Testing Library, Vitest/Jest, MSW |
| `frontend-patterns` | React state management, performance, UI |
| `postgres-patterns` | schema design, indexing, query optimization |
| `database-migrations` | schema/data migrations, rollbacks |
| `api-design` | REST resource naming, status codes, errors, pagination |
| `coding-standards` | naming, readability, immutability |

Nothing else from ECC is vendored. `backend-patterns` was deliberately **removed** — it is Node/Express/Next.js-oriented and its advice does not transfer to a Go backend. Use `golang-patterns` + `api-design` for backend work.

All skills this project uses live in `.claude/skills/` — 9 stack skills from ECC, 20 process skills from mattpocock, 29 total. Nothing this project depends on is installed only outside the repo.

### ECC rules: standards apply, agent delegation does not

`~/.claude/rules/ecc/common/` loads globally every session. Treat it as follows:

- **Applies** — `coding-style.md`, `testing.md`, `security.md`, `git-workflow.md`, and the review checklists in `code-review.md`. These are prose standards.
- **Does not apply** — the agent-delegation instructions in `agents.md`, `development-workflow.md`, and `performance.md`. They name agents (`planner`, `tdd-guide`, `code-reviewer`, `security-reviewer`, `go-reviewer`, …) that are **not installed**; `~/.claude/agents/` does not exist. Process comes from the mattpocock pipeline above instead.
- **Does not apply** — `hooks.md`. No ECC hook runtime is installed.

Do not spawn subagents unless explicitly asked.

## Agent skills

### Issue tracker

Issues and specs live as markdown files under `.scratch/<feature-slug>/` in this repo. See `docs/agents/issue-tracker.md`.

### Triage labels

The five canonical triage roles, each label string equal to its name, recorded as a `Status:` line in each issue file. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context — one `CONTEXT.md` and one `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Not yet defined

The assignment (§7) requires this file to carry architecture conventions, development commands, test commands, constraints, and a definition of done. Those depend on stack and structure decisions that have not been made yet — they land after `/to-spec`. Do not invent them before then.
