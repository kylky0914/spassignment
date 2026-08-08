import { expect, test, type Page } from "@playwright/test";

/**
 * Ticket 12's browser-level flows, and the only seam that can discharge
 * them. Seams 1 to 3 each mock the thing next to them; a component test can
 * simulate a remount but not a real browser refresh, and the requirement is
 * specifically that refreshing the browser retains the selected Asset.
 *
 * The global setup truncates the database and loads the supplied fixture
 * once, before any worker starts — see e2e/global-setup.ts for why that is
 * not done per test.
 */

/** The asset ids currently rendered as tree rows. */
async function visibleTreeIds(page: Page): Promise<string[]> {
  return page.locator('[role="treeitem"]').evaluateAll((rows) =>
    rows.map((row) => (row as HTMLElement).dataset.assetId ?? ""),
  );
}

test("a real browser refresh on an Asset route restores the selection and the expanded chain", async ({
  page,
}) => {
  // PNL-001-1-01 sits three levels down: SS-001 → SWB-001-1 → PNL-001-1-01.
  await page.goto("/assets/PNL-001-1-01");

  await expect
    .poll(() => visibleTreeIds(page))
    .toEqual(expect.arrayContaining(["SS-001", "SWB-001-1", "PNL-001-1-01"]));

  const selected = page.locator('[role="treeitem"][aria-selected="true"]');
  await expect(selected).toHaveAttribute("data-asset-id", "PNL-001-1-01");

  // The actual requirement: a real browser reload, not a simulated
  // remount. Everything above must still hold with no interaction.
  await page.reload();

  await expect
    .poll(() => visibleTreeIds(page))
    .toEqual(expect.arrayContaining(["SS-001", "SWB-001-1", "PNL-001-1-01"]));
  await expect(page.locator('[role="treeitem"][aria-selected="true"]')).toHaveAttribute(
    "data-asset-id",
    "PNL-001-1-01",
  );
});

test("searching and selecting a result navigates, reveals and highlights it", async ({ page }) => {
  await page.goto("/assets");

  // Deliberately mixed case against uppercase-stored ids: the register is
  // searched case-insensitively on the server.
  await page.getByLabel(/search assets/i).fill("pnl-001-1-01");

  await page.getByRole("button", { name: /Aurora Panel A1/i }).click();

  // Selecting a result leaves the user oriented rather than teleported: the
  // URL follows, the ancestors open, and the Asset is highlighted.
  await expect(page).toHaveURL(/\/assets\/PNL-001-1-01$/);
  await expect
    .poll(() => visibleTreeIds(page))
    .toEqual(expect.arrayContaining(["SS-001", "SWB-001-1", "PNL-001-1-01"]));
  await expect(page.locator('[role="treeitem"][aria-selected="true"]')).toHaveAttribute(
    "data-asset-id",
    "PNL-001-1-01",
  );
});

test("a link to an Asset that does not exist shows a not-found state, not an empty tree", async ({
  page,
}) => {
  await page.goto("/assets/NO-SUCH-ASSET");

  await expect(page.getByRole("alert")).toContainText(/no asset with id/i);
  // The register is still there behind the message — a stale link must be
  // diagnosable as a bad link rather than looking like data loss.
  await expect.poll(() => visibleTreeIds(page)).toContain("SS-001");
});
