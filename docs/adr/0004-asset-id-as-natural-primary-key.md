# `asset_id` is the primary key, with no surrogate

`assets.asset_id text PRIMARY KEY`, rather than a generated `bigint`/`uuid` with a `UNIQUE`
constraint on `asset_id`. §4.4 requires a stable route of the form `/…/{asset_id}`, so `asset_id` is
already the public identifier; a surrogate would add a resolution step to every lookup and to the
self-referencing foreign key without changing what the routes expose.

The brief never designates a key — it states only that "Asset IDs must be unique" (§4.1) and hands
schema design to us (§6). §2's count of "220 fictional assets" matches the number of distinct
`asset_id` values in the file exactly, which corroborates the choice without mandating it.

## Consequences

If upstream ever changes its identifier scheme, or a second source system collides, the migration is
painful — the key cascades through `parent_asset_id` on every child row. That is the cost we accepted
in exchange for a schema a reviewer can read directly. It belongs in `KNOWN_LIMITATIONS.md`.

Two related questions are deliberately left open rather than constrained: `serial_number` is
near-unique in the supplied data but is treated as an attribute, since a second source system could
legitimately reuse one; and `asset_id` uniqueness is case-sensitive, which the data supports but the
brief never states.
