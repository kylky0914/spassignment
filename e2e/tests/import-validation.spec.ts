import { expect, test, type Page } from "@playwright/test";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { breakdownValue, statValue } from "./importResults";

/**
 * The rejection side of the import flow, through a real browser: uploading
 * a file with real validation problems and reading them back off the
 * results screen rather than the API response. Nothing else in this suite
 * exercises a Rejection at the browser level at all.
 *
 * validation-errors.csv isolates one rejection reason per row, verified
 * directly against the live API before this spec was written — every
 * expected line/assetId/message pair below is the server's actual response,
 * not a guess. asset_ids are VAL-E2E-* prefixed so nothing here can collide
 * with the base fixture or the other e2e specs sharing this database.
 */

const here = path.dirname(fileURLToPath(import.meta.url));
const FIXTURES = path.resolve(here, "../fixtures");

interface ExpectedRejection {
  line: number;
  assetId: string;
  messageContains: string;
}

const EXPECTED_REJECTIONS: ExpectedRejection[] = [
  { line: 3, assetId: "(no asset_id)", messageContains: "asset_id is required" },
  { line: 4, assetId: "VAL-E2E-NONAME", messageContains: "asset_name is required" },
  { line: 5, assetId: "VAL-E2E-BADTYPE", messageContains: 'unsupported asset_type "GENERATOR"' },
  { line: 6, assetId: "VAL-E2E-BADSTATUS", messageContains: 'unsupported operational_status "BROKEN"' },
  { line: 7, assetId: "VAL-E2E-NEGKVA", messageContains: "rating_kva cannot be negative" },
  { line: 8, assetId: "VAL-E2E-SELF", messageContains: "cannot be its own parent_asset_id" },
  { line: 9, assetId: "VAL-E2E-DUP", messageContains: "is not unique in this file" },
  { line: 10, assetId: "VAL-E2E-DUP", messageContains: "is not unique in this file" },
  { line: 11, assetId: "VAL-E2E-BADDATE", messageContains: "invalid value" },
  {
    line: 12,
    assetId: "VAL-E2E-WRONGPARENTTYPE",
    messageContains: "requires a parent of type SWITCHBOARD",
  },
];

/**
 * One rejection row, matched on its exact "Line N" text — `hasText: "Line
 * 1"` would also match "Line 10"/"Line 11"/"Line 12" as a substring, which
 * is exactly the kind of ambiguity this fixture's line numbers walk
 * straight into, so the match is anchored.
 */
function rejectionRow(page: Page, line: number) {
  return page.locator(".rejection-row").filter({
    has: page.locator(".rejection-row__line", { hasText: new RegExp(`^Line ${line}$`) }),
  });
}

test("uploading a file of validation problems reports each rejection with its line, kind and reason", async ({
  page,
}) => {
  await page.goto("/");

  await page.getByLabel("CSV file").setInputFiles(path.join(FIXTURES, "validation-errors.csv"));
  await page.getByRole("button", { name: "Upload" }).click();

  await expect(page.getByRole("heading", { name: "Import results" })).toBeVisible();
  await expect(page.getByText("Data committed to the database.")).toBeVisible();

  // total = imported + rejected, ADR-0001's invariant — one clean row
  // (VAL-E2E-SS) alongside ten different ways to break a rule.
  expect(await statValue(page, "Total rows")).toBe("11");
  expect(await statValue(page, "Imported")).toBe("1");
  expect(await statValue(page, "Rejected")).toBe("10");
  expect(await breakdownValue(page, "Imported breakdown", "Inserted")).toBe("1");
  expect(await breakdownValue(page, "Rejected breakdown", "Direct")).toBe("10");
  expect(await breakdownValue(page, "Rejected breakdown", "Cascade")).toBe("0");

  for (const rejection of EXPECTED_REJECTIONS) {
    const row = rejectionRow(page, rejection.line);
    await expect(row.locator(".rejection-row__asset-id")).toHaveText(rejection.assetId);
    await expect(row.locator(".rejection-row__kind")).toHaveText("direct");
    await expect(row.locator(".rejection-row__message")).toContainText(rejection.messageContains);
  }
});

test("the raw submitted row is available behind a details toggle, not shown by default", async ({
  page,
}) => {
  await page.goto("/");

  await page.getByLabel("CSV file").setInputFiles(path.join(FIXTURES, "validation-errors.csv"));
  await page.getByRole("button", { name: "Upload" }).click();
  await expect(page.getByRole("heading", { name: "Import results" })).toBeVisible();

  const missingIdRow = rejectionRow(page, 3);
  const rawDetails = missingIdRow.locator("details.rejection-row__raw");

  // A rejection list with a hundred bad rows must stay scannable — the raw
  // row is collapsed until asked for. Checked as the DOM property rather
  // than the "open" attribute string: a boolean HTML attribute's presence,
  // not any particular value, is what "collapsed" means here.
  expect(await rawDetails.evaluate((el) => (el as HTMLDetailsElement).open)).toBe(false);
  await expect(missingIdRow.getByText("Missing Asset Id")).not.toBeVisible();

  await missingIdRow.getByText("Raw row").click();

  expect(await rawDetails.evaluate((el) => (el as HTMLDetailsElement).open)).toBe(true);
  // The raw asset_name survived even though the row was rejected for a
  // missing asset_id entirely unrelated to it — the whole submitted row is
  // preserved, not just the field that broke the rule.
  await expect(missingIdRow.getByText("Missing Asset Id")).toBeVisible();
});
