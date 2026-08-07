# Three Compose services, and migrations run at API startup

Local setup is `docker compose up` and nothing else: three services — `db` (PostgreSQL), `api` (Go),
`web` (the built React SPA behind nginx) — with the schema applying itself when the API starts.

§5 asks for "clear containerized local setup, run and test instructions" and §10 scores Infra at 5%
on "can deploy and run locally". The bar being graded is **reproducible startup on a clean machine**,
so every decision below is settled by asking which option removes a manual step rather than which is
most flexible.

## The decisions

**The frontend is its own service, not assets embedded in the Go binary.** Embedding via `embed.FS`
is genuinely fewer moving parts — one image, one port, no proxy — but it couples the two builds: the
API image cannot be built without first running the frontend toolchain, so a backend-only change
rebuilds Vite. A separate service also makes §5's "communicates only with your backend API" a
boundary visible in the Compose file rather than a claim in a README. nginx serves the SPA with a
`try_files` fallback and proxies `/api` to the `api` service, which keeps the browser on one origin.

**Migrations run in-process when the API starts**, using golang-migrate as a library rather than a
CLI. A documented `make migrate` step would be the one manual step §5 asks us to eliminate. This is a
single-instance application, and golang-migrate takes an advisory lock regardless. It is a poor
pattern under rolling deploys with multiple replicas — `KNOWN_LIMITATIONS.md`.

**The API waits on a healthcheck, not on a sleep.** `pg_isready` on `db` plus
`depends_on: condition: service_healthy` on `api`. Without it the migration races PostgreSQL's first
boot and `compose up` fails intermittently on exactly the clean machine Infra is scored on.

**PostgreSQL is pinned to `postgres:16-alpine`.** [ADR-0003](0003-hierarchy-rules-enforced-in-the-schema.md)'s
deferred-FK behaviour and the search benchmarks in `docs/research/postgres-hierarchy.md` §4.3 were
both verified against **16.14**. Pin the version that was actually tested, not the newest available.
`WITH RECURSIVE ... CYCLE` needs ≥ 14, so there is headroom.

**The database starts empty. `grid_assets.csv` is not seeded by `compose up`.** The upload workflow
is §4.1 and the largest single share of the assessment; auto-loading the fixture bypasses the first
thing a reviewer wants to watch work. A documented `curl` one-liner against `POST /api/imports` is
offered as a shortcut, not as the default path.

## Integration tests

Tests run against a **separate `assets_test` database on the same PostgreSQL instance**, not against
a container spun up from inside the test process. `testcontainers-go` is the better default when
tests must run with no Compose file at all; here Compose is already the specified mechanism, so
reusing it is one less thing for a reviewer to install or reason about.

A `test` service in the Compose file runs `go test ./...` inside a container, so
`docker compose run --rm test` works with **only Docker installed**. Running `go test ./...` directly
against the same database also works for anyone with a Go toolchain. §5 asks for containerized *test*
instructions, not just run instructions.

**Tests must commit and then `TRUNCATE` — not wrap each test in a transaction and roll back.** This
is the non-obvious one, and getting it wrong would quietly void the most important guarantee in the
schema:

> [ADR-0003](0003-hierarchy-rules-enforced-in-the-schema.md)'s composite foreign key is
> `DEFERRABLE INITIALLY DEFERRED`, so its check fires at `COMMIT`. **A test that never commits never
> exercises it.** The fixture's forward reference — `PNL-T01` at line 85, appearing before its parent
> — would pass a rollback-per-test suite whether or not the deferral actually works, and so would a
> parent that never arrives at all, which is supposed to fail.

Rollback-per-test remains fine for read-path tests. It is specifically the import tests that must
reach `COMMIT`.

## Consequences

- **Two Dockerfiles, both multi-stage.** `golang:alpine` → minimal runtime for the API;
  `node:alpine` → `nginx:alpine` for the web service.
- **`docker compose up` is the whole contract.** If it needs a second command to produce a working
  app, this ADR has been violated.
- **Cloud deployment is deliberately not covered here.** It is a separate phase with its own
  consequences (CORS, build-time API base URL) — see [`docs/agents/deploy-flow.md`](../agents/deploy-flow.md).
- **CI, if it happens, runs tests only.** §10 allocates it nothing. It is worth a green check on the
  PRs `docs/agents/git-flow.md` mandates and no more than that.
