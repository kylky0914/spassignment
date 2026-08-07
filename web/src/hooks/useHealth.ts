import { useQuery } from "@tanstack/react-query";
import { fetchHealth } from "../api/health";
import { queryKeys } from "../api/queryKeys";

/**
 * Reads GET /api/health through TanStack Query. This is seam 4 from ticket
 * 03: in Vitest it is intercepted by MSW, in Playwright it hits the real
 * API through the nginx proxy — proving the pieces actually connect.
 */
export function useHealth() {
  return useQuery({
    queryKey: queryKeys.health,
    queryFn: fetchHealth,
  });
}
