import { apiFetch } from "./client";

export interface HealthResponse {
  status: string;
}

/** GET /api/health — real endpoint today, per api/internal/httpapi/health.go. */
export function fetchHealth(): Promise<HealthResponse> {
  return apiFetch<HealthResponse>("/health");
}
