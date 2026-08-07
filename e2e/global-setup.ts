import { Client } from "pg";

// Same default the api service and .env.example use for the app's own
// database (see docker-compose.yml, .env.example). Overridable so this
// harness can also target a CI database.
const DATABASE_URL =
  process.env.DATABASE_URL ??
  "postgres://postgres:postgres@localhost:5432/assets";

/**
 * Truncates the `assets` table before the Playwright run, so runs do not
 * contaminate each other. Guarded with `to_regclass` because the table is
 * owned by a migration that may not have landed yet at the time this
 * harness is exercised (ticket 03 lands before the schema ticket merges) —
 * this must be a no-op, not a failure, when the table does not exist.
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
}
