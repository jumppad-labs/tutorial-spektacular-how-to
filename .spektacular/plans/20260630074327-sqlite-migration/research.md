# Research: 20260630074327-sqlite-migration

## Alternatives considered and rejected

### Storage schema
- **Fully normalized columns for the whole Monster** — a column per scalar plus
  join tables for `actions`/`traits`/`speed`. Rejected: the spec non-goal forbids
  redesigning the data model (`.spektacular/specs/20260630074327-sqlite-migration.md:64`),
  and the model is read/written whole (`handlers/monsters.go:39` encodes the entire
  struct). Normalization adds large mapping surface for zero functional gain.
- **Normalized scalar columns + JSON for nested fields (hybrid)** — queryable on
  AC/HP/CR. Rejected by user for this work: no query-by-attribute requirement exists
  (only get-by-name, `data/store.go:17`), so the extra mapping code is unjustified.
- **Chosen: JSON-blob-per-record** — `monsters(name TEXT PRIMARY KEY, data TEXT NOT NULL)`,
  marshalling the existing `models.Monster` (`models/monster.go:4`) to JSON. Preserves
  the model exactly, mirrors current persistence format (`monsters.json`), supports
  per-record lazy fetch.

### SQLite driver
- **mattn/go-sqlite3** — canonical/most-tested, but cgo + C toolchain. Rejected for a
  tutorial repo that today has zero non-stdlib deps (`go.mod` has no `require` block).
- **ncruces/go-sqlite3** (WASM) — pure-Go but heavier/less familiar. Rejected.
- **Chosen: modernc.org/sqlite** — pure Go, no cgo, trivial build/test/cross-compile;
  registers under driver name `"sqlite"`.

### Concurrency strategy
- **App-level `sync.Mutex` around writes** — works but reinvents what SQLite already does
  and doesn't help multi-process. Rejected.
- **Default rollback-journal mode** — readers block writers and vice-versa; "database is
  locked" under concurrency. Rejected.
- **Chosen: WAL journal mode + `busy_timeout`**, writes wrapped in transactions. WAL lets
  readers and a writer proceed concurrently; `busy_timeout` makes contending writers wait
  rather than erroring. Satisfies the "safe concurrent updates without corruption"
  requirement (spec:17, AC spec:37).

### Seeding / data carry-over
- **No seeding (empty DB)** — rejected by user: would make AC#1 (monsters available after
  restart, spec:34) vacuous on first run; GET would 404 for everything.
- **One-time migration command** — rejected by user: more moving parts for a tutorial.
- **Chosen: seed-from-files-if-empty** — on startup, if a table is empty, import from the
  existing `monsters.json` / `users.txt`, idempotently. Preserves like-for-like behavior;
  files become a one-time seed source.

### Dependency wiring (globals vs injection)
- **Keep package-level globals** (`data/store.go:13`, `auth/credentials.go:10`) and just
  swap the backing store. Rejected: violates the project DI convention
  (`knowledge/conventions/dependency-injection.md`) and blocks `t.Parallel()` /
  `:memory:` test isolation, which the migration to SQLite makes essential.
- **Chosen: `Store` structs holding `*sql.DB`, constructed in `main`, injected down**, with
  narrow consumer-side interfaces in `handlers` and `auth`.

## Chosen approach — evidence
- Current monster access is a package global + free function — `data/store.go:13,17` — to
  become `data.Store` with `*sql.DB` and `GetMonster(ctx,...)` per
  `knowledge/conventions/dependency-injection.md` and `knowledge/conventions/context-cancellation.md`.
- Current user store is a package global map — `auth/credentials.go:10,16,61` — to become
  `auth.Store` querying a `users` table; `RequireAuth` (`auth/middleware.go:10`) currently
  calls the free `ValidateCredentials`, so it must take an injected validator interface.
- Handler currently calls `data.GetMonster(name)` with no context — `handlers/monsters.go:28`
  — to take an injected `MonsterStore` interface and pass `r.Context()`.
- Composition root wires everything today — `main.go:12-30` — the natural place to open the
  DB, run schema migration, seed, and construct/inject the stores.
- Monster is serialized whole as JSON to clients already — `handlers/monsters.go:39` — so a
  JSON blob column round-trips with zero model change (`models/monster.go:4-43`).
- Single DB file `./data.db` (configurable) per constraints (spec:30); both `monsters` and
  `users` tables live in that one file, sharing one `*sql.DB`.

## Files examined
- `data/store.go:13` — global `map[string]*Monster`; `:17` `GetMonster(name)` free func,
  case-insensitive via `strings.ToLower`; `:24` `InitMonsters()` loads `monsters.json`,
  falls back to hardcoded Goblin/Orc/Dragon. All to be replaced by `Store`+SQLite.
- `auth/credentials.go:10` — global `users` map; `:16` `LoadCredentials(path)` parses
  `username:password`; `:61` `ValidateCredentials` plain-text compare. Becomes `Store` + `users` table.
- `auth/middleware.go:10` — `RequireAuth(handler)` wraps with `r.BasicAuth()` then calls
  free `ValidateCredentials`. Must accept an injected validator; signature/wiring changes.
- `handlers/monsters.go:13` — `GetMonsterHandler`; `:28` calls `data.GetMonster`; `:39`
  `json.NewEncoder(w).Encode(monster)`. Becomes a method/closure over injected `MonsterStore`, passes ctx.
- `models/monster.go:4-43` — `Monster`/`Trait`/`Action` with json tags; unchanged (stored as JSON blob).
- `main.go:12-30` — composition root: loads creds, `InitMonsters()`, registers route, serves.
  Gains DB open + migrate + seed + store construction.
- `data/store_test.go:9` — table-driven tests, `InitMonsters()` then `GetMonster`; manipulates
  the global `monsters` map directly (`:96`). Must move to `:memory:` DB + `Store`; tests get a ctx.
- `users.txt` — `admin:password`, `user:secret` (plus `#` comments) — seed source for users.
- `monsters.json` — array of full Monster JSON — seed source for monsters.
- `go.mod` — module `github.com/jumppad-labs/tutorial-spektacular-how-to`, `go 1.26.1`, no deps yet.
- `knowledge/conventions/dependency-injection.md` — mandates injected `Store{db}`, consumer-side
  narrow interfaces, "accept interfaces / return concrete types"; shows the exact target shape.
- `knowledge/conventions/context-cancellation.md` — mandates `ctx context.Context` first param on
  all I/O, `...Context` `database/sql` variants, propagate `r.Context()`.

## External references
- modernc.org/sqlite — pure-Go SQLite driver; `database/sql` driver name `"sqlite"`. Why: chosen
  driver; no cgo. DSN supports pragmas (e.g. `file:./data.db?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)`).
- SQLite WAL mode (sqlite.org/wal.html) — concurrent readers + single writer; why: the mechanism
  satisfying the safe-concurrency requirement.
- `database/sql` (pkg.go.dev) — `*Context` methods, `BeginTx`, `SetMaxOpenConns`; why: convention
  requires the Context variants; connection-pool tuning matters for SQLite writers.

## Prior plans / specs consulted
- `spektacular plan file read 20260529091646-initial-scaffold/plan.md` — established the layered
  packages (`auth`/`handlers`/`models`/`data`), basic-auth middleware pattern, case-insensitive
  lookup, and the stdlib-only/in-memory choices this spec now supersedes. Confirms `main` is the
  intended composition/DI root.
- `spektacular spec file read 20260630074327-sqlite-migration.md` — source of truth: SQLite
  embedded, replace file storage, configurable path default `./data.db`, create/update/retrieve
  (no delete), lazy load, no API/model change.

## Open assumptions
- **Seeding source files remain present at first run.** Seed-if-empty reads `monsters.json` /
  `users.txt`; if they're absent on a fresh DB the DB stays empty. If product intent is to drop
  the files entirely before first run, implement MUST stop and confirm the seed source.
- **"Create/update" lives at the storage layer only, not new HTTP endpoints.** Spec requires
  create/update/retrieve support (spec:20-21) but non-goals forbid new API capabilities (spec:59).
  Assumed: `Store` exposes Create/Update/Get; only Get is wired to HTTP (the existing route).
  If new endpoints are actually wanted, implement MUST stop and confirm.
- **Plain-text password storage is retained** (no hashing). Current behavior compares plaintext
  (`auth/credentials.go:66`); non-goal "no redesign" + "like-for-like" implies keeping it. Hashing
  would be a behavior change — out of scope unless user says otherwise.
- **DB path is configured via env var (default `./data.db`).** Exact mechanism (env vs flag)
  finalized in architecture step; assumed env var `DATA_DB_PATH` for minimal surface.

## Rehydration cues
- Re-read conventions: `spektacular knowledge always-applied` (DI + context-cancellation + glossary).
- Knowledge search returns empty for database/sqlite/storage/config/concurrency — no topic knowledge
  exists yet; don't re-search expecting hits.
- Re-read the four code seams to mutate: `data/store.go`, `auth/credentials.go`, `auth/middleware.go`,
  `handlers/monsters.go`, and the wiring in `main.go`.
- Confirmed user decisions (architecture step depends on them): seed-from-files-if-empty; driver
  `modernc.org/sqlite`; monster stored as JSON blob per record.
