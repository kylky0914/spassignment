// Thin fetch wrapper all API calls go through. Centralising the base URL
// and error handling here means later tickets (04, 08-12) add new fetch
// functions in sibling files without repeating either concern.

// Build-time configuration per docs/adr/0009-local-container-topology.md and
// docs/agents/deploy-flow.md: `/api` under Compose (nginx proxies same
// origin), the deployed API origin on Cloudflare Pages in the cloud phase.
const API_BASE_URL = import.meta.env.VITE_API_BASE_URL ?? "/api";

export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

/**
 * Fetch `path` (relative to the API base URL) and parse the response as
 * JSON. Throws `ApiError` for any non-2xx response so callers — TanStack
 * Query hooks — can rely on rejected promises rather than checking `.ok`
 * themselves.
 */
export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers: {
      Accept: "application/json",
      ...init?.headers,
    },
  });

  if (!response.ok) {
    const body = await response.text().catch(() => "");
    throw new ApiError(
      response.status,
      body || `Request to ${path} failed with status ${response.status}`,
    );
  }

  return response.json() as Promise<T>;
}
