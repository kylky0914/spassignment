import { apiFetch } from "./client";

interface ResetResponse {
  reset: boolean;
}

/** POST /api/reset — truncates every Asset. A dev/demo reset, no undo. */
export function resetAssets(): Promise<ResetResponse> {
  return apiFetch<ResetResponse>("/reset", { method: "POST" });
}
