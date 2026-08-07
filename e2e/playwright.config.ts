import { defineConfig, devices } from "@playwright/test";

// Runs against the already-running Compose stack (`docker compose up -d
// --build web`), not a dev server Playwright spawns itself — per ticket 03,
// this harness proves the real nginx-fronted SPA reaches the real API.
export default defineConfig({
  testDir: "./tests",
  // Truncates the `assets` table (tolerant of it not existing yet) before
  // the run, so runs do not contaminate each other. See global-setup.ts.
  globalSetup: "./global-setup.ts",
  fullyParallel: true,
  reporter: "list",
  use: {
    baseURL: process.env.WEB_BASE_URL ?? "http://localhost:3001",
    trace: "on-first-retry",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
