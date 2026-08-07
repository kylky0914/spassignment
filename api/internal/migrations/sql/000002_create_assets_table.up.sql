-- The assets table backs the substation/equipment hierarchy (CONTEXT.md).
-- Hierarchy rules from ASSIGNMENT.md §3 are enforced here, not only in the
-- Go validator arriving in a later ticket — see
-- docs/adr/0003-hierarchy-rules-enforced-in-the-schema.md. The CHECK below
-- is the single source of truth for the Permitted Parent table in SQL; it
-- is mirrored (not shared code, by design) in Go by internal/domain, and
-- ticket 05 tests both against the same table so they cannot drift.
CREATE TABLE assets (
    -- Natural primary key, no surrogate — see docs/adr/0004. asset_id is
    -- already the public identifier the routes expose.
    asset_id            text NOT NULL,

    -- Self-referencing adjacency-list edge — see docs/adr/0005.
    -- SUBSTATION rows leave this NULL; every other Asset Type must set it.
    parent_asset_id     text,

    asset_type          text NOT NULL,

    -- Denormalised copy of the parent row's asset_type. Carries no
    -- independent information — it exists solely so the composite foreign
    -- key below can catch a parent_asset_id that points at a real row of
    -- the *wrong* type. See docs/adr/0003.
    parent_type         text,

    asset_name          text NOT NULL,
    operational_status  text NOT NULL,

    voltage_kv          numeric,
    rating_kva          numeric,
    manufacturer        text,
    model               text,
    serial_number       text,
    commissioned_date   date,

    CONSTRAINT assets_pkey PRIMARY KEY (asset_id),

    -- Shadow key the composite FK targets, per docs/adr/0003 and
    -- docs/adr/0004.
    CONSTRAINT assets_asset_id_asset_type_key UNIQUE (asset_id, asset_type),

    -- DEFERRABLE INITIALLY DEFERRED so a child row may be written before
    -- its parent within the same transaction — ASSIGNMENT.md §2: "CSV row
    -- order must not determine validity." The check is postponed to
    -- COMMIT, not waived: a parent that never arrives still fails the
    -- transaction, at COMMIT rather than at INSERT. Load-bearing, not
    -- decorative — see docs/adr/0003.
    CONSTRAINT assets_parent_fkey
        FOREIGN KEY (parent_asset_id, parent_type)
        REFERENCES assets (asset_id, asset_type)
        DEFERRABLE INITIALLY DEFERRED,

    -- Known Asset Type value set (ASSIGNMENT.md §3). An asset_type such as
    -- "GENERATOR" — outside this table entirely — is rejected here, not
    -- merely by accident because it also fails the permitted-parent CHECK
    -- below.
    CONSTRAINT assets_asset_type_check
        CHECK (asset_type IN (
            'SUBSTATION', 'TRANSFORMER', 'LV_BOARD', 'SWITCHBOARD', 'SWITCHBOARD_PANEL'
        )),

    -- Known Operational Status value set (ASSIGNMENT.md §3).
    CONSTRAINT assets_operational_status_check
        CHECK (operational_status IN ('IN_SERVICE', 'MAINTENANCE', 'OUT_OF_SERVICE')),

    -- Encodes the Permitted Parent table (ASSIGNMENT.md §3): SUBSTATION
    -- has no parent; every other Asset Type has exactly the one parent
    -- type shown here. Each branch requires parent_asset_id to be
    -- non-NULL and parent_type to equal an exact literal, so the only way
    -- to satisfy any branch is for both columns to be NULL (SUBSTATION)
    -- or both to be set consistently (everything else) — setting one
    -- without the other satisfies no branch and so fails the whole CHECK.
    --
    -- The parent_type comparisons use IS NOT DISTINCT FROM rather than
    -- plain `=` deliberately: plain `=` against a NULL parent_type
    -- evaluates to NULL (SQL's three-valued logic), and PostgreSQL treats
    -- a CHECK expression that evaluates to NULL as *passing* — only an
    -- outright FALSE fails it. With plain `=`, a row like
    -- (asset_type = 'TRANSFORMER', parent_asset_id = 'X', parent_type =
    -- NULL) made every branch evaluate to NULL or FALSE, so the OR of all
    -- five was NULL, and the row was silently accepted. `IS NOT DISTINCT
    -- FROM` is NULL-safe: it always evaluates to TRUE or FALSE, never
    -- NULL, closing that gap. Found by TestAssets_PermittedParentCheck's
    -- half-null cases, which is exactly what they exist to catch.
    CONSTRAINT assets_permitted_parent_check
        CHECK (
            (asset_type = 'SUBSTATION'
                AND parent_asset_id IS NULL AND parent_type IS NULL)
            OR (asset_type = 'TRANSFORMER'
                AND parent_asset_id IS NOT NULL AND parent_type IS NOT DISTINCT FROM 'SUBSTATION')
            OR (asset_type = 'LV_BOARD'
                AND parent_asset_id IS NOT NULL AND parent_type IS NOT DISTINCT FROM 'SUBSTATION')
            OR (asset_type = 'SWITCHBOARD'
                AND parent_asset_id IS NOT NULL AND parent_type IS NOT DISTINCT FROM 'SUBSTATION')
            OR (asset_type = 'SWITCHBOARD_PANEL'
                AND parent_asset_id IS NOT NULL AND parent_type IS NOT DISTINCT FROM 'SWITCHBOARD')
        ),

    CONSTRAINT assets_rating_kva_check CHECK (rating_kva >= 0)
);

-- Every tree expansion (children of X) queries parent_asset_id — a hot
-- path, not a nicety. See docs/adr/0005 and docs/adr/0006.
CREATE INDEX assets_parent_asset_id_idx ON assets (parent_asset_id);

-- Trigram indexes for the search endpoint arriving in a later ticket. A
-- lower() btree index cannot serve a leading-wildcard ILIKE, which is why
-- trigram is the only indexed option here.
--
-- Built on the bare columns, not lower(asset_id)/lower(asset_name):
-- pg_trgm's gin_trgm_ops opclass supports the ILIKE (~~*) operator
-- directly, and its index support is already case-insensitive — verified
-- against PostgreSQL 16.14 with EXPLAIN, a bare-column GIN trigram index
-- is chosen by the planner for `col ILIKE '%pattern%'` regardless of the
-- pattern's case, with no lower() needed on the column or the query. A
-- lower() index would only pay off for the case-sensitive `%` similarity
-- operator, which the search endpoint does not use.
CREATE INDEX assets_asset_id_trgm_idx ON assets USING gin (asset_id gin_trgm_ops);
CREATE INDEX assets_asset_name_trgm_idx ON assets USING gin (asset_name gin_trgm_ops);
