import { Navigate, Route, Routes } from "react-router";
import { Layout } from "./components/Layout";
import { HomePage } from "./routes/HomePage";
import { ExplorerPage } from "./routes/ExplorerPage";

// Router does routing only; TanStack Query (wired in main.tsx) holds data.
// No route loaders — see docs/adr/0006-lazy-tree-loading.md's "frontend
// needs a client-side cache" consequence for why.
//
// The explorer answers to /assets and /assets/:assetId — the same screen,
// with the route naming the selection, which is what makes a pasted link
// and a browser refresh restore the same view.
//
// /assets was previously unusable: Vite emitted its bundles to dist/assets
// and nginx's `try_files $uri $uri/` matched that real directory, 301ing
// the bare path before the router ran. Fixed at the source by building to
// dist/static (see vite.config.ts) rather than by moving the application's
// route, since the route is the one the spec requires.
//
// /explorer redirects rather than 404ing: it was the interim route while
// /assets was blocked, and anyone who bookmarked it should land somewhere
// useful.
export function App() {
  return (
    <Layout>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/assets" element={<ExplorerPage />} />
        <Route path="/assets/:assetId" element={<ExplorerPage />} />
        <Route path="/explorer" element={<Navigate to="/assets" replace />} />
      </Routes>
    </Layout>
  );
}
