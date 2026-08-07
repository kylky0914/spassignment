import { useParams } from "react-router";

/**
 * Placeholder for the eventual deep-link route (ticket 12 builds the real
 * view: ancestor breadcrumb, expanded tree, highlighted node). It exists now
 * so `try_files` in nginx has a real client-side route to prove — loading
 * this path directly must return the app shell, not a 404.
 */
export function AssetDetailPage() {
  const { assetId } = useParams<{ assetId: string }>();

  return (
    <section aria-labelledby="asset-heading">
      <h1 id="asset-heading">Asset {assetId}</h1>
      <p>Asset detail view not built yet — see ticket 12.</p>
    </section>
  );
}
