# Go backend stack for the grid asset explorer — research notes

Scope: the Go HTTP API that accepts a CSV upload (~220 rows), validates it against domain rules,
stores accepted rows in PostgreSQL, and serves hierarchy browse/search endpoints. This is
**research to support a decision, not the decision itself** — no application code was written for
this task. Claims are sourced against official docs and package READMEs, with URLs and minimum
version requirements noted. Where the docs don't state a number, that gap is called out explicitly.

Context assumed from the brief (`docs/take-home_assignment_kang_yang/ASSIGNMENT.md` §5–§6) and
`docs/research/postgres-hierarchy.md`: **Go 1.26 installed**, Docker + Compose available, ~220-row
CSV import that must be atomic (all-or-nothing per the import-boundary decision made elsewhere),
adjacency-list hierarchy queried via recursive CTEs, max depth 3, five endpoints (`POST
/api/imports`, `GET /api/assets/search?q=`, `GET /api/assets/{id}`, `GET /api/assets/{id}/children`,
`GET /api/assets/{id}/ancestors`). Microservices frameworks, Kubernetes, auth and cloud deployment
are explicitly out of scope (§8). The brief asks for "reasonable separation of concerns without
unnecessary abstraction" (§5) and the author will be interviewed on every decision (§10).

---

## Proposed stack (a proposal, not a decision)

| Layer | Option leaning toward | One-line rationale |
|---|---|---|
| DB access | `pgx/v5` direct (`pgxpool` + plain SQL) | Recursive CTEs are raw SQL either way; an ORM buys nothing and `sqlc` is a viable middle ground worth considering |
| Batch insert | Multi-row `INSERT ... VALUES (...), (...)` inside one transaction, or `pgx.Batch` | 220 rows is far below where `COPY`'s advantages appear, and `COPY` doesn't return generated data the way `INSERT ... RETURNING` does |
| Transactions | `pgxpool.Pool.BeginTxFunc` / manual `Begin` + `defer tx.Rollback(ctx)` + `Commit` | Standard pgx idiom for "validate then commit-or-rollback" without leaking a transaction on an error path |
| Migrations | `golang-migrate` | Plain `.up.sql`/`.down.sql` files, `embed.FS` support, a documented Compose init pattern; `goose` is a close second |
| HTTP routing | stdlib `net/http.ServeMux` (Go 1.22+) | Method + wildcard patterns (`GET /api/assets/{id}/children`) now ship in the standard library; five endpoints don't justify a router dependency |
| CSV parsing | stdlib `encoding/csv`, with a manual line-number wrapper | Stdlib covers structure; line-number tracking needs ~10 lines of wrapper code either way |
| Logging | stdlib `log/slog` | Structured logging is stdlib since Go 1.21; nothing external needed at this scale |
| Testing | stdlib `testing` + table-driven tests; `testify` optional for assertions; Compose-managed Postgres for integration tests | `testcontainers-go` is more hermetic but a Compose Postgres is what a reviewer already has running and is simpler to explain |

Every row above is discussed with alternatives, code shape, and an explicit "what scale would
change this" note in its section below.

---

## 1. DB access layer — `pgx/v5` vs `sqlc` vs `gorm`

**Decisive consideration per the brief:** all three query patterns needed here (ancestors,
children, per-substation counts) are recursive CTEs (`WITH RECURSIVE ...`), and no Go ORM turns
a recursive CTE into a chained method call — you write it as a SQL string either way. That
collapses most of the usual "ORM vs. raw SQL" argument down to: how much machinery do you want
wrapped around a SQL string you were always going to write by hand?

Minimum Go versions (from each module's `go.mod`, checked directly): `pgx/v5` requires **Go
1.25+**, `gorm.io/gorm` requires **Go 1.18+**. `sqlc` is a code generator, not a runtime
dependency, so it has no Go-version floor of its own — it just needs a driver package
(`database/sql`, or `pgx/v5` as its `sql_package`) that does. All three are compatible with the
installed **Go 1.26**.

### 1.1 `pgx/v5` direct

Query with a pool, scanning into variables or structs by hand:

```go
conn, err := pgx.Connect(context.Background(), os.Getenv("DATABASE_URL"))
// or: pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
defer conn.Close(context.Background())

var name string
var weight int64
err = conn.QueryRow(context.Background(),
    "select name, weight from widgets where id=$1", 42).Scan(&name, &weight)
```
— [pkg.go.dev/github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5)

The recursive CTE for ancestors (from `docs/research/postgres-hierarchy.md`) is passed straight
through as a string, exactly as it would be run in `psql`:

```go
rows, err := conn.Query(ctx, `
    WITH RECURSIVE ancestors AS (
        SELECT id, asset_type, name, parent_id, 0 AS depth
        FROM assets WHERE id = $1
      UNION ALL
        SELECT a.id, a.asset_type, a.name, a.parent_id, anc.depth + 1
        FROM assets a JOIN ancestors anc ON a.id = anc.parent_id
    )
    SELECT id, asset_type, name, depth FROM ancestors ORDER BY depth DESC`, assetID)
```

Transactions (Section 3 covers this in depth):

```go
tx, err := conn.Begin(context.Background())
if err != nil { return err }
defer tx.Rollback(context.Background())
_, err = tx.Exec(context.Background(), "insert into foo(id) values (1)")
if err != nil { return err }
err = tx.Commit(context.Background())
```
— [pkg.go.dev/github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5)

`pgx.BeginTxFunc`/`pgx.BeginFunc` wrap the same pattern in a closure so rollback-on-error can't be
forgotten (see Section 3).

### 1.2 `sqlc`

`sqlc` generates typed Go from SQL you write yourself — the workflow is: write `query.sql`
annotated with `-- name: X :one`/`:many`, run `sqlc generate`, call the generated method.

```yaml
# sqlc.yaml
version: "2"
sql:
  - engine: "postgresql"
    queries: "query.sql"
    schema: "schema.sql"
    gen:
      go:
        package: "tutorial"
        out: "tutorial"
        sql_package: "pgx/v5"
```
```sql
-- name: GetAuthor :one
SELECT * FROM authors WHERE id = $1 LIMIT 1;
```
— [docs.sqlc.dev, Getting started with PostgreSQL](https://docs.sqlc.dev/en/stable/tutorials/getting-started-postgresql.html)

Because `sqlc` operates on arbitrary SQL text, a `WITH RECURSIVE ancestors AS (...)` query is just
another `.sql` file with a `-- name: GetAncestors :many` annotation — sqlc infers the returned
columns and generates a matching struct. There's no special recursive-CTE support because none is
needed: sqlc never interprets the query, it only parses it well enough to infer types.

Transactions use a `WithTx` wrapper around the generated `Queries` struct:

```go
tx, err := db.Begin()
defer tx.Rollback()
qtx := queries.WithTx(tx)
r, err := qtx.GetRecord(ctx, id)
// ...
return tx.Commit()
```
— [docs.sqlc.dev, Database transactions](https://docs.sqlc.dev/en/stable/howto/transactions.html)
(the same pattern applies against `pgx/v5`'s `Tx`, with `Begin(ctx)`/`Rollback(ctx)`).

### 1.3 `gorm`

GORM's chained query builder (`db.Where(...).Find(...)`) has no representation for a recursive
CTE — there is no `.WithRecursive()` method in the public API. The documented escape hatch is raw
SQL plus `Scan`:

```go
type AncestorRow struct {
    ID, AssetType, Name string
    Depth               int
}
var rows []AncestorRow
db.Raw(`WITH RECURSIVE ancestors AS (...) SELECT id, asset_type, name, depth FROM ancestors`,
    assetID).Scan(&rows)
```
— pattern per [gorm.io/docs/sql_builder.html](https://gorm.io/docs/sql_builder.html) (`Raw`/`Scan`);
GORM's docs do not show a recursive-CTE example specifically, but `Raw` accepts any SQL string.

Self-referencing parent/child would use a `belongs to` association — GORM's docs don't show a
self-referencing example directly, but the documented `belongs to` shape extends naturally:

```go
type Asset struct {
    ID       string
    ParentID *string
    Parent   *Asset `gorm:"foreignKey:ParentID"`
}
```
— pattern extended from [gorm.io/docs/belongs_to.html](https://gorm.io/docs/belongs_to.html)

That association is useless for the four required queries, though — none of them is "load one
row's immediate parent," they're all N-hop traversals, so the association mapping GORM is built
around never gets exercised. Its `Transaction` helper is convenient:

```go
db.Transaction(func(tx *gorm.DB) error {
    if err := tx.Create(&Animal{Name: "Giraffe"}).Error; err != nil {
        return err // rolls back
    }
    return nil // commits
})
```
— [gorm.io/docs/transactions.html](https://gorm.io/docs/transactions.html)

### Verdict at this scale

| | Ancestors/children CTE | Transactions | What you're paying for |
|---|---|---|---|
| `pgx/v5` | Raw SQL string, `Scan` into variables/structs by hand | `Begin`/`Commit`/`Rollback` or `BeginTxFunc` closure | Nothing extra — write SQL, write scan code |
| `sqlc` | Raw SQL string in a `.sql` file, generates the scan code for you | `queries.WithTx(tx)` wrapper, same underlying `pgx`/`database/sql` tx | A build step (`sqlc generate`) and a generated-code directory, in exchange for not hand-writing `Scan()` calls and getting compile-time column/type checking |
| `gorm` | Same raw SQL escape hatch as `pgx`, via `Raw().Scan()` — the ORM layer (associations, chained `Where`) is bypassed entirely for this query | `db.Transaction(func(tx *gorm.DB) error {...})` | A full ORM (model tags, association mapping, hooks, migrations via `AutoMigrate`) whose main features — the query builder and association loading — are not used by the two hierarchy queries that matter most |

**Bottom line:** since every hierarchy query is a hand-written recursive CTE regardless of layer,
`gorm` is buying convenience (`db.Transaction`, `AutoMigrate`, association helpers) that this
project's read path never uses, while adding its own query-building abstraction that has to be
learned and worked around for the one thing (`Raw`) that actually matters here — that's the
"unnecessary abstraction" the brief warns against. The real choice is between **`pgx/v5` direct**
(smallest surface, most boilerplate `Scan()` calls — for ~5 endpoints and ~4 query shapes, this is
not much boilerplate) and **`sqlc`** (a thin code-generation step that removes the `Scan()`
boilerplate and catches column/type mismatches at generate-time, at the cost of a generated-code
directory and a build step to explain in an interview). `gorm` earns its place when the project
has many CRUD-shaped entities with real relational structure the query builder can exploit and
where `AutoMigrate`-driven schema evolution matters more than transaction/CTE control — neither is
true of five endpoints over one self-referencing table.

## 2. Atomic batch insert — `CopyFrom` vs `Batch` vs multi-row `INSERT`

**~220 rows, all-or-nothing.** The three pgx-native options, and the one non-obvious finding that
should drive the choice more than raw throughput:

### 2.1 The FK-ordering asymmetry (the decisive finding)

`docs/research/postgres-hierarchy.md` §3.3 established empirically (PostgreSQL 16.14) that a
**single multi-row `INSERT`** sidesteps the CSV's "child may appear before its parent" case for
free, because PostgreSQL's default (non-deferred) FK check for a multi-row `INSERT` validates
against the table state *after all rows in that one statement are written* — `VALUES` order inside
the statement doesn't matter. Two **separate** `INSERT` statements in the same transaction, by
contrast, fail immediately if the child's statement runs before the parent's.

`CopyFrom` and `pgx.Batch` do not get the multi-row-`INSERT` exemption, because of how PostgreSQL
implements FK checking — confirmed directly against the docs:

> "`COPY FROM` will invoke any triggers and check constraints on the destination table."
> "The `COPY FROM` command physically inserts input rows into the table as it progresses."
— [PostgreSQL 18 docs, COPY](https://www.postgresql.org/docs/current/sql-copy.html)

> "when you load data into a table with existing foreign key constraints, each new row requires an
> entry in the server's list of pending trigger events (since it is the firing of a trigger that
> checks the row's foreign key constraint)."
— [PostgreSQL 18 docs, 14.4.4. Remove Foreign Key Constraints](https://www.postgresql.org/docs/current/populate.html)

FK constraints are themselves implemented as triggers, and both `COPY` and `pgx.Batch` (queued,
individually-executed statements — see 2.3) fire that trigger **per row as it lands**, exactly like
the "two separate statements" case that failed order-independence in the prior test. So: **only a
single multi-row `INSERT` gets automatic order-independence; `CopyFrom` and `Batch` both need the
rows pre-sorted (parents before children) or the FK declared `DEFERRABLE INITIALLY DEFERRED`.**
In this project that's moot in practice — `postgres-hierarchy.md` also established that a full
graph pass (topological sort / cycle detection) is required before persistence anyway, to catch
root-resolution failures no per-row check can see, so the accepted rows arrive at the DB layer
already ordered regardless of which insert mechanism is used. But it's a subtlety worth stating
explicitly in an interview, since the brief specifically grades "order independence" (§10) and a
reach for `CopyFrom`/`Batch` without pre-sorting would silently reintroduce the bug the brief is
testing for.

### 2.2 `pgx.CopyFrom`

```go
copyCount, err := conn.CopyFrom(ctx, pgx.Identifier{"assets"},
    []string{"asset_id", "asset_type", "parent_id"},
    pgx.CopyFromRows(rows))
```
— [pkg.go.dev/github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5)

- **No `RETURNING` support.** Confirmed against the docs: `COPY` only accepts a `RETURNING`-bearing
  subquery for `COPY (INSERT ... RETURNING ...) TO ...` (copying *out*), not for `COPY table FROM`
  (copying *in*) — [PostgreSQL 18 docs, COPY](https://www.postgresql.org/docs/current/sql-copy.html).
  If the schema needs a DB-generated value back per row (a serial import-row id, a timestamp), a
  follow-up `SELECT` is needed; if `asset_id` is caller-supplied (as the CSV already provides it),
  this doesn't come up.
- **Enum wrinkle:** if the schema uses a native `CREATE TYPE ... AS ENUM` for `asset_type`/status
  (an open option per `postgres-hierarchy.md` §5) rather than `text` + `CHECK`, the enum type must
  be explicitly registered with pgx's type map before `CopyFrom` will accept it, since `CopyFrom`
  requires the binary protocol for every column. `text`+`CHECK` has no such requirement.
- **Where its advantage actually shows up:** a third-party benchmark (not official docs — treat as
  illustrative, not authoritative) measured `CopyFrom` at ~357k rows/sec vs. `SendBatch`'s ~57k
  rows/sec at 50,000 rows, but at 500 rows the gap was 3.2ms vs. 12ms — both imperceptible to a
  human clicking "upload." ([Gold Lapel benchmark](https://goldlapel.com/grounds/go-postgres/pgx-bulk-insert-benchmarks)).
  The PostgreSQL docs' own bulk-load guidance is calibrated for "millions of rows," where the FK
  trigger-event queue can exhaust memory and dropping/recreating the FK becomes *necessary, not
  just desirable* — [PostgreSQL 18 docs, 14.4.4](https://www.postgresql.org/docs/current/populate.html).
  None of that applies at 220 rows.

### 2.3 `pgx.Batch` / `SendBatch`

```go
batch := &pgx.Batch{}
for _, r := range rows {
    batch.Queue("INSERT INTO assets (...) VALUES ($1,$2,$3) RETURNING asset_id",
        r.ID, r.Type, r.ParentID).QueryRow(func(row pgx.Row) error {
        return row.Scan(&r.InsertedID)
    })
}
err := conn.SendBatch(ctx, batch).Close()
```
— shape per [pkg.go.dev/github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5)

- **`RETURNING` works per-row** via the `.QueryRow(callback)` hook on each queued statement — the
  one clear advantage over `CopyFrom` when generated values are needed back.
- **Implicit transaction, but per-statement FK checks.** The docs state: "All queries are run in an
  implicit transaction unless explicit transaction control statements are executed" — [pkg.go.dev,
  `Conn.SendBatch`](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.SendBatch). That means a failure
  partway through *will* roll back everything already run in the batch (good for "all-or-nothing"),
  but each queued `INSERT` is still checked against the table as it lands (per 2.1), inheriting the
  ordering caveat.
- 220 queued statements is a reasonable size for `Batch`; it stops being a good fit only well before
  network-round-trip savings matter at this row count anyway.

### 2.4 Multi-row `INSERT ... VALUES (...), (...) RETURNING ...`

```sql
INSERT INTO assets (asset_id, asset_type, parent_id, ...)
VALUES ($1,$2,$3), ($4,$5,$6), ...
RETURNING asset_id;
```

- Single statement, so implicitly atomic without any extra transaction ceremony, **and** gets the
  FK order-independence exemption in 2.1 for free.
- `RETURNING` works directly — one round trip returns all generated/echoed values.
- **Ceiling:** PostgreSQL's parameter limit is 65,535 per statement (`$1`...`$65535`). At ~10
  columns per row that's a ceiling around 6,500 rows per statement — nowhere near a constraint at
  220 rows, but the reason this approach stops scaling and `CopyFrom`/`Batch` take over at real bulk
  volumes (confirmed in the same third-party benchmark above, which noted multi-row `INSERT`
  "exceeds the 65,535-parameter protocol limit at 50,000 rows with 3 columns/row").

### Verdict at ~220 rows

| | `RETURNING` | FK order-independence | Where it wins |
|---|---|---|---|
| Multi-row `INSERT` | Yes, directly | **Yes, for free** | Simplest code, single statement, fits comfortably under the parameter ceiling at 220 rows |
| `pgx.Batch` | Yes, per-row callback | No — needs pre-sorted rows or deferred FK | Only pays off over multi-row `INSERT` if the statement text must vary per row (it doesn't here — one shape, `assets` table) |
| `pgx.CopyFrom` | **No** | No — needs pre-sorted rows or deferred FK | Bulk-load throughput at volumes far above 220; also no natural place to enforce the recursive hierarchy check at insert time |

**Bottom line:** for ~220 rows that must all land or none and where the accepted set is already
topologically sorted by the required validation pass, a **single multi-row `INSERT ... RETURNING`
inside one transaction** is the simplest option that is *also* correct without extra safeguards.
`CopyFrom`'s throughput advantage is real but only visible at volumes (tens of thousands of rows)
this project's dataset is roughly three orders of magnitude below — reaching for it here would be
optimizing for a size the domain rules (§3, depth ≤ 3) guarantee will never occur.

## 3. Transaction boundaries — validate-then-commit-or-rollback

The requirement (brief §4.1/§4.2): "validate everything, then commit or roll back atomically" and
"make it clear whether data was committed." Two idiomatic pgx shapes cover this without leaking a
transaction on an error path.

### 3.1 Manual `Begin`/`defer Rollback`/`Commit`

The core idiom, straight from pgx's own doc comment:

```go
tx, err := conn.Begin(ctx)
if err != nil {
    return err
}
// Rollback is safe to call even if the tx is already closed, so if
// the tx commits successfully, this is a no-op.
defer tx.Rollback(ctx)

_, err = tx.Exec(ctx, "insert into foo(id) values (1)")
if err != nil {
    return err // deferred Rollback() runs, tx never commits
}

err = tx.Commit(ctx)
if err != nil {
    return err
}
```
— [pkg.go.dev/github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5) (`Tx` doc comment)

The key guarantee that makes this safe rather than merely conventional: **`Rollback` and `Commit`
are each safe to call on an already-closed `Tx`** — both return an `ErrTxClosed`-wrapped error in
that case, which the deferred call simply discards. So `defer tx.Rollback(ctx)` immediately after a
successful `Begin` is the standard way to guarantee **no code path leaves a transaction open**:
every `return err` before `Commit` triggers a real rollback; the one `return` *after* a successful
`Commit` triggers a harmless no-op rollback attempt against an already-closed tx.

Applied to this project's shape — parse CSV, run full validation (per-row rules + graph pass for
cycles/root-resolution per `docs/csv-findings.md`), and only then touch the DB:

```go
tx, err := pool.Begin(ctx)
if err != nil {
    return nil, fmt.Errorf("begin import tx: %w", err)
}
defer tx.Rollback(ctx)

if _, err := tx.Exec(ctx, insertSQL, args...); err != nil {
    return nil, fmt.Errorf("insert assets: %w", err) // rolled back on return
}

if err := tx.Commit(ctx); err != nil {
    return nil, fmt.Errorf("commit import: %w", err)
}
```

Because validation (the expensive, error-prone part per the brief's 15% weighting on CSV rules)
happens **before** `Begin` is ever called, the transaction's lifetime is short and its only two
outcomes are "insert the already-validated rows" or "roll back" — there's no path where invalid
rows reach the DB and get rolled back after the fact; they never get an `INSERT` attempted for them
in the first place. This matches the "make it clear whether data was committed" requirement: the
import handler can report `committed: true/false` directly from whether `Commit` returned `nil`.

### 3.2 `pgx.BeginTxFunc` / pool equivalent

```go
err = pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{}, func(tx pgx.Tx) error {
    _, err := tx.Exec(ctx, insertSQL, args...)
    return err // non-nil => automatic rollback; nil => automatic commit
})
```
— [pkg.go.dev/github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5)

`BeginTxFunc` wraps the same `Begin`/`defer Rollback`/`Commit` shape in a closure: a non-nil return
rolls back, a nil return commits, and the rollback-on-panic/error path can't be forgotten because
it's handled once, in the library, rather than at every call site. For a single import endpoint
this is a matter of taste over 3.1 — both give the same atomicity guarantee — but it becomes more
valuable if the codebase ends up with several transactional operations, since it removes the
`defer tx.Rollback(ctx)` boilerplate from each one.

### Applied to "validate everything, then commit or roll back"

The natural shape for `POST /api/imports` given both the brief and `docs/csv-findings.md`'s
finding that validation requires a full graph pass (not just per-row checks):

1. Parse CSV into rows (Section 6), tracking original line numbers.
2. Run all per-row + relational validation **in memory**, against parsed rows plus (if the
   all-or-nothing/partial import decision requires it) existing DB state — no transaction open yet.
3. If any row fails and the chosen import mode is all-or-nothing: return the rejection report,
   touch the DB not at all.
4. Otherwise, open exactly one transaction, insert the accepted set (Section 2), commit.
5. Report `total`, `imported`, `rejected`, and whether the transaction committed.

This keeps the transaction's job to exactly one thing — persist an already-known-good set of
rows — which is what keeps it short-lived and avoids the classic failure mode of holding a
transaction open across slow, fallible work (CSV parsing, graph traversal) that has nothing to do
with the database.

## 4. Migrations — `golang-migrate` vs `goose` vs `atlas` vs gorm `AutoMigrate`

Kept brief per the brief's own technical expectation (§5): "PostgreSQL persistence with migrations
or reproducible schema setup" — for a project this size the tool matters far less than that
up/down + startup story exists and is documented.

### 4.1 `golang-migrate`

Plain versioned `.up.sql`/`.down.sql` file pairs, timestamp- or sequence-prefixed:
`000001_create_assets.up.sql` / `000001_create_assets.down.sql`.

Embed the migrations into the binary via the `iofs` source driver:

```go
//go:embed migrations/*.sql
var fs embed.FS

d, err := iofs.New(fs, "migrations")
m, err := migrate.NewWithSourceInstance("iofs", d,
    "postgres://user@host/db?sslmode=disable")
err = m.Up()
```
— [pkg.go.dev, `.../v4/source/iofs`](https://pkg.go.dev/github.com/golang-migrate/migrate/v4/source/iofs)

Compose-startup pattern: run the official `migrate/migrate` CLI image as a one-shot service (or an
init step) pointed at a mounted migrations directory before the app container starts, or call
`m.Up()` from the app's own `main()` at boot — both are common; the CLI-container approach keeps
the app binary's startup path free of migration logic — [github.com/golang-migrate/migrate](https://github.com/golang-migrate/migrate).

### 4.2 `goose`

Single-file migrations with `-- +goose Up` / `-- +goose Down` annotations in one `.sql` file
(vs. golang-migrate's paired files) — a matter of taste. `embed.FS` is supported for *applying*
migrations (not for `goose create`/`fix`, which still need a real filesystem):

```go
//go:embed migrations/*.sql
var embedMigrations embed.FS

goose.SetBaseFS(embedMigrations)
goose.SetDialect("postgres")
err := goose.Up(db, "migrations")
```
— [github.com/pressly/goose](https://github.com/pressly/goose)

### 4.3 `atlas`

Schema-diffing rather than hand-written migrations: Atlas computes the diff between a declared
desired-state schema and the live database and generates the migration. It has first-class
integrations for both `golang-migrate` and GORM (planning migrations *for* AutoMigrate's schema) —
[atlasgo.io/guides/migration-tools/golang-migrate](https://atlasgo.io/guides/migration-tools/golang-migrate),
[atlasgo.io/guides/orms/gorm/getting-started](https://atlasgo.io/guides/orms/gorm/getting-started).
This is real power for a schema that changes often and needs to catch destructive diffs
automatically — it's also the heaviest option here to explain in an interview for a schema that,
per the brief, has one table family and doesn't change post-submission.

### 4.4 gorm `AutoMigrate`

```go
db.AutoMigrate(&Asset{})
```

Per GORM's own docs: AutoMigrate "will create tables, missing foreign keys, constraints, columns
and indexes... [but] **won't** delete unused columns to protect your data" — [gorm.io/docs/migration.html](https://gorm.io/docs/migration.html).
There is no documented "down" direction at all — it is a one-way, best-effort schema sync, not a
migration history. Only a coherent choice if `gorm` is already the DB-access layer (Section 1);
it's the weakest fit for the brief's explicit ask for "migrations" with reproducible up/down state.

### Verdict

For one schema (`assets` + whatever import-audit table the transaction design needs) that's written
once and not expected to evolve mid-assessment, **`golang-migrate`** is the least ceremony that
still gives real up/down files, a Docker-friendly CLI, and `embed.FS` support — and it's the
industry-default choice, which matters for "a reviewer can clone and run this." `goose` is an
equally reasonable pick (arguably nicer single-file migrations); reach for **`atlas`** only once
schema changes are frequent enough that diff-generation and destructive-change detection start
paying for their setup cost — not the case for a fixed five-table schema submitted once.

## 5. HTTP routing — stdlib `net/http.ServeMux` vs `chi`

Go 1.22 (well below the installed **Go 1.26**) added method- and wildcard-aware patterns straight
into `net/http.ServeMux`, which changes this trade-off from what it was pre-1.22.

### 5.1 Pattern syntax (stdlib, Go 1.22+)

```go
mux := http.NewServeMux()
mux.HandleFunc("POST /api/imports", handleImport)
mux.HandleFunc("GET /api/assets/search", handleSearch)
mux.HandleFunc("GET /api/assets/{id}", handleGetAsset)
mux.HandleFunc("GET /api/assets/{id}/children", handleChildren)
mux.HandleFunc("GET /api/assets/{id}/ancestors", handleAncestors)

func handleChildren(w http.ResponseWriter, r *http.Request) {
    id := r.PathValue("id")
    // ...
}
```
— [pkg.go.dev/net/http#ServeMux](https://pkg.go.dev/net/http#ServeMux),
[go.dev/blog, Routing Enhancements for Go 1.22](https://go.dev/blog/routing-enhancements)

Syntax notes directly relevant to the five required endpoints:
- `METHOD /path` restricts by HTTP method; an unmatched method on a matched path returns
  **405 with an `Allow` header** automatically — no manual `if r.Method != "GET"` needed.
- `{id}` matches exactly one path segment (`/api/assets/{id}` matches `/api/assets/PNL-1`, not
  `/api/assets/PNL-1/children` — that's a separate, more specific pattern, matched correctly by
  Go's precedence rule, not by registration order).
- `{name...}` (trailing dots) matches multiple remaining segments — not needed for this API's flat
  `/assets/{id}[/children|/ancestors]` shape.
- `{$}` anchors an exact end-of-path match (e.g. `/api/assets/{$}` matches only `/api/assets`, not
  `/api/assets/anything`) — useful if a bare collection route needs to be distinguished from `/search`.
- **Precedence is "most specific wins," not registration order**; patterns that overlap with
  neither more specific than the other **panic at startup (registration time)**, not silently at
  request time — a safety property regex-based routers don't universally offer.
  `r.PathValue(name)` reads a captured wildcard.

### 5.2 What `chi` adds

```go
r := chi.NewRouter()
r.Use(middleware.Logger)
r.Route("/api/assets/{id}", func(r chi.Router) {
    r.Get("/", getAsset)
    r.Get("/children", getChildren)
})
// chi.URLParam(r, "id") reads the wildcard
```
— [github.com/go-chi/chi](https://github.com/go-chi/chi)

`chi`'s real value-adds over the stdlib mux are: composable middleware chaining (`r.Use(...)`),
route grouping/mounting for large APIs, and a slightly more ergonomic nested-route builder. None
of the wildcard/method matching this project needs requires `chi` any more post-1.22 — that was
`chi`'s core reason for existing pre-1.22, when stdlib routing had neither method nor wildcard
patterns.

### Verdict at 5 endpoints

| | Method matching | Path wildcards | Middleware chaining | Dependency footprint |
|---|---|---|---|---|
| stdlib `ServeMux` (1.22+) | Yes, `"GET /path"` | Yes, `{id}` via `PathValue` | Manual (wrap handlers by hand, or a tiny `func(http.Handler) http.Handler` helper) | Zero — already in the standard library |
| `chi` | Yes | Yes, `chi.URLParam` | Built-in, composable | One small, stable dependency |

**Bottom line:** for five flat, non-nested endpoints, stdlib's Go 1.22+ `ServeMux` expresses every
required route directly — `GET /api/assets/{id}/children` is literally the pattern string. The
only thing `chi` still buys here is middleware chaining, and this API needs at most a couple of
cross-cutting concerns (structured request logging via `log/slog`, maybe a panic-recovery wrapper)
— both are a few lines of `func(http.HandlerFunc) http.HandlerFunc` wrapping, not a reason to add a
router dependency. **What would change the answer:** a much larger route surface with deep nesting
and nested middleware scoping (e.g. per-resource auth or per-group logging), or a need for
constrained/typed wildcards (numeric-only IDs, regex segments) that stdlib's matcher doesn't
support — neither applies to this brief (§8 explicitly excludes auth).

## 6. CSV parsing and error reporting — `encoding/csv` + `log/slog`

### 6.1 `encoding/csv` basics

```go
r := csv.NewReader(file)
header, err := r.Read()          // no special header API — read the first record yourself
for {
    record, err := r.Read()
    if err == io.EOF {
        break
    }
    if err != nil {
        // malformed CSV syntax (bad quoting, wrong field count) — see 6.2
    }
    // record is []string
}
```
— [pkg.go.dev/encoding/csv](https://pkg.go.dev/encoding/csv)

`FieldsPerRecord`: "If `FieldsPerRecord` is positive, `Read` requires each record to have the given
number of fields. If `FieldsPerRecord` is 0 [the default], `Read` sets it to the number of fields
in the first record, so that future records must have the same field count. If negative, no check
is made." — [pkg.go.dev/encoding/csv](https://pkg.go.dev/encoding/csv). Practical effect for this
project: leaving the default (0) means the header row's column count becomes the enforced count
for every data row for free — a malformed row with the wrong number of commas surfaces as
`ErrFieldCount` from `Read` itself, before any domain validation runs.

### 6.2 The line-number problem (the section's central question)

**`csv.Reader` does not expose the line number of a successfully-read record.** This is a
long-standing, acknowledged gap, not an oversight on the researcher's part — there are two open
upstream feature requests asking for exactly this:
[golang/go#26679](https://github.com/golang/go/issues/26679) and
[golang/go#44221](https://github.com/golang/go/issues/44221), both titled around "getting a line
number of current record."

What *does* exist, and why it doesn't solve this project's need:

- **`ParseError`** — returned by `Read` on a syntax-level parse failure — does carry `Line` and
  `StartLine int` fields (1-indexed): `type ParseError struct { StartLine, Line, Column int; Err
  error }` — [pkg.go.dev/encoding/csv](https://pkg.go.dev/encoding/csv). But this only fires for
  malformed CSV *syntax* (unterminated quotes, wrong field count) — the great majority of this
  project's validation failures (bad `asset_type`, negative `rating_kva`, unresolvable `parent_id`)
  are on **syntactically well-formed rows that `Read` returns successfully with `err == nil`**, so
  there's no `ParseError` to read a line number from.
- **`Reader.InputOffset() int64`** (Go 1.19+) — "returns the input stream byte offset of the
  current reader position... the location of the end of the most recently read row and the
  beginning of the next row" — [pkg.go.dev/encoding/csv#Reader.InputOffset](https://pkg.go.dev/encoding/csv#Reader.InputOffset).
  A *byte* offset, not a line number — usable to reconstruct a line number only by separately
  counting newlines up to that offset, which is more machinery than this dataset needs.

**The practical fix, used throughout the Go community for this exact gap:** maintain your own
counter alongside the `Read` loop.

```go
lineNumber := 1 // header is physical line 1
for {
    record, err := r.Read()
    lineNumber++ // this record's physical line, assuming no embedded newlines in a field
    if errors.Is(err, io.EOF) {
        break
    }
    if err != nil {
        var pe *csv.ParseError
        if errors.As(err, &pe) {
            report(pe.StartLine, nil, err.Error()) // trust the parser's own line number here
            continue
        }
        return err
    }
    if rowErr := validate(record); rowErr != nil {
        report(lineNumber, record[idAsset], rowErr.Error())
    }
}
```

The one caveat worth stating explicitly (and the reason this isn't simply "correct by
construction"): a plain per-`Read()` counter equals the true physical line number only if no field
contains an embedded newline inside a quoted value — if it did, one `Read()` call would consume
more than one physical line, and the counter would drift from the file's real line numbers.
**Verified directly against the supplied fixture in this session:** `grid_assets.csv` has 222
physical newlines for 223 CSV records (header + 222 data rows) and zero fields containing an
embedded newline character — so the simple per-`Read()` counter is exactly correct for this
dataset, not just a probably-fine approximation. The more rigorous (`InputOffset` + newline
counting) approach would only be needed if a future upstream export started quoting multi-line
values.

### 6.3 `log/slog` for rejection logging

Structured logging is stdlib since **Go 1.21** — no dependency needed:

```go
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
logger.Warn("row rejected",
    slog.Int("csv_line", lineNumber),
    slog.String("asset_id", assetID), // may be empty/unknown per brief §4.2
    slog.String("reason", rowErr.Error()),
)
```
— [pkg.go.dev/log/slog](https://pkg.go.dev/log/slog)

`logger.With(slog.String("import_id", importID))` produces a child logger carrying that field on
every subsequent call — a natural fit for tagging every rejection log line within one import run
without repeating the field, and for correlating "which import produced these rejections" if logs
are later aggregated. `slog.NewJSONHandler` output is what the brief's "appropriate logs" (§10,
Logging & Unit Tests, 10%) most likely wants to see for a server-side log stream — machine-parseable, one
JSON object per rejection — while the same rejections are also returned in the HTTP response body
per §4.2's "report the original CSV row, asset ID where available, and a meaningful validation
message." The two are complementary, not redundant: the API response is for the uploading user, the
`slog` line is for whoever operates the service.

## 7. Testing — stdlib vs `testify`, `testcontainers-go` vs Compose Postgres

Minimum Go versions: `testify` supports **Go 1.19+**; `testcontainers-go` requires **Go 1.25+**
(per its `go.mod`). Both are well under the installed Go 1.26.

### 7.1 Table-driven tests (stdlib convention either way)

The canonical shape, straight from the Go wiki, applies identically whether assertions are stdlib
or `testify`:

```go
var validateTests = []struct {
    name    string
    row     AssetRow
    wantErr string
}{
    {"negative rating_kva rejected", AssetRow{RatingKVA: -1}, "rating_kva must not be negative"},
    {"unknown asset_type rejected", AssetRow{Type: "FOO"}, "unsupported asset_type"},
}

func TestValidateRow(t *testing.T) {
    for _, tt := range validateTests {
        t.Run(tt.name, func(t *testing.T) {
            err := validateRow(tt.row)
            if err == nil || err.Error() != tt.wantErr {
                t.Errorf("got %v, want %q", err, tt.wantErr)
            }
        })
    }
}
```
— [go.dev/wiki/TableDrivenTests](https://go.dev/wiki/TableDrivenTests)

With `testify`, the same loop reads slightly more declaratively:

```go
require.NoError(t, err)               // fails fast, stops the subtest
assert.Equal(t, tt.wantErr, err.Error()) // records failure, keeps checking other assertions
```
— [pkg.go.dev/github.com/stretchr/testify](https://pkg.go.dev/github.com/stretchr/testify)
(`require` = fatal on failure; `assert` = non-fatal, test keeps running to report more failures)

`testify` is a well-known, near-zero-risk dependency (assert/require are the only pieces likely
needed here — the `mock` and `suite` packages solve problems, like mocking interfaces or shared
suite setup, that ~18 rejection rules and 5 handlers don't really have). stdlib `testing` alone is
equally sufficient for this project's size; the choice is closer to house style than a functional
trade-off, unlike Sections 1–6.

### 7.2 Integration tests against PostgreSQL: `testcontainers-go` vs Compose-managed Postgres

**`testcontainers-go`** starts and tears down a real Postgres container from inside the Go test
process itself:

```go
ctx := context.Background()
pgContainer, err := postgres.Run(ctx, "postgres:16-alpine",
    postgres.WithDatabase(dbName),
    postgres.WithUsername(dbUser),
    postgres.WithPassword(dbPassword),
    postgres.BasicWaitStrategies(),
)
defer func() { _ = testcontainers.TerminateContainer(pgContainer) }()

connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
```
— [golang.testcontainers.org/modules/postgres](https://golang.testcontainers.org/modules/postgres/)

Prerequisite: Docker running locally (or in CI) — the module talks to the Docker daemon directly,
no `docker-compose` file involved.

**Compose-managed Postgres**, by contrast, means the test suite assumes a Postgres instance is
already up (started via `docker compose up -d db` before `go test` runs) and just connects to a
fixed `DATABASE_URL`/host:port — no container lifecycle code in the test files at all.

### Verdict: which gives the easiest "clone and run the tests" experience

| | Setup a reviewer must do first | What's in the test code | Isolation between test runs |
|---|---|---|---|
| `testcontainers-go` | Docker daemon running — nothing else; no need to remember to start anything | Container lifecycle (`postgres.Run`, `defer Terminate`) in every integration test file (or a shared `TestMain`) | Strong — a fresh container per test run (or per package), no leftover state to reason about |
| Compose-managed Postgres | `docker compose up -d db` (or a `make test` target that does it) before `go test ./...` | Just a connection string / `DATABASE_URL` env var — test code has zero container-management logic | Depends on discipline — a `TRUNCATE`/transaction-rollback-per-test convention is needed, or state leaks between runs |

**Bottom line:** since the brief already requires "clear containerized local setup, run and test
instructions" (§5) and the project is being containerized with Compose anyway, a **Compose-managed
Postgres reused for both the running app and the integration tests** is one less moving part for a
reviewer to reason about — one `docker compose up`, one `README` command, no separate
Docker-in-Docker-style dependency inside the test binary itself. `testcontainers-go` is the better
default when tests must be runnable with a bare `go test` and no Compose file at all (e.g., a
library, or a monorepo where Postgres isn't already part of the dev environment) — that's not this
project's situation, since Compose is already the specified local-dev mechanism. The trade-off
flips if integration tests need per-test isolated databases running in parallel (`testcontainers-go`
easily spins up N independent containers); at ~220 test rows and roughly a handful of
integration-test scenarios, that parallel-isolation need doesn't materialize.

---

## Open questions for the human

1. **`pgx/v5` direct vs `sqlc`.** Both are defensible and neither is "overkill" at this scale —
   this is closer to a taste call than the other sections. `sqlc` buys compile-time-checked scan
   code and removes hand-written `Scan()` calls, at the cost of a `sqlc generate` build step and a
   generated-code directory to explain in the interview. Worth deciding before writing any
   repository code, since switching later means rewriting every query method.
2. **Does the ENUM-vs-`text`+`CHECK` decision left open in `docs/research/postgres-hierarchy.md`
   §5 interact with the batch-insert choice?** If native `ENUM` is chosen, `pgx.CopyFrom` needs the
   enum type explicitly registered with pgx's type map before it will accept it (Section 2.2) —
   one more reason (on top of that section's own findings) to prefer `text`+`CHECK` if `CopyFrom`
   is ever reached for later, though the recommended multi-row `INSERT` path in Section 2.4 doesn't
   have this issue either way.
3. **`golang-migrate` vs `goose`.** Both are genuinely comparable at this scale (paired `.up/.down`
   files vs. single-file `-- +goose Up/Down` annotations); this section leaned `golang-migrate` for
   being the more common default, not because `goose` is worse. A quick look at whichever the
   author already has muscle memory with is a reasonable tiebreaker.
4. **Does `POST /api/imports` need a persisted import-history row** (an `imports` table recording
   `total`/`imported`/`rejected`/`committed_at`), or is "make it clear whether data was committed"
   (§4.2) satisfiable entirely from the synchronous HTTP response? This affects Section 3's
   transaction boundary — if import history must be persisted transactionally alongside the asset
   rows, the transaction in 3.1 grows by one more insert but the boundary logic is otherwise
   unchanged.
5. **Does the all-or-nothing vs. partial-import decision (tracked separately, per
   `docs/prompt.md`'s grill item 1) land the way Sections 2–3 assumed** — i.e., that validation
   fully completes in memory *before* any transaction opens, so the DB transaction's only job is
   "insert an already-known-good set"? If partial import is chosen instead, Section 3's shape
   still holds (validate, then commit-or-rollback) but the "accepted set" becomes a per-row decision
   rather than an all-or-nothing gate, which may argue for the `pgx.Batch` per-row `RETURNING`
   pattern (2.3) over the single multi-row `INSERT` (2.4) if partial results must be reported
   per-row as they're attempted.
6. **`testify` or bare stdlib `testing`?** Functionally interchangeable at this project's size
   (Section 7.1); this is a house-style preference more than a technical one — worth stating the
   choice once in `AGENTS.md`/`CLAUDE.md` so it's applied consistently rather than mixed.
7. **CORS.** The brief's frontend is a separate React app calling this API — some CORS middleware
   (allowed origin, methods, headers) will be needed regardless of router choice. Not covered above
   because it's a constant-size concern either way (one small `net/http` middleware function, or
   one `chi` middleware import), but worth deciding early since it touches every handler.

