# web

React + TypeScript SPA, built by Vite, served by nginx in Compose. See
[`docs/adr/0009-local-container-topology.md`](../docs/adr/0009-local-container-topology.md)
for why this is a separate service rather than assets embedded in the Go binary.

## Commands

```bash
npm install              # install dependencies
npm run dev               # Vite dev server on :5173, proxies /api to localhost:8080
npm run typecheck         # tsc -b --noEmit (project references; bare `tsc --noEmit` is a no-op here)
npm run build              # typecheck + production build to dist/
npm run test                # Vitest + React Testing Library + MSW, one-shot
npm run test:watch          # Vitest in watch mode
```

Under `docker compose up`, this service is built by [`Dockerfile`](./Dockerfile) (`node:alpine`
build stage -> `nginx:alpine` runtime) and served on the port mapped to `web` in the root
`docker-compose.yml`. [`nginx.conf`](./nginx.conf) proxies `/api/*` to the `api` service and falls
back to `index.html` for any other path, so client-side routes survive a direct hit.

The API base URL is build-time configuration (`VITE_API_BASE_URL`, defaulting to `/api`), not
hard-coded — see [`docs/agents/deploy-flow.md`](../docs/agents/deploy-flow.md) for the cloud-phase
override.

## Testing

- **Component tests** (`src/**/*.test.tsx`): Vitest + React Testing Library + MSW. MSW handlers live
  in [`src/mocks/handlers.ts`](./src/mocks/handlers.ts); the Node server for tests is
  [`src/mocks/server.ts`](./src/mocks/server.ts), wired up in
  [`src/test/setup.ts`](./src/test/setup.ts). `src/test/test-utils.tsx` exports
  `renderWithProviders`, which wraps a component in `QueryClientProvider` + `MemoryRouter` the same
  way `main.tsx` does in production.
- **End-to-end tests**: Playwright, in the sibling [`../e2e`](../e2e) package — runs against the full
  Compose stack (not Vitest/JSDOM). Bring the stack up first (`docker compose up -d` from the repo
  root), then from `e2e/`: `npm install`, `npx playwright install --with-deps chromium` (first run
  only), `npm test`. `e2e/global-setup.ts` truncates the `assets` table before the run so runs do not
  contaminate each other.

## Conventions for later tickets

- **API client**: `src/api/client.ts` exports `apiFetch<T>(path, init)`, a thin fetch wrapper that
  prefixes `VITE_API_BASE_URL` and throws `ApiError` on non-2xx responses. Add new endpoint modules
  (`src/api/assets.ts`, etc.) alongside `src/api/health.ts` following the same shape.
- **Query keys**: `src/api/queryKeys.ts` centralises the TanStack Query key convention — an array
  starting with the resource name, namespaced per resource (`queryKeys.assets.roots()`,
  `.children(id)`, `.ancestors(id)`, `.search(q)`). Add fetch functions and hooks; the key shapes
  already exist so an import invalidation call is one `invalidateQueries({ queryKey:
  queryKeys.assets.all })` away.
- **Routing**: React Router, wired at the root in `main.tsx` via `BrowserRouter`. Router does routing
  only — no loaders, per `docs/adr/0006-lazy-tree-loading.md`. Data lives in TanStack Query.
