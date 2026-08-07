# Git flow

Two long-lived branches. **`main` is production**; `staging` is the integration branch. There is no
branch named `prod` — `main` plays that role. This is stated explicitly because "main" reads as
"default" to most people, and here it means "live".

```
feature/*  ──PR──▶  staging  ──PR──▶  main (prod)
```

## Branches

| Branch | Role | Who writes to it |
|---|---|---|
| `main` | Production. Tagged releases cut from here. | Reviewer, by merging a PR from `staging` |
| `staging` | Integration. Everything lands here first. | Reviewer, by merging a PR from a feature branch |
| `<type>/<slug>` | Short-lived work. | The author |

Feature branches are named with the same types as commits — `feat/csv-ingest`,
`fix/duplicate-asset-id`, `docs/discovery`, `chore/docker-compose`.

## Rules

1. **Never commit or push directly to `main` or `staging`.** Both hops go through a pull request.
2. **Cut feature branches from `staging`**, not from `main`. Basing on `staging` means you develop
   against what is actually integrated.
3. **feature → staging: squash merge.** One commit per feature keeps the integration branch legible.
4. **staging → main: merge commit, never squash.** Squashing here would collapse every shipped
   feature into a single opaque commit. The merge commit preserves what actually went live.
5. **A reviewer approves and merges.** The author does not self-merge, even when the reviewer is the
   same person wearing a different hat — the PR is the record.
6. **Delete the feature branch after merge.** `staging` is the only place work accumulates.

## Commit messages

```
<type>: <description>

<optional body>
```

Types: `feat`, `fix`, `refactor`, `docs`, `test`, `chore`, `perf`, `ci`.

Subject line in the imperative mood, no trailing period. The body explains *why*, not *what* — the
diff already says what.

## Before opening a PR

- The build passes.
- Tests pass and coverage meets the bar.
- No debug statements, no commented-out code, no hardcoded secrets.

The exact commands land with the stack — see *Not yet defined* in [`AGENTS.md`](../../AGENTS.md).
Until they exist, state in the PR description what you actually ran.

## For agents

**An agent writes only to a working branch. A human performs every merge.** That is the whole rule;
everything below is its consequence.

- **Never commit or push to `main` or `staging`** — not with a flag, not "just this once", not to fix
  something small. Those branches change only when a human merges a PR into them.
- **Any other branch is fair game to commit to** once asked. `<type>/<slug>` branches are where agent
  work lands.
- **Do not commit, push, or open PRs unless explicitly asked.** Prepare the branch and stop.
- **Never merge a PR**, and never merge one branch into another to "catch up" without being asked.
  Both are the human's call.

### A branch cut from `staging` does not contain unmerged work

This has already bitten once. A feature branch cut from `staging` contains what `staging` contains —
which excludes anything still sitting in an open PR, however finished it looks locally. Cutting
`docs/spec-preparation` from `staging` while the architecture-decisions PR was still open produced a
branch with no `CONTEXT.md` and no `docs/adr/`, and a spec written there would have cited files that
were not present.

**Before starting work that builds on a previous branch, check that what you depend on is actually
present** — `ls` the files, don't assume. If it is missing, say so and ask; the fix is either the
human merging the parent PR or stacking this branch on the parent, and both are their decision, not
yours.

## Enforcement

These rules are enforced mechanically by a `PreToolUse` hook, not left to good intentions:
[`.claude/hooks/block-protected-branch-writes.sh`](../../.claude/hooks/block-protected-branch-writes.sh),
wired up in [`.claude/settings.json`](../../.claude/settings.json).

It blocks:

- `git commit`, `git merge`, `git rebase`, `git push` while HEAD is on `main` or `staging`
- any `git push` naming `main` or `staging`
- force pushes (`--force`, `-f`) on any branch
- `git reset --hard`, `git clean -f`, `git branch -D`, `git checkout .`, `git restore .`

It **fails open** — if the JSON payload can't be parsed, the command is allowed. A guard that wedges
the session is worse than no guard. It is a fast local check, not a security boundary.

It matches against the **whole command string**, so a compound command is blocked wholesale —
`ls && git branch -D old` is rejected in full, not just the `git` half. That is deliberate: splitting
shell commands into segments to judge them individually is exactly the kind of cleverness that
creates bypasses. If a blocked pattern appears anywhere in the string, run the safe part as its own
command.

> **The real backstop is GitHub branch protection, which is not yet configured.** The remote
> (`kylky0914/spassignment`) is currently empty. Once `main` and `staging` are pushed, enable
> "Require a pull request before merging" with at least one approval on both, and the rules above
> stop depending on a local hook that only runs inside Claude Code.
