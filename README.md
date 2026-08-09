# Smart Grid & Asset Management

Ingests master asset CSVs, validates them, persists accepted records to PostgreSQL, and lets users
explore and search the resulting substation/equipment hierarchy.

Go API · React + TypeScript SPA · PostgreSQL 16 · Docker Compose

---

## Live demo

**<https://spassignment.pages.dev>**

Hosted on Cloudflare Pages (frontend) and Render's free tier (API + PostgreSQL) — see
[`docs/agents/cloud.md`](./docs/agents/cloud.md) for the deploy steps.

The Render free tier spins the API down after 1 minutes idle, so **the first request after a
period of inactivity can take 30–60 seconds to wake up.** This is expected, not a bug — the app
shows it on screen ("API status: checking…", with an explanatory note) rather than looking broken.
Give it a moment and reload if the Import page seems stuck on "checking…".

---

## Prerequisites

**Docker** is the only hard requirement. `docker compose up` builds and runs everything; nothing else
needs installing to run the application or its backend test suite.

Verified against Docker 29.5.3 / Compose v5.1.4.

Optional, only if you want to run suites outside containers:

| Tool | Version used        |
| ---- | ------------------- |
| Go   | 1.26.2              |
| Node | 25.2.1 (npm 11.6.2) |

**Ports used:** `3001` (web), `8080` (API), `5432` (PostgreSQL). Free them or edit
`docker-compose.yml` before starting.

---

## Run it

```bash
docker compose up -d --build
```

That is the whole contract. It starts three services — `db`, `api`, `web` — applies the database
migrations in-process as the API boots, and serves the application at:

**<http://localhost:3001>**

There is no separate migration step and no `.env` to write. The API waits on a `pg_isready`
healthcheck, so a cold volume cannot race the first migration.

Check it is up:

```bash
curl -s localhost:8080/api/health
# {"status":"ok"}
```

Stop it, keeping the data:

```bash
docker compose down
```

Stop it and wipe the database:

```bash
docker compose down -v
```

### The database starts empty, on purpose

`grid_assets.csv` is **not** seeded by `docker compose up`. Uploading it is the workflow this
application exists for, and auto-loading it would bypass the first thing worth watching work. Open
<http://localhost:3001>, choose `docs/take-home_assignment_kang_yang/grid_assets.csv`, and upload it.

If you would rather skip the browser:

```bash
curl -s -X POST localhost:8080/api/imports \
  -F "file=@docs/take-home_assignment_kang_yang/grid_assets.csv"
```

Either way, the supplied file produces:

```
total=222  imported=203 (inserted=203, updated=0, unchanged=0)
           rejected=19  (direct=18, cascade=1)   committed=true
```

Then open <http://localhost:3001/assets> to explore what landed.

### Migrations

Applied automatically, in-process, when the API starts — golang-migrate used as a library rather
than a CLI, over SQL files embedded in the binary (`api/internal/migrations/sql/`). Re-running
`docker compose up` is idempotent; already-applied migrations are detected and skipped.

To add one, drop a numbered pair (`000003_*.up.sql` / `.down.sql`) into that directory. It ships in
the binary, so no volume mount or extra step is involved.

---

## Test it

### Everything, with only Docker installed

```bash
docker compose run --rm --build test
```

Runs the full Go suite — unit, schema and HTTP-integration — against a separate `assets_test`
database, never the application's own.

> **Use `--build`.** `docker compose run` reuses a cached image by default, so without it you can
> silently test a stale binary. This was found the honest way: the command was correct when ticket 01
> wrote it down, and had quietly rotted by the time a later migration existed.

### With a local toolchain

The stack must be running (`docker compose up -d`) so the database is reachable.

```bash
# Go — unit + integration
cd api
TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/assets_test?sslmode=disable' \
  go test ./...
```

```bash
# Frontend — Vitest + React Testing Library + MSW
cd web
npm install
npm run typecheck
npm run test
```

```bash
# End-to-end — Playwright against the full Compose stack
cd e2e
npm install
npx playwright install --with-deps chromium
npm test
```

Playwright truncates the `assets` table and loads the supplied fixture once before the run, so runs
do not contaminate each other and the tests do not depend on prior state. The stack must be running.

`TEST_DATABASE_URL` is optional for the Go suite: without it the integration tests **skip** with a
clear message rather than failing, so `go test ./...` still passes on a machine with no database.

---

## What it does

**Upload.** Choose a CSV and upload it. Every row is validated before anything is written, then the
accepted rows are committed in a single transaction. The response reports each row's fate — Inserted,
Updated, Unchanged or Rejected — with every Rejection carrying its original CSV line number, its
`asset_id` where one exists, the raw row as submitted, and a message naming the rule it broke.

Rejections are split into **Direct** (broke a rule on its own terms) and **Cascade** (only invalid
because an ancestor was rejected), so the count reflects how many rows actually need fixing rather
than how many symptoms exist.

**Explore.** The stored hierarchy renders as a lazily-loaded tree: Substations first, children
fetched when a node is expanded. Selecting an Asset shows its full details, its immediate children
grouped by Asset Type, and counts of every descendant beneath it by type. Search matches Asset ID or
Asset Name, case-insensitively, exactly or partially, with an optional type filter. Selecting a
result navigates to `/assets/{assetId}`, expands the tree to reveal its ancestors and highlights it —
so a refresh or a pasted link restores the same view.

### Validity depends on the database, not just the file

A parent reference resolves against the rows accepted from this file **plus what is already stored**.
So the same file can behave differently on a second Import: a row rejected the first time because its
parent was missing will pass once that parent exists.

The 203/19 figures above are for a **first Import into an empty database**, which is what
`docs/csv-findings.md` computes. Re-uploading the same file into the populated database reports 203
**Unchanged** rather than 203 Inserted — nothing changed, and the response says so rather than
claiming hundreds of updates that did not happen.

This matters more than it first looks: the 2,000-row upload cap makes multi-file loading the normal
path rather than a curiosity.

---

## API

```
POST /api/imports                  multipart CSV upload
GET  /api/assets/roots
GET  /api/assets/{id}
GET  /api/assets/{id}/children
GET  /api/assets/{id}/ancestors
GET  /api/assets/search?q=&type=
GET  /api/health
```

Every collection returns `{ "items": [...] }` rather than a bare array, so adding pagination later is
additive rather than breaking. Errors use one envelope with a machine-readable code and a
human-readable message: `400` malformed, `404` unknown Asset, `413` Refused Import.

---

## Documentation

| File                                             | What it covers                                           |
| ------------------------------------------------ | -------------------------------------------------------- |
| [`ARCHITECTURE.md`](./ARCHITECTURE.md)           | Design and trade-offs, including measured search timings |
| [`KNOWN_LIMITATIONS.md`](./KNOWN_LIMITATIONS.md) | What is deliberately not built, and what gives out first |
| [`AI_JOURNAL.md`](./AI_JOURNAL.md)               | How the agentic workflow was run                         |
| [`AGENTS.md`](./AGENTS.md)                       | Repository conventions and definition of done            |
| [`CONTEXT.md`](./CONTEXT.md)                     | Domain glossary — the vocabulary the code uses           |
| [`docs/adr/`](./docs/adr/)                       | Nine architecture decisions with their reasoning         |
| [`docs/csv-findings.md`](./docs/csv-findings.md) | Analysis of the supplied fixture, derived independently  |
