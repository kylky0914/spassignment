import { Route, Routes } from "react-router";
import { Layout } from "./components/Layout";
import { HomePage } from "./routes/HomePage";
import { ExplorerPage } from "./routes/ExplorerPage";
import { AssetDetailPage } from "./routes/AssetDetailPage";

// Router does routing only; TanStack Query (wired in main.tsx) holds data.
// No route loaders — see docs/adr/0006-lazy-tree-loading.md's "frontend
// needs a client-side cache" consequence for why.
//
// /explorer (ticket 09) is its own route rather than folded into HomePage:
// the import workflow HomePage hosts is a separate agent's active surface
// (see the ticket's file-ownership note), and ticket 12 is what unifies
// the two screens — not this ticket. Not /assets — see ExplorerPage's
// module comment for the nginx/Vite path collision that rules it out.
export function App() {
  return (
    <Layout>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/explorer" element={<ExplorerPage />} />
        <Route path="/assets/:assetId" element={<AssetDetailPage />} />
      </Routes>
    </Layout>
  );
}
