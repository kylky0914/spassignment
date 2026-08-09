# Known limitations

What this application does not do, what gives out first, and what it would cost to change. Required
by §9.

Everything here is a decision rather than an oversight — where a limitation was accepted deliberately
the reasoning is recorded, and where it has a removal path that path is stated.

---

## Scale and performance

### The root list is unpaginated

`GET /api/assets/roots` returns every Substation in one response, and the explorer renders all of
them. This is the **first thing that will give out** as the register grows: at a few hundred
Substations it is fine, at tens of thousands the first paint becomes large and slow.

**Removal path:** the `{ "items": [...] }` envelope was chosen specifically so adding pagination is
additive rather than a breaking change — add `nextCursor` alongside `items` and the existing clients
keep working.

### The per-upload cap is 2,000 rows

An upload of more than 2,000 data rows is refused whole. A large register is therefore reached over
several Imports rather than one.

**Removal path, in order of cost:** the write is currently a single multi-row `INSERT … VALUES …
ON CONFLICT`, whose parameter count scales with row count. First switch that statement to `unnest`
arrays, which removes the parameter ceiling. Only beyond that is `COPY` into a staging table worth
reaching for. Note the validation fixpoint holds the whole file in memory and walks it repeatedly, so
raising the cap substantially would want that revisited too.

### Descendant counts are computed per request

No counter column, no trigger, no closure table. Each request runs a recursive query scoped to that
Asset's subtree, so the cost is bounded by fan-out rather than by the total number of Assets — but it
is not free, and a much deeper or much wider hierarchy is where this would need revisiting.

Maintaining counts on write was considered and declined: it would add a second thing to keep correct
on every import, to make a read cheaper that is not currently slow.

### The trigram indexes do nothing at fixture scale

PostgreSQL declines them outright at 220 rows and chooses a sequential scan, which is the right call.
They are insurance against growth rather than a fix for a measured problem — the numbers are in
[`ARCHITECTURE.md`](./ARCHITECTURE.md#search-the-honest-version).

---

## Data model

### `asset_id` is the primary key, with no surrogate

It is the identifier the brief, the CSV, the API and the URLs all use, and adding a surrogate key
would mean carrying two identities with no current use for the second.

**The cost is real and worth naming:** if an upstream system ever renames an Asset, that is not an
`UPDATE` — it is a migration touching the primary key, the `UNIQUE (asset_id, asset_type)` shadow
key, and every `parent_asset_id` referencing it. The composite foreign key makes this safe but not
cheap.

### `asset_id` uniqueness is case-sensitive

`SS-001` and `ss-001` are two different Assets as far as the database is concerned, because the
primary key is a plain `text` column with default collation. Search is case-insensitive, so a user
searching `ss-001` finds both — but an import containing both would store both rather than treating
the second as a duplicate.

No upstream system seen so far emits mixed-case identifiers, so this is recorded rather than fixed. A
`CITEXT` column or a `lower(asset_id)` unique index would close it.

### `serial_number` is an Attribute Field, not a key

It is treated as ordinary mutable data: an import may overwrite it, and nothing enforces uniqueness
across Assets. If serial numbers are meant to be unique equipment identifiers, that constraint does
not exist here.

### `parent_type` is denormalised

It carries no independent information — it exists solely so the composite foreign key can catch a
`parent_asset_id` pointing at a real row of the wrong type. It must be written correctly on every
insert and update, and the foreign key is what guarantees it stays honest.

---

## Operations

### Migrations run at API startup

There is no separate migrate step, which is what makes `docker compose up` the whole contract. This
is a **poor pattern under rolling deploys with multiple replicas**: several instances would attempt
to migrate at once. golang-migrate takes an advisory lock so they would not corrupt each other, but
the losing replicas block on boot, and a long migration becomes a rolling-restart outage.

For anything beyond a single instance, migrations belong in a separate job that runs before the new
version starts.

### Concurrent Imports referencing the same new parent are not coordinated

`store.Import` resolves an unresolved parent's `asset_type` with a plain `SELECT` before its own
`INSERT … ON CONFLICT`, inside its own transaction, with no locking against another Import running at
the same time. If two Imports overlap and one introduces an Asset the other references as a
brand-new parent, the second can commit `parent_type = NULL` for that row and fail
`assets_permitted_parent_check` at commit — which rolls back that Import's **entire** transaction,
rather than producing a clean per-row Rejection for just that one row.

This is a narrow window — it only bites when two Imports overlap in time and reference the same
not-yet-stored `asset_id` — and nothing here assumes concurrent operators, so it is recorded rather
than fixed.

**Removal path:** advisory-lock Imports against each other (the same mechanism already used for
migrations), or re-validate parent existence inside the transaction immediately before commit rather
than trusting the pre-write read.

### No import history

The response to an upload is the only record that it happened. There is no table of past Imports, no
audit trail, and no way to ask "what did we load last Tuesday" after the browser tab is closed —
beyond the structured server logs, which do carry an import identifier on every line.

"Make it clear whether data was committed" is satisfied by the synchronous response, which is why
this was not built.

### No authentication

Explicitly out of scope. There is no auth layer of any kind: anyone who can reach the API can upload
to it. This matters more once cloud deployment (below) puts the API on a public URL than it does
against `localhost`.

### Cloud deployment is bonus scope, and not yet live

CORS middleware and the build-time `VITE_API_BASE_URL` — the two things
[`docs/agents/deploy-flow.md`](./docs/agents/deploy-flow.md) identified as needed before cloud hosting
was possible — are now built. The deploy steps themselves (Cloudflare Pages + Render, both free tier)
are in [`docs/agents/cloud.md`](./docs/agents/cloud.md); whether they have actually been run, and
what the live URLs are, is not something this file tracks — see that document or the README for
current status.

---

## Behaviour worth knowing about

### Validity depends on database state, not only the file

A parent may resolve from what is already stored rather than from the upload, so **the same file can
behave differently on a second Import**. A row rejected the first time for a missing parent passes
once that parent exists.

This is correct and intended, but it means the counts in `docs/csv-findings.md` (203 accepted / 19
rejected) hold only for a first Import into an empty database.

### Deleting is not possible

There is no delete endpoint and no UI for it — editing and deleting individual Assets are out of
scope. An Asset that should no longer exist can only be marked `OUT_OF_SERVICE` via an import.

### Manual tree expansion is discarded on refresh

Branches expanded by hand survive navigating between Assets but not a page reload. Only the selected
Asset's ancestors are restored, since only the selection is in the URL. The requirement is that a
refresh restores the selection and reveals its ancestors, which it does; persisting arbitrary
exploration was not asked for and would mean putting the expanded set in the URL or in storage.

### A row downstream of a cycle is labelled the same as a row inside one

Root Resolution's cycle rejections are always a `DirectRejection` — appropriate for the rows actually
forming the cycle, since no single ancestor's repair clears the rest. But a row whose only problem is
that its parent chain *passes through* a cycle gets the identical label and a message naming the
cycle it walked into, even though fixing the cycle would clear it too — the kind of relationship
`CascadeRejection` exists to describe elsewhere. The row is still correctly excluded from the
Accepted Set; only the Direct/Cascade classification is imprecise here. Cycles are not present in the
supplied fixture, so nothing exercises this distinction today.

### A two-digit year pivot is assumed

`commissioned_date` parses as D/M/YY. Day-first is **proven** by the data — 122 rows have a first
component above 12 — but the century for a two-digit year is not: `09` could be 1909 or 2009. Go's
convention is used (00–68 → 2000s, 69–99 → 1900s) and every date in the supplied file falls in the
2000s, so nothing in the fixture distinguishes it. Equipment commissioned before 1969 would be dated
wrongly.
