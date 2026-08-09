import { useNavigate, useParams } from "react-router";
import { AssetTree } from "../components/AssetTree";
import { AssetDetailPanel } from "../components/AssetDetailPanel";
import { AssetSearch } from "../components/AssetSearch";
import { useAssetAncestors } from "../hooks/useAssetAncestors";
import { useAssetRoots } from "../hooks/useAssetRoots";
import { ApiError } from "../api/client";

/**
 * The Asset explorer. Served at both `/assets` and `/assets/:assetId` —
 * the same screen, with the route naming the selection.
 *
 * Selection lives in the URL rather than in component state, so a refresh
 * or a pasted link restores the same view. Everything else derives from it:
 * the details panel fetches that Asset, and the tree expands the branches
 * above it.
 *
 * Expansion is `ancestorIds ∪ userToggledIds`, computed on render inside
 * AssetTree rather than stored — see its comment for why an effect that
 * seeds expansion from ancestors goes stale whichever way it is written.
 * Manual expansions survive navigating between Assets because they live in
 * the tree's own state, and are discarded on refresh; §4.4 requires only
 * that ancestors be revealed, never that arbitrary exploration persist.
 */
export function ExplorerPage() {
  const { assetId } = useParams<{ assetId: string }>();
  const navigate = useNavigate();
  const selectedId = assetId ?? null;

  // A root Substation's ancestor chain is knowably empty, and the roots
  // list already confirms it exists — asking /ancestors would only repeat
  // what selecting it from that list already told us. rootsQuery shares
  // AssetTree's own cache (same query key), so this costs no extra
  // request: by the time a root is clickable at all, its data is already
  // here. A selection this render has not yet seen as a root (a cold
  // deep-link load, still-loading roots, or an Asset that turns out not to
  // exist) still falls through to the network call below.
  const rootsQuery = useAssetRoots();
  const isKnownRoot = rootsQuery.data?.some((node) => node.assetId === selectedId) ?? false;

  const ancestorsQuery = useAssetAncestors(isKnownRoot ? null : selectedId);
  const ancestorIds = isKnownRoot ? [] : ancestorsQuery.data?.map((node) => node.assetId);

  // A 404 from the ancestors call is how a stale link announces itself: the
  // Asset named in the URL is not in the register. Distinguished from a
  // transport failure, which is not the link's fault and should not tell
  // the user their Asset does not exist.
  const isNotFound =
    ancestorsQuery.isError &&
    ancestorsQuery.error instanceof ApiError &&
    ancestorsQuery.error.status === 404;

  function selectAsset(nextAssetId: string) {
    navigate(`/assets/${encodeURIComponent(nextAssetId)}`);
  }

  return (
    <section aria-labelledby="explorer-heading">
      <h1 id="explorer-heading">Asset explorer</h1>

      {isNotFound && (
        <div className="explorer__not-found" role="alert">
          <p>
            No Asset with ID <code>{selectedId}</code> exists. It may have been
            removed, or the link may be mistyped.
          </p>
          <button type="button" onClick={() => navigate("/assets")}>
            Clear selection
          </button>
        </div>
      )}

      <div className="explorer">
        <div>
          {/*
            Search and the tree report selection the same way, so an Asset
            reached by searching and one reached by walking the hierarchy
            produce the same URL and the same view.
          */}
          <AssetSearch onSelectAsset={selectAsset} selectedId={selectedId} />
          <AssetTree
            onSelectAsset={selectAsset}
            selectedId={selectedId}
            ancestorIds={ancestorIds}
          />
        </div>
        <AssetDetailPanel assetId={isNotFound ? null : selectedId} />
      </div>
    </section>
  );
}
