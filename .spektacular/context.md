# Working context: 20260630074327-sqlite-migration

## Key facts / decisions
- Feature: migrate monsters and users from plain text file storage to a datastore (SQLite).
- Core problem: plain text file writes are not safe under concurrent/multi-threaded updates.
- Value: more reliable and scalable data updates.
- Beneficiaries: teams operating the service + developers extending it.

## User answers
- Overview: currently monsters and users stored in plain text files; migrate to a
  datastore for safe multi-threaded updates without relying on file writes.

## User answers (requirements)
- Old text files do NOT need to be retained after migration.
- All existing data must be migrated (no loss).
- Like-for-like migration: no new user-facing capabilities; every existing
  text-file operation must keep working identically.
- Emphasis on: atomic updates, well-defined ordering of concurrent updates,
  safe concurrent read/update, no partial/corrupt records on write failure.

## Revised requirements (user rewrote at acceptance step)
- Persist monsters/users across restarts.
- Multiple threads update safely without corruption.
- Readers get latest committed data.
- Support create/update/retrieve for monster + user records.
- Query datastore on demand; do NOT load all data into memory at startup.

## Open / scope notes
- Asked whether migrating EXISTING text-file data is in scope. User did not
  answer directly and the revised requirements + acceptance criteria do not
  include a data-migration item — treating carry-over of existing data as out of
  scope unless user says otherwise.

## Constraints (binding)
- Must use SQLite, embedded (no separate DB server).
- Must replace existing file-based storage: monsters.json + users.txt.
- DB file location configurable, default ./data.db.

## Success metrics
- None quantitative; verified by manual testing against acceptance criteria.

## Non-goals (user confirmed)
- Delete out of scope (only create/update/retrieve).
- No new API capabilities / no response-shape changes.
- No performance/scaling targets beyond safe concurrency.
- No data-model/schema redesign.

## Technical approach
- None decided; left to plan workflow.

## Verification fixes applied (user-approved)
- Overview + Requirements: "threads" -> "concurrent" (mechanism leak).
- Overview: softened "direct file writes" wording.
- Requirement + AC #5: rephrased "query on demand / load into memory at startup"
  to observable behavior ("begin serving without first loading all data").

## Learnings to carry forward
- Existing storage files are concretely: monsters.json and users.txt.

## Plan-phase decisions (user-confirmed at discovery)
- Seeding: SEED-FROM-FILES-IF-EMPTY. On startup, if a table is empty, import from
  monsters.json / users.txt (idempotent). Resolves the earlier open question —
  data carry-over IS in scope, via lazy seed, so AC#1 (data available after restart)
  holds on first run.
- SQLite driver: modernc.org/sqlite (pure Go, no cgo). Driver name "sqlite".
- Monster schema: JSON-blob-per-record — monsters(name TEXT PRIMARY KEY, data TEXT).
  Marshal existing models.Monster; no model change.
- Concurrency: WAL journal mode + busy_timeout, writes in transactions (confirmed in arch).
- Store shape (confirmed at architecture): TWO narrow stores sharing one *sql.DB —
  data.Store (monsters) + auth.Store (users); consumer-side interfaces
  (handlers.MonsterStore, auth.CredentialValidator); constructors return concrete *Store.
- DB path config (confirmed): env var DATA_DB_PATH, default ./data.db.
- Schema/seed DDL lives WITH each owning store (no separate migration package).
- Phases (final): 1.1 monster store+DB foundation, 1.2 wire monsters to API,
  2.1 user store, 2.2 wire auth. Dependency chain 1.1->1.2->2.1->2.2.
- Only genuine open question: modernc.org/sqlite DSN pragma form + whether WAL+busy_timeout
  alone avoids "database is locked" (may need SetMaxOpenConns(1)); concurrency test is arbiter.

## Codebase reality (must refactor as part of migration)
- Storage is package-level GLOBALS today: data.monsters map (data/store.go:13),
  auth.users map (auth/credentials.go:10). These violate the DI convention.
  Migration => Store structs holding *sql.DB, constructed in main, injected down.
- Free funcs to convert to ctx-aware methods/interfaces:
  data.GetMonster (store.go:17), auth.ValidateCredentials (credentials.go:61),
  RequireAuth (middleware.go:10) calls the free validator and must take an injected one,
  handlers.GetMonsterHandler (monsters.go:28) calls data.GetMonster w/o ctx.
- main.go:12-30 is the composition root — add DB open + migrate + seed + store wiring.
- Tests (data/store_test.go) poke the global map directly (:96) — must move to :memory: + Store.
- No external deps yet (go.mod has no require block); modernc.org/sqlite is the first.

## Assumptions flagged for implement (STOP if wrong)
- Create/Update are STORAGE-LAYER only; no new HTTP endpoints (only existing GET is wired).
- Plain-text passwords retained (no hashing) — like-for-like.
- Seed source files present at first run; DB path via env var default ./data.db.
