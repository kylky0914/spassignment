import type { ImportResult } from "../api/imports";

interface ImportResultsProps {
  result: ImportResult;
}

/**
 * One row of a breakdown list — CONTEXT.md's Import outcomes (Inserted /
 * Updated / Unchanged) or its Rejection kinds (Direct / Cascade). Rendered
 * as a plain <ul>/<li> rather than a second <dl>: the top-level stats below
 * are the only <dt>/<dd> pairs on this page on purpose, so a definition-role
 * query targeting them (see src/routes/HomePage.test.tsx) keeps seeing
 * exactly three.
 */
function BreakdownList({ label, rows }: { label: string; rows: [string, number][] }) {
  return (
    <ul className="import-results__breakdown" aria-label={label}>
      {rows.map(([rowLabel, value]) => (
        <li key={rowLabel}>
          <span className="import-results__breakdown-label">{rowLabel}</span>
          <span className="import-results__breakdown-value">{value}</span>
        </li>
      ))}
    </ul>
  );
}

/**
 * The results screen ASSIGNMENT.md §4.2 and ticket 04 ask for: total rows,
 * Imported rows, Rejected rows, and an explicit, unmissable statement of
 * whether data was committed. Ticket 07 adds the breakdown beneath each
 * total — Inserted/Updated/Unchanged under Imported, Direct/Cascade under
 * Rejected — so a re-uploaded file reads as "203 unchanged" rather than
 * leaving the asset data manager to guess whether "203 imported" means
 * anything actually moved. Each Rejection shows its line, asset_id, kind
 * and message up front; the raw row as submitted sits behind a <details>
 * toggle so a file with a hundred bad rows stays scannable rather than
 * turning into a wall of raw CSV cells.
 */
export function ImportResults({ result }: ImportResultsProps) {
  const rejections = result.rejections.items;

  return (
    <section aria-labelledby="import-results-heading" className="import-results">
      <h2 id="import-results-heading">Import results</h2>

      <p
        className={
          result.committed
            ? "import-results__commit-status is-committed"
            : "import-results__commit-status is-not-committed"
        }
        role="status"
      >
        {result.committed
          ? "Data committed to the database."
          : "Nothing was committed — the database rejected the write."}
      </p>
      {result.message && <p className="import-results__message">{result.message}</p>}

      <dl className="import-results__stats">
        <div>
          <dt>Total rows</dt>
          <dd>{result.totalRows}</dd>
        </div>
        <div>
          <dt>Imported</dt>
          <dd>{result.importedCount}</dd>
        </div>
        <div>
          <dt>Rejected</dt>
          <dd>{result.rejectedCount}</dd>
        </div>
      </dl>

      <div className="import-results__breakdowns">
        <BreakdownList
          label="Imported breakdown"
          rows={[
            ["Inserted", result.insertedCount],
            ["Updated", result.updatedCount],
            ["Unchanged", result.unchangedCount],
          ]}
        />
        <BreakdownList
          label="Rejected breakdown"
          rows={[
            ["Direct", result.directRejectedCount],
            ["Cascade", result.cascadeRejectedCount],
          ]}
        />
      </div>

      {rejections.length > 0 && (
        <div className="import-results__rejections">
          <h3>Rejections</h3>
          <ul className="import-results__rejection-list">
            {rejections.map((rejection) => (
              <li key={`${rejection.line}-${rejection.assetId ?? ""}`} className="rejection-row">
                <div className="rejection-row__summary">
                  <span className="rejection-row__line">Line {rejection.line}</span>
                  <span className="rejection-row__asset-id">
                    {rejection.assetId || "(no asset_id)"}
                  </span>
                  {rejection.kind && (
                    <span className={`rejection-row__kind rejection-row__kind--${rejection.kind}`}>
                      {rejection.kind}
                    </span>
                  )}
                  <span className="rejection-row__message">{rejection.message}</span>
                </div>
                <details className="rejection-row__raw">
                  <summary>Raw row</summary>
                  <dl>
                    {Object.entries(rejection.raw).map(([key, value]) => (
                      <div key={key}>
                        <dt>{key}</dt>
                        <dd>{value || "—"}</dd>
                      </div>
                    ))}
                  </dl>
                </details>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
