import { useHealth } from "../hooks/useHealth";
import { useImportMutation } from "../hooks/useImportMutation";
import { ImportForm } from "../components/ImportForm";
import { ImportResults } from "../components/ImportResults";
import { ApiError } from "../api/client";

/**
 * The tracer bullet (ticket 04): select a CSV, upload it, see how many
 * rows were Imported and how many were Rejected, with an explicit
 * statement of whether data was committed. The asset explorer (tickets
 * 09-12) is a future addition to this same page, not a competing route —
 * there is nothing to explore before an Import has happened.
 */
export function HomePage() {
  const { data, isPending: healthPending, isError: healthError } = useHealth();
  const importMutation = useImportMutation();

  const statusText = healthPending ? "checking…" : healthError ? "unreachable" : data.status;

  return (
    <section aria-labelledby="home-heading">
      <h1 id="home-heading">Import assets</h1>
      <p className="status-line">API status: {statusText}</p>

      <ImportForm
        onSubmit={(file) => importMutation.mutate(file)}
        isSubmitting={importMutation.isPending}
      />

      {importMutation.isError && (
        <p className="import-error" role="alert">
          {importMutation.error instanceof ApiError
            ? importMutation.error.message
            : "The upload failed. Check your connection and try again."}
        </p>
      )}

      {importMutation.isSuccess && <ImportResults result={importMutation.data} />}
    </section>
  );
}
