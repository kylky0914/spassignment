// Package domain holds the pure data shared across the Go validator and the
// database schema: the Asset Type and Operational Status value sets, and
// the Permitted Parent table from ASSIGNMENT.md §3.
//
// This package is deliberately data plus trivial lookups only — no
// validation logic, no I/O. The schema CHECK constraint in migration
// 000002 encodes the same Permitted Parent table independently, in SQL;
// docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md requires a test
// that drives both from this one table so the two cannot silently drift.
// That test belongs to the Go validator (ticket 05) and reads the tables
// defined here rather than duplicating them.
package domain
