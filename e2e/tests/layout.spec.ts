import { expect, test } from "@playwright/test";

/**
 * Layout guards for the design system. Cheap, and they catch the class of
 * breakage that unit tests structurally cannot: CSS is not evaluated in the
 * jsdom component tests (`css: false` in vite.config.ts), so a rule that
 * collapses the layout passes every one of them.
 *
 * The explorer's two-column split is driven by a container query on
 * .app-main. That is easy to get subtly wrong — an element cannot query its
 * own size, so declaring the container on .explorer itself silently yields
 * one column forever, with no error anywhere.
 */
const VIEWPORTS = [
  { name: "narrow", width: 640, height: 900 },
  { name: "wide", width: 1280, height: 900 },
];

for (const viewport of VIEWPORTS) {
  test(`no horizontal overflow at ${viewport.name} width`, async ({ page }) => {
    await page.setViewportSize(viewport);
    await page.goto("/assets/PNL-001-1-01");
    await page.waitForSelector('[role="treeitem"][aria-selected="true"]');

    // Long Asset names, monospace ids and status labels all share a row, so
    // this is the assertion that catches a row that refuses to wrap.
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow, "the page must never scroll horizontally").toBeLessThanOrEqual(0);
  });
}

test("the details panel sits beside the tree when there is room, and below it when there is not", async ({
  page,
}) => {
  await page.goto("/assets/PNL-001-1-01");
  const tree = page.locator(".asset-tree");
  const panel = page.locator(".detail-panel");

  await page.setViewportSize({ width: 1280, height: 900 });
  await page.waitForSelector(".detail-panel");
  const wideTree = await tree.boundingBox();
  const widePanel = await panel.boundingBox();
  expect(widePanel!.x, "side by side on a wide viewport").toBeGreaterThan(
    wideTree!.x + wideTree!.width - 1,
  );

  await page.setViewportSize({ width: 640, height: 900 });
  const narrowTree = await tree.boundingBox();
  const narrowPanel = await panel.boundingBox();
  expect(narrowPanel!.y, "stacked on a narrow viewport").toBeGreaterThan(narrowTree!.y);
});
