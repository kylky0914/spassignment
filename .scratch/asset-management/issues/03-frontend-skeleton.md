# 03 — Frontend skeleton: SPA, web service and test harnesses

**What to build:** `docker compose up` now serves a React application in the browser that can reach
the API on the same origin. Both frontend test harnesses exist and run, so no later ticket pays the
cost of setting them up.

As with 01, there is no domain behaviour here — just the third service and the two seams that test
it.

**Blocked by:** 01 — Walking skeleton.

**Status:** ready-for-agent

- [ ] A React + TypeScript application built by Vite, served by nginx as a third Compose service
- [ ] nginx serves the single-page application with a `try_files` fallback so client-side routes survive a direct hit
- [ ] nginx proxies API requests to the API service, so the browser sees one origin and needs no CORS locally
- [ ] The API base URL is build-time configuration rather than hard-coded, since the deployed path will differ
- [ ] `docker compose up` serves the application and the API together with no extra step
- [ ] A component test harness — Vitest, React Testing Library and MSW — with one smoke test that renders the application and asserts on mocked network data
- [ ] A Playwright harness that runs against the full Compose stack, with one smoke test that loads the application in a real browser
- [ ] The Playwright run resets the database beforehand, so runs do not contaminate each other
- [ ] Both test commands are documented and runnable

**Reference:** [ADR-0009 — three Compose services](../../../docs/adr/0009-local-container-topology.md).
The frontend is its own service rather than assets embedded in the Go binary; that ADR explains why.
