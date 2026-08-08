import { readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { Client } from "pg";

const here = path.dirname(fileURLToPath(import.meta.url));
const FIXTURE = path.resolve(here, "../docs/take-home_assignment_kang_yang/grid_assets.csv");

// The API through nginx, same origin the browser uses.
const API_BASE_URL = process.env.E2E_API_BASE_URL ?? "http://localhost:8080";

// Same default the api service and .env.example use for the app's own
// database (see docker-compose.yml, .env.example). Overridable so this
// harness can also target a CI database.
const DATABASE_URL =
  process.env.DATABASE_URL ??
  "postgres://postgres:postgres@localhost:5432/assets";

/**
 * Resets the `assets` table and loads the supplied fixture once, before the
 * Playwright run.
 *
 * The import happens here rather than inside each test on purpose. Tests run
 * in parallel workers, and three tests each uploading the same 222 rows meant
 * three concurrent transactions upserting the same primary keys — they
 * contend, and one of them times out waiting. Importing once is also simply
 * faster than importing three times.
 *
 * The truncate is guarded with `to_regclass` because this harness predates
 * the schema migration and must be a no-op, not a failure, when the table
 * does not exist yet.
 */
export default async function globalSetup(): Promise<void> {
  const client = new Client({ connectionString: DATABASE_URL });
  await client.connect();

  try {
    await client.query(`
      DO $$
      BEGIN
        IF to_regclass('public.assets') IS NOT NULL THEN
          EXECUTE 'TRUNCATE TABLE assets RESTART IDENTITY CASCADE';
        END IF;
      END $$;
    `);
  } finally {
    await client.end();
  }

  await importFixture();
}

/**
 * Uploads the supplied CSV through the real API, exactly as the README's
 * documented shortcut does. Fails loudly rather than letting every test fail
 * later with a confusing empty explorer.
 */
async function importFixture(): Promise<void> {
  const csv = await readFile(FIXTURE);
  const form = new FormData();
  form.append("file", new Blob([csv], { type: "text/csv" }), "grid_assets.csv");

  const response = await fetch(`${API_BASE_URL}/api/imports`, {
    method: "POST",
    body: form,
  });
  if (!response.ok) {
    throw new Error(
      `global setup: importing the fixture failed with ${response.status}: ${await response.text()}`,
    );
  }

  const body = (await response.json()) as { importedCount: number; committed: boolean };
  if (!body.committed || body.importedCount !== 203) {
    throw new Error(
      `global setup: expected 203 imported and committed, got ${body.importedCount} ` +
        `(committed=${body.committed})`,
    );
  }
}
