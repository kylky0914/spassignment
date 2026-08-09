import type { Page } from "@playwright/test";

/** One row's value from the "Total rows / Imported / Rejected" <dl>. */
export async function statValue(page: Page, label: string): Promise<string> {
  return page
    .locator(".import-results__stats > div", { hasText: label })
    .locator("dd")
    .innerText();
}

/** One row's value from an Imported/Rejected breakdown list. */
export async function breakdownValue(page: Page, listLabel: string, rowLabel: string): Promise<string> {
  return page
    .getByRole("list", { name: listLabel })
    .locator("li", { hasText: rowLabel })
    .locator(".import-results__breakdown-value")
    .innerText();
}
