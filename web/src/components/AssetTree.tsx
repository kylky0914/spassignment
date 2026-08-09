import { useEffect, useMemo, useRef, useState } from "react";
import type { KeyboardEvent } from "react";
import { useAssetRoots } from "../hooks/useAssetRoots";
import { AssetTreeNode } from "./AssetTreeNode";

/**
 * The lazy tree explorer's root (ticket 09, docs/adr/0006-lazy-tree-loading.md):
 * loads every Substation on open, nothing below them, and lets the user
 * walk down the hierarchy by expanding nodes — each expansion fetches only
 * that node's immediate children (AssetTreeNode / useAssetChildren).
 *
 * Expansion, selection and focus are plain component state held here,
 * above the router — ADR-0006 rules out route loaders (they re-run on
 * every navigation with no cache) in favour of TanStack Query's per-id
 * cache. Ticket 12 turns expansion into `ancestorIds ∪ userToggledIds` once
 * search/deep-linking need the tree to auto-expand to a result; a plain
 * Set of expanded ids is meant to absorb that without a rewrite.
 *
 * Keyboard support follows the WAI-ARIA tree view pattern
 * (https://www.w3.org/WAI/ARIA/apg/patterns/treeview/): one roving
 * tabindex, moved with the arrow keys, Enter/Space to select. Rather than
 * maintaining a second "flattened visible nodes" structure that would have
 * to track which branches TanStack Query has loaded, this walks the
 * actual rendered DOM in document order — safe specifically because the
 * ticket calls for "a plain recursive component, no virtualisation": every
 * visible node really is in the DOM, in visual order, so DOM order and
 * tree order are the same thing.
 */
export interface AssetTreeProps {
  /**
   * The Asset the route names, if any. The tree highlights it and shows the
   * branches above it expanded.
   */
  selectedId?: string | null;

  /**
   * The selected Asset's ancestors, root-first. These are always expanded
   * and cannot be collapsed — collapsing an ancestor would hide the
   * selection, which is the one thing the route promised to show.
   */
  ancestorIds?: string[];

  /**
   * Lifts selection to a parent that needs to react to it — the details
   * panel (ticket 10) renders whichever Asset is selected here.
   *
   * Optional, and the tree keeps its own state when omitted, because
   * selection is only ever set from inside the tree: a caller supplying
   * `onSelectAsset` still does not have to own the value. That keeps the
   * tree usable on its own, which is how ticket 09's tests render it, and
   * avoids every caller having to hold state it does not otherwise care
   * about.
   */
  onSelectAsset?: (assetId: string) => void;
}

export function AssetTree({
  onSelectAsset,
  selectedId: selectedIdProp,
  ancestorIds,
}: AssetTreeProps = {}) {
  const rootsQuery = useAssetRoots();
  const [userToggledIds, setUserToggledIds] = useState<Set<string>>(() => new Set());
  const [ownSelectedId, setOwnSelectedId] = useState<string | null>(null);

  // Controlled by the route when a caller supplies selectedId, otherwise
  // self-managed so the tree still works standalone.
  const selectedId = selectedIdProp !== undefined ? selectedIdProp : ownSelectedId;

  // Selection is mirrored outward rather than owned by the caller.
  // aria-selected and the highlight are the tree's own business; the details
  // panel and the URL are further readers of the same fact.
  function selectAsset(assetId: string) {
    setOwnSelectedId(assetId);
    onSelectAsset?.(assetId);
  }

  // Expansion is `ancestorIds ∪ userToggledIds`, computed on every render
  // rather than stored.
  //
  // The alternative — keeping one expanded set in state and merging
  // ancestors into it with an effect when the selection changes — is what
  // makes this kind of tree go stale. The effect has to decide when to
  // re-seed, and any answer is wrong somewhere: re-seed on every selection
  // and you re-open branches the user deliberately collapsed; re-seed once
  // and a deep link followed after the first render never expands. Deriving
  // it means there is no moment at which the two can disagree.
  //
  // The consequence that matters: an ancestor cannot be collapsed. Toggling
  // one adds it to userToggledIds, which is already a superset member, so
  // the union is unchanged and the branch stays open. That is the intended
  // behaviour rather than an accident of the data flow — collapsing an
  // ancestor would hide the selected Asset.
  const ancestorSet = useMemo(() => new Set(ancestorIds ?? []), [ancestorIds]);
  const expandedIds = useMemo(
    () => new Set([...ancestorSet, ...userToggledIds]),
    [ancestorSet, userToggledIds],
  );

  const [focusedId, setFocusedId] = useState<string | null>(null);
  const treeRef = useRef<HTMLUListElement>(null);

  // The first root becomes the initial roving-tabindex stop once the list
  // loads, so Tab from outside the tree lands somewhere useful.
  useEffect(() => {
    if (focusedId === null && rootsQuery.data && rootsQuery.data.length > 0) {
      setFocusedId(rootsQuery.data[0].assetId);
    }
  }, [rootsQuery.data, focusedId]);

  function toggleExpand(assetId: string) {
    // Never touches ancestorIds, so an ancestor stays expanded however many
    // times its control is activated — see the expandedIds comment above.
    setUserToggledIds((prev) => {
      const next = new Set(prev);
      if (next.has(assetId)) {
        next.delete(assetId);
      } else {
        next.add(assetId);
      }
      return next;
    });
  }

  function moveFocusTo(el: HTMLElement | null | undefined) {
    if (!el) return;
    el.focus();
    setFocusedId(el.dataset.assetId ?? null);
  }

  function visibleTreeItems(): HTMLElement[] {
    if (!treeRef.current) return [];
    return Array.from(treeRef.current.querySelectorAll<HTMLElement>('[role="treeitem"]'));
  }

  // Delegated from the `tree` root rather than handled per-node: moving
  // focus between siblings, into a parent, or into a just-rendered child
  // all require knowing about elements outside the node that received the
  // keypress, which a single AssetTreeNode cannot see on its own.
  function handleKeyDown(event: KeyboardEvent<HTMLUListElement>) {
    const current = (event.target as HTMLElement).closest<HTMLElement>('[role="treeitem"]');
    if (!current) return;
    const assetId = current.dataset.assetId;
    if (!assetId) return;

    const items = visibleTreeItems();
    const index = items.indexOf(current);
    const hasChildren = current.dataset.hasChildren === "true";
    const isExpanded = current.getAttribute("aria-expanded") === "true";

    switch (event.key) {
      case "ArrowDown":
        event.preventDefault();
        moveFocusTo(items[index + 1]);
        break;

      case "ArrowUp":
        event.preventDefault();
        moveFocusTo(items[index - 1]);
        break;

      case "ArrowRight":
        event.preventDefault();
        if (hasChildren && !isExpanded) {
          // Collapsed branch: expand it. Its children are not in the DOM
          // yet (they are being fetched), so focus stays here — a second
          // ArrowRight after they load descends, per the case below.
          toggleExpand(assetId);
        } else if (hasChildren && isExpanded) {
          const next = items[index + 1];
          const nextLevel = next ? Number(next.getAttribute("aria-level")) : 0;
          const currentLevel = Number(current.getAttribute("aria-level"));
          if (next && nextLevel > currentLevel) {
            moveFocusTo(next);
          }
        }
        break;

      case "ArrowLeft":
        event.preventDefault();
        if (hasChildren && isExpanded) {
          toggleExpand(assetId);
        } else {
          const parent = current.parentElement?.closest<HTMLElement>('[role="treeitem"]');
          moveFocusTo(parent);
        }
        break;

      case "Enter":
      case " ":
        event.preventDefault();
        selectAsset(assetId);
        break;

      default:
        break;
    }
  }

  if (rootsQuery.isPending) {
    return (
      <p className="asset-tree__status" role="status">
        Loading Substations…
      </p>
    );
  }

  if (rootsQuery.isError) {
    return (
      <div className="asset-tree__status asset-tree__status--error" role="alert">
        <p>Could not load the asset hierarchy. The API may be unreachable.</p>
        <button type="button" onClick={() => rootsQuery.refetch()}>
          Retry
        </button>
      </div>
    );
  }

  if (rootsQuery.data.length === 0) {
    return <p className="asset-tree__status">No assets have been imported yet.</p>;
  }

  return (
    <ul
      ref={treeRef}
      role="tree"
      aria-label="Asset hierarchy"
      className="asset-tree"
      onKeyDown={handleKeyDown}
    >
      {rootsQuery.data.map((node) => (
        <AssetTreeNode
          key={node.assetId}
          node={node}
          level={1}
          expandedIds={expandedIds}
          selectedId={selectedId}
          focusedId={focusedId}
          onToggleExpand={toggleExpand}
          onSelect={selectAsset}
          onFocusNode={setFocusedId}
        />
      ))}
    </ul>
  );
}
