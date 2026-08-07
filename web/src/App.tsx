import { Route, Routes } from "react-router";
import { Layout } from "./components/Layout";
import { HomePage } from "./routes/HomePage";
import { AssetDetailPage } from "./routes/AssetDetailPage";

// Router does routing only; TanStack Query (wired in main.tsx) holds data.
// No route loaders — see docs/adr/0006-lazy-tree-loading.md's "frontend
// needs a client-side cache" consequence for why.
export function App() {
  return (
    <Layout>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/assets/:assetId" element={<AssetDetailPage />} />
      </Routes>
    </Layout>
  );
}
