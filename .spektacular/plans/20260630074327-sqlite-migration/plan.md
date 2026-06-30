# Plan: 20260630074327-sqlite-migration

<!-- Metadata -->
<!-- Created: 2026-06-30T12:54:12Z -->
<!-- Commit: 987f221977dce0136356e8d64e6bad91bc2bc13f -->
<!-- Branch: main -->
<!-- Repository: tutorial-spektacular-how-to -->

## Overview

This plan migrates the monster API's storage from in-memory data loaded out of
flat files (`monsters.json`, `users.txt`) to an embedded SQLite database, so that
monsters and users persist across restarts and concurrent updates are handled
safely without corruption. It solves the reliability problem of file-based
storage under concurrent access while keeping the public API and data model
exactly as they are today. The teams operating the service and the developers
extending it benefit from a storage foundation that holds up under concurrent
access with no change to how the service is used.

## Conventions

No project conventions apply to this feature. The project's knowledge base
contains only the placeholder `conventions` and `glossary` scaffolding (no
defined convention rules or glossary terms) as of planning, so there are no
always-applied conventions to honour beyond the existing codebase idioms already
captured in the Architecture & Design Decisions section.

## Architecture & Design Decisions

This work replaces the service's in-memory, file-loaded storage with an embedded
SQLite datastore while keeping the existing layered package structure
(`models` / `data` / `auth` / `handlers` / `main`) and the GET-only HTTP surface
intact. A new `db` package owns the database lifecycle: it opens a single shared
`*sql.DB` against the pure-Go `modernc.org/sqlite` driver (no cgo), applies a
small idempotent migration that creates two tables, and the storage packages seed
them once from data embedded in the binary via `go:embed`. The `data` and `auth`
packages keep the project's existing package-global idiom — but the global
becomes the shared `*sql.DB` handle rather than an in-memory map — so the
migration is the data-layer swap the original scaffold plan explicitly
anticipated ("swapping in-memory storage for a database would only touch the data
layer").

The schema stores each record as a JSON blob to preserve the data model exactly,
honoring the non-goal of no model redesign: `monsters(name TEXT PRIMARY KEY
COLLATE NOCASE, data TEXT)` holds the marshalled `models.Monster` struct (which
already carries the `json:` tags the HTTP layer serializes), and
`users(username TEXT PRIMARY KEY, password TEXT)` holds credentials as-is
(plaintext, like-for-like). `COLLATE NOCASE` on the monster key reproduces the
current case-insensitive lookup without normalizing names in application code.
Reads happen on demand — `GetMonster` and `ValidateCredentials` become single
`SELECT ... WHERE key = ?` queries rather than map lookups over a fully
preloaded set — which satisfies the requirement to begin serving without first
loading all data. The public signatures `data.GetMonster(name) (*Monster, bool)`
and `auth.ValidateCredentials(user, pass) bool` are preserved, so `handlers` and
the auth middleware need no changes; new `Create*`/`Update*` store methods are
added alongside to satisfy the create/update storage requirement without
extending the HTTP API.

Concurrency safety comes from SQLite itself: the connection DSN enables WAL
journal mode plus a `busy_timeout`, giving concurrent readers a consistent view
of the latest committed data while writers are serialized, and every write runs
in a transaction so a failed write leaves no partial or corrupt record. The
database file path is configurable and defaults to `./data.db`; the local DB and
its `-wal`/`-shm` sidecars are added to `.gitignore`. This direction was chosen
as the minimal-blast-radius "Option A": it beats a repository/dependency-
injection refactor (which would change handler/middleware signatures and rewrite
every test for no functional gain on a like-for-like migration) and beats a
normalized relational schema (which would effectively redesign the monster
model). The first external dependency in this previously stdlib-only repo
(`modernc.org/sqlite`) is the deliberate cost of the SQLite constraint, and the
pure-Go driver keeps the build cgo-free for the tutorial audience. See
`research.md#alternatives-considered-and-rejected` for the full comparison and
evidence behind each rejected option.

## Component Breakdown

- **`db` package (new)** — Owns the database lifecycle. Opens a single shared
  `*sql.DB` against the pure-Go SQLite driver using a DSN that enables WAL
  journal mode and a busy timeout; runs the schema migration that creates the
  `monsters` and `users` tables (idempotent — safe to run on every startup); and
  exposes the shared connection and a configurable database path (default
  `./data.db`) to the rest of the application. Depended on by `data`, `auth`, and
  `main`; depends on no other internal package.

- **`data` package (changed)** — Continues to own monster storage and retrieval,
  but backed by SQLite instead of an in-memory map. Keeps the existing
  `GetMonster(name) (*Monster, bool)` contract (now a case-insensitive
  `SELECT ... WHERE name = ?` returning the JSON-decoded monster), and gains
  `Create`/`Update` methods that write a monster as a JSON blob inside a
  transaction, plus a one-time seed routine fed by embedded data. No longer
  preloads all monsters at startup. Depends on `db` for the connection and
  `models` for the record type; consumed by `handlers` and by startup wiring.

- **`auth` package — credentials (changed)** — Continues to own user credential
  storage and validation, backed by SQLite. Keeps the existing
  `ValidateCredentials(user, pass) bool` contract (now a `SELECT` by username),
  and gains `Create`/`Update` methods for user records written inside a
  transaction, plus a one-time seed routine fed by embedded data. The
  `LoadCredentials` file-loading responsibility is removed in favour of seeded
  database records. Depends on `db`; consumed by the auth middleware and startup
  wiring.

- **`auth` package — middleware (unchanged)** — The basic-auth wrapper keeps its
  current shape and continues to call `ValidateCredentials`. It is unaffected by
  the storage change because that contract is preserved.

- **`handlers` package (unchanged)** — The GET `/monsters/{name}` handler keeps
  its current shape and continues to call `GetMonster`. Unaffected because the
  retrieval contract and response shape are preserved.

- **`models` package (unchanged)** — The `Monster`/`Trait`/`Action` types are
  preserved as-is and are marshalled to/from the JSON blob column. No model
  redesign.

- **Embedded seed data (new)** — The current monster set and a default user set
  are embedded into the binary (replacing the runtime `monsters.json` and
  `users.txt` files) and consumed once by the storage packages' seed routines on
  first run.

- **`main` package (changed)** — Wiring only. Replaces the previous
  "load credentials file + load monsters file" startup with "open database +
  migrate + seed", reading the configurable database path. HTTP route
  registration and server startup are otherwise unchanged.

## Data Structures & Interfaces

No application data *types* change: the existing `models.Monster` (with `Trait`
and `Action`) is preserved verbatim and remains the contract between the store,
the handlers, and the JSON wire format. What this plan introduces is the
**persistence schema** and the **store interfaces** that wrap it.

### SQLite schema

Two single-table-per-entity schemas, each storing a record as a JSON blob to
preserve the data model as-is:

```sql
CREATE TABLE IF NOT EXISTS monsters (
    name TEXT PRIMARY KEY COLLATE NOCASE,  -- case-insensitive lookup, no app-side normalization
    data TEXT NOT NULL                      -- JSON-encoded models.Monster
);

CREATE TABLE IF NOT EXISTS users (
    username TEXT PRIMARY KEY,
    password TEXT NOT NULL                   -- plaintext, like-for-like (no hashing)
);
```

### Store contracts

The `data` package preserves its existing retrieval contract and adds writes:

```
GetMonster(name string) (*models.Monster, bool)   // preserved — SELECT by name (NOCASE)
CreateMonster(m *models.Monster) error            // new — INSERT blob in a txn
UpdateMonster(m *models.Monster) error            // new — UPDATE blob in a txn
```

The `auth` (credentials) package preserves its validation contract and adds
writes:

```
ValidateCredentials(username, password string) bool  // preserved — SELECT by username
CreateUser(username, password string) error          // new — INSERT in a txn
UpdateUser(username, password string) error          // new — UPDATE in a txn
```

(`LoadCredentials(filepath)` is removed; credentials now come from the seeded
table.)

### Database lifecycle contract

The new `db` package exposes a small surface for opening and migrating, with
seeding owned by the storage packages:

```
Open(path string) (*sql.DB, error)   // open with WAL + busy_timeout DSN; default path "./data.db"
Migrate(db *sql.DB) error            // idempotent CREATE TABLE IF NOT EXISTS for both tables
```

```
data.Init(conn *sql.DB) / data.SeedMonsters() error   // receive handle; one-time seed when empty
auth.Init(conn *sql.DB) / auth.SeedUsers() error
```

The exact method names/receivers (free functions vs. a `Store` struct method
set) are an implementation choice deferred to the implement step; the contracts
above — preserved read signatures, JSON-blob persistence, and the
open/migrate/seed lifecycle — are what other components depend on.

## Implementation Detail

The dominant new pattern is a **database lifecycle module** (`db`) that
centralizes connection and migration, with seeding owned by the storage packages.
Today startup is two ad-hoc file loads scattered across `main`, `data`, and
`auth`; after this change there is one clear sequence — open the connection,
apply the schema, seed if empty — that `main` calls once and then hands the
shared connection to the storage packages. This replaces the
"load-everything-into-a-global-map-at-startup" pattern with "hold a shared
`*sql.DB`, query on demand". A developer reading the code will see the in-memory
maps disappear from `data` and `auth` and be replaced by SQL queries against the
shared handle, while the function names they already know (`GetMonster`,
`ValidateCredentials`) stay put.

**Storage as JSON-blob persistence.** Rather than mapping every monster field to
a column, the store marshals the whole `models.Monster` to JSON on write and
unmarshals on read. The new pattern a reviewer should expect is a thin
round-trip: a write path that opens a transaction, encodes the record, executes
an INSERT/UPDATE, and commits; a read path that runs a single keyed SELECT,
scans the blob, and decodes it. Case-insensitive monster lookup moves out of
application code (no more `strings.ToLower`) and into the schema via
`COLLATE NOCASE`, so the normalization concern lives in exactly one place.

**Embedded seed + idempotent migration.** Seed data that used to live in
on-disk `monsters.json` / `users.txt` becomes compiled-in via `go:embed`, and the
files are removed from the runtime contract (they remain in the repo only as the
embed source). Migration uses `CREATE TABLE IF NOT EXISTS` and seeding guards on
an emptiness check, so both are safe to run on every boot — the service is
self-initializing on a fresh database and a no-op on an existing one. This is a
new convention for the repo (it had no migration story before) and is
deliberately the simplest thing that works at this scale; there is no
migration-versioning framework.

**Concurrency is delegated to SQLite, not hand-rolled.** The safe-concurrent-
update requirement is met by the database engine — WAL mode plus a busy timeout
configured on the connection, with each write wrapped in a transaction — rather
than by mutexes in Go. Reviewers should look for the absence of application-level
locking and the presence of the WAL/busy-timeout configuration at connection
open, plus transactional write paths.

**Configuration surface.** The database file path becomes the one new
configurable input (default `./data.db`); it is read once at startup and threaded
into `db.Open`. The HTTP layer, routing, middleware, and response shapes are
untouched, so the change is invisible from outside the process except that data
now survives restarts. The `.gitignore` is extended to keep the local database
and its WAL/SHM sidecars out of version control.

The codebase's existing idioms are otherwise followed: the layered package
structure, package-global state in `data`/`auth`, standard-library `database/sql`
usage, and `encoding/json` for serialization. The only genuinely new module
boundary is the `db` package; everything else is a swap of internals behind
preserved interfaces.

## Dependencies

### External libraries

- **`modernc.org/sqlite`** — Pure-Go SQLite driver registered with `database/sql`
  under the name `"sqlite"`. This is the project's **first external dependency**
  (the repo was previously stdlib-only); it must be added to `go.mod`/`go.sum`
  via `go get` before implementation. Chosen for being cgo-free so the build needs
  no C toolchain. Its transitive dependencies (modernc support packages) come
  along automatically.

### Go standard library (already available, no changes)

- **`database/sql`** — Connection pooling and query API the store packages build
  on. Used as-is.
- **`embed`** — Compiles the seed data (`go:embed`) into the binary, replacing the
  runtime `monsters.json` / `users.txt` files. Used as-is.
- **`encoding/json`** — Already used by the HTTP layer; now also marshals/unmarshals
  the monster JSON blob. Used as-is.
- **`net/http`**, **`os`**, **`log`** — Existing usage in `main`, handlers, and
  middleware is unchanged.

### Internal packages

- **`models`** — Provides the `Monster`/`Trait`/`Action` types serialized into the
  blob column. No change.
- **`db` (new)** — Provides the shared `*sql.DB` and migration; depended on by
  `data`, `auth`, and `main`. Created by this plan.
- **`data`** — Depends on `db` and `models`; changed to be SQLite-backed.
- **`auth`** — Depends on `db`; credential storage changed to SQLite-backed,
  middleware unchanged.
- **`handlers`** — Depends on `data` and `models`; unchanged.

### Removed runtime dependencies

- **`monsters.json` and `users.txt` files** — No longer read at runtime; their
  content is embedded as seed data and the files are removed from the runtime
  contract (they remain only as the `go:embed` source).

### Planning dependencies

- **Plan `20260529091646-initial-scaffold`** — Already landed; established the
  layered packages and the data-layer boundary this migration swaps behind. No
  new prior plan or spec must land before this work begins.

## Testing Approach

Testing stays with the project's existing convention: standard-library
`testing` unit tests living beside each package, table-driven where the current
tests already are. The migration's main change to the test harness is the
fixture: tests no longer rely on package-global maps initialized from on-disk
files, and instead open a fresh SQLite database in a per-test temp directory
(`t.TempDir()`), migrate it, and seed or insert only the records that test
needs. This keeps every test hermetic and able to run in parallel without
sharing state, and exercises the real driver and real SQL rather than a mock —
which is the point of the migration.

**Where coverage concentrates.** The `db` and `data`/`auth` storage packages get
the most new coverage, because that is where behaviour actually changed. The
load-bearing assertions are:

- **Round-trip integrity** — a monster (including its nested maps/slices: speed,
  saving throws, skills, actions, legendary actions) and a user written through
  the store come back byte-for-byte equal on read, proving the JSON-blob
  encode/decode preserves the model as-is.
- **Persistence across "restart"** — records written to a database file remain
  retrievable when a new connection is opened against the same file, simulating a
  service restart.
- **On-demand retrieval** — `GetMonster` and `ValidateCredentials` return correct
  results via direct queries without any bulk preload step, and a missing record
  returns the not-found path.
- **Case-insensitive monster lookup** — the existing exact/lower/upper/mixed-case
  expectations (already encoded in the current store tests) still hold, now via
  `COLLATE NOCASE` instead of `strings.ToLower`.
- **Update visibility** — after an update, the next read returns the new values
  (read-your-writes).
- **Concurrent-write safety** — multiple goroutines creating/updating distinct
  and overlapping records concurrently all complete without error and leave the
  database with consistent, non-corrupt rows (relies on WAL + busy_timeout +
  per-write transactions). This is the assertion that most directly de-risks the
  spec's core requirement.
- **Migration/seed idempotency** — running migrate+seed twice against the same
  database yields the seeded record set exactly once (no duplicates, no error).

**Preserved contracts.** The `handlers` and auth-middleware tests are kept and
adapted only to the new store fixture; because `GetMonster` and
`ValidateCredentials` signatures and the HTTP response shapes are unchanged,
these tests double as regression guards proving the migration is genuinely
like-for-like at the API boundary.

**Deliberate gaps.** No end-to-end HTTP-server-on-a-socket test is added — the
handler/middleware unit tests plus the storage tests already cover the full
request path, and the API surface itself does not change. No load/performance
testing is added, consistent with the spec's non-goal of performance targets
beyond safe concurrency.

### Success metrics → verification

The spec defines **no quantitative success metrics**; it states success is
confirmed by manual testing against the acceptance criteria. Each acceptance
criterion is mapped to a verification below — all are expressible as automated
behavioural tests, so none require a manual fallback:

- **Data survives restart** → behavioural test (write to a file-backed DB, reopen,
  read back).
- **Concurrent updates preserved without corruption** → behavioural test
  (concurrent-write safety, above).
- **Updated record's next read returns new values** → behavioural test (update
  visibility / read-your-writes).
- **Create/update/retrieve operations succeed and return expected data** →
  behavioural test (round-trip integrity for the new store methods).
- **Service serves requests without preloading all data; requested records return
  correctly** → behavioural test (on-demand retrieval via keyed query, no bulk
  load step).

## Milestones & Phases

### Milestone 1: Monsters persist in an embedded SQLite database

**What changes**: The service stores and serves monsters from an embedded SQLite
database instead of loading `monsters.json` into memory at startup. On first run
against a fresh database it self-initializes — creating its tables and seeding
the existing monster set — then fetches each monster on demand by name (still
case-insensitive) through the unchanged GET endpoint. Monsters created or updated
through the new storage methods are written transactionally and survive a
restart, and concurrent updates are handled safely by the database. This
milestone also introduces the reusable database foundation (connection with WAL
concurrency, idempotent migrations, embedded-seed-on-first-run, configurable DB
path defaulting to `./data.db`) that the next milestone builds on. User-visible
difference: monster data now persists across restarts and the service no longer
depends on the `monsters.json` file. **Validation point:** storage and handler
tests pass against a temp-directory database (round-trip integrity, case-
insensitive lookup, restart persistence, update visibility, concurrent-write
safety); the running service boots on an empty DB, seeds, and serves a known
monster over HTTP unchanged.

#### - [ ] Phase 1.1: Database foundation

Introduce a new database module that opens an embedded SQLite connection
configured for safe concurrent access, creates the monster and user tables if
they do not already exist, and exposes a configurable database path that defaults
to `./data.db`. This phase adds the project's first external dependency (a
pure-Go SQLite driver) and ensures the local database file is not committed to
version control. Nothing user-visible changes yet; this is the foundation the
storage swap builds on.

*Technical detail:* [context.md#phase-11](./context.md#phase-11-database-foundation)

**Acceptance criteria**:

- [ ] Opening the database against a fresh path creates a usable connection and
      the expected tables, and is safe to run repeatedly without error.
- [ ] The database path is configurable and defaults to `./data.db`.
- [ ] The local database file (and its WAL/SHM sidecars) is ignored by version
      control.

#### - [ ] Phase 1.2: SQLite-backed monster store

Replace the in-memory monster map with the embedded database. Monsters are read
on demand by name (case-insensitive) and stored as records that preserve every
existing field exactly, with new methods to create and update a monster
transactionally. The existing monster set is embedded into the binary and used to
seed the database once when it is empty, so a fresh service self-populates. After
this phase the data layer no longer reads the `monsters.json` file at runtime.

*Technical detail:* [context.md#phase-12](./context.md#phase-12-sqlite-backed-monster-store)

**Acceptance criteria**:

- [ ] Retrieving a monster by name returns the same data as before, including
      nested fields, and is case-insensitive.
- [ ] A monster created or updated through the store is returned correctly by the
      next read.
- [ ] Multiple simultaneous monster updates all complete without error or
      corrupted records.
- [ ] A fresh database is seeded once with the existing monster set, and seeding
      again does not duplicate records.
- [ ] Monster data written to the database is still present after the service is
      restarted.

#### - [ ] Phase 1.3: Serve monsters from the database end-to-end

Wire the service startup to open, migrate, and seed the database, and hand the
shared connection to the monster store, removing the old "load the JSON file into
memory at startup" step. The GET monster endpoint and its responses are
unchanged. After this phase the running service serves monsters from SQLite and
no longer needs the `monsters.json` file present to operate.

*Technical detail:* [context.md#phase-13](./context.md#phase-13-serve-monsters-from-the-database-end-to-end)

**Acceptance criteria**:

- [ ] The service boots against an empty database, seeds itself, and serves a
      known monster over the unchanged HTTP endpoint with an identical response
      shape.
- [ ] The service starts and serves requests without first loading all monsters
      into memory.
- [ ] A monster requested after a restart is still returned correctly.

### Milestone 2: User credentials persist in the database

**What changes**: User credentials move from the `users.txt` file into the same
SQLite database, seeded on first run from a default user set. Authentication
validates each request against the database on demand, and credentials can be
created or updated through the new storage methods transactionally. After this
milestone the file-based storage is fully replaced — neither `monsters.json` nor
`users.txt` is read at runtime. User-visible difference: the auth behaviour is
identical, but credentials now live in the database alongside monsters.
**Validation point:** credential and middleware tests pass against a
temp-directory database (validation correct/incorrect, restart persistence,
update visibility); the running service authenticates a seeded user against a
fresh DB and the `users.txt` file is no longer required to start.

#### - [ ] Phase 2.1: SQLite-backed user store

Move user credentials from the in-memory map (loaded from `users.txt`) into the
embedded database. Credentials are validated on demand against the database, with
new methods to create and update a user transactionally, and a default user set
is embedded and used to seed the database once when it is empty. After this phase
the auth layer no longer reads the `users.txt` file at runtime.

*Technical detail:* [context.md#phase-21](./context.md#phase-21-sqlite-backed-user-store)

**Acceptance criteria**:

- [ ] Validating correct credentials succeeds and incorrect or unknown
      credentials fail, matching the previous behaviour.
- [ ] A user created or updated through the store is validated correctly on the
      next request.
- [ ] A fresh database is seeded once with the default user set, and seeding again
      does not duplicate users.
- [ ] User credentials written to the database are still present after the service
      is restarted.

#### - [ ] Phase 2.2: Authenticate from the database end-to-end

Wire startup to seed and use the database-backed user store, removing the
`users.txt` file-loading step. Basic-auth behaviour is unchanged. After this
phase the file-based storage is fully replaced — neither `monsters.json` nor
`users.txt` is read at runtime — completing the migration.

*Technical detail:* [context.md#phase-22](./context.md#phase-22-authenticate-from-the-database-end-to-end)

**Acceptance criteria**:

- [ ] The service authenticates a seeded user against a fresh database without the
      `users.txt` file being present.
- [ ] An authenticated request reaches the monster endpoint and an unauthenticated
      one is rejected, exactly as before.
- [ ] Neither `monsters.json` nor `users.txt` is read at runtime anywhere in the
      service.

## Open Questions

All design decisions (driver, schema, seeding, write-API scope, architecture
shape) were resolved during planning. The remaining items are narrow,
implementation-time verifications that are answered by exercising the code rather
than by asking — they are not blocking design questions.

- **Exact DSN pragma syntax for the resolved `modernc.org/sqlite` version.** The
  plan assumes WAL + busy timeout are set via the query-parameter form
  `file:<path>?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)` and that the
  `database/sql` driver name is `"sqlite"`. The precise spelling can drift
  between driver versions. *Depends on:* the version pinned by `go get` during
  Phase 1.1. *Implementer action:* confirm empirically by asserting WAL is active
  in the Phase 1.1 package test; if the pragma form differs, use the form the
  installed version documents — no need to stop or ask, this is a mechanical fix.

- **Whether concurrent-write behaviour needs `SetMaxOpenConns(1)` in addition to
  WAL + busy timeout.** WAL serializes writers and the busy timeout should absorb
  contention, but with the pure-Go driver a write-heavy concurrent test could
  still surface `SQLITE_BUSY`. *Depends on:* observed behaviour of the
  concurrent-write test in Phase 1.2. *Implementer action:* if the concurrency
  test is flaky, constrain the writer pool (e.g. `db.SetMaxOpenConns(1)`) or
  raise the busy timeout; this is a tuning decision within the agreed approach,
  not a design change requiring user input.

If either item turns out to contradict a planning assumption in a way that
changes the design (rather than the mechanics), STOP and ask the user.

## Out of Scope

- **Deleting monster or user records** — not implemented. This migration covers
  create, update, and retrieve only (spec § Non-Goals). A delete capability would
  be a separate spec.
- **New HTTP API capabilities or response-shape changes** — the create/update
  storage methods are not exposed over HTTP; the API stays GET-only with identical
  request/response shapes (spec § Non-Goals; confirmed at the Write-API decision).
  Exposing writes over HTTP would be a future spec.
- **Performance, scaling, or tuning targets** — beyond correct safe-concurrent
  access there are no throughput/latency goals; no benchmarking or load testing is
  added (spec § Non-Goals; confirmed in Testing Approach).
- **Monster or user data-model redesign** — existing fields are preserved exactly
  via JSON-blob storage; no normalization into relational tables (spec § Non-Goals;
  confirmed at the Schema decision). The normalized-schema option is recorded in
  `research.md § Alternatives considered and rejected`.
- **Password hashing / credential-security hardening** — credentials remain
  plaintext, matching the current file-based behaviour (like-for-like). Introducing
  hashing would change behaviour and belongs to a future security-focused spec.
- **Migrating pre-existing on-disk data** — there is no production data to carry
  over; the database is populated from embedded seed data, not by importing any
  existing `data.db` or prior records. (The old `monsters.json` / `users.txt`
  contents become the embedded seed; they are not "migrated" at runtime.)
- **A migration-versioning framework** — schema setup is a single idempotent
  `CREATE TABLE IF NOT EXISTS` step; no versioned migration tooling is introduced
  (deliberate design choice for this scale). A later schema change would revisit
  this.
- **Repository / dependency-injection refactor of the storage layer** — the
  package-global "Option A" shape is kept; the `MonsterStore`/`UserStore` DI
  refactor was considered and deferred (recorded in `research.md` and the
  Architecture section).
