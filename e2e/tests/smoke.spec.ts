import { expect, test } from "@playwright/test";

// Smoke test for ticket 03's seams: nginx's try_files fallback (a
// client-side route survives a direct hit) and the /api proxy (the app
// reaches the real Go API through nginx, on one origin). This is the only
// seam in the stack that proves the three services actually connect — see
// docs/adr/0009-local-container-topology.md.
test("loads a deep link directly and reaches the real API through the nginx proxy", async ({
  page,
}) => {
  // Direct hit on a client-side route (not "/") exercises try_files: nginx
  // must serve index.html rather than a 404 for a path with no matching
  // static file.
  await page.goto("/assets/SS-001");
  await expect(
    page.getByRole("heading", { name: "Asset SS-001" }),
  ).toBeVisible();

  // Navigate home via client-side routing and confirm the real API is
  // reachable through the proxy — the health check hits the actual `api`
  // container, not a mock.
  await page.getByRole("link", { name: "Smart Grid Asset Management" }).click();
  await expect(page.getByText("API status: ok")).toBeVisible();
});
