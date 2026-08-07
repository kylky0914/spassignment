import { AssetTree } from "../components/AssetTree";

/**
 * The lazy tree explorer's own route (ticket 09). Deliberately thin: this
 * page owns nothing but the heading — AssetTree owns the data, expansion
 * state and keyboard behaviour. The details panel (ticket 10), search
 * (ticket 11) and unifying this with HomePage's import workflow behind one
 * screen (ticket 12) are not built here.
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
  return (
    <section aria-labelledby="explorer-heading">
      <h1 id="explorer-heading">Asset explorer</h1>
      <AssetTree />
    </section>
  );
}
