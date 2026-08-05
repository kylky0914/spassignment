# Deploy flow

**Status: not yet decided — deliberately.** Recorded here so the gap stays visible instead of being
discovered at submission time.

## What the assignment actually asks for

Reading the brief before designing anything, because it bounds this tightly:

| Source | Says |
|---|---|
| §5 | "Cloud deployment is a bonus." |
| §8 Out of scope | "Cloud deployment or Kubernetes" |
| §9 Submission | README with prerequisites and **exact** run/test commands; migrations and seed/import instructions |
| §10 Scoring | Infra **5%** — "Can deploy and run locally". Bonus **5%** — "e.g. hosting on cloud" |

The graded bar is *reproducible local startup*, not a deployed URL. Effort spent on hosting competes
with the 90% of the rubric that isn't Infra or Bonus.

## Settled

- The Go backend ships as a **Docker image**.
- The local stack comes up via **Docker Compose** — Go API + PostgreSQL + frontend.
- The target is `docker compose up` on a clean machine with no manual steps beyond what the README
  documents.
- **Cloud deployment is out of scope.** Revisit only if every graded row is already solid.

## Open

- Compose topology, and whether the Go binary serves the built frontend assets or the frontend runs
  as its own service
- Whether migrations run on container startup, as a one-shot init container, or as a documented
  separate command
- Multi-stage build layout and base image choice (`golang:x-alpine` builder → `distroless`/`alpine`
  runtime, or scratch)
- Seed/import path for `docs/take-home_assignment_kang_yang/grid_assets.csv` — is loading the sample
  CSV part of `compose up`, or a separate documented command?
- Whether any CI runs at all for a take-home, and if so whether it gates the PRs described in
  [`git-flow.md`](./git-flow.md)

## When to decide

After `to-spec`, once the stack and module boundaries are fixed. Record the outcome as an ADR in
`docs/adr/` — see [`domain.md`](./domain.md) for the ADR convention.

Do not invent any of this earlier. A Dockerfile written before the schema and module layout exist
gets rewritten.
