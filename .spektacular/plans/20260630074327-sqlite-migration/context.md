# Context: 20260630074327-sqlite-migration

## Current State Analysis

The service is a small Go (1.26) stdlib HTTP API with no external dependencies
(`go.mod` has no `require` block). Storage today is package-level global state
loaded from flat files at startup:

- `data/store.go:13` — `var monsters = make(map[string]*models.Monster)`, a package
  global; `:17` `GetMonster(name) (*Monster, bool)` (case-insensitive via
  `strings.ToLower`); `:24` `InitMonsters()` loads `monsters.json`, falling back to
  hardcoded Goblin/Orc/Dragon (`:52`).
- `auth/credentials.go:10` — `var users = make(map[string]string)`, a package
  global; `:16` `LoadCredentials(path)` parses `username:password` lines (`#`
  comments, blank lines skipped); `:61` `ValidateCredentials` does a plain-text
  compare.
- `auth/middleware.go:10` — `RequireAuth(handler)` wraps with `r.BasicAuth()` then
  calls the free `ValidateCredentials` (`:27`); 401 JSON body + `WWW-Authenticate`
  on failure (`:20-31`).
- `handlers/monsters.go:13` — `GetMonsterHandler`, a free function; `:28` calls
  `data.GetMonster`; `:39` `json.NewEncoder(w).Encode(monster)`; 404 body at
  `:22-24`/`:31-34`.
- `main.go:12-30` — composition root: `auth.LoadCredentials("users.txt")`,
  `data.InitMonsters()`, registers `http.HandleFunc("/monsters/", auth.RequireAuth(handlers.GetMonsterHandler))`,
  serves on `:8080`.
- `models/monster.go:4-43` — `Monster`/`Trait`/`Action` with json tags; unchanged
  by this work.
- `data/store_test.go` — table-driven tests that poke the global `monsters` map
  directly (`:96`), so they cannot run in parallel.

Both global maps directly conflict with the project conventions
(`knowledge/conventions/dependency-injection.md`,
`knowledge/conventions/context-cancellation.md`), so the SQLite migration is also
the moment to convert them to injected, ctx-aware `Store` structs. Knowledge
search returns no hits for database/sqlite/storage/config/concurrency — there is
no prior topic knowledge to consult.

## Per-Phase Technical Notes

### Phase 1.1: Monster store and database foundation

**File changes:**
- `go.mod` / `go.sum` — add `modernc.org/sqlite` (first external dep; `go get modernc.org/sqlite`). Import side-effect package `_ "modernc.org/sqlite"` so the `"sqlite"` driver registers.
- New `data/db.go` (or `data/sqlite.go`) — `OpenDB(path string) (*sql.DB, error)` helper: `sql.Open("sqlite", dsn)` with DSN pragmas for WAL + busy_timeout, e.g. `file:<path>?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(on)`. Call `db.PingContext`. Note: this helper is shared by `auth` in M2 — it returns the raw `*sql.DB`; keep it in `data` (or a tiny shared spot) and pass the handle to `auth.NewStore` rather than reopening.
- New monster schema/migration — `CREATE TABLE IF NOT EXISTS monsters (name TEXT PRIMARY KEY, data TEXT NOT NULL)`, run via `ExecContext` at startup (a `Migrate(ctx)` method or run inside `NewStore` wiring; keep DDL idempotent).
- `data/store.go` — replace the package global `var monsters` (`data/store.go:13`) and free `GetMonster` (`:17`) / `InitMonsters` (`:24`) / `initHardcodedMonsters` (`:52`) with:
  - `type Store struct { db *sql.DB }` + `func NewStore(db *sql.DB) *Store`.
  - `GetMonster(ctx, name) (*models.Monster, error)`: `QueryRowContext` `SELECT data FROM monsters WHERE name = ?` with `strings.ToLower(name)`; on `sql.ErrNoRows` return `(nil, nil)`; else `json.Unmarshal` the blob into `*models.Monster`.
  - `CreateMonster(ctx, *models.Monster)` / `UpdateMonster(ctx, *models.Monster)`: `json.Marshal`, write inside a tx (`BeginTx`→`ExecContext`→`Commit`); use `INSERT`/`UPDATE` (or `INSERT ... ON CONFLICT(name) DO UPDATE` for upsert) keyed on lowercased name.
  - `SeedFromFile(ctx, path)` (or `seedIfEmpty`): if `SELECT COUNT(*) FROM monsters` is 0, read+decode `monsters.json` (reuse the existing decode shape from old `InitMonsters`, `store.go:34-46`) and insert each. Idempotent: guarded by the empty-check. Decide hardcoded fallback: keep the old Goblin/Orc/Dragon as a fallback seed when the file is absent (preserves current behavior), or drop it — recommend keeping as in-code fallback so a missing file still yields a working service.
- `data/store_test.go` — rework: construct `NewStore(OpenDB(":memory:"))` per test (or `file::memory:?cache=shared`); port the case-insensitivity table tests (`store_test.go:9-92`, `:137-171`); add round-trip create/update/get, not-found `(nil,nil)`, and seed-idempotency tests; all `t.Parallel()`-safe with isolated DBs. Add a persistence test using a `t.TempDir()` file DB (write, `db.Close()`, reopen, assert present) and a concurrency test (N goroutines create/update, assert all present, no corruption, no "database is locked").

**Complexity:** Medium
**Token estimate:** ~45k tokens
**Agent strategy:** Single agent, sequential — the store, schema, seed, and its tests are tightly coupled and share the same file; one agent writing them in order avoids churn. (Low parallelism benefit.)

### Phase 1.2: Wire monsters through the API

**File changes:**
- `handlers/monsters.go` — declare `type MonsterStore interface { GetMonster(ctx context.Context, name string) (*models.Monster, error) }` in this package. Change `GetMonsterHandler` (`handlers/monsters.go:13`) from a free function calling `data.GetMonster` (`:28`) to a method/closure bound to an injected `MonsterStore` (e.g. `type MonsterHandler struct { store MonsterStore }` with `func (h *MonsterHandler) Get(...)`, or a `NewMonsterHandler(store) http.HandlerFunc`). Replace `data.GetMonster(monsterName)` with `h.store.GetMonster(r.Context(), monsterName)`; map `(nil, nil)`→404 (existing body, `:22-24`/`:31-34`), error→500, value→200 encode (`:37-39`). URL parsing (`:18`) unchanged.
- `main.go` — replace `data.InitMonsters()` (`main.go:20`) and its logging: resolve path via `os.Getenv("DATA_DB_PATH")` defaulting to `./data.db`; `db, err := data.OpenDB(path)` (fatal on err); run monster migrate; construct `store := data.NewStore(db)`; seed-if-empty; build the handler from the store and register it (`http.HandleFunc("/monsters/", auth.RequireAuth(handlerFn))`, `main.go:24`). Keep `defer db.Close()`. Auth wiring still uses the old `LoadCredentials` until Phase 2.2.
- `handlers/monsters_test.go` — rework to inject a store-backed (`:memory:`) `MonsterStore` (or a small fake implementing the interface) instead of relying on `data.InitMonsters` globals; assert 200 + exact JSON for a known monster, 404 for unknown. Keep the existing assertions on response shape.
- Remove any now-dead references to the old global map across the package.

**Complexity:** Medium
**Token estimate:** ~35k tokens
**Agent strategy:** Single agent, sequential — handler change, main wiring, and handler tests form one dependency chain (interface defined → main injects → tests exercise). Depends on Phase 1.1 being merged.

### Phase 2.1: User credential store

**File changes:**
- User schema/migration — `CREATE TABLE IF NOT EXISTS users (username TEXT PRIMARY KEY, password TEXT NOT NULL)`, idempotent `ExecContext` at startup. Reuses the shared `*sql.DB` from `data.OpenDB` (no second handle / second file).
- `auth/credentials.go` — replace the package global `var users` (`auth/credentials.go:10`) and free `LoadCredentials` (`:16`) / `ValidateCredentials` (`:61`) with:
  - `type Store struct { db *sql.DB }` + `func NewStore(db *sql.DB) *Store`.
  - `ValidateCredentials(ctx, username, password) (bool, error)`: `QueryRowContext` `SELECT password FROM users WHERE username = ?`; on `sql.ErrNoRows` return `(false, nil)`; compare plain text (`:66`) — no hashing (like-for-like).
  - `CreateUser(ctx, username, password)` / `UpdateUser(ctx, username, password)`: write in a tx; upsert keyed on `username`.
  - `SeedFromFile(ctx, path)`: if `users` empty, parse `users.txt` reusing the existing `username:password`, `#`-comment, blank-line rules (`credentials.go:23-47`) and insert; idempotent via empty-check. Preserve the "no valid users" handling as a seed-time warning/behavior decision (don't hard-fail startup if the file is absent but the table is already populated).
- `auth/credentials_test.go` — rework to `NewStore(:memory:)`: port the malformed-line/valid-credential cases to exercise the seed + validate path; add round-trip create/validate, unknown-user `(false,nil)`, persistence (TempDir file DB reopen), and concurrency (parallel updates) tests; `t.Parallel()`-safe.

**Complexity:** Medium
**Token estimate:** ~35k tokens
**Agent strategy:** Single agent, sequential — mirrors Phase 1.1's shape on the `auth` package; store + seed + tests in one file group. Reuses the `OpenDB`/pragma/tx patterns established in 1.1, so it is largely mechanical once that lands.

### Phase 2.2: Wire authentication to the store

**File changes:**
- `auth/middleware.go` — declare `type CredentialValidator interface { ValidateCredentials(ctx context.Context, username, password string) (bool, error) }` in this package. Change `RequireAuth` (`auth/middleware.go:10`) from calling the free `ValidateCredentials` (`:27`) to taking an injected validator — e.g. `func RequireAuth(v CredentialValidator, handler http.HandlerFunc) http.HandlerFunc` (or a struct/closure). Call `v.ValidateCredentials(r.Context(), username, password)`; on error → 401 (or 500) keeping the existing JSON body + `WWW-Authenticate` header (`:20-31`). `r.BasicAuth()` flow (`:13`) unchanged.
- `main.go` — replace `auth.LoadCredentials("users.txt")` (`main.go:14`) with `authStore := auth.NewStore(db)` over the shared handle; run user migrate; seed-if-empty from `users.txt`; update route registration to `auth.RequireAuth(authStore, handlerFn)` (`main.go:24`). Remove the credentials-loaded logging/fatal path tied to the old loader.
- `auth/middleware_test.go` — rework to inject a fake/`:memory:` `CredentialValidator`; assert valid→pass-through, missing/invalid→401 with existing body. Update any `main`-level smoke as needed.
- Final: confirm neither `users.txt` nor `monsters.json` is read during serving (only at seed time); run the manual acceptance-criteria smoke pass.

**Complexity:** Low
**Token estimate:** ~25k tokens
**Agent strategy:** Single agent, sequential — small, well-scoped middleware + wiring change. Depends on Phase 2.1; integration point with `main` is shared with 1.2 so it lands last.

## Testing Strategy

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

## Project References

- **Spec (source of truth):** `spektacular spec file read 20260630074327-sqlite-migration.md`
  — SQLite embedded, replace file storage, configurable path default `./data.db`,
  create/update/retrieve (no delete), lazy load, no API/model change.
- **Prior plan:** `spektacular plan file read 20260529091646-initial-scaffold/plan.md`
  — established the layered packages (`auth`/`handlers`/`models`/`data`), basic-auth
  middleware, case-insensitive lookup, and `main` as the composition root.
- **Conventions (always-applied):** `spektacular knowledge always-applied` —
  `knowledge/conventions/dependency-injection.md` (injected `Store{db}`, consumer-side
  narrow interfaces, accept interfaces / return concrete types) and
  `knowledge/conventions/context-cancellation.md` (ctx-first I/O, `database/sql`
  `...Context` variants, propagate `r.Context()`).
- **Knowledge search:** returns no hits for database / sqlite / storage / config /
  concurrency — no topic knowledge exists yet; don't re-search expecting results.
- **Key source files:** `data/store.go`, `auth/credentials.go`, `auth/middleware.go`,
  `handlers/monsters.go`, `main.go`, `models/monster.go`; seed sources `monsters.json`,
  `users.txt`.
- **Driver docs:** modernc.org/sqlite (pure-Go, `database/sql` driver name `"sqlite"`);
  SQLite WAL mode (sqlite.org/wal.html).

## Token Management Strategy

| Tier | Token Budget | Agent Strategy |
|------|-------------|----------------|
| Low | ~10k | Single agent, sequential |
| Medium | ~25k | 2-3 parallel agents |
| High | ~50k+ | Parallel analysis, sequential integration |

Per-phase estimates: Phase 1.1 ~45k (Medium), Phase 1.2 ~35k (Medium), Phase 2.1 ~35k (Medium), Phase 2.2 ~25k (Low). Each phase runs as a single sequential agent — the store/seed/test changes within a phase are tightly coupled and share files, so parallelism offers little benefit; phases themselves run in dependency order 1.1 → 1.2 → 2.1 → 2.2.

## Migration Notes

This is a storage migration with a built-in data-carry-over path rather than a
one-shot conversion script:

- **Seed-if-empty bootstrap.** On startup each store checks whether its table is
  empty and, if so, imports from the existing flat file (`monsters.json` /
  `users.txt`) using the same parsing the old loaders used (`data/store.go:34-46`,
  `auth/credentials.go:23-47`). The check makes seeding idempotent across restarts.
- **In-code fallback for monsters.** The old hardcoded Goblin/Orc/Dragon
  (`data/store.go:52`) should be retained as an in-code seed fallback when
  `monsters.json` is absent, so a fresh database still yields a working service.
- **Legacy files are not deleted** by this work; they simply stop being read once a
  table is populated. Removing them is a manual/operator follow-up.
- **No pre-existing `data.db` importer.** The bootstrap assumes a fresh database;
  migrating an already-populated production DB is out of scope.
- **Schema is created idempotently** with `CREATE TABLE IF NOT EXISTS` at startup
  for both tables on the single shared handle; no versioned migration framework is
  introduced for this small two-table schema.

## Performance Considerations

The spec sets no throughput/latency targets beyond safe concurrent access, so
performance work is limited to correctness-under-concurrency:

- **WAL journal mode + `busy_timeout`** let readers and a single writer proceed
  concurrently and make a contended writer wait rather than fail with "database is
  locked". Writes run inside transactions so a failure leaves no partial record.
- **Single-writer caveat.** SQLite serializes writers; if WAL + busy_timeout does
  not eliminate lock errors under the concurrency test, constrain the writer with
  `db.SetMaxOpenConns(1)` (or serialize writes) — this is the one open question and
  the concurrency test is the arbiter (see plan.md § Open Questions).
- **On-demand reads.** Each retrieval fetches a single row by primary key rather
  than loading the whole table, satisfying the "begin serving without first loading
  all data" requirement; lookups are O(index) on the `name`/`username` primary key.
- **JSON-blob storage** trades query-by-attribute ability (not required) for a tiny
  marshal/unmarshal cost per record, which is negligible at this scale.

