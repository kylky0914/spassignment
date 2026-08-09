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
| Deploy flow | [deploy-flow.md](./docs/agents/deploy-flow.md) | Local Compose topology (decided, ADR-0009); cloud hosting phase-2 reasoning |
| Cloud deploy | [cloud.md](./docs/agents/cloud.md) | Cloudflare Pages + Render steps, env vars, deploy ordering, free-tier constraints |
| Issue tracker | [issue-tracker.md](./docs/agents/issue-tracker.md) | Issues and specs as markdown under `.scratch/<feature-slug>/` |
| Triage labels | [triage-labels.md](./docs/agents/triage-labels.md) | The five canonical triage roles, recorded as a `Status:` line |
| Domain docs | [domain.md](./docs/agents/domain.md) | Single-context — one `CONTEXT.md` and one `docs/adr/` at the repo root |

Plain markdown links, not `@` imports: a human grader reads this file on GitHub, where `@path`
renders as dead text. Links stay clickable for them and readable for you.

## Architecture conventions

Full reasoning in [`ARCHITECTURE.md`](./ARCHITECTURE.md) and [`docs/adr/`](./docs/adr/). The rules
that bind day-to-day work:

- **Backend modules have a one-directional dependency chain.** `httpapi` depends on
  `importcsv`/`importvalidate`/`store`; `importvalidate` depends on nothing but `domain`. Nothing
  depends upward. In particular: `importcsv` emits **no domain judgements**, `importvalidate` does
  **no I/O**, and `httpapi` holds **no domain logic**.
- **Hand-written SQL against `pgx/v5`.** No ORM, no generated code, no query builder.
- **Routing is the `net/http` standard library ServeMux.** Go 1.22 method+wildcard patterns cover
  every route here; no third-party router.
- **Every collection endpoint returns `{"items": [...]}`,** never a bare array.
- **Errors use one envelope** with a machine-readable code and a human-readable message.
- **Frontend: React + TypeScript via Vite.** TanStack Query holds data keyed per resource id; the
  router does routing only. **No route loaders** — see [ADR-0006](./docs/adr/0006-lazy-tree-loading.md).
- **Use the glossary.** [`CONTEXT.md`](./CONTEXT.md) terms are used exactly, in code, comments, UI
  copy and error messages — `Rejected` and `Refused Import` are different things.
- **Files stay focused:** 200–400 lines typical, 800 max. Functions under 50 lines.
- **A rule encoded twice gets a test comparing the two encodings** — not two tests that each check
  one. This exists for the permitted-parent matrix (Go vs `CHECK`) and the upload cap (Go vs
  TypeScript).

## Development commands

```bash
docker compose up -d --build     # the whole stack: db, api, web → localhost:3001
docker compose down              # stop, keep data
docker compose down -v           # stop, wipe the database
```

```bash
cd api  && go build ./... && go vet ./... && gofmt -l .
cd web  && npm install && npm run typecheck && npm run build
```

Migrations apply in-process at API startup; there is no separate migrate command. Add one as a
numbered `.up.sql`/`.down.sql` pair in `api/internal/migrations/sql/`.

## Test commands

```bash
docker compose run --rm --build test          # full Go suite, only Docker needed
```

```bash
cd api
TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/assets_test?sslmode=disable' \
  go test ./...                               # requires the stack to be running

cd web && npm run test                        # Vitest + RTL + MSW
cd e2e && npm test                            # Playwright against the full stack
```

**`--build` on the container run is not optional** — `docker compose run` reuses a cached image, so
without it you can test a stale binary against current source.

**Import tests must commit and then `TRUNCATE`, never roll back.** The composite foreign key is
`DEFERRABLE INITIALLY DEFERRED`, so its check fires at `COMMIT`; a rollback-per-test suite would pass
whether or not the deferral works. Read-path tests may roll back safely.

## Definition of done

A change is done when **all** of these hold:

1. `go build ./...`, `go vet ./...` and `gofmt -l .` are clean.
2. `npm run typecheck` and `npm run build` are clean.
3. Every suite passes: `go test ./...`, `npm run test`, and Playwright if the change touches a wired
   flow.
4. New behaviour is covered at the **outermost seam that can observe it** — assert on response
   bodies, rendered output and rows in the database, never on how a function got there.
5. A test that could pass without the feature working has been checked by making it fail on purpose.
   This applies to anti-drift tests, cache assertions and anything intermittent.
6. Commands written into documentation have been **run**, and their real output recorded.
7. Glossary terms are used exactly; no invented synonyms.
8. No hardcoded credentials, no debug statements, no commented-out code.
9. Anything deliberately not done is recorded in [`KNOWN_LIMITATIONS.md`](./KNOWN_LIMITATIONS.md)
   rather than left silent.
