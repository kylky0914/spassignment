import type { MouseEvent } from "react";
import { StatusBadge } from "./StatusBadge";
import { formatAssetType, formatOperationalStatus } from "../lib/assetLabels";
import type { AssetNode } from "../api/assets";
import { useAssetChildren } from "../hooks/useAssetChildren";

interface AssetTreeNodeProps {
  node: AssetNode;
  level: number;
  expandedIds: Set<string>;
  selectedId: string | null;
  focusedId: string | null;
  onToggleExpand: (assetId: string) => void;
  onSelect: (assetId: string) => void;
  onFocusNode: (assetId: string) => void;
}

// Asset Type (CONTEXT.md) display labels. Falls back to the raw value for
// any type this map does not know about, so an unexpected value degrades
// gracefully instead of rendering blank.
/**
 * One row of the lazy tree explorer (ticket 09, docs/adr/0006), recursive:
 * it renders itself, and — once expanded — the children it fetched as
 * further AssetTreeNodes one level down. No virtualisation, per the
 * ticket: the tree is at most three levels deep (CONTEXT.md's hierarchy),
 * so a plain recursive component is the right amount of machinery.
 *
 * ARIA roles follow the WAI-ARIA tree view pattern: this element is a
 * `treeitem`; if it has children, an expanded one wraps a nested `group`.
 * Keyboard handling (arrow keys, Enter/Space) lives one level up in
 * AssetTree, which delegates from the `tree` root — see its module comment
 * for why.
 */
export function AssetTreeNode({
  node,
  level,
  expandedIds,
  selectedId,
  focusedId,
  onToggleExpand,
  onSelect,
  onFocusNode,
}: AssetTreeNodeProps) {
  const isExpanded = expandedIds.has(node.assetId);
  const isSelected = selectedId === node.assetId;
  const isFocused = focusedId === node.assetId;

  // Gated on isExpanded (and hasChildren, so a leaf never queries at all):
  // children are fetched when this branch opens, not before. See
  // useAssetChildren for why re-expanding does not repeat the fetch.
  const childrenQuery = useAssetChildren(node.assetId, isExpanded && node.hasChildren);

  function handleToggle(event: MouseEvent) {
    // Stop the click from also bubbling to the row's onClick (select) —
    // toggling the disclosure triangle is a distinct action from
    // selecting the node.
    event.stopPropagation();
    onToggleExpand(node.assetId);
  }

  // An explicit aria-label rather than name-from-content for two reasons:
  // it announces the name/type/status cleanly instead of a screen reader
  // reading out every visual span in the row, and — since a `treeitem`'s
  // default accessible name is computed from its full text content,
  // including any expanded nested `group` — leaving it implicit would make
  // an expanded parent's computed name a superstring containing every
  // descendant's name too, which is both a poor announcement and, in
  // practice, made this node ambiguous to query by name once expanded.
  const accessibleName = `${node.assetName}, ${formatAssetType(node.assetType)}, ${formatOperationalStatus(node.operationalStatus)}`;

  return (
    <li
      role="treeitem"
      aria-expanded={node.hasChildren ? isExpanded : undefined}
      aria-selected={isSelected}
      aria-level={level}
      aria-label={accessibleName}
      data-asset-id={node.assetId}
      data-has-children={node.hasChildren}
      tabIndex={isFocused ? 0 : -1}
      className={isSelected ? "tree-node tree-node--selected" : "tree-node"}
      // Guarded to this treeitem. React's onFocus rides focusin, which
      // bubbles, so without the check an ancestor would overwrite focusedId
      // with its own id whenever a descendant took focus.
      onFocus={(event) => {
        if (event.target === event.currentTarget) {
          onFocusNode(node.assetId);
        }
      }}
    >
      {/*
        Selection is bound to the row, not to the treeitem, because a node's
        children live *inside* its own li as a nested ul[role="group"]. With
        the handler on the li, a click on a descendant bubbled through every
        ancestor treeitem and each ran its own onSelect — the outermost fired
        last and won, so clicking any child selected its top-level Substation
        while the clicked row still visibly took focus.

        The row is a sibling of that nested group rather than an ancestor of
        it, so a click inside the group never passes through it.
      */}
      <div
        className="tree-node__row"
        style={{ paddingLeft: `${(level - 1) * 1.25}rem` }}
        onClick={() => onSelect(node.assetId)}
      >
        {node.hasChildren ? (
          <button
            type="button"
            className="tree-node__disclosure"
            aria-hidden="true"
            tabIndex={-1}
            onClick={handleToggle}
          >
            {isExpanded ? "▾" : "▸"}
          </button>
        ) : (
          <span className="tree-node__disclosure-spacer" aria-hidden="true" />
        )}
        <span className="tree-node__name">{node.assetName}</span>
        <span className="tree-node__type">{formatAssetType(node.assetType)}</span>
        <StatusBadge status={node.operationalStatus} />
        {isExpanded && node.hasChildren && childrenQuery.isFetching && (
          <span className="tree-node__loading" role="status">
            Loading…
          </span>
        )}
      </div>

      {isExpanded && node.hasChildren && (
        <ul role="group" className="tree-node__group">
          {childrenQuery.isError && (
            <li className="tree-node__error">
              <span role="alert">Could not load children.</span>
              <button type="button" onClick={() => childrenQuery.refetch()}>
                Retry
              </button>
            </li>
          )}
          {childrenQuery.data?.map((child) => (
            <AssetTreeNode
              key={child.assetId}
              node={child}
              level={level + 1}
              expandedIds={expandedIds}
              selectedId={selectedId}
              focusedId={focusedId}
              onToggleExpand={onToggleExpand}
              onSelect={onSelect}
              onFocusNode={onFocusNode}
            />
          ))}
        </ul>
      )}
    </li>
  );
}
