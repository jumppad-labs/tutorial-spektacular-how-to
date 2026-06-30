# Context: 20260630074327-sqlite-migration

## Current State Analysis

The service today is a stdlib-only Go REST API with a layered package structure
and **read-only, fully in-memory storage** loaded from flat files at startup:

- `main.go:12-31` — entry point. Calls `auth.LoadCredentials("users.txt")` then
  `data.InitMonsters()`, registers `auth.RequireAuth(handlers.GetMonsterHandler)`
  on `/monsters/`, and serves on `:8080`. No configuration; paths and port
  hardcoded.
- `data/store.go:13` — `var monsters = make(map[string]*models.Monster)` package
  global. `GetMonster(name)` (`:17-21`) does a `strings.ToLower` + map lookup.
  `InitMonsters()` (`:24-49`) loads all monsters from `monsters.json` (47 records)
  with a hardcoded fallback (`initHardcodedMonsters`, `:51-203`). All data loaded
  at startup; **no create/update anywhere**.
- `auth/credentials.go:10` — `var users = make(map[string]string)`.
  `LoadCredentials(filepath)` (`:16-58`) parses `username:password` lines.
  `ValidateCredentials(user, pass)` (`:61-67`) does a map lookup. Loaded at
  startup; no mutation.
- `auth/middleware.go:10-37` — `RequireAuth` basic-auth wrapper; depends only on
  `ValidateCredentials`. Unchanged by this work.
- `handlers/monsters.go:13-40` — GET `/monsters/{name}`; depends only on
  `data.GetMonster`. Returns 200+JSON or 404. Unchanged by this work.
- `models/monster.go:4-43` — `Monster`/`Trait`/`Action`, already JSON-tagged.
- `go.mod:1-3` — module `github.com/jumppad-labs/tutorial-spektacular-how-to`,
  go 1.26.1, **no require block** (stdlib-only).
- `.gitignore` — ignores only `.bob`.
- Data files: `monsters.json` (47 monsters), `users.txt` (`admin:password`,
  `user:secret`).
- Knowledge base: only placeholder `conventions/README.md` and
  `glossary/README.md`; `spektacular knowledge search` returns no hits.

The original scaffold plan (`20260529091646-initial-scaffold`) explicitly
designed the data layer so "swapping in-memory storage for a database would only
touch the data layer" — this migration realizes that.

## Per-Phase Technical Notes

### Phase 1.1: Database foundation

**Goal:** New `db` package owning connection + migration; add the SQLite driver
dependency; keep the local DB out of git. No store or wiring changes yet.

**File changes:**
- `go.mod:1-3` — add `require modernc.org/sqlite <version>` (run `go get
  modernc.org/sqlite`); `go.sum` populated. First external dep in the repo.
- `db/db.go` (new) — `Open(path string) (*sql.DB, error)`: if `path == ""`
  default to `./data.db`; open via `sql.Open("sqlite", dsn)` where the DSN sets
  WAL + busy timeout. VERIFY the modernc pragma DSN spelling against the resolved
  version — expected form `file:<path>?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)`.
  `Migrate(db *sql.DB) error`: `CREATE TABLE IF NOT EXISTS monsters (name TEXT
  PRIMARY KEY COLLATE NOCASE, data TEXT NOT NULL)` and `CREATE TABLE IF NOT
  EXISTS users (username TEXT PRIMARY KEY, password TEXT NOT NULL)`. Both tables
  created here so M2 needs no second migration. `db` imports no internal package
  (avoids a cycle with `data`/`auth`).
- `db/db_test.go` (new) — open against `t.TempDir()` path, assert tables exist
  and `Migrate` is idempotent (run twice, no error); assert default-path
  resolution; assert WAL is active (confirms DSN spelling).
- `.gitignore:1` — append `data.db`, `data.db-wal`, `data.db-shm` (currently only
  ignores `.bob`).

**Complexity:** Low
**Token estimate:** ~15k
**Agent strategy:** Single agent, sequential. The only subtlety is confirming the
driver name (`"sqlite"`) and the DSN pragma syntax for the installed modernc
version — verify by running the package test, not from memory.

### Phase 1.2: SQLite-backed monster store

**Goal:** Replace `data/store.go` internals with SQLite; preserve `GetMonster`;
add transactional `CreateMonster`/`UpdateMonster`; embed `monsters.json` and seed
once when empty.

**File changes:**
- `data/store.go:13` — remove `var monsters = make(map[string]*models.Monster)`;
  add package-global `var db *sql.DB` plus `func Init(conn *sql.DB)` (Option A
  package-global pattern) to receive the shared handle from `main`.
- `data/store.go:17-21` — reimplement `GetMonster(name) (*models.Monster, bool)`
  as `SELECT data FROM monsters WHERE name = ?` (case-insensitivity provided by
  `COLLATE NOCASE` on the column — drop the `strings.ToLower` normalization),
  scan the blob, `json.Unmarshal` into `*models.Monster`; return `false` on
  `sql.ErrNoRows`.
- `data/store.go:24-203` — delete `InitMonsters` JSON-file load + the entire
  `initHardcodedMonsters` fallback (lines 51-203). Replace with: embed the seed
  via `//go:embed monsters.json` into a package var, and a `SeedMonsters() error`
  that checks `SELECT COUNT(*) FROM monsters`, and if zero, decodes the embedded
  JSON and inserts each via the create path.
- `data/store.go` — add `CreateMonster(m *models.Monster) error` and
  `UpdateMonster(m *models.Monster) error`: `json.Marshal` then
  `INSERT INTO monsters(name,data) VALUES(?,?)` / `UPDATE monsters SET data=?
  WHERE name=?` inside a `db.Begin()`/`tx.Commit()` transaction.
- `monsters.json` — stays in the repo as the `go:embed` source (no longer opened
  at runtime). `go:embed` paths are relative to the source file; if the embed
  directive in `data/store.go` cannot reach the repo-root `monsters.json`, move
  the file next to the package (`data/monsters.json`) or add an embed-friendly
  copy.
- `data/store_test.go:9-` — replace `InitMonsters()` setup with a temp-DB fixture
  helper: `db.Open(t.TempDir()+"/test.db")` → `db.Migrate` → `data.Init` →
  `data.SeedMonsters`. Preserve the existing case-insensitive table cases
  (exact/lower/upper/mixed) and not-found case. Add tests: create/update
  round-trip incl. nested fields, update visibility, concurrent-write safety
  (N goroutines), seed idempotency, persistence across reopen.

**Complexity:** Medium
**Token estimate:** ~30k
**Agent strategy:** Single agent, sequential — the store rewrite and its tests are
tightly coupled and small enough for one agent; run `go test ./data/...` to
confirm the DSN/driver behaviour empirically.

### Phase 1.3: Serve monsters from the database end-to-end

**Goal:** Wire `main` to open/migrate/seed and inject the connection into the
monster store; remove the in-memory startup load; keep HTTP unchanged.

**File changes:**
- `main.go:19-21` — replace `data.InitMonsters()` with: read DB path from config
  (env var e.g. `DATABASE_PATH`, fallback `./data.db`), `conn, err :=
  db.Open(path)`, `db.Migrate(conn)`, `data.Init(conn)`, `data.SeedMonsters()`;
  `log.Fatalf` on any error.
- `main.go:7-10` — add the `db` import; keep `auth`/`handlers`/`data` imports.
- `main.go:24` — route registration unchanged (still
  `auth.RequireAuth(handlers.GetMonsterHandler)`); auth still file-based here
  (changes in M2).
- `handlers/monsters_test.go` (227 lines) — update setup that relied on
  `data.InitMonsters()` to the temp-DB fixture (open/migrate/Init/SeedMonsters);
  assertions on status codes / JSON body unchanged since `GetMonster` contract
  and response shape are preserved.

**Complexity:** Low–Medium
**Token estimate:** ~20k
**Agent strategy:** Single agent, sequential. Validate by booting the binary
against an empty temp dir and cur-ling a known monster; confirm identical JSON.

### Phase 2.1: SQLite-backed user store

**Goal:** Replace `auth/credentials.go` internals with SQLite; preserve
`ValidateCredentials`; add transactional `CreateUser`/`UpdateUser`; embed default
users and seed once when empty. Remove file loading.

**File changes:**
- `auth/credentials.go:10` — remove `var users = make(map[string]string)`; add
  package-global `var db *sql.DB` + `func Init(conn *sql.DB)`.
- `auth/credentials.go:16-58` — delete `LoadCredentials` (file parsing). Replace
  with embed of the default user set (`//go:embed users.txt` parsed once, or an
  embedded users file) and `SeedUsers() error`: if `SELECT COUNT(*) FROM users`
  is zero, insert each default user via the create path.
- `auth/credentials.go:61-67` — reimplement `ValidateCredentials(username,
  password) bool` as `SELECT password FROM users WHERE username = ?`, compare;
  return false on `sql.ErrNoRows` or mismatch (preserve empty-input short-circuit).
- `auth/credentials.go` — add `CreateUser(username, password string) error` and
  `UpdateUser(username, password string) error`: `INSERT`/`UPDATE` inside a
  transaction.
- `users.txt` — stays as the `go:embed` seed source (admin:password,
  user:secret), no longer opened at runtime (same embed-path caveat as
  `monsters.json` in Phase 1.2).
- `auth/credentials_test.go` (223 lines) — replace file-temp setup with temp-DB
  fixture (`db.Open`/`Migrate`/`auth.Init`/`auth.SeedUsers`). Preserve
  valid/invalid/empty validation cases; add create/update round-trip, update
  visibility, seed idempotency, persistence across reopen.

**Complexity:** Medium
**Token estimate:** ~25k
**Agent strategy:** Single agent, sequential. Mirror the Phase 1.2 store pattern
exactly so the two stores stay consistent.

### Phase 2.2: Authenticate from the database end-to-end

**Goal:** Wire `main` to seed/use the DB-backed user store; drop the `users.txt`
load; confirm no file storage remains at runtime.

**File changes:**
- `main.go:13-17` — replace `auth.LoadCredentials("users.txt")` with
  `auth.Init(conn)` (reuse the same `conn` opened for monsters) + `auth.SeedUsers()`;
  `log.Fatalf` on error. Net startup sequence: open → migrate → init both stores →
  seed both → register routes → listen.
- `main.go:7-10` — imports unchanged except already-added `db`.
- `auth/middleware_test.go` (226 lines) — update any setup depending on
  `LoadCredentials`/global `users` to the temp-DB fixture + `SeedUsers`;
  middleware logic and 401/pass-through assertions unchanged (`ValidateCredentials`
  contract preserved).
- Final sweep — grep for `os.Open("monsters.json")`, `os.Open("users.txt")`,
  `LoadCredentials`, `InitMonsters` to confirm no runtime file reads remain
  (both files now only `//go:embed` sources).

**Complexity:** Low
**Token estimate:** ~15k
**Agent strategy:** Single agent, sequential. Validate full suite green +
authenticated/unauthenticated request behaviour against a fresh temp DB.

## Testing Strategy

Per-package stdlib `testing`, table-driven, hermetic via per-test `t.TempDir()`
SQLite databases (real driver, no mocks). Per-phase coverage:

- **Phase 1.1 (`db`)** — table creation, `Migrate` idempotency, default-path
  resolution, WAL active (validates DSN spelling).
- **Phase 1.2 (`data`)** — preserve existing case-insensitive lookup cases
  (exact/lower/upper/mixed) + not-found; add round-trip integrity (nested
  fields), update visibility (read-your-writes), concurrent-write safety
  (N goroutines, no corruption/error), seed idempotency, persistence across
  reopen.
- **Phase 1.3 (`handlers`)** — existing status-code / JSON-body assertions kept,
  re-pointed at the temp-DB fixture; act as like-for-like regression guards.
- **Phase 2.1 (`auth` credentials)** — preserve valid/invalid/empty validation;
  add create/update round-trip, update visibility, seed idempotency, persistence
  across reopen.
- **Phase 2.2 (`auth` middleware)** — existing 401/pass-through assertions kept,
  re-pointed at the temp-DB fixture + `SeedUsers`.

Success metrics: spec defines none quantitative; all five acceptance criteria map
to automated behavioural tests (restart persistence, concurrent-write safety,
update visibility, create/update/retrieve round-trip, on-demand retrieval). No
manual-only checks.

## Project References

- Spec: `spektacular spec file read 20260630074327-sqlite-migration.md` (the spec
  being planned).
- Prior plan: `spektacular plan file read 20260529091646-initial-scaffold/plan.md`
  (established the layered packages + data-layer boundary swapped here).
- Research log: `research.md` (this plan) — alternatives, evidence, assumptions.
- Working context: `.spektacular/context.md` and per-section files under
  `.spektacular/work/20260630074327-sqlite-migration/`.
- Key code: `main.go`, `data/store.go`, `auth/credentials.go`,
  `auth/middleware.go`, `handlers/monsters.go`, `models/monster.go`.
- Seed sources: `monsters.json` (47 monsters), `users.txt` (admin:password,
  user:secret).
- External: `modernc.org/sqlite` (pure-Go driver, `database/sql` name `"sqlite"`);
  SQLite WAL + `busy_timeout` docs for the concurrency model.
- Knowledge base: `.spektacular/knowledge` (only placeholder conventions/glossary
  as of planning — no hits).

## Token Management Strategy

| Tier | Token Budget | Agent Strategy |
|------|-------------|----------------|
| Low | ~10k | Single agent, sequential |
| Medium | ~25k | 2-3 parallel agents |
| High | ~50k+ | Parallel analysis, sequential integration |

All phases here are Low–Medium and best done by a single sequential agent each,
because the store rewrites are tightly coupled to their tests and depend on
empirically confirming driver/DSN behaviour. Phases 1.2 and 2.1 deliberately
mirror each other, so doing 1.2 first and reusing its established pattern reduces
the effective cost of 2.1.

## Migration Notes

- This is a storage *mechanism* migration, not a data migration: there is no
  pre-existing `data.db` to upgrade. A fresh database self-seeds from embedded
  data (the former `monsters.json` 47 records and the two default users).
- `monsters.json` and `users.txt` remain in the repo as `go:embed` sources but
  are no longer read at runtime; this is how the "replace file-based storage"
  constraint is satisfied.
- Schema setup is a single idempotent `CREATE TABLE IF NOT EXISTS`; no
  migration-versioning framework. A future schema change would need to introduce
  versioning.
- Both tables are created in Phase 1.1 even though users are not seeded until
  Milestone 2, so no second migration is needed.

## Performance Considerations

- No performance targets beyond safe concurrent access (spec non-goal). The
  pure-Go `modernc.org/sqlite` driver is slightly slower than the cgo driver but
  irrelevant at this scale (tens of records).
- Concurrency is handled by SQLite (WAL + `busy_timeout`) plus per-write
  transactions, not Go-level locking. If the concurrent-write test surfaces
  `SQLITE_BUSY`, constrain the writer pool (`db.SetMaxOpenConns(1)`) or raise the
  busy timeout — a tuning decision within the chosen approach (see plan.md § Open
  Questions).
- Reads are on-demand single-key SELECTs rather than a startup bulk load, so
  startup is cheap and memory does not scale with record count.
