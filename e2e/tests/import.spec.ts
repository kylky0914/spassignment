import { expect, test } from "@playwright/test";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { breakdownValue, statValue } from "./importResults";

/**
 * The import flow itself, through a real browser. Nothing else in this
 * suite exercises the upload form or the results screen at all —
 * global-setup.ts loads the base fixture with a raw fetch(), never the UI —
 * so these are the only tests that actually drive <input type="file"> and
 * the Upload button the way a user would.
 *
 * Both fixtures are deliberately scoped to touch nothing the other specs
 * assert on: children-only.csv grows SWB-001-2, while deep-link.spec.ts
 * pins its exact panel count to the sibling SWB-001-1; new-parent-and-
 * children.csv introduces a brand-new root id nothing else names.
 * playwright.config.ts's fullyParallel:true runs every test in every spec
 * file against the one shared database, so that separation is what makes
 * these safe to add rather than a source of flaky cross-test contamination.
 */

const here = path.dirname(fileURLToPath(import.meta.url));
const FIXTURES = path.resolve(here, "../fixtures");

test("uploading children for an already-stored parent grows that branch", async ({ page }) => {
  await page.goto("/");

  await page.getByLabel("CSV file").setInputFiles(path.join(FIXTURES, "children-only.csv"));
  await page.getByRole("button", { name: "Upload" }).click();

  await expect(page.getByRole("heading", { name: "Import results" })).toBeVisible();
  await expect(page.getByText("Data committed to the database.")).toBeVisible();

  expect(await statValue(page, "Total rows")).toBe("3");
  expect(await statValue(page, "Imported")).toBe("3");
  expect(await statValue(page, "Rejected")).toBe("0");
  expect(await breakdownValue(page, "Imported breakdown", "Inserted")).toBe("3");

  // SWB-001-2 was already stored from the base fixture — ADR-0002's "parent
  // already stored satisfies the parent rule" — so this is a second Import
  // against a populated database, not a fresh hierarchy. Confirmed by
  // actually finding the new panels under it, not just trusting the count.
  await page.goto("/assets/SWB-001-2");
  await expect(page.getByText("PNL-E2E-C01")).toBeVisible();
  await expect(page.getByText("PNL-E2E-C02")).toBeVisible();
  await expect(page.getByText("PNL-E2E-C03")).toBeVisible();
});

test("uploading a new parent with its own children creates a whole new branch", async ({ page }) => {
  await page.goto("/");

  await page
    .getByLabel("CSV file")
    .setInputFiles(path.join(FIXTURES, "new-parent-and-children.csv"));
  await page.getByRole("button", { name: "Upload" }).click();

  await expect(page.getByRole("heading", { name: "Import results" })).toBeVisible();
  await expect(page.getByText("Data committed to the database.")).toBeVisible();

  expect(await statValue(page, "Total rows")).toBe("6");
  expect(await statValue(page, "Imported")).toBe("6");
  expect(await statValue(page, "Rejected")).toBe("0");
  expect(await breakdownValue(page, "Imported breakdown", "Inserted")).toBe("6");

  // The new root shows up in the roots list...
  await page.goto("/assets");
  await expect(page.getByText("E2E New Substation")).toBeVisible();

  // ...and its hierarchy is real, not just a row count: three direct
  // children of three different Asset Types, two of them nested a level
  // deeper under the new Switchboard.
  await page.goto("/assets/SS-E2E-01");
  await expect(page.getByRole("heading", { name: "E2E New Substation" })).toBeVisible();

  const counts = page.locator(".detail-panel__counts tr");
  await expect(counts.filter({ hasText: "Transformer" }).locator("td")).toHaveText("1");
  await expect(counts.filter({ hasText: "LV board" }).locator("td")).toHaveText("1");
  await expect(counts.filter({ hasText: "Switchboard" }).locator("td")).toHaveText("1");
  await expect(counts.filter({ hasText: "Panel" }).locator("td")).toHaveText("2");
});
