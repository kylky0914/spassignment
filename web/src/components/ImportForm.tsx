import { useId, useState } from "react";
import type { ChangeEvent, FormEvent } from "react";
import { MAX_IMPORT_ROWS } from "../api/imports";
import { countCsvDataRows } from "../lib/countCsvDataRows";

interface ImportFormProps {
  onSubmit: (file: File) => void;
  isSubmitting: boolean;
}

/** A file the client-side row count refused before it was ever uploaded. */
interface LocalRefusal {
  fileName: string;
  rowCount: number;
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
 *
 * docs/adr/0007-upload-size-limit.md's row cap is stated up front, before
 * any file is chosen, and re-checked locally on selection: the file's text
 * is read and scanned (countCsvDataRows) and an oversized file is refused
 * right here, with no network request at all — a Refused Import
 * (CONTEXT.md) rendered without ever leaving the browser. This is UX only;
 * the server enforces the same cap independently (see
 * api/internal/httpapi/imports.go's refuseIfOverRowCap), so a client that
 * skips this check entirely is still refused.
 */
export function ImportForm({ onSubmit, isSubmitting }: ImportFormProps) {
  const [file, setFile] = useState<File | null>(null);
  const [isCounting, setIsCounting] = useState(false);
  const [refusal, setRefusal] = useState<LocalRefusal | null>(null);
  const inputId = useId();

  async function handleFileChange(event: ChangeEvent<HTMLInputElement>) {
    const selected = event.target.files?.[0] ?? null;
    setRefusal(null);
    setFile(null);

    if (!selected) {
      return;
    }

    setIsCounting(true);
    try {
      const text = await selected.text();
      const { count, exceeded } = countCsvDataRows(text, MAX_IMPORT_ROWS);
      if (exceeded) {
        setRefusal({ fileName: selected.name, rowCount: count });
        return;
      }
      setFile(selected);
    } finally {
      setIsCounting(false);
    }
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (file && !isSubmitting) {
      onSubmit(file);
    }
  }

  return (
    <form className="import-form" onSubmit={handleSubmit}>
      <p className="import-form__limit">
        An Import may contain at most {MAX_IMPORT_ROWS.toLocaleString()} data rows.
      </p>
      <div className="import-form__field">
        <label htmlFor={inputId}>CSV file</label>
        <input
          id={inputId}
          type="file"
          accept=".csv,text/csv"
          disabled={isSubmitting || isCounting}
          onChange={handleFileChange}
        />
      </div>

      {isCounting && (
        <p className="import-form__counting" role="status" aria-live="polite">
          Checking row count…
        </p>
      )}

      {refusal && (
        <p className="import-form__refusal" role="alert">
          <strong>Import refused —</strong> &ldquo;{refusal.fileName}&rdquo; was not uploaded. It has{" "}
          {refusal.rowCount.toLocaleString()} data rows, over the {MAX_IMPORT_ROWS.toLocaleString()}-row
          limit per Import. Split it into multiple files and upload each separately.
        </p>
      )}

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
