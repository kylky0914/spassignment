import { formatOperationalStatus } from "../lib/assetLabels";

/**
 * Operational Status (CONTEXT.md) as a coloured dot plus a muted label.
 *
 * This is the one element in the interface carrying hue, and it is shared
 * rather than restyled per view on purpose: service state is what an
 * operations user scans for, so it has to look identical in the tree, in
 * search results and in the details panel, or the eye has to relearn it in
 * each place.
 *
 * The dot carries the colour and the label stays muted — at tree density a
 * column of filled, coloured pills becomes the loudest thing on screen,
 * which is the opposite of what scanning a hierarchy needs.
 */
export function StatusBadge({ status }: { status: string }) {
  return (
    <span className={`status-badge status-badge--${status.toLowerCase()}`}>
      {formatOperationalStatus(status)}
    </span>
  );
}
