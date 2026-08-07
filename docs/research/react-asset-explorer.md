# React + TypeScript frontend for the asset explorer — research notes

Scope: the frontend only (React + TypeScript SPA talking to a Go backend). This is
**research to support a decision, not the decision itself** — no application code was written
for this task, and no library/framework choice below is final. Every claim is sourced against
official documentation, with URLs and versions as observed on the date of this research.

Context assumed from the brief (`docs/take-home_assignment_kang_yang/ASSIGNMENT.md`):
~220 assets, max depth 3 (`SUBSTATION → TRANSFORMER|LV_BOARD|SWITCHBOARD → SWITCHBOARD_PANEL`),
priority order **correctness → readability → optimisation**, pixel-perfect design explicitly
out of scope, and a plausible backend endpoint shape including
`GET /api/assets/{assetId}/ancestors` (§6 of the brief lists this as an example, not a
guarantee — see [Open questions](#open-questions-for-the-human)).

---

## Recommended stack — a proposal, not a decision

| Area | Proposal | One-line rationale |
|---|---|---|
| Routing | **React Router v7** (Data Mode, `createBrowserRouter`) — or v8.3.0 if the team wants latest | Loaders + typed params cover everything this app needs; TanStack Router's extra type-inference power isn't worth its newer, smaller ecosystem for ~5–6 routes |
| Tree expansion state | **Derive from the ancestors API, not the URL** | The backend already resolves the ancestor chain (`GET /assets/{id}/ancestors`); re-encoding that in a query string is a second source of truth for the same fact |
| Tree rendering | **Hand-rolled recursive component**, `react-complex-tree` as the fallback if APG compliance by hand is too costly to review | 220 nodes / depth 3 doesn't need virtualisation or drag-and-drop; a plain component is the most readable option and keeps the dependency surface small |
| Data fetching | **Router loaders**, TanStack Query only if background revalidation after CSV import turns out to be worth the extra concept | Loaders already solve loading state, error state, and re-run-on-navigation; TanStack Query adds a second caching model on top |
| File upload | **`fetch` for the request, plain client checks for pre-validation**; reach for `XMLHttpRequest` only if a progress bar is a real requirement | `fetch` cannot report upload progress — that's the one thing it can't do — but for a CSV of ~220 rows a progress bar is unlikely to be needed |
| Testing | **Vitest + React Testing Library + MSW** | This is the documented, current combination for Vite projects; no Jest translation layer needed |
| Build tooling | **Vite `react-ts` template**, `server.proxy` for `/api` in dev, `server.host` under Compose | Standard, minimal-config path; the only wrinkle is host binding inside a container |

---

## 1. Routing — React Router vs TanStack Router

### React Router (`react-router`, npm `dist-tags.latest` = **8.3.0**; the v7 line is still maintained at **7.18.2**)

React Router v8 shipped 2026-06-17 as what its own team calls a "boring major release": nearly
every v8 change was already available as an opt-in "future flag" in v7, so v8 mostly just
flips those flags on by default (middleware, Vite env API, split route modules), moves to
ESM-only, and raises the floor to Node 22+ / React 19+ / Vite 7+.
[React Router v8 announcement](https://x.com/ReactRouter/status/2067346871962493172),
[Updating from v7](https://reactrouter.com/upgrading/v7). Practically: everything below that's
true of "v7's data APIs" is true of v8 too, so the choice is really "pin to the well-documented
7.18.2 line" vs "start on 8.3.0" — not a difference in API shape.

React Router ships **three modes** — Framework, Data, Declarative
([reactrouter.com/home](https://reactrouter.com/home)):

- **Declarative Mode** (`<Routes>`/`<Route>`) has no loaders — not relevant here.
- **Data Mode** (`createBrowserRouter` + `RouterProvider`) — routes as plain objects, each with
  an optional `loader`.
- **Framework Mode** — file-based routing conventions, a Vite plugin, and **typegen**
  (`+types/<route>` modules) that generate exact TypeScript types for `params` and
  `loaderData` from your route file structure
  ([Route Module docs](https://reactrouter.com/start/framework/route-module)).

Framework Mode typed params/loader data:

```tsx
// app/routes/asset.$assetId.tsx
import type { Route } from "./+types/asset.$assetId";

export async function loader({ params }: Route.LoaderArgs) {
  // params.assetId: string — generated from the file name asset.$assetId.tsx
  const asset = await getAsset(params.assetId);
  return asset;
}

export default function AssetRoute({ loaderData }: Route.ComponentProps) {
  // loaderData is typed as the loader's return type, no casting
  return <AssetDetail asset={loaderData} />;
}
```

Data Mode typed params/loader data — **no typegen**, so params come through as
`Record<string, string | undefined>` via `LoaderFunctionArgs`, and `useLoaderData()` is
untyped unless you annotate it yourself:

```tsx
import { createBrowserRouter, useLoaderData } from "react-router";
import type { LoaderFunctionArgs } from "react-router";

async function assetLoader({ params }: LoaderFunctionArgs) {
  return getAsset(params.assetId!); // no compile-time guarantee assetId exists
}

createBrowserRouter([
  { path: "/assets/:assetId", loader: assetLoader, Component: AssetRoute },
]);

function AssetRoute() {
  const asset = useLoaderData() as Asset; // manual cast
  return <AssetDetail asset={asset} />;
}
```

Sources: [Route Module](https://reactrouter.com/start/framework/route-module),
[Data Loading](https://reactrouter.com/start/framework/data-loading),
[reactrouter.com/home](https://reactrouter.com/home).

**Cold-load restoration**: a `loader` (Framework Mode, SSR) or `clientLoader` (SPA mode, no
server) runs and resolves *before* the route component mounts. On a hard refresh of
`/assets/PNL-042`, the loader receives `params.assetId = "PNL-042"` straight from the URL and
can fetch everything needed (asset + ancestors) before first paint — no separate "rehydrate
from URL" step is needed beyond "the loader runs with the URL's params." This is the standard
mechanism, not a workaround.

**SPA mode matters here.** This app has no Node server — it's a pure client SPA hitting a Go
API. React Router's Framework Mode supports that via `ssr: false`
([How to: SPA mode](https://reactrouter.com/how-to/spa)), but with a real constraint: only the
**root** route may use a build-time `loader`; every other route (i.e. the asset route) must use
`clientLoader` instead. That's a small but real piece of ceremony (a `react-router.config.ts`,
a `HydrateFallback` in the root route) that Data Mode doesn't require at all — Data Mode is
just `createBrowserRouter([...])` rendered into `index.html` the normal Vite way, no SSR
concept to opt out of. **For a pure client SPA with ~5–6 routes, Data Mode is plausibly the
better fit — Framework Mode's file conventions and typegen buy real type safety, but they're
solving a problem (multi-route codegen, SSR toggling) this app barely has.**

### TanStack Router (`@tanstack/react-router`, latest = **1.170.19** — still a v1 line, no v2 yet)

Loaders read params directly, with **no code generation**:

```tsx
export const Route = createFileRoute("/assets/$assetId")({
  loader: ({ params }) => getAsset(params.assetId), // params.assetId inferred as string
});

function AssetRoute() {
  const asset = Route.useLoaderData(); // fully typed from the loader's return
}
```

Type safety comes from TypeScript inference over the route tree plus a module-augmentation
`Register` interface, not `.d.ts` codegen:
[Type Safety guide](https://tanstack.com/router/latest/docs/guide/type-safety),
[Data Loading guide](https://tanstack.com/router/latest/docs/guide/data-loading),
[Path Params guide](https://tanstack.com/router/latest/docs/guide/path-params).

TanStack Router also ships a built-in stale-while-revalidate cache on top of loaders
(`staleTime`, `gcTime`, `staleReloadMode`) — genuinely more capable out of the box than React
Router's loaders, which re-run on every navigation with no cache by default.

**Cold-load behaviour** is the same shape as React Router: on initial load the router matches
the route, parses `$assetId` from the URL, and runs the loader before rendering — so refresh
restores state the same way, via "loader keyed on URL param," not via a special mechanism.

### Verdict signal (not a decision)

TanStack Router's type inference is strictly better (no codegen step to remember to run,
tighter param types) and its built-in cache is a genuine feature React Router's loaders lack.
But for **~5–6 routes and no nested-layout complexity**, that advantage is marginal, and it
comes with a smaller ecosystem, less prior art, and one more new API surface for whoever reviews
this to learn. **Given the stated priority of readability over optimisation, React Router (Data
Mode specifically, to avoid Framework Mode's SPA-mode ceremony) is the lower-complexity choice**
— TanStack Router's caching and type-safety wins matter more at a scale (many routes, deep
nesting, frequent param changes) this app doesn't have.

---

## 2. URL as source of truth for tree state

The hard requirement: refreshing `/assets/PNL-042` must restore the **selection** and the
**expanded ancestor chain**. Three options, evaluated against the brief's own suggested
endpoint `GET /api/assets/{assetId}/ancestors` (§6).

### Option A — Derive expansion from the ancestors API (recommended direction)

The backend already knows the ancestor chain of any asset (it has to, to answer
`.../ancestors`). On route load:

```tsx
async function loader({ params }: LoaderFunctionArgs) {
  const [asset, ancestors] = await Promise.all([
    getAsset(params.assetId!),
    getAssetAncestors(params.assetId!), // e.g. [substation, switchboard]
  ]);
  return { asset, ancestors };
}

function AssetRoute() {
  const { asset, ancestors } = useLoaderData() as { asset: Asset; ancestors: Asset[] };
  // expandedIds is *derived*, not stored: ancestors' IDs, always in sync with the URL
  const expandedIds = new Set(ancestors.map((a) => a.id));
  return <AssetExplorer selectedId={asset.id} expandedIds={expandedIds} />;
}
```

`expandedIds` is a pure function of `loaderData` — there is no separate state to rehydrate,
nothing to get out of sync, and refresh is correct by construction because the loader re-runs
from the URL every time. This is the same pattern React Router's own docs use for "derive UI
from loader data" (see loader examples above) — it isn't a special trick, it's the ordinary
use of the mechanism.

### Option B — Encode expanded IDs in a query param (`?expanded=SS-01,SWB-02`)

Gives the user manual control over which *non-ancestor* branches stay open across a refresh
(e.g. they expanded a sibling substation just to look, unrelated to the selected asset).
Costs: a second thing to keep in sync with selection, a URL that grows with tree depth/branches
expanded, and a requirement (§4.4) that only asks for the ancestor chain to be revealed — not
for arbitrary expansion state to persist. This solves a problem the brief doesn't ask for.

### Option C — Component state + manual rehydration

`useState<Set<string>>` for expanded nodes, populated in an effect after ancestors load.
Functionally similar to Option A's result, but done imperatively (`useEffect` + `setState`)
instead of as a render-time derivation — more code, a re-render, and a state-sync bug class
(stale expansion after navigating between assets) that Option A cannot have because there's no
state to go stale.

### Recommendation direction

**Option A.** It satisfies the requirement exactly, needs no extra endpoint or query param
design, and has no state-sync failure mode because expansion is computed, not stored. Option B
only becomes worth its cost if a future requirement asks users' manual tree exploration to
survive a refresh independent of the selected asset — nothing in the brief asks for that (see
[Open questions](#open-questions-for-the-human) on whether `/ancestors` is guaranteed to exist
as specified).

---

## 3. Tree rendering — hand-rolled vs library

### Is virtualisation warranted at ~220 nodes / depth 3?

No. Every virtualisation library's own framing targets much larger lists —
[TanStack Virtual's introduction](https://tanstack.com/virtual/latest/docs/introduction)
demonstrates itself against a 10,000-row example; react-arborist's virtualisation is likewise
pitched at large trees. 220 `<li>` nodes (and at any time, given depth 3, a much smaller number
actually mounted — only expanded branches render their children) is trivial for React's
reconciler and the DOM. Virtualising here adds a real cost (positioning math, the accessibility
caveats below) for zero measurable benefit — a textbook case of the brief's "optimisation" tier
being unnecessary.

### WAI-ARIA tree semantics (the thing that's easy to get wrong by hand)

Per the [ARIA Authoring Practices Guide — Tree View pattern](https://www.w3.org/WAI/ARIA/apg/patterns/treeview/):

- Roles: `tree` (container), `treeitem` (each node), `group` (a node's children container).
- Required attributes: `aria-expanded` (`true`/`false`, **only on nodes that have children**),
  `aria-selected` for the selected node, `aria-label`/`aria-labelledby` on the tree itself.
- Recommended for dynamically-loaded trees: `aria-level`, `aria-setsize`, `aria-posinset`.
- Keyboard model: only one node is ever `tabindex="0"` (roving tabindex) so Tab enters/exits
  the whole widget once; **within** the widget, arrow keys move focus (Right opens/descends,
  Left closes/ascends), Home/End jump to first/last node, type-ahead jumps to a matching label,
  Enter activates.

This is a lot of small, easy-to-miss detail (roving tabindex is the one people get wrong most
often — using `tabindex="0"` on every node breaks the "Tab moves past the whole tree in one
hop" expectation). Hand-rolling it correctly is very achievable at this scale — it's exactly
the surface area of this app's tree — but it is real work to review and get right, which is the
trade-off against a library below.

### Hand-rolled recursive component

```tsx
function TreeNode({ asset, depth, expandedIds, selectedId, onToggle, onSelect }: TreeNodeProps) {
  const isExpanded = expandedIds.has(asset.id);
  const hasChildren = asset.childCount > 0;
  return (
    <li role="treeitem" aria-expanded={hasChildren ? isExpanded : undefined}
        aria-selected={asset.id === selectedId} aria-level={depth}>
      <button onClick={() => { onToggle(asset.id); onSelect(asset.id); }}>
        {asset.name}
      </button>
      {hasChildren && isExpanded && (
        <ul role="group">
          {asset.children.map((c) => (
            <TreeNode key={c.id} asset={c} depth={depth + 1} {...{ expandedIds, selectedId, onToggle, onSelect }} />
          ))}
        </ul>
      )}
    </li>
  );
}
```

Roving tabindex and arrow-key handling need to be added on top (typically a `useTreeKeyboard`
hook managing one `focusedId` and wiring `onKeyDown` at the `role="tree"` root) — omitted here
for brevity, but it's the part that needs the most care.

### Libraries

| Library | Latest (npm) | Fit for this app |
|---|---|---|
| [react-arborist](https://github.com/brimdata/react-arborist) | 3.16.0 | README lists virtualised rendering, drag-and-drop, inline rename, and ARIA attributes as core features ([README](https://github.com/brimdata/react-arborist)). All of those beyond "ARIA attributes" and "keyboard nav" are capabilities this app doesn't need — drag-and-drop reordering and renaming aren't in scope (§8 excludes editing). Virtualised-by-default also means rows are absolutely positioned, which is exactly the pattern the APG's `aria-setsize`/`aria-posinset` guidance exists for — solvable, but it's solving a problem this tree (220 nodes) doesn't have. |
| [react-complex-tree](https://rct.lukasbach.com/) | 2.6.2 | Pitched specifically as accessibility-first: "conforms to W3C's specification for accessible trees," ships a visually-hidden live region for screen-reader announcements automatically, and documents that custom renderers must preserve the `ul`-list DOM structure themselves ([Accessibility guide](https://rct.lukasbach.com/docs/guides/accessibility/)). No drag-and-drop/rename baggage forced on you. Closest fit to "get ARIA right without hand-rolling it." |
| [MUI X Tree View](https://mui.com/x/react-tree-view/) (`@mui/x-tree-view`) | 9.10.1 | Free (`SimpleTreeView`/`RichTreeView`) covers expansion, selection, keyboard support "compliant with WCAG and WAI-ARIA." **Virtualisation and lazy-loading are Pro-tier (paid)** — moot here since virtualisation isn't needed anyway — but the real cost is pulling in `@mui/material` (peer dep `^5.15.14`) as a whole design system just for a tree widget, which is a heavier and more opinionated dependency than this app otherwise needs. |
| [React Aria `<Tree>`](https://react-aria.adobe.com/Tree) (`react-aria-components`) | — | Headless/unstyled: ships `role="tree"` semantics, keyboard nav, and selection state, zero visual opinion — you style with plain CSS. Closer in spirit to "just fix the ARIA problem" than MUI, without react-complex-tree's own API surface. Worth a look if the team specifically wants headless. |

### Recommendation direction

Given the priority order (correctness, then readability, then optimisation) and that this tree
is small and read-only (no drag/drop, no rename — both excluded by §8), **either a careful
hand-rolled component or `react-complex-tree`** is the reasonable range. `react-arborist` and
MUI X Tree View both bring real capability this app isn't asked for (virtualisation, DnD, a
whole design system) — flagging both as **more complexity than this app needs**, per the
brief's own stated priorities.

---

## 4. Data fetching — TanStack Query vs router loaders vs `useEffect`

### Plain `useEffect`

```tsx
useEffect(() => {
  let cancelled = false;
  setLoading(true);
  getAsset(assetId).then((a) => !cancelled && setAsset(a)).catch(setError).finally(() => setLoading(false));
  return () => { cancelled = true; };
}, [assetId]);
```

Every call site re-derives loading/error/cancellation handling by hand. No request
deduplication, no shared cache, and a well-known race class (fast navigation between two
assets can resolve out of order without the `cancelled` guard above). This is explicitly the
pattern both React Router's and TanStack Router's own docs supersede with loaders — not a
primary-source citation so much as the documented reason loaders exist at all.

### Router loaders (React Router or TanStack Router, per §1 above)

Loading state, error state (thrown errors are caught by an `ErrorBoundary`/`errorElement`),
and re-fetch-on-navigation are handled by the router itself — no bespoke plumbing per route.
This is likely **sufficient on its own** for this app's scale: a handful of read endpoints
(asset, children, ancestors, search) with no complex cross-component cache-sharing need.

### TanStack Query (`@tanstack/react-query`, latest **5.101.4**)

Adds a real cache with background revalidation and `invalidateQueries`:

```tsx
const importAssets = useMutation({
  mutationFn: uploadCsv,
  onSuccess: () => queryClient.invalidateQueries({ queryKey: ["assets"] }),
});
```

[Query Invalidation guide](https://tanstack.com/query/latest/docs/framework/react/guides/query-invalidation)
— `invalidateQueries` marks matching queries stale and triggers a background refetch for any
that are currently rendered; prefix matching (`["assets"]` matches `["assets", "SS-01"]` etc.)
makes "invalidate everything asset-related after a CSV import" a one-liner.

**Where this genuinely helps**: after a successful CSV import, the tree and any currently-open
asset detail need to reflect newly-imported data. With router loaders alone, the natural way to
force that is `navigate(".", { replace: true })` or a manual `revalidator.revalidate()" call to
re-run the loader — workable, but TanStack Query's `invalidateQueries` is a more direct,
purpose-built primitive for exactly this "mutation succeeded, go refetch related reads" case.

**Where it's more than this app needs**: TanStack Query is a second data-fetching mental model
layered on top of whatever router is chosen — a second cache, a second set of loading/error
primitives, `queryKey` design as a new thing to get right. For an app with ~4 read endpoints and
one write endpoint, that's meaningful conceptual overhead for a correctness-first, readability-
second app. **Flag: reach for TanStack Query only if the "reflect the import immediately"
requirement turns out to be awkward with loader revalidation alone — don't add it by default.**

---

## 5. File upload — `multipart/form-data` to the Go backend

### Is `fetch` enough?

For sending the request: yes. `FormData` + `fetch` handles multipart encoding automatically:

```tsx
const formData = new FormData();
formData.append("file", file);
const res = await fetch("/api/imports", { method: "POST", body: formData });
```

For **upload progress**: no. Per MDN, `fetch()` has no native upload-progress event —
[`XMLHttpRequest.upload`](https://developer.mozilla.org/en-US/docs/Web/API/XMLHttpRequest/upload)
is the documented way to get `progress` events, and listeners must be attached before `send()`:

```tsx
const xhr = new XMLHttpRequest();
xhr.upload.addEventListener("progress", (e) => {
  if (e.lengthComputable) setPercent((e.loaded / e.total) * 100);
});
xhr.open("POST", "/api/imports");
xhr.send(formData);
```

Libraries like axios wrap this same `XMLHttpRequest` mechanism to expose `onUploadProgress` —
they don't add a capability `fetch` lacks, they just give it a nicer API.

**Flag**: for a CSV of ~220 rows (kilobytes, not megabytes), the upload itself is near-instant
on any reasonable connection — a progress *bar* is unlikely to ever visibly move. What the UI
genuinely needs is a **busy/pending state** while the server parses and validates (which may
take longer than the upload), not upload-byte progress. If that's the real requirement, `fetch`
is enough and `XMLHttpRequest` is unneeded complexity.

### Client-side pre-validation

Fail fast, before spending a round trip:

```tsx
function validateFile(file: File): string | null {
  if (!file.name.toLowerCase().endsWith(".csv")) return "File must be a .csv file";
  if (file.size > MAX_UPLOAD_BYTES) return `File exceeds ${MAX_UPLOAD_BYTES / 1_000_000}MB limit`;
  return null;
}
```

This is a UX nicety only — the Go backend must re-validate independently, since client checks
are trivially bypassed. On the Go side, the documented primitives are
[`Request.ParseMultipartForm`](https://pkg.go.dev/net/http#Request.ParseMultipartForm) (buffers
up to `maxMemory` in RAM, spills the rest to temp files) and
[`http.MaxBytesReader`](https://pkg.go.dev/net/http#MaxBytesReader) wrapping `r.Body` to enforce
a hard size cap before parsing even starts — the standard-library pattern for "reject
oversized uploads without reading the whole body into memory first."

### Rendering a potentially long rejection list readably

At up to ~220 rows this is a plain, non-virtualised table — well under the scale where
[TanStack Virtual](https://tanstack.com/virtual/latest/docs/introduction) (pitched at
thousands of rows) would earn its complexity. What matters for readability, per §4.2's required
fields (row number, asset ID where available, message): a sortable/scrollable `<table>`,
grouped or at minimum sorted by row number, with the "committed vs not" outcome stated once,
prominently, above the table — not implied by row counts alone.

---

## 6. Testing — React Testing Library + Vitest + MSW

### Current versions

`vitest` **4.1.10**, `@testing-library/react` **16.3.2**, `msw` **2.15.0** (npm registry,
`dist-tags.latest`, checked directly).

### Idiomatic setup

Vitest config ([Vitest config reference](https://vitest.dev/config/) /
[`test.environment`](https://vitest.dev/config/environment)):

```ts
// vitest.config.ts
export default defineConfig({
  test: {
    environment: "jsdom", // default is 'node'; jsdom (separate install) needed for DOM tests
    setupFiles: "./src/test/setup.ts",
    globals: true,
  },
});
```

MSW's Node integration for tests
([mswjs.io/docs/integrations/node](https://mswjs.io/docs/integrations/node)):

```ts
// src/test/setup.ts
import { beforeAll, afterEach, afterAll } from "vitest";
import { server } from "../mocks/node"; // setupServer(...handlers) from msw/node

beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());
```

RTL's stated philosophy, directly from the docs:

> "The more your tests resemble the way your software is used, the more confidence they can
> give you."
> — [testing-library.com/docs/react-testing-library/intro](https://testing-library.com/docs/react-testing-library/intro/)

i.e. query by role/label/text, interact via `user-event`, assert on rendered output — not on
component internals or instances.

### Component tests vs end-to-end, for this app's three key behaviours

| Behaviour | Recommended level | Why |
|---|---|---|
| Tree expansion (click a node, children appear, `aria-expanded` flips) | **RTL component test** | Pure DOM/state interaction, no real network or navigation needed — MSW mocks the one children-fetch call if children are lazy-loaded. Fast, and exercises the actual accessibility attributes the tree needs to get right. |
| Search → navigate → ancestors expand → selection highlighted | **RTL component/integration test**, with a mocked router (`MemoryRouter`/`createMemoryRouter`) and MSW mocking the search + ancestors endpoints | This is really "does the app derive the right state from a URL," which RTL + MSW can assert on directly (render at a route, check the right nodes have `aria-selected`/`aria-expanded`) without a real browser. **True end-to-end** (real browser, real backend) is worth one smoke test for this flow, but not the primary test — it's slow and the logic under test is pure state derivation, not real navigation timing. |
| CSV upload result view (counts, rejection rows, commit status) | **RTL component test** for rendering the result given a mocked API response; **one real end-to-end test** for the actual `multipart/form-data` wire format against the real Go backend | RTL + MSW can fully verify "given this JSON response, the table renders these rows correctly" — that's the bulk of the logic and 100% unit-testable. What RTL/MSW *cannot* verify is whether the browser's real multipart encoding is something the Go server actually parses correctly (MSW intercepts before the request leaves the mocking layer) — that needs one true integration/e2e test against the real backend, which is a good candidate for a Go-side or Playwright-driven test rather than an RTL one. |

Sources: [React Testing Library docs](https://testing-library.com/docs/react-testing-library/intro/),
[MSW docs](https://mswjs.io/docs/), [Vitest config](https://vitest.dev/config/).

---

## 7. Build tooling — Vite

### Scaffolding

`npm create vite@latest <name> -- --template react-ts` — the documented React+TS template
command ([vite.dev/guide](https://vite.dev/guide/)). Current Vite `dist-tags.latest` = **8.2.0**
(previous major line at 7.3.6, per `npm view vite dist-tags`).

### Dev proxy to the Go backend

[`server.proxy`](https://vite.dev/config/server-options.html) config:

```ts
// vite.config.ts
export default defineConfig({
  server: {
    proxy: {
      "/api": {
        target: "http://localhost:8080", // the Go backend, dev
        changeOrigin: true,
      },
    },
  },
});
```

This lets the frontend call same-origin `/api/...` in dev (no CORS configuration needed on the
Go side for local dev) while Vite forwards those requests to the real backend port.

### Under Docker Compose

Two things change, both about container networking rather than Vite's proxy logic itself
(the official docs don't cover Compose specifically, so this is drawn from Vite's own
`server.host` option plus common practice, flagged as such):

1. **Vite must bind to all interfaces, not just loopback.** Inside a container, Vite's default
   `localhost` bind is only reachable from within that same container — the host machine (or
   another Compose service) can't reach it unless `server.host` is set (`true` or `"0.0.0.0"`),
   with the corresponding port published in `docker-compose.yml` (`ports: ["5173:5173"]`).
2. **The proxy target becomes the Compose service name, not `localhost`.** If the Go backend is
   another service in the same Compose network (e.g. `backend`), `target` becomes
   `http://backend:8080` — Compose's internal DNS resolves service names, but `localhost` inside
   the frontend container no longer refers to the backend container.

```ts
// vite.config.ts, under Compose
export default defineConfig({
  server: {
    host: true, // bind 0.0.0.0 so the container's published port is reachable
    proxy: { "/api": { target: "http://backend:8080", changeOrigin: true } },
  },
});
```

HMR's websocket may also need an explicit `hmr.host`/`hmr.clientPort` if the browser (outside
Docker) can't reach the container's internal port directly — this is a common gotcha reported
across Vite+Docker discussions but isn't part of Vite's own documented proxy guide, so treat it
as "watch for this" rather than a settled recommendation.

---

## Open questions for the human

These couldn't be settled from primary sources alone — they're either genuine unknowns, or
judgment calls the docs don't make for you:

1. **Does `GET /api/assets/{assetId}/ancestors` actually exist as specified?** §6 of the brief
   lists it only as an *example* endpoint ("you may choose a different design"). Section 2's
   recommendation (derive expansion from ancestors, not the URL) depends on this endpoint — or
   an equivalent — actually being built. If the backend instead only returns a full
   parent-chain-free asset record, expansion would need to be derived client-side by walking
   from root, which is a materially different (and worse) design.
2. **React Router v7 vs v8.** v8 landed 2026-06-17, is described by its own team as a "boring"
   near-drop-in upgrade from v7, and the API shape documented in §1 is stable across both — but
   this wasn't verified against a real migration of a non-trivial app, and v8's dependency floor
   (Node 22+, React 19+, Vite 7+) is a real constraint worth confirming against whatever Node/
   React versions the rest of the toolchain lands on.
3. **Data Mode vs Framework Mode (SPA mode) for React Router**, specifically for this app: this
   research leans toward Data Mode as lower-ceremony for a pure client SPA, but that's a
   judgment call from reading the docs, not something either doc page states as a
   recommendation for "small SPA with a non-Node backend" specifically.
4. **Whether a CSV-import progress bar is actually wanted.** §4.1/4.2 of the brief describe the
   *result* view in detail but say nothing about progress reporting during upload. This research
   treats it as optional/likely-unnecessary at ~220 rows, but that's an inference, not a stated
   requirement either way.
5. **True end-to-end tooling** (Playwright, Cypress, or a Go-side integration test) wasn't
   evaluated in depth here — the brief doesn't name a required e2e framework, and this research
   focused on the component-testing tier (RTL/Vitest/MSW) since that's what was explicitly
   asked about. If an e2e tier is wanted for the "search → navigate → refresh" and "real
   multipart upload" cases flagged in §6, that's a separate follow-up.
6. **Bundle-size/perf budgets** were not investigated — "optimisation" is explicitly the lowest
   priority per the brief, so this research didn't chase bundle-size numbers for the tree
   library options; if that becomes relevant later it would need its own pass.
