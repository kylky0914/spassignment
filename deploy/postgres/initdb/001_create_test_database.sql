-- Runs once, at container init time, on a fresh volume only. Creates the
-- database integration tests connect to so they never touch the
-- application's own `assets` database. See
-- docs/adr/0009-local-container-topology.md ("Integration tests").
CREATE DATABASE assets_test;
