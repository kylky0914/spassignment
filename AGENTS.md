# AGENTS.md

Instructions for AI agents working in this repo.

Smart Grid & Asset Management — ingests master asset CSVs, validates them, persists accepted records
to PostgreSQL, and lets users explore and search the resulting substation/equipment hierarchy.
Assignment brief: [`docs/take-home_assignment_kang_yang/ASSIGNMENT.md`](./docs/take-home_assignment_kang_yang/ASSIGNMENT.md).

## Hard rules

These are stated here rather than in a linked file because they must be in context **every** session,
not fetched on demand.

1. **Never commit or push directly to `main` or `staging`.** `main` is production. Cut feature
   branches from `staging`; both hops merge via PR, and a reviewer performs the merge.
   A `PreToolUse` hook enforces this — see [git-flow.md](./docs/agents/git-flow.md).
2. **Do not commit, push, or open PRs unless explicitly asked.** Prepare the branch and stop. Never
   merge a PR.
3. **Do not spawn subagents unless explicitly asked.** No agents are installed and none are expected.
4. **Do not mix the two skill sets.** Process comes from the mattpocock plugin; stack patterns come
   from the vendored ECC skills. Never the reverse — see [harness.md](./docs/agents/harness.md).
5. **Do not invent conventions that aren't decided yet.** See *Not yet defined* below. An invented
   convention is worse than a missing one, because it looks settled.

## Conventions

Detail lives in one file per topic under [`docs/agents/`](./docs/agents/). Read the one you need.

| Topic | File | Covers |
|---|---|---|
| Harness | [harness.md](./docs/agents/harness.md) | The two skill sets, the `to-spec` → `to-tickets` → `implement` pipeline, context hygiene, which ECC rules apply |
| Git flow | [git-flow.md](./docs/agents/git-flow.md) | Branch model, PR rules, merge strategy per hop, commit format, the enforcement hook |
| Deploy flow | [deploy-flow.md](./docs/agents/deploy-flow.md) | Local Compose topology (decided, ADR-0009); cloud hosting recorded as phase-2 intent only |
| Issue tracker | [issue-tracker.md](./docs/agents/issue-tracker.md) | Issues and specs as markdown under `.scratch/<feature-slug>/` |
| Triage labels | [triage-labels.md](./docs/agents/triage-labels.md) | The five canonical triage roles, recorded as a `Status:` line |
| Domain docs | [domain.md](./docs/agents/domain.md) | Single-context — one `CONTEXT.md` and one `docs/adr/` at the repo root |

Plain markdown links, not `@` imports: a human grader reads this file on GitHub, where `@path`
renders as dead text. Links stay clickable for them and readable for you.

## Not yet defined

The assignment (§7) requires this file to carry architecture conventions, development commands, test
commands, constraints, and a definition of done.

| Required by §7 | Status |
|---|---|
| Constraints | **Partly done** — git flow and the hard rules above |
| Architecture conventions | Not yet — depends on stack and module decisions |
| Development commands | Not yet — no `go.mod` or `package.json` exists |
| Test commands | Not yet — test framework unchosen |
| Definition of done | Not yet |

These land after `to-spec`. **Do not invent them before then.**
