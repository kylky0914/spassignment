import { useState } from "react";
import { AssetTree } from "../components/AssetTree";
import { AssetDetailPanel } from "../components/AssetDetailPanel";
import { AssetSearch } from "../components/AssetSearch";

/**
 * The lazy tree explorer's own route (ticket 09). Deliberately thin: this
 * page owns the selected Asset id and nothing else — AssetTree owns the
 * data, expansion state and keyboard behaviour, and AssetDetailPanel owns
 * its own fetch. Selection lives here because it is the one fact both
 * halves need. Search (ticket 11) and unifying this with HomePage's import
 * workflow behind one screen (ticket 12) are not built here.
 *
 * Routed at /explorer, not the more obvious /assets: nginx's SPA fallback
 * (web/nginx.conf) does `try_files $uri $uri/ /index.html`, and Vite's
 * build output puts every JS/CSS bundle under a real `dist/assets/`
 * directory — so a bare request for `/assets` matches that directory via
 * `$uri/` and nginx 301s it before React Router ever sees the request.
 * `/assets/:assetId` (ticket 12's future deep link) does not collide,
 * since only the exact bare segment matches the static directory.
 */
export function ExplorerPage() {
  const [selectedId, setSelectedId] = useState<string | null>(null);

  return (
    <section aria-labelledby="explorer-heading">
      <h1 id="explorer-heading">Asset explorer</h1>
      <div className="explorer">
        <div>
          {/*
            Search shares ExplorerPage's selectedId rather than owning its
            own: an Asset reached by searching and one reached by walking
            the tree are the same selection, and the details panel should
            not be able to tell them apart.
          */}
          <AssetSearch onSelectAsset={setSelectedId} selectedId={selectedId} />
          <AssetTree onSelectAsset={setSelectedId} />
        </div>
        <AssetDetailPanel assetId={selectedId} />
      </div>
    </section>
  );
}
