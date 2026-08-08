import { useAssetDetail } from "../hooks/useAssetDetail";
import { useAssetChildren } from "../hooks/useAssetChildren";
import { ASSET_TYPES_FOR_COUNTS } from "../api/assets";
import type { AssetNode } from "../api/assets";
import { StatusBadge } from "./StatusBadge";
import { formatAssetType } from "../lib/assetLabels";

/**
 * The details panel (ticket 10): everything known about the selected Asset,
 * its immediate children grouped by Asset Type, and counts of every
 * descendant beneath it by type.
 *
 * Its loading and error states are deliberately its own, not shared with
 * the tree's. The tree staying usable while details load is the point — a
 * single shared spinner would blank the hierarchy every time the selection
 * changed, which is precisely the behaviour lazy loading exists to avoid.
 *
 * Children come from the same useAssetChildren cache the tree fills when a
 * node is expanded, so selecting an already-expanded node groups its
 * children without a second request.
 */
export interface AssetDetailPanelProps {
  assetId: string | null;
}

export function AssetDetailPanel({ assetId }: AssetDetailPanelProps) {
  const detailQuery = useAssetDetail(assetId);
  const childrenQuery = useAssetChildren(assetId ?? "", assetId !== null);

  if (assetId === null) {
    return (
      <aside className="detail-panel" aria-labelledby="detail-heading">
        <h2 id="detail-heading">Asset details</h2>
        <p className="detail-panel__status">Select an Asset to see its details.</p>
      </aside>
    );
  }

  if (detailQuery.isPending) {
    return (
      <aside className="detail-panel" aria-labelledby="detail-heading">
        <h2 id="detail-heading">Asset details</h2>
        <p className="detail-panel__status" role="status">
          Loading {assetId}…
        </p>
      </aside>
    );
  }

  if (detailQuery.isError) {
    return (
      <aside className="detail-panel" aria-labelledby="detail-heading">
        <h2 id="detail-heading">Asset details</h2>
        <div className="detail-panel__status detail-panel__status--error" role="alert">
          <p>Could not load details for {assetId}.</p>
          <button type="button" onClick={() => detailQuery.refetch()}>
            Retry
          </button>
        </div>
      </aside>
    );
  }

  const asset = detailQuery.data;

  return (
    <aside className="detail-panel" aria-labelledby="detail-heading">
      <h2 id="detail-heading">{asset.assetName}</h2>
      <p className="detail-panel__subtitle">
        <span>{asset.assetId}</span>
        <span>{formatAssetType(asset.assetType)}</span>
        <StatusBadge status={asset.operationalStatus} />
      </p>

      <h3>Attributes</h3>
      <dl className="detail-panel__fields">
        <Field label="Parent Asset" value={asset.parentAssetId} />
        <Field label="Voltage (kV)" value={asset.voltageKv} />
        <Field label="Rating (kVA)" value={asset.ratingKva} />
        <Field label="Manufacturer" value={asset.manufacturer} />
        <Field label="Model" value={asset.model} />
        <Field label="Serial number" value={asset.serialNumber} />
        <Field label="Commissioned" value={asset.commissionedDate} />
      </dl>

      <h3>Descendants by Asset Type</h3>
      {/*
        Rendered from ASSET_TYPES_FOR_COUNTS rather than from the response's
        own keys, so the four rows are always present and always in the same
        order. The server already guarantees all four including zeros; this
        makes the panel independent of that guarantee rather than silently
        dropping a row if it ever regressed.
      */}
      <table className="detail-panel__counts">
        <tbody>
          {ASSET_TYPES_FOR_COUNTS.map((assetType) => (
            <tr key={assetType}>
              <th scope="row">{formatAssetType(assetType)}</th>
              <td>{asset.descendantCounts[assetType] ?? 0}</td>
            </tr>
          ))}
        </tbody>
      </table>

      <h3>Immediate children</h3>
      <ImmediateChildren
        isPending={childrenQuery.isPending}
        isError={childrenQuery.isError}
        children={childrenQuery.data}
      />
    </aside>
  );
}

/** One Attribute Field row. Absent values read as an em dash, not a blank. */
function Field({ label, value }: { label: string; value?: string | number }) {
  return (
    <>
      <dt>{label}</dt>
      <dd>{value === undefined || value === "" ? "—" : String(value)}</dd>
    </>
  );
}

/**
 * Immediate children grouped by Asset Type. Only types actually present are
 * shown — unlike the descendant counts, where a zero is meaningful because
 * the four rows are compared across Assets, an empty group here would just
 * be noise.
 */
function ImmediateChildren({
  isPending,
  isError,
  children,
}: {
  isPending: boolean;
  isError: boolean;
  children?: AssetNode[];
}) {
  if (isPending) {
    return (
      <p className="detail-panel__status" role="status">
        Loading children…
      </p>
    );
  }
  if (isError) {
    return (
      <p className="detail-panel__status detail-panel__status--error" role="alert">
        Could not load children.
      </p>
    );
  }
  if (!children || children.length === 0) {
    return <p className="detail-panel__status">No children.</p>;
  }

  const byType = new Map<string, AssetNode[]>();
  for (const child of children) {
    byType.set(child.assetType, [...(byType.get(child.assetType) ?? []), child]);
  }

  return (
    <>
      {[...byType.entries()].map(([assetType, nodes]) => (
        <div key={assetType} className="detail-panel__group">
          <h4>
            {formatAssetType(assetType)} ({nodes.length})
          </h4>
          <ul>
            {nodes.map((node) => (
              <li key={node.assetId}>
                {node.assetName} <span className="detail-panel__muted">{node.assetId}</span>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </>
  );
}
