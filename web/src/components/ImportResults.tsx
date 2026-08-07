import type { ImportResult } from "../api/imports";

interface ImportResultsProps {
  result: ImportResult;
}

/**
 * The results screen ASSIGNMENT.md §4.2 and ticket 04 ask for: total rows,
 * Imported rows, Rejected rows, and an explicit, unmissable statement of
 * whether data was committed. Each Rejection shows its line, asset_id and
 * message up front; the raw row as submitted sits behind a <details> toggle
 * so a file with a hundred bad rows stays scannable rather than turning
 * into a wall of raw CSV cells.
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
