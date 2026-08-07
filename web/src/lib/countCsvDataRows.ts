/** The result of scanning a CSV file's text for data rows. */
export interface CsvRowCount {
  /** Data rows found, not counting the header. */
  count: number;
  /** Whether count exceeds the limit the caller passed in. */
  exceeded: boolean;
}

/**
 * Counts the CSV data rows in `text`, not counting the header row. Mirrors
 * api/internal/importcsv.CountDataRows's quoting-safety exactly, and for
 * the same reason: a legal row whose value is wrapped in quotes and spans
 * several physical lines must still count as one row, not one row per
 * embedded newline — docs/adr/0007-upload-size-limit.md warns explicitly
 * that a naive count of "\n" characters gets this wrong and refuses a
 * legal file.
 *
 * Unlike the Go implementation, this does not short-circuit once `limit`
 * is exceeded. By the time this function runs, the whole file is already
 * in memory (ImportForm reads it via File.text() to get here), so the
 * expensive step — reading the file — has already happened; finishing the
 * scan costs very little more and lets the UI state the file's *exact*
 * row count rather than "at least N". The server-side check is the one
 * that matters for a genuinely huge file, and it does short-circuit — see
 * that function's doc comment. This one is UX only (docs/adr/0007's
 * "the client check is UX, not enforcement"), so being simple wins over
 * matching the server's short-circuit behaviour it doesn't need.
 *
 * This is a small hand-written quote-aware scanner rather than a CSV
 * parsing library: the only thing it needs to know about a field is where
 * it ends, never its value, so a parser dependency would be more machinery
 * than the problem calls for.
 */
export function countCsvDataRows(text: string, limit: number): CsvRowCount {
  let count = 0;
  let inQuotes = false;
  let sawHeaderRow = false;
  let sawContentOnCurrentLine = false;

  for (let i = 0; i < text.length; i++) {
    const char = text[i];

    if (inQuotes) {
      if (char === '"') {
        // A doubled quote ("") is an escaped literal quote inside a
        // quoted field, not the closing quote — skip the pair and stay
        // inside quotes.
        if (text[i + 1] === '"') {
          i++;
        } else {
          inQuotes = false;
        }
      }
      sawContentOnCurrentLine = true;
      continue;
    }

    if (char === '"') {
      inQuotes = true;
      sawContentOnCurrentLine = true;
      continue;
    }

    if (char === "\n") {
      // The first newline outside quotes ends the header row, which is
      // never counted as data. Every one after that ends one data row.
      // \r\n line endings fall out of this for free: \r is just an
      // ordinary character here, so the row boundary is still exactly at
      // the \n that follows it.
      if (sawHeaderRow) {
        count++;
      }
      sawHeaderRow = true;
      sawContentOnCurrentLine = false;
      continue;
    }

    sawContentOnCurrentLine = true;
  }

  // A file's final row does not need a trailing newline to count — but a
  // header with no trailing newline and no data rows at all must still
  // report zero, not one.
  if (sawContentOnCurrentLine && sawHeaderRow) {
    count++;
  }

  return { count, exceeded: count > limit };
}
