# Deploy flow

**Local: decided.** See [ADR-0009](../adr/0009-local-container-topology.md).
**Cloud: underway.** The intent recorded below is now being executed — see [cloud.md](./cloud.md)
for the concrete steps (Blueprint config, env vars, ordering, verification).

## What the assignment actually asks for

Reading the brief before designing anything, because it bounds this tightly:

| Source | Says |
|---|---|
| §5 | "Cloud deployment is a bonus." |
| §8 Out of scope | "Cloud deployment or Kubernetes" |
| §9 Submission | README with prerequisites and **exact** run/test commands; migrations and seed/import instructions |
| §10 Scoring | Infra **5%** — "Can deploy and run locally". Bonus **5%** — "e.g. hosting on cloud" |

The graded bar is *reproducible local startup*, not a deployed URL. Effort spent on hosting competes
with the 90% of the rubric that isn't Infra or Bonus. That is why the local path is settled first and
the cloud path waits until it works end to end.

## Settled — local

All of this is recorded in [ADR-0009](../adr/0009-local-container-topology.md); the summary here is
for orientation only.

- Three Compose services: `db` (`postgres:16-alpine`), `api` (Go), `web` (built SPA behind nginx).
- The frontend is its own service. The Go binary does **not** embed the built assets.
- Migrations run in-process at API startup; `api` waits on a `pg_isready` healthcheck.
- The database starts **empty** — `grid_assets.csv` is uploaded through the app, not seeded.
- Integration tests run against a separate `assets_test` database; `docker compose run --rm test`
  works with only Docker installed.
- Import tests **commit and truncate**; they must not roll back, or ADR-0003's deferred FK goes
  untested.

## Phase 2 — cloud, intent only

Recorded so the reasoning is not re-derived. **Nothing here is decided, and no work starts on it
until the local stack is verified working.**

| Piece | Intended | Notes |
|---|---|---|
| React SPA | **Cloudflare Pages** | Static hosting, no cold start, builds from git |
| Go API | **Render**, from the Docker image | Free tier **spins down after 15 min idle; 30–60 s cold start** |
| PostgreSQL | **Render Postgres** | Free instances **expire 30 days after creation**, then a 14-day grace period, then the data is deleted. One free database per account, 1 GB. |

**On the 30-day expiry.** It is survivable *because* this is deferred: the clock starts when the
database is created, so creating it at the end of the project puts the expiry after the review and
follow-up window rather than inside it. Creating it now would not.

**The recorded fallback trigger:** if the review window looks like it will exceed 30 days, or a
second free database is needed, move to **Neon** — its free plan does not expire (0.5 GB storage,
100 compute-hours/month, scale-to-zero after 5 minutes idle). This is the only change of substance
between the two options; everything else in the deployment is identical.

**Two consequences that do not exist in the local design and must be built if this phase happens:**

1. **CORS.** Under Compose, nginx proxies `/api` and the browser sees a single origin. Pages → Render
   are different origins, so the Go API needs allowlist-driven CORS middleware with the permitted
   origin supplied by environment variable.
2. **Build-time API base URL.** `VITE_API_BASE_URL` is `/api` under Compose and the Render URL on
   Pages. It is baked at build time, so the two builds are not interchangeable artefacts.

**Document the cold start; do not defeat it.** A keep-alive pinger every 14 minutes is the common
workaround and is not worth it — it works around the free tier's intent and adds a moving part that
fails silently. A line beside the link in the README ("hosted on a free tier; the first request after
idle takes up to a minute to wake") reads as awareness rather than a defect, and awareness is what
Documentation (5%) is actually marked on.

## Still open

- Whether any CI runs at all, and if so whether it gates the PRs described in
  [`git-flow.md`](./git-flow.md). ADR-0009's position is tests-only, if it happens.

See [cloud.md](./cloud.md) for everything phase 2 now needs: the Blueprint, the environment
variables, the deploy ordering, and the free-tier constraints (cold start, the 30-day Postgres
expiry, the Neon fallback trigger).
