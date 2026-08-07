import { useHealth } from "../hooks/useHealth";

/**
 * Placeholder root route. Ticket 03 builds no domain behaviour — the tree,
 * upload form and search arrive in tickets 04-12. This page exists to give
 * the router something real to render and to prove the data-fetching seam
 * (TanStack Query -> API client -> nginx proxy -> Go API) end to end.
 */
export function HomePage() {
  const { data, isPending, isError } = useHealth();

  const statusText = isPending
    ? "checking…"
    : isError
      ? "unreachable"
      : data.status;

  return (
    <section aria-labelledby="home-heading">
      <h1 id="home-heading">Asset Explorer</h1>
      <p>The substation and equipment hierarchy will be built here.</p>
      <p>API status: {statusText}</p>
    </section>
  );
}
