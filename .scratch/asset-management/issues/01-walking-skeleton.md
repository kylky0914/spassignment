# 01 — Walking skeleton: API, database and Compose

**What to build:** a reviewer clones the repository, runs one command, and has a running API talking
to PostgreSQL with its schema already applied. A second command runs the test suite. Neither requires
anything installed beyond Docker.

There is no domain behaviour in this ticket. Its job is to make every later ticket cheap by getting
the stack, the migration pipeline and the Go test harness standing first.

**Blocked by:** None — can start immediately.

**Status:** ready-for-agent

- [ ] `docker compose up` starts `db` and `api` on a clean machine with no manual step beyond that command
- [ ] `api` waits on a `pg_isready` healthcheck before starting, so a cold volume cannot race the migration
- [ ] Migrations apply in-process when the API starts, using golang-migrate as a library rather than a CLI
- [ ] The first migration creates the `pg_trgm` extension — real work, and it proves the pipeline end to end
- [ ] PostgreSQL is pinned to `postgres:16-alpine`, matching the version ADR-0003 and the search benchmarks were verified against
- [ ] Bringing the stack down and up again is idempotent — migrations detect they have already run
- [ ] A health endpoint returns a success response once the API is ready
- [ ] `docker compose run --rm test` runs the Go suite with only Docker installed
- [ ] `go test ./...` also works for anyone with a Go toolchain, against the same database instance
- [ ] Integration tests connect to a separate `assets_test` database, never the application's
- [ ] The API image is a multi-stage build with a minimal runtime layer
- [ ] Database connection details come from environment variables, with no credentials in source

**Reference:** [ADR-0009 — three Compose services, migrations at API startup](../../../docs/adr/0009-local-container-topology.md).
