import { apiFetch } from "./client";

/**
 * Mirrors api/internal/importcsv.MaxImportRows (docs/adr/0007-upload-size-limit.md):
 * the per-upload data-row cap the server enforces independently, returning
 * HTTP 413 for a file over it. Go and this Vite app have no shared build
 * step, so this number cannot be fetched from one physical source at build
 * time — it is defined exactly once in this file and referenced everywhere
 * else in the UI (ImportForm's stated-limit copy and its client-side
 * refusal check, via lib/countCsvDataRows) so nothing here repeats the
 * literal 2000. The server remains authoritative regardless: a client that
 * skips this constant entirely is still refused by the check in
 * api/internal/httpapi/imports.go.
 */
export const MAX_IMPORT_ROWS = 2000;

/** One Rejection (CONTEXT.md), as api/internal/httpapi/imports.go reports it. */
export interface Rejection {
  line: number;
  assetId?: string;
  raw: Record<string, string>;
  message: string;
  /** Direct broke a rule on its own terms; Cascade only because an ancestor was Rejected. */
  kind: "direct" | "cascade";
}

/** The results screen ASSIGNMENT.md §4.2 asks for. */
export interface ImportResult {
  importId: string;
  totalRows: number;
  importedCount: number;
  /** CONTEXT.md's three Import outcomes — inserted + updated + unchanged === importedCount. */
  insertedCount: number;
  updatedCount: number;
  unchangedCount: number;
  rejectedCount: number;
  /** direct + cascade === rejectedCount — see Rejection.kind. */
  directRejectedCount: number;
  cascadeRejectedCount: number;
  committed: boolean;
  message?: string;
  rejections: { items: Rejection[] };
}

/**
 * POST /api/imports — uploads a CSV as multipart/form-data under the "file"
 * field, matching api/internal/httpapi/imports.go's uploadFormField. Content-Type
 * is deliberately left unset: the browser fills in the multipart boundary
 * itself when the body is a FormData instance, and setting it manually
 * would drop that boundary.
 */
export function uploadImport(file: File): Promise<ImportResult> {
  const formData = new FormData();
  formData.append("file", file);
  return apiFetch<ImportResult>("/imports", { method: "POST", body: formData });
}
