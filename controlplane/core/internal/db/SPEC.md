# Database specification

**Version:** 0.6.1 · **Status:** draft · **Decisions:** D-041, D-058, D-287–D-291, D-295–D-323, D-583, D-584, D-601, D-611, D-619, D-875, D-981
**Implementation plan:** `docs/design/build-plan.md`, phase 6

The package `db` holds the pool, the transactions, and the migrations of the core.
Engineers and AI agents read this spec before they add a table, a query, or a transaction.
It also fixes how a capability shares its tables with another, and the test that checks it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/db`.
"A capability" means a package directly below `controlplane/core/internal/`, other than `db`, `access`, and `webui`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Pool | The connection pool of one core replica. |
| Opener | The code that opens a transaction: a Connect handler, a call of the broker, a schedule, the start of the core, or a command that starts no process (D-297). |
| Transaction | A `db.Tx`. Only an open transaction satisfies it (D-296). |
| Reader | A `db.Reader`. The pool and a transaction both satisfy it. |
| Transaction mark | The value in a context that shows an open transaction (D-300). |
| Table owner | The one capability that writes a table. Its schema carries its name (D-287, D-306). |
| Export | A column that its owner lets other capabilities read, granted in `exports.sql` (D-307). |
| Read table | A table that an owner writes only so that other capabilities can read it (D-313). |
| Ownership test | The test that runs every generated query as the role of its capability (D-308). |
| Template database | The test database that holds every migration. Each suite clones it (D-303). |

## 3. A request writes its own schema and reads exports of others

```text
Connect handler (opener)
  │ pool.InTx(ctx, opts, fn) ── BEGIN, marks ctx
  ▼
release.Create(ctx, tx) ──── INSERT ──────► schema release   (owner writes)
broker.Enqueue(ctx, tx) ──── INSERT ──────► schema broker    (owner writes)
  │ fn returns nil ── COMMIT
  ▼
slot.Slots(ctx, pool) ────── SELECT JOIN ─► schema slot
                                └─────────► release.release, exported columns only
```

An owner writes its schema through its own exported functions.
A reader reads another schema only through exported columns, in its own SQL.

## 4. The package exposes a pool, a transaction, and a reader

```go
package db

// Reader matches the DBTX interface that sqlc generates for pgx/v5.
type Reader interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	CopyFrom(ctx context.Context, table pgx.Identifier, cols []string, src pgx.CopyFromSource) (int64, error)
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// Tx is an open transaction. The unexported method keeps other packages from satisfying it.
type Tx interface {
	Reader
	open()
}

type Isolation int

const (
	ReadCommitted Isolation = iota // the default (D-298)
	Serializable
)

type Config struct {
	URL      string          // core.database.url
	MaxConns int32           // core.database.maxConns; 0 keeps the pgxpool default (D-317)
	Tracer   pgx.QueryTracer // nil in production
}

type TxOptions struct {
	Isolation Isolation
}

func Open(ctx context.Context, cfg Config) (*Pool, error)
func (p *Pool) Close()
func (p *Pool) InTx(ctx context.Context, opts TxOptions, fn func(ctx context.Context, tx Tx) error) error
func (p *Pool) InReadTx(ctx context.Context, fn func(ctx context.Context, r Reader) error) error
func Migrate(ctx context.Context, url string, migrations fs.FS) error

// Listener holds one connection of the pool that listens on one channel (D-875).
type Listener struct{ /* unexported */ }

func (p *Pool) Listen(ctx context.Context, channel string) (*Listener, error)
func (l *Listener) Wait(ctx context.Context) (payload string, err error)
func (l *Listener) Close()
```

- `*Pool` MUST satisfy `Reader`, and MUST NOT satisfy `Tx`.
- The caller of `Open` MUST close the pool. `Close` waits until every connection is back.
- An exported write function MUST take a `Tx` (D-289, D-296).
- An exported read function MUST take a `Reader`.
- Only an opener MAY hold a `*Pool`. No exported function of a capability MAY take one (D-297).
- Production code MUST leave `Tracer` nil. Tests set it to the query tracer of `dbtest` (section 12).
- `Listen` MUST refuse a channel that is not one or more lowercase letters.
- `Listen` MUST hold its connection until `Close`, and run `LISTEN <channel>` on it.
- `Wait` MUST return the payload of the next notification, or an error when the connection breaks.
- After an error of `Wait`, the caller MUST close the listener and call `Listen` again.

P4b is the first slice that updates a row from a version its caller read, so `ErrStale` arrives with it (D-611):

```go
// ErrStale reports an update whose version no longer matches the row (D-320).
var ErrStale = errors.New("db: stale version")
```

- P2 builds sqlc, the ownership test, and the query tracer (D-584, D-611).

## 5. Only the opener opens a transaction

- `InTx` MUST commit when `fn` returns nil, and roll back otherwise.
- `InTx` MUST roll back and re-raise when `fn` panics.
- `InTx` MUST put the transaction mark of `internal/runtime` into the context that `fn` receives (D-300).
- `InTx` and `InReadTx` MUST refuse a context that already carries the mark. A nested opener is a bug (D-297).
- `InTx` MUST run Read Committed unless `opts` asks for Serializable (D-298).
- For Serializable, `InTx` MUST retry `fn` up to three times on SQLSTATE `40001` or `40P01`.
- Before retry n, `InTx` MUST wait a random time between 0 and 10 ms times 2^n (D-318).
- A retried `fn` MUST cause no effect outside the database. Work that calls out goes into a job (D-041, D-300).
- `InReadTx` MUST run `fn` in a read-only Repeatable Read transaction (D-299).
- A read that needs no agreement with other reads MUST run on the pool, without a transaction.

A lock on a row of another owner MUST go through the lock function of that owner. Otherwise the transaction runs Serializable (D-311).

## 6. Every connection carries time limits

| Setting | Value | Ends |
| --- | --- | --- |
| `statement_timeout` | 5 s | one statement |
| `idle_in_transaction_session_timeout` | 10 s | a transaction that waits on the core |
| `transaction_timeout` | 30 s | a whole transaction, retries not included |

- `Open` MUST set these values on every connection of the pool (D-301).
- `Open` and `Migrate` MUST refuse a server older than PostgreSQL 18, with an error that names its version.
- The core MUST require PostgreSQL 18 or later. `uuidv7()` of D-302 needs it (D-323).
- `Config.URL` MUST come from `core.database.url` of the configuration file.
- The pool MUST keep the pgxpool defaults: at most the greater of 4 and the CPU count (D-317).
- `core.database.maxConns` MAY override that maximum.
- The core and `konfidence schema migrate` MUST use one database role that owns every schema of the core (D-322).

## 7. Each capability owns one schema

- Each capability MUST own the schema of its name, such as `release` (D-306).
- A capability that owns no table MUST have no schema and no entry in `sqlc.yaml`, such as `setup` (D-601).
- `00002_setup_drop_schema.sql` MUST drop the empty schema `setup` that `00001_setup_create_schema.sql` created (D-601).
- A private part under `<capability>/internal/` MUST use the schema of its capability (D-305).
- A capability name MUST work as an unquoted PostgreSQL identifier. `user` and `group` do not.
- `public` MUST hold no table but the version table of goose.
- Every table reference in a query or a migration MUST name its schema.
- Every table MUST have `id uuid PRIMARY KEY DEFAULT uuidv7()`, `created_at`, and `updated_at` (D-302).
- A table whose rows change MUST also have `version bigint`.
- An update MUST set `updated_at = now()` and `version = version + 1` in its own SQL, without a trigger (D-319).
- An update from a version that the caller read MUST filter on that version.
- When that filter matches no row, the capability MUST return `db.ErrStale`. The handler answers `aborted` (D-320).
- An update that depends on no version read before MAY skip the filter. It still sets `updated_at` and `version`.
- The end of every setup link in `FinishSetup` is such an update (setup spec §8).
- A query MUST pass a list of values as an array with `= ANY($n)`, not with `sqlc.slice`.

## 8. An owner exports columns, and readers join them directly

```sql
-- controlplane/core/internal/release/exports.sql
GRANT SELECT (id, organisation_id, application_id, number, state, created_at) ON release.release TO core_reader;
```

- An owner MUST list each column that others may read in `<capability>/exports.sql` (D-307).
- `exports.sql` MUST hold only `GRANT SELECT (<columns>) ON <own schema>.<table> TO core_reader` statements.
- Only the ownership test applies `exports.sql`. Production runs without these roles.
- A reader MAY read exported columns anywhere in its SQL: joins, filters, order, CTEs, subqueries, and LATERAL (D-310).
- A reader MUST NOT write, lock, or truncate a table of another owner.
- An owner MAY export a read table that it writes in the same transaction as its other tables (D-313).
- sqlc MUST generate a foreign enum type into each capability that reads it (D-314).
- Every `exports.sql` MUST have a line in CODEOWNERS.

## 9. Foreign keys across owners never cascade

- A foreign key into another schema MUST reference `id` (D-309).
- Its `ON DELETE` and `ON UPDATE` MUST be `RESTRICT` or `NO ACTION`.
- The opener MUST delete the rows of the reader before the row of the owner.

## 10. Migrations change one schema each

- `controlplane/core/migrations` MUST hold every migration, as goose SQL files (D-291, D-304).
- A migration file MUST be named `NNNNN_<schema>_<what>.sql` and change only that schema (D-315).
- An index MUST live in the schema of its table. A reader that needs one asks the owner.
- The comment of an index for another capability MUST name the query it serves.
- An index on a filled table SHOULD use `CREATE INDEX CONCURRENTLY` under `-- +goose NO TRANSACTION`.
- The package `core` MUST embed the migrations and hand them to `Migrate`.
- `konfidence schema migrate` MUST call `Migrate`. The Helm chart runs it before install and upgrade (D-288).
- `Migrate` MUST apply only migrations that the database lacks.
- `Migrate` MUST hold the PostgreSQL session locker of goose while it runs (D-321).

## 11. A change to an export breaks its readers on purpose

- A change to an exported column MUST update every reader in the same pull request (D-316).
- Such a change alters the name, type, nullability, or meaning of the column.
- `task generate` MUST run sqlc. CI fails on a diff in generated code (TC-65a).
- A rename fails sqlc in every reader. `DROP NOT NULL` changes a reader field to `pgtype.Text` without an error.

## 12. Conformance is tested by the ownership test and one suite

The ownership test lives in `controlplane/core` and runs in `task test` against a clone of the template database:

1. It creates a NOLOGIN role `core_<capability>` for each capability in `sqlc.yaml`, and the role `core_reader`.
2. It hands each schema with its tables, sequences, and types to the role of its capability.
3. It grants `USAGE` on every schema and membership of `core_reader` to every capability role.
4. It applies every `exports.sql`.
5. It reads each query constant from the generated `*.sql.go` files with `go/parser`.
6. It runs each as `SET ROLE core_<capability>; SET search_path = ''; EXPLAIN (GENERIC_PLAN) <sql>`.
7. It checks the target table of each `:copyfrom` query by name.

The ownership test creates roles idempotently, because roles span the whole PostgreSQL cluster.

| Violation | Fails in |
| --- | --- |
| a read of an unexported column, also through `*`, `sqlc.embed`, or a whole-row value | the ownership test, with the capability, the query, and the PostgreSQL error |
| a write, lock, or truncate on a table of another owner | the ownership test |
| an unqualified table name | the ownership test, through the empty `search_path` |
| a table in `public`, or a schema without a capability | the catalog check of the ownership test |
| a capability without tables, such as `setup`, beside capabilities with tables | the ownership test passes, and the catalog finds no schema `setup` |
| a foreign key across owners that cascades or targets a column other than `id` | the catalog check of the ownership test |
| an `exports.sql` that grants a column that does not exist | the ownership test, when it applies the file |
| SQL that sqlc did not generate, run in a test | the query tracer of the test pool (D-312). It allows `LISTEN` of a channel of lowercase letters (D-875) |
| stale generated code | `task generate` followed by `git diff --exit-code` in CI |
| a migration that changes another schema | review, through CODEOWNERS (D-315) |

The package `dbtest` builds the template database, clones it per suite (D-303), and installs the query tracer.
The suite of `db` runs its own SQL, so it MUST use a pool without the query tracer (D-584).
The tracer also allows the transaction statements that `db` and pgx v5 send: `begin` with the isolation of section 4, `commit`, and `rollback`.
It allows no `SET`, because `db` sends its settings in the startup message (section 6).
The tracer collects each violation and fails the spec at its end, on the goroutine of the spec (D-619).
A statement on a server goroutine then fails the spec cleanly, without a panic or a hung drain.
Every pool of a test runs the tracer, also the pool of `InviteSuperadmin`.

Each row of the suite of `db` guards an outcome that a person or an operator would notice (TC-39).

| Outcome | Test |
| --- | --- |
| a slow query fails the request within 5 s and frees its connection | run `pg_sleep(6)`, expect SQLSTATE `57014` near 5 s |
| a request that hangs inside a transaction frees its connection within 10 s | open a transaction, wait 11 s, expect the connection back in the pool |
| two operators who change the same thing at once both succeed | run two conflicting Serializable transactions, expect both committed |
| a failed request leaves no half-written change | return an error after two writes, expect neither row |
| a repeated upgrade does not fail on migrations | run `Migrate` twice, expect the second run to change nothing |
| two upgrades started at once apply each migration once | run `Migrate` twice at the same time, expect both to succeed |
| a change based on an old view does not overwrite a newer change | update with an old version, expect `db.ErrStale` and the newer row (D-611) |

## 13. The schema changes safely in these steps

`konfidence schema migrate` runs before new replicas start, so old replicas read the new schema during an upgrade.

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a table or a nullable column | yes | Add a migration of the owner. |
| Export a column | yes | Add it to `exports.sql`. |
| Stop exporting a column | yes | Change every reader in the same pull request. |
| Add an index | yes | Use `CREATE INDEX CONCURRENTLY` on a filled table. |
| Rename or drop a column | no | Add the new column and write both. Move the readers, then drop the old column in a later release. |
| Change the type of a column | no | Treat it as a rename. |
| Make a column nullable | no | Release the migration and the readers first. Write NULL only in a later release. |
| Move a table to another owner | no | Create it in the new schema, write both, move the readers, then drop the old table. |

## 14. Version 0.6.1 does not cover these cases


Version 0.4.0 leaves these cases to the operator:


- Backups and restores of the database (D-323).
- Major upgrades of PostgreSQL. The core supports version 18 and later.
- Keeping replicas times `maxConns` below `max_connections` of PostgreSQL (D-317).
- Connection poolers in transaction mode. The session settings of section 6 and the lock of `Migrate` need sessions.

## Appendix A. Example: a slot list that joins releases

The example follows the slot spec 0.1.0 and the release spec 0.1.1.

```sql
-- controlplane/core/migrations/00002_slot_create_slot.sql
-- +goose Up
CREATE SCHEMA slot;
CREATE TABLE slot.slot (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  organisation_id uuid NOT NULL REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
  application_id  uuid NOT NULL REFERENCES application.application (id) ON DELETE RESTRICT,
  landscape_id    uuid NOT NULL REFERENCES landscape.landscape (id) ON DELETE RESTRICT,
  release_id      uuid NOT NULL REFERENCES release.release (id) ON DELETE RESTRICT,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  version         bigint NOT NULL DEFAULT 1,
  UNIQUE (application_id, landscape_id)
);
-- +goose Down
DROP SCHEMA slot CASCADE;
```

```sql
-- controlplane/core/internal/slot/queries.sql
-- name: SlotsOfOrganisation :many
SELECT s.id, s.landscape_id, r.application_id, r.number
FROM slot.slot s
JOIN release.release r ON r.id = s.release_id
WHERE s.organisation_id = @organisation_id
ORDER BY r.created_at DESC;
```

A read of `r.record` in the same query fails the ownership test:

```text
slot SlotsOfOrganisation: ERROR: permission denied for table release (SQLSTATE 42501)
```
