# Plan: 20260630074327-sqlite-migration

<!-- Metadata -->
<!-- Created: 2026-06-30T13:48:42Z -->
<!-- Commit: 987f221977dce0136356e8d64e6bad91bc2bc13f -->
<!-- Branch: main -->
<!-- Repository: tutorial-spektacular-how-to -->

## Overview

This plan migrates the Monster API's monster and user data from in-memory maps
backed by flat files (`monsters.json`, `users.txt`) into an embedded SQLite
database, so records persist across restarts and can be updated safely under
concurrent access without corruption. It solves the reliability gap of file-based
storage — where simultaneous updates can collide or lose data — while keeping the
existing API behavior identical (a like-for-like storage swap, no new endpoints or
response changes). Operators gain a configurable, durable datastore and developers
gain a storage foundation aligned with the project's dependency-injection and
context conventions.

## Conventions

- **Dependency Injection (injected `Store`, no globals; consumer-side narrow interfaces; return concrete types)** — the migration replaces the `data.monsters` and `auth.users` package globals with `data.Store` / `auth.Store` structs holding a shared injected `*sql.DB`, constructed once in `main`; `handlers` declares a narrow `MonsterStore` interface and `auth.RequireAuth` takes an injected validator, while constructors return concrete `*Store`. This also enables isolated `:memory:` databases and `t.Parallel()` in tests.
- **Context Cancellation (`ctx` first param on all I/O; `database/sql` `...Context` variants; propagate `r.Context()`)** — every new store method performs SQLite queries, so each takes `context.Context` first and uses `QueryRowContext`/`ExecContext`/`BeginTx`, with HTTP handlers passing `r.Context()` down so client disconnects and timeouts cancel in-flight work.

## Architecture & Design Decisions

This work replaces the two in-memory, file-backed global stores — the monster
`map` in `data` and the user `map` in `auth` — with an embedded SQLite database
accessed through injected `Store` structs. A single SQLite file (path from the
`DATA_DB_PATH` env var, defaulting to `./data.db`) is opened once at the
composition root in `main`, which then runs schema migration, performs a
one-time seed when a table is empty, and constructs the stores. SQLite is opened
in WAL journal mode with a `busy_timeout` pragma so concurrent readers and a
single writer proceed without "database is locked" errors, and every mutation
runs inside a transaction — this is what delivers the spec's core requirement of
safe concurrent updates without corruption. Because the driver is the pure-Go
`modernc.org/sqlite`, the project gains its first external dependency but needs
no C toolchain.

The data is organized as **two narrow stores sharing one `*sql.DB`**: `data.Store`
owns the `monsters` table and `auth.Store` owns the `users` table. This keeps the
existing package boundaries intact while satisfying the project's dependency-injection
convention — dependencies are constructed once in `main` and passed down, never
reached through package globals or accessors. Consumers depend on the smallest
interface they need, declared on the consumer side: `handlers` declares a
`MonsterStore` interface (just the read it performs) and `auth.RequireAuth` takes
an injected credential validator rather than calling a free function. Constructors
return the concrete `*Store` so each caller can pick its own narrow interface.
Every store method takes a `context.Context` as its first parameter and uses the
`database/sql` `...Context` variants, with HTTP handlers threading `r.Context()`
down so client disconnects and timeouts cancel in-flight queries.

Each monster is persisted as a **JSON blob keyed by lowercase name**
(`monsters(name TEXT PRIMARY KEY, data TEXT NOT NULL)`): the existing
`models.Monster` struct is marshalled whole, exactly as it is already serialized
to API clients, so the data model is preserved verbatim per the spec's non-goals
and no per-field mapping or join tables are introduced. Users are stored in a
small `users(username TEXT PRIMARY KEY, password TEXT NOT NULL)` table preserving
the current plain-text credential behavior (like-for-like; hashing is out of
scope). On startup, if a table is empty, the store seeds it idempotently from the
existing `monsters.json` / `users.txt` files, which keeps the service's observable
behavior identical on first run and lets the legacy files be retired afterwards.
Reads fetch a single record on demand rather than loading the whole table, meeting
the spec's "begin serving without first loading all data" requirement. The store
API exposes create, update, and retrieve at the storage layer; only the existing
retrieve path is wired to HTTP, since adding endpoints is an explicit non-goal.

This direction beats the alternatives because it makes the SQLite migration the
moment to bring the storage layer into line with the project conventions —
injected stores enable isolated `:memory:` databases and `t.Parallel()` in tests,
which the package globals actively blocked — while a JSON-blob schema and a
seed-if-empty bootstrap keep the change strictly like-for-like in behavior. The
rejected options (a single combined store package, normalized columns, the
cgo `mattn/go-sqlite3` driver, app-level mutex concurrency, and keeping the
globals) and the evidence for each are recorded in
`research.md#alternatives-considered-and-rejected`.

## Component Breakdown

- **`main` package (changed)** — the composition root and application lifecycle
  owner. Resolves the database path from the `DATA_DB_PATH` environment variable
  (default `./data.db`), opens the single SQLite handle with the WAL and
  `busy_timeout` pragmas, runs schema migration, triggers the one-time seed of
  each empty table, constructs `data.Store` and `auth.Store` over the shared
  handle, and injects them into the HTTP handler and the auth middleware before
  starting the server. Replaces the previous `data.InitMonsters()` /
  `auth.LoadCredentials()` global-init calls.

- **`data` package (changed)** — owns monster persistence. Exposes a `Store`
  struct holding the injected `*sql.DB` and constructed via `NewStore`. Provides
  context-aware retrieve, create, and update operations for monsters, persisting
  each record as a JSON blob keyed by lowercase name and preserving the existing
  case-insensitive lookup behavior. Owns the seed-from-`monsters.json`-if-empty
  logic. Replaces the package-level monster map and the free `GetMonster` /
  `InitMonsters` functions.

- **`auth` package (changed)** — owns user-credential persistence and the
  authentication middleware. Exposes a `Store` struct over the shared `*sql.DB`
  providing context-aware credential validation plus create/update of user
  records, with plain-text passwords retained as today and seed-from-`users.txt`-if-empty
  logic. `RequireAuth` becomes a middleware that closes over (or accepts) an
  injected credential validator instead of calling a package-global function, so
  it depends only on the validation behavior it needs. Replaces the package-level
  users map and the free `LoadCredentials` / `ValidateCredentials` functions.

- **`handlers` package (changed)** — owns HTTP request/response logic for
  monsters. `GetMonsterHandler` becomes bound to an injected `MonsterStore`
  interface (the narrow read contract it actually uses, declared in this package)
  and threads the request context into the store call. Response shapes, status
  codes, and URL parsing are unchanged.

- **`models` package (unchanged)** — continues to define `Monster`, `Trait`, and
  `Action` as the shared data contract. The structs are marshalled to/from the
  JSON blob column without modification; no new fields or types.

- **Database schema & seed (new responsibility, no new package)** — the
  `monsters` and `users` tables plus their `CREATE TABLE IF NOT EXISTS` migration
  and idempotent seed routines. These live with their owning stores (`data` and
  `auth` respectively) rather than in a separate package, keeping each table's
  lifecycle next to the code that uses it and reusing the shared handle opened in
  `main`.

## Data Structures & Interfaces

The domain types (`models.Monster`, `models.Trait`, `models.Action`) are
**unchanged** — they remain the shared contract and are marshalled whole into the
JSON storage column. The new and changed contracts are the store types, the
consumer-side interfaces they satisfy, and the SQLite table shapes.

### Store types (concrete, returned by constructors)

```go
// package data
type Store struct { db *sql.DB }
func NewStore(db *sql.DB) *Store

func (s *Store) GetMonster(ctx context.Context, name string) (*models.Monster, error)
func (s *Store) CreateMonster(ctx context.Context, m *models.Monster) error
func (s *Store) UpdateMonster(ctx context.Context, m *models.Monster) error

// package auth
type Store struct { db *sql.DB }
func NewStore(db *sql.DB) *Store

func (s *Store) ValidateCredentials(ctx context.Context, username, password string) (bool, error)
func (s *Store) CreateUser(ctx context.Context, username, password string) error
func (s *Store) UpdateUser(ctx context.Context, username, password string) error
```

Per the DI convention, constructors return the concrete `*Store`; each consumer
declares the narrow interface it needs. `GetMonster` returns `(nil, nil)` for a
genuine not-found (preserving today's found/not-found distinction) and a non-nil
error only for real failures — callers map the nil monster to HTTP 404.

### Consumer-side interfaces (declared where used)

```go
// package handlers — the read contract GetMonsterHandler needs
type MonsterStore interface {
    GetMonster(ctx context.Context, name string) (*models.Monster, error)
}

// package auth — the contract RequireAuth needs to authenticate a request
type CredentialValidator interface {
    ValidateCredentials(ctx context.Context, username, password string) (bool, error)
}
```

`*data.Store` satisfies `handlers.MonsterStore` and `*auth.Store` satisfies
`auth.CredentialValidator` implicitly — no changes to the concrete types are
needed to conform.

### SQLite schema (storage boundary)

```sql
CREATE TABLE IF NOT EXISTS monsters (
    name TEXT PRIMARY KEY,   -- lowercased name, the case-insensitive lookup key
    data TEXT NOT NULL       -- JSON-encoded models.Monster
);

CREATE TABLE IF NOT EXISTS users (
    username TEXT PRIMARY KEY,
    password TEXT NOT NULL    -- plain text, like-for-like with users.txt
);
```

The monster `data` column is the serialization boundary: write marshals
`models.Monster` to JSON, read unmarshals it back, so the wire/storage format is
the same JSON already produced for API responses and the model needs no change.

## Implementation Detail

The defining shift is from **package-level global state to injected
dependencies**. Today `data` and `auth` each keep a `map` in a package variable
and expose free functions that read it; `handlers` and the auth middleware call
those free functions directly. The migration turns each store into a `Store`
struct that holds a shared `*sql.DB`, constructed once in `main` and passed down.
This is not a new pattern for the project so much as finally applying the one the
conventions already mandate — but it touches every package, because the call
sites that reached global functions must now reach injected instances, and the
middleware/handler must be parameterised over the behavior they need rather than
importing it.

A new module boundary appears at the database handle. `main` becomes the single
place that knows about SQLite: it resolves the configured path, opens the handle
with the concurrency pragmas, ensures the schema exists, runs the one-time seed,
and wires the stores. Nothing below `main` opens connections or reads
environment/config. Each store owns its own table's DDL and seed routine, so the
"how this table comes to exist and get populated" logic sits next to the code
that queries it rather than in a shared migration module — a deliberate choice to
keep the two tables independent and the change small.

Two cross-cutting patterns thread through every store method. First, **context
propagation**: methods take `ctx` first and use the `database/sql` `...Context`
calls, with the HTTP layer passing the request context down — so a developer
reading any store method sees the same ctx-first shape, and a cancelled request
stops its query. Second, **transactional writes under WAL**: create/update run
inside a transaction so a failed write leaves no partial record, while WAL plus a
busy timeout lets reads proceed during a write and makes a contended writer wait
rather than fail. Reads deliberately fetch a single row by key instead of loading
the table, which is the observable "don't load everything at startup" behavior.

A seam developers should expect: the not-found contract moves from a boolean to a
`(value, error)` shape. Retrieval returns a nil value with no error when a record
simply doesn't exist, and a non-nil error only for real failures; the handler
keeps mapping "no record" to 404 exactly as before, so external behavior is
unchanged even though the internal signature gains an error. Seeding is written to
be idempotent and self-healing — it only fires when a table is empty — so repeated
restarts neither duplicate rows nor depend on the legacy files after the first
run. The existing layered package structure, basic-auth middleware shape, and
case-insensitive name handling are all preserved; only their backing store and
wiring change.

## Dependencies

### External libraries

- **`modernc.org/sqlite`** (new) — the pure-Go SQLite driver, registered with
  `database/sql` under the name `"sqlite"`. This is the project's first external
  dependency; it must be added as a module dependency (`go.mod`/`go.sum`) before
  implementation. No C toolchain or cgo required.
- **`database/sql`** (stdlib) — the standard database abstraction used for the
  handle, context-aware queries, and transactions. No change; already available.
- **`encoding/json`** (stdlib) — already used to (de)serialize monsters; reused to
  marshal `models.Monster` into the JSON storage column. No change.

### Internal packages

- **`models`** — provides the unchanged `Monster`/`Trait`/`Action` contract that is
  marshalled to/from the JSON column. No changes required.
- **`data`** — changed: gains the `Store` type, monster table DDL/seed, and SQLite-backed
  operations, replacing its global map.
- **`auth`** — changed: gains the `Store` type, user table DDL/seed, and an
  injected-validator middleware, replacing its global map.
- **`handlers`** — changed: depends on a narrow `MonsterStore` interface instead of
  the `data` package's free function.
- **`main`** — changed: depends on `data`, `auth`, and the new driver to open the DB
  and wire the stores.

### Runtime / data dependencies

- **`monsters.json` and `users.txt`** — required as one-time seed sources for a fresh
  database; the seed-if-empty path reads them on first run. Must be present at first
  startup (flagged assumption); can be retired afterwards.
- **SQLite database file** (default `./data.db`, path from `DATA_DB_PATH`) — created on
  first run; its containing directory must be writable.

### Planning dependencies

- **Spec `20260630074327-sqlite-migration`** — the upstream source of truth for this plan.
- **Prior plan `20260529091646-initial-scaffold`** — already landed; established the
  layered packages and basic-auth middleware this plan modifies. No further work needed
  from it before starting.

## Testing Approach

Testing stays with Go's standard `testing` package and the existing table-driven
style already used in the repo, so new tests read like the ones they replace. The
key enabler is dependency injection: each test constructs its own isolated store
over a fresh SQLite database, so tests no longer mutate shared global state and
can run with `t.Parallel()`. Most tests use an in-memory database for speed and
isolation; the persistence and concurrency tests use a real temporary file
database because those behaviors only manifest with on-disk SQLite.

**Unit tests — store layer (most coverage).** The `data` and `auth` stores get
the bulk of the new tests, because they are where behavior changed. Load-bearing
assertions, in plain language:

- Round-trip: a created/updated monster or user can be retrieved and equals what
  was written (the JSON-blob marshal/unmarshal preserves every model field).
- Case-insensitive monster lookup is preserved across the new storage (the
  existing `GetMonster` case tests are ported to the store).
- Not-found semantics: retrieving an absent record returns the nil-value/no-error
  contract, never a spurious error — so the handler still produces 404.
- Update visibility: after an update, the next read returns the new values.
- Seed-if-empty: against an empty database the seed loads the expected records
  from the source files and is idempotent (running startup twice does not
  duplicate rows or fail).

**Integration / regression tests — HTTP layer.** The existing handler and
middleware tests are reworked to inject a store-backed (in-memory) implementation
instead of the global maps, asserting the unchanged contract: a valid request
returns 200 with the correct stat block, an unknown monster returns 404, and
missing/invalid credentials return 401. This guards the "like-for-like, no
response-shape change" non-goal.

**Persistence test.** A store is written to a temporary file database, closed, and
reopened with a new handle; previously written monsters and users are still
retrievable. This exercises acceptance criterion 1 (data survives restart) without
launching the process.

**Concurrency test.** Multiple goroutines issue concurrent creates/updates (and
interleaved reads) against one file-backed store; the test asserts every
successful write is present and consistent afterward, with no corrupted or partial
records and no unexpected "database is locked" failures — validating the WAL +
busy-timeout + transactional-write design against the safe-concurrency requirement
(acceptance criterion 2).

**Deliberate gaps.** No full end-to-end test that boots `main` and binds a real
socket — the HTTP behavior is covered by handler/middleware tests with an injected
store, and the database wiring by the store and persistence tests, so a process-level
test would add fragility without new coverage. No load/performance testing, which
the spec explicitly lists as a non-goal.

**Success-metric verification.** The spec defines **no quantitative success
metrics** — it states success is confirmed by manual testing against the
acceptance criteria — so there are no numeric metrics to carry into automated
behavioural tests. Each acceptance criterion is instead covered above: restart
persistence (criterion 1) by the persistence test, safe concurrent updates
(criterion 2) by the concurrency test, update-then-read visibility (criterion 3)
and create/update/retrieve success (criterion 4) by the store unit tests, and
serve-without-loading-all-data plus correct per-record retrieval (criterion 5) by
the on-demand single-row read behavior asserted in the store and handler tests. A
brief manual smoke pass against a running service — **Manual — captured in the
implementation test plan** — confirms the end-to-end acceptance-criteria walkthrough
the spec calls for.

## Milestones & Phases

### Milestone 1: Monsters served from a durable, concurrent-safe database

**What changes:** Monster data moves out of the in-memory map and the
`monsters.json` file and into the embedded SQLite database. Operators get a
configurable database location (`DATA_DB_PATH`, defaulting to `./data.db`) that is
created and populated automatically on first run from the existing monster file,
so the `/monsters/{name}` endpoint behaves exactly as before — same responses,
same case-insensitive lookups, same 401/404 behavior — but the data now survives
restarts and can be created and updated safely while the service is handling other
requests. This milestone also establishes the shared database foundation (the
handle, schema setup, seeding, and injected stores) that the user migration
reuses, and brings the monster storage code into line with the project's
dependency-injection and context conventions.

**Validation point:** The service starts against an empty location, auto-creates
and seeds the database, and serves the same monster responses as before; restarting
the service returns the previously available monsters with no file reload; the
store's create/update/retrieve and concurrency tests pass, including the
write-then-read and concurrent-update assertions; `monsters.json` is no longer read
during normal request serving.


#### - [x] Phase 1.1: Monster store and database foundation

Introduce the embedded SQLite database and a monster store that reads and writes
records through it. This phase adds the pure-Go SQLite driver, opens a single
database handle configured for safe concurrent access, creates the monster table,
and provides context-aware create, update, and retrieve operations that persist
each monster as JSON while preserving case-insensitive lookup. On first run
against an empty database, the existing monster file is imported automatically so
no data is lost. The store is a self-contained, injectable component with its own
tests; nothing is wired into the running service yet.

*Technical detail:* [context.md#phase-11](./context.md#phase-11-monster-store-and-database-foundation)

**Acceptance criteria**:
- [x] A monster written to the store can be retrieved and matches every field of what was written.
- [x] Looking up a monster by any capitalization of its name returns the same record, as it does today.
- [x] Retrieving a monster that does not exist reports "not found" without raising an error.
- [x] After an empty database is started, the standard monsters from the existing file are present, and starting again does not duplicate them.
- [x] Monsters written to a file-backed database are still present after the database is closed and reopened.
- [x] Many simultaneous updates all succeed with no corrupted, partial, or lost records.

#### - [x] Phase 1.2: Wire monsters through the API

Connect the new monster store to the running service so the `/monsters/{name}`
endpoint is served from SQLite instead of the in-memory map. The application
entry point now resolves the configurable database location, opens and prepares
the database, seeds it if empty, constructs the monster store, and injects it into
the request handler, which passes the request's context down to the store. The old
global monster map and its file-loading initialization are removed. The endpoint's
responses, status codes, and authentication behavior are unchanged.

*Technical detail:* [context.md#phase-12](./context.md#phase-12-wire-monsters-through-the-api)

**Acceptance criteria**:
- [x] Requesting an existing monster returns the same JSON stat block and 200 status as before the migration.
- [x] Requesting an unknown monster returns a 404 with the existing error body.
- [x] The database location can be changed by configuration and defaults to `./data.db` when unset.
- [x] The service serves monster requests without first loading the entire monster collection into memory.
- [x] The monster stat-block file is no longer read while serving requests.


### Milestone 2: User credentials served from the same database

**What changes:** User credentials move out of the in-memory map and the
`users.txt` file into the same SQLite database, reusing the foundation from
Milestone 1. Authentication now validates against the database, seeded on first run
from the existing credentials file, so logins behave identically to today while
credentials persist across restarts and can be created and updated safely under
concurrent access. With this milestone the service no longer depends on either flat
file for live operation, completing the replacement of file-based storage.

**Validation point:** Valid credentials authenticate and invalid/missing ones are
rejected exactly as before; credentials survive a restart; the user store's
validate/create/update and concurrency tests pass; neither `users.txt` nor
`monsters.json` is read during normal operation, and the full acceptance-criteria
smoke pass succeeds end to end.

#### - [x] Phase 2.1: User credential store

Add a user credential store backed by the same database, reusing the foundation
from Milestone 1. This phase creates the user table and provides context-aware
operations to validate, create, and update credentials, keeping the existing
plain-text credential behavior. On first run against an empty database, the
existing credentials file is imported automatically. The store is self-contained
with its own tests; authentication is not yet switched over to it.

*Technical detail:* [context.md#phase-21](./context.md#phase-21-user-credential-store)

**Acceptance criteria**:
- [x] A credential written to the store validates successfully with the correct username and password.
- [x] An incorrect or unknown username/password fails validation without raising an error.
- [x] After an empty database is started, the users from the existing credentials file can authenticate, and starting again does not duplicate them.
- [x] Credentials written to a file-backed database still validate after the database is closed and reopened.
- [x] Many simultaneous credential updates all succeed with no corrupted or lost records.

#### - [x] Phase 2.2: Wire authentication to the store

Switch the authentication middleware to validate against the user store, completing
the move off flat files. The entry point constructs the user store over the shared
database and injects a validator into the middleware, which depends only on the
validation behavior it needs. The old global user map and its file-loading
initialization are removed. Login behavior — which requests are accepted and which
are rejected — is unchanged.

*Technical detail:* [context.md#phase-22](./context.md#phase-22-wire-authentication-to-the-store)

**Acceptance criteria**:
- [x] Requests with valid credentials are accepted exactly as before the migration.
- [x] Requests with missing or invalid credentials are rejected with the existing 401 response.
- [x] The credentials file is no longer read while serving requests.
- [x] Neither the credentials file nor the monster file is required for the service to run after the database is populated.
- [x] A full manual walkthrough of the acceptance criteria against a running service succeeds end to end.

## Open Questions

- **Exact pragma/DSN form and concurrency behavior of `modernc.org/sqlite`.** The
  plan relies on WAL journal mode plus a `busy_timeout` to make concurrent writers
  wait rather than fail with "database is locked". The precise DSN pragma syntax
  this driver accepts, and whether WAL + busy_timeout alone fully eliminates lock
  errors under the concurrency test (vs. also needing `db.SetMaxOpenConns(1)` for
  the writer), can only be confirmed by exercising the driver. **Depends on:** the
  driver's runtime behavior under the concurrency test. **What the implementer
  should do:** treat the concurrency test as the arbiter — if lock errors surface,
  apply the standard SQLite remedies (raise busy_timeout, serialize writes via a
  single open connection) rather than changing the design; only STOP and ask the
  user if no pragma/connection configuration achieves corruption-free concurrent
  updates.

There are no other implementation-time-only uncertainties. All other choices —
SQLite driver, JSON-blob schema, seed-from-files-if-empty, `DATA_DB_PATH` config,
two-stores-sharing-one-handle, plain-text passwords, storage-layer-only
create/update — were resolved with the user during planning and are recorded in
the Architecture and Data Structures sections and in `research.md`.

## Out of Scope

- **Deleting monster or user records.** Only create, update, and retrieve are in
  scope (spec non-goal). No delete operation is added at the storage or API layer.
- **New API capabilities or response-shape changes.** This is a like-for-like
  storage migration; the `/monsters/{name}` endpoint, its JSON responses, status
  codes, and the basic-auth flow are unchanged. The storage layer gains
  create/update methods, but no new HTTP endpoints are wired to expose them.
- **Performance, scaling, and tuning.** No throughput, latency, or capacity
  targets beyond "safe concurrent access" (spec non-goal). Connection-pool sizing
  is adjusted only as far as correctness under concurrency requires.
- **Redesigning the monster or user data model.** The existing `Monster`/`Trait`/
  `Action` types and the username/password pair are preserved as-is and stored
  verbatim; no schema normalization or field changes (spec non-goal).
- **Password hashing / credential security hardening.** Plain-text passwords are
  retained to keep the migration like-for-like; introducing hashing or other auth
  changes is a behavior change left to a future spec.
- **Migrating an existing production data file.** The bootstrap seeds a fresh
  database from `monsters.json` / `users.txt` on first run; there is no separate
  importer for a pre-existing populated `data.db`, and the legacy flat files are
  not actively deleted by this work (they simply stop being read after seeding).
- **End-to-end / process-level automated tests.** No test boots `main` and binds a
  real socket; HTTP behavior is covered by injected-store handler/middleware tests
  and the wiring by store/persistence tests (see § Testing Approach).

## Changelog

### 2026-06-30 — Phase 1.1: Monster store and database foundation

**What was done**: Replaced the `data` package's in-memory global monster map and
its free `GetMonster`/`InitMonsters` functions with an injected, SQLite-backed
`Store`. Added the pure-Go `modernc.org/sqlite` driver and a shared `OpenDB` helper
(WAL journal mode + `busy_timeout`), a `Migrate` step that creates the `monsters`
table, context-aware `GetMonster`/`CreateMonster`/`UpdateMonster` (JSON blob keyed
by lowercased name, writes wrapped in transactions), and an idempotent
seed-if-empty routine that imports `monsters.json` with a hardcoded
Goblin/Orc/Dragon fallback. Nothing is wired into the running service yet.

**Deviations**: None. Implemented as planned. The plan's one open question —
whether WAL + `busy_timeout` alone avoids "database is locked" or whether
`db.SetMaxOpenConns(1)` is needed — was resolved in favour of WAL + busy_timeout:
the concurrency test (40 goroutines) passes cleanly under `-race` with no lock
errors, so no connection-limit constraint was added.

**Files changed**:
- `go.mod` / `go.sum` (added `modernc.org/sqlite` and its transitive deps)
- `data/db.go` (new — `OpenDB`, driver registration)
- `data/store.go` (rewritten — `Store`, `NewStore`, `Migrate`, CRUD, seed)
- `data/store_test.go` (rewritten — isolated `:memory:`/temp-file DBs, `t.Parallel`)

**Discoveries**:
- The `monsters` table is created by `Store.Migrate(ctx)`, not by `OpenDB` or
  `NewStore` — callers (and Phase 1.2's `main` wiring) must call `Migrate` before
  use, then `SeedFromFile`.
- `GetMonster` not-found contract changed from `(monster, bool)` to
  `(*models.Monster, error)` returning `(nil, nil)` on no-row; Phase 1.2's handler
  must map nil→404 and non-nil error→500.
- `OpenDB` returns the raw shared `*sql.DB` and lives in `data` — Phase 2.1's
  `auth.Store` should reuse this same handle rather than opening a second one.
- The module does not build at the module level until Phase 1.2 wires the new
  `data` API into `handlers` and `main`; `go test ./data/` passes in isolation.

### 2026-06-30 — Phase 1.2: Wire monsters through the API

**What was done**: Wired the monster store into the running service. `handlers`
now declares a narrow `MonsterStore` interface and exposes
`NewMonsterHandler(store) http.HandlerFunc` (replacing the free
`GetMonsterHandler` that read the global map); it threads `r.Context()` into the
store and maps a store error to 500, a nil monster to 404, and a found monster to
200. `main` resolves `DATA_DB_PATH` (default `./data.db`), opens the shared DB,
migrates and seeds the monster table, constructs the store, and injects it into
the handler behind the existing auth middleware. The old `data.InitMonsters`
global-init call is gone.

**Deviations**: None. Chose the `NewMonsterHandler(store) http.HandlerFunc`
closure form (over a handler struct) for minimal surface; both were sanctioned by
the plan. Auth still uses the legacy `auth.LoadCredentials` until Phase 2.2, as
planned. Acceptance criteria 1–2 (200 same stat block, 404 body) are verified by
the reworked handler tests; criteria 3–5 (configurable DB path/default,
serve-without-loading-all, monster file not read while serving) are satisfied by
construction but are observational/manual — deferred to the implementation test
plan and the end-to-end manual smoke pass (Phase 2.2's final criterion), so their
checkboxes remain unchecked here.

**Files changed**:
- `handlers/monsters.go` (rewritten — `MonsterStore` interface, `NewMonsterHandler`)
- `main.go` (DB open + migrate + seed + store injection; `DATA_DB_PATH` config)
- `handlers/monsters_test.go` (rewritten — in-test `fakeStore`, error/500 path)

**Discoveries**:
- The handler now serves on-demand per-record reads (`store.GetMonster`), so the
  full collection is never loaded; `monsters.json` is only touched by
  `SeedFromFile` at startup on an empty table — both are design guarantees, not
  asserted by unit tests, so capture them as manual checks in the test plan.
- The `auth` package is still on the pre-migration API; `gofmt` currently flags
  `auth/middleware.go` and `auth/middleware_test.go` (pre-existing) — run
  `gofmt -w` on them while rewriting auth in Phase 2.1/2.2 so module-wide gofmt
  ends clean.

### 2026-06-30 — Phase 2.1: User credential store

**What was done**: Added a SQLite-backed credential `Store` to the `auth` package
(`auth/store.go`) over the shared database handle. It provides `Migrate` (creates
the `users` table), context-aware `ValidateCredentials` (plain-text compare, absent
user → `(false, nil)`), `CreateUser`/`UpdateUser` (transactional), and an
idempotent `SeedFromFile` that imports `users.txt` on an empty table using the
legacy parsing rules (`username:password`, `#` comments, blank lines skipped). The
store is self-contained with its own tests; authentication is not yet switched
over to it.

**Deviations**: One ordering deviation. The plan's Phase 2.1 describes *replacing*
the legacy global `users` map, `LoadCredentials`, and free `ValidateCredentials`.
Those are still in `auth/credentials.go` and still used by `auth/middleware.go`
(same package) and `main.go`; removing them now would break the `auth` package
build and prevent the new store from being tested in isolation. So the new `Store`
was **added alongside** the legacy code (the method `(*Store).ValidateCredentials`
and the free `ValidateCredentials` have different signatures and namespaces, so
they coexist legally), and the legacy global/free functions are removed in Phase
2.2 when the middleware and `main` are switched to the injected validator. The net
end-state after 2.2 matches the plan. Also reused `data.OpenDB` for the store's DB
handle rather than introducing a second opener, per the Phase 1.1 discovery.

**Files changed**:
- `auth/store.go` (new — `Store`, `NewStore`, `Migrate`, `ValidateCredentials`,
  `CreateUser`, `UpdateUser`, `SeedFromFile`, `parseCredentialsFile`)
- `auth/store_test.go` (new — isolated `:memory:`/temp-file DBs, `t.Parallel`)
- `auth/middleware.go`, `auth/middleware_test.go` (gofmt-only whitespace
  normalization of the pre-existing formatting drift; no logic change)

**Discoveries**:
- The legacy credential API and its tests (`auth/credentials_test.go`) are still
  live and green — **Phase 2.2 must delete** the global `users` map,
  `LoadCredentials`, and free `ValidateCredentials`, and update/remove
  `auth/credentials_test.go` accordingly (those tests reference the removed
  symbols).
- `auth.NewStore(db)` takes the SAME `*sql.DB` that `data.NewStore` uses — `main`
  in Phase 2.2 should construct both stores over the one handle from
  `data.OpenDB`, and call `authStore.Migrate` + `authStore.SeedFromFile("users.txt")`.
- WAL + busy_timeout again handled 40-way concurrent writes with no lock errors;
  no `SetMaxOpenConns(1)` needed for users either.

### 2026-06-30 — Phase 2.2: Wire authentication to the store

**What was done**: Switched authentication onto the SQLite credential store,
completing the move off flat files. `auth/middleware.go` now declares a narrow
`CredentialValidator` interface and `RequireAuth(validator, handler)` validates
via `validator.ValidateCredentials(r.Context(), …)`, treating both an error and a
false result as 401 (unchanged body and `WWW-Authenticate` header). `main`
constructs `auth.NewStore` over the shared DB handle, migrates and seeds the
`users` table from `users.txt`, and injects the store into the middleware. The
legacy `auth/credentials.go` (global `users` map, `LoadCredentials`, free
`ValidateCredentials`) was deleted.

**Deviations**: None beyond the Phase 2.1 ordering note now resolved — the legacy
global/free credential code that 2.1 left in place was deleted here, as planned.
A full end-to-end manual smoke pass was run against the built binary: a fresh DB
at a custom `DATA_DB_PATH` seeded 10 monsters + 2 users; valid creds → 200 (incl.
case-insensitive), unknown monster → 404, missing/invalid creds → 401 with the
`WWW-Authenticate` header. Restarting from a directory with **no**
`monsters.json`/`users.txt` against the populated DB still served monsters and
authenticated users with no re-seed — confirming persistence, that the flat files
are not read while serving, and that they are not required once the DB is
populated. On the strength of that walkthrough, Phase 1.2's deferred criteria
(configurable DB path/default, serve-without-loading-all, monster file not read
while serving) were also marked complete.

**Files changed**:
- `auth/middleware.go` (rewritten — `CredentialValidator` interface, injected `RequireAuth`)
- `auth/credentials.go` (deleted — legacy global/file-based credential code)
- `main.go` (construct + migrate + seed + inject `auth.Store`; legacy loader removed)
- `auth/middleware_test.go` (reworked — fake `CredentialValidator`)
- `auth/credentials_test.go` (deleted — its subjects no longer exist; coverage now in `auth/store_test.go`)

**Discoveries**:
- The service now requires neither `monsters.json` nor `users.txt` for live
  operation once `data.db` is populated; the flat files are read only by the
  seed-if-empty path on first run and can be retired by operators (not deleted by
  this work).
- Minor untested edge: the specific malformed-credentials-file variants
  (too-many-colons, empty username/password, empty file, only-comments) are not
  individually asserted, but they all exercise the same `len(parts) != 2` /
  empty-field branches in `auth/store.go`'s `parseCredentialsFile` that the
  existing seed test covers; the legacy parsing behavior is preserved.

