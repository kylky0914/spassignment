import { useId, useState } from "react";
import type { FormEvent } from "react";

interface ImportFormProps {
  onSubmit: (file: File) => void;
  isSubmitting: boolean;
}

/**
 * File picker + submit for one CSV Import. "Progress is visible while the
 * request is in flight" (ticket 04) is rendered as a busy state — the form
 * disables and an indeterminate bar animates — rather than a byte-level
 * percentage: these are small operational-extract CSVs (the assignment
 * caps an upload at 2,000 rows), so a real progress bar would read as
 * complete before a user could see it move. The state itself is exactly
 * what stops a double submission (user story: "I want to see that an
 * upload is in progress, so that I do not submit the same file twice").
 */
export function ImportForm({ onSubmit, isSubmitting }: ImportFormProps) {
  const [file, setFile] = useState<File | null>(null);
  const inputId = useId();

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (file && !isSubmitting) {
      onSubmit(file);
    }
  }

  return (
    <form className="import-form" onSubmit={handleSubmit}>
      <div className="import-form__field">
        <label htmlFor={inputId}>CSV file</label>
        <input
          id={inputId}
          type="file"
          accept=".csv,text/csv"
          disabled={isSubmitting}
          onChange={(event) => setFile(event.target.files?.[0] ?? null)}
        />
      </div>
      <button type="submit" disabled={!file || isSubmitting}>
        {isSubmitting ? "Uploading…" : "Upload"}
      </button>
      {isSubmitting && (
        <div className="import-form__progress" role="status" aria-live="polite">
          <div className="import-form__progress-track">
            <div className="import-form__progress-bar" />
          </div>
          <span>Uploading {file?.name}…</span>
        </div>
      )}
    </form>
  );
}
