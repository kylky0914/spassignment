-- pg_trgm backs the trigram search used by later tickets. Creating it here,
-- as the first migration, proves the embed -> golang-migrate -> Postgres
-- pipeline end to end before any domain schema exists.
CREATE EXTENSION IF NOT EXISTS pg_trgm;
