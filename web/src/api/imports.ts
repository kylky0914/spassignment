import { apiFetch } from "./client";

/** One Rejection (CONTEXT.md), as api/internal/httpapi/imports.go reports it. */
export interface Rejection {
  line: number;
  assetId?: string;
  raw: Record<string, string>;
  message: string;
}

/** The results screen ASSIGNMENT.md §4.2 asks for. */
export interface ImportResult {
  importId: string;
  totalRows: number;
  importedCount: number;
  rejectedCount: number;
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
