import { useHealth } from "../hooks/useHealth";
import { useImportMutation } from "../hooks/useImportMutation";
import { useResetMutation } from "../hooks/useResetMutation";
import { ImportForm } from "../components/ImportForm";
import { ImportResults } from "../components/ImportResults";
import { ApiError } from "../api/client";

// HTTP status a Refused Import (CONTEXT.md, docs/adr/0007-upload-size-limit.md)
// comes back as — a client that skipped ImportForm's own local row-count
// check (or was written against a different client entirely) still lands
// here, so this branch is what actually enforces the two-failure
// distinction, not just ImportForm's UX shortcut.
const REFUSED_IMPORT_STATUS = 413;

/**
 * Extracts the human message from an upload error. api/client.ts's
 * apiFetch throws ApiError with the *raw response text* as `message` (it
 * does not parse the {error:{code,message}} envelope errors.go sends), so
 * this tries to parse that envelope here and falls back to the raw text —
 * which is still readable, just less polished — if it is not JSON at all
 * (a network failure never produces a JSON body to parse).
 */
function describeImportError(error: unknown): string {
  if (!(error instanceof ApiError)) {
    return "The upload failed. Check your connection and try again.";
  }
  try {
    const parsed = JSON.parse(error.message) as { error?: { message?: string } };
    if (parsed.error?.message) {
      return parsed.error.message;
    }
  } catch {
    // Not JSON — fall through to the raw text below.
  }
  return error.message;
}

/**
 * The tracer bullet (ticket 04): select a CSV, upload it, see how many
 * rows were Imported and how many were Rejected, with an explicit
 * statement of whether data was committed. The asset explorer (tickets
 * 09-12) is a future addition to this same page, not a competing route —
 * there is nothing to explore before an Import has happened.
 *
 * ticket 08 adds a second failure shape: a Refused Import (CONTEXT.md)
 * never reaches this page's results screen at all — importMutation stays
 * isError, not isSuccess, so ImportResults (which would otherwise show a
 * results screen with row outcomes) is never rendered for one. The 413
 * case is additionally labelled "Import refused" so it reads as distinct
 * from an ordinary upload failure (a bad header, a network error, …).
 */
export function HomePage() {
  const { data, isPending: healthPending, isError: healthError } = useHealth();
  const importMutation = useImportMutation();
  const resetMutation = useResetMutation();

  const statusText = healthPending ? "checking…" : healthError ? "unreachable" : data.status;
  const isRefusedImport =
    importMutation.isError &&
    importMutation.error instanceof ApiError &&
    importMutation.error.status === REFUSED_IMPORT_STATUS;

  // A native confirm() is the only guard, deliberately — see
  // useResetMutation and api/internal/httpapi/reset.go's doc comments for
  // why this stays this simple.
  function handleReset() {
    if (window.confirm("Delete every Asset? This cannot be undone.")) {
      resetMutation.mutate();
    }
  }

  return (
    <section aria-labelledby="home-heading">
      <h1 id="home-heading">Import assets</h1>
      <p className="status-line">API status: {statusText}</p>
      {(healthPending || healthError) && (
        <p className="status-line" role="status" aria-live="polite">
          Hosted on a free tier — if this is the first visit in a while, the API can take 30–60
          seconds to wake up. This resolves on its own; no need to do anything.
        </p>
      )}

      <ImportForm
        onSubmit={(file) => importMutation.mutate(file)}
        isSubmitting={importMutation.isPending}
      />

      {importMutation.isError && (
        <p
          className={isRefusedImport ? "import-error import-error--refused" : "import-error"}
          role="alert"
        >
          {isRefusedImport && <strong>Import refused: </strong>}
          {describeImportError(importMutation.error)}
        </p>
      )}

      {importMutation.isSuccess && <ImportResults result={importMutation.data} />}

      <div className="danger-zone">
        <h2>Reset</h2>
        <p className="status-line">Deletes every imported Asset. There is no undo.</p>
        <button type="button" onClick={handleReset} disabled={resetMutation.isPending}>
          {resetMutation.isPending ? "Resetting…" : "Reset data"}
        </button>
        {resetMutation.isSuccess && (
          <p className="status-line" role="status">
            All Assets removed.
          </p>
        )}
        {resetMutation.isError && (
          <p className="import-error" role="alert">
            Could not reset the register. Try again.
          </p>
        )}
      </div>
    </section>
  );
}
