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

## Discovery findings (codebase)
- Current storage is READ-ONLY, fully in-memory: data/store.go loads all 47
  monsters from monsters.json into map[string]*Monster at startup; auth loads 2
  users from users.txt. No create/update exists anywhere.
- HTTP surface is GET-only: /monsters/{name} behind basic-auth middleware.
- No external dependencies yet (stdlib-only); SQLite adds the first one.
- Stable interfaces to PRESERVE: data.GetMonster(name)(*Monster,bool) and
  auth.ValidateCredentials(user,pass)bool — keeps handlers/middleware + their
  tests nearly unchanged.
- Tests use package-global state; will need temp-DB fixtures (t.TempDir()).

## Plan decisions (user-confirmed at discovery)
1. Write API: STORE METHODS ONLY (Create/Update/Get on data+auth stores). HTTP
   stays GET-only. Honors non-goals.
2. Seeding: SEED-ON-FIRST-RUN from embedded data (go:embed monsters.json + default
   users). Idempotent; seed only when table empty. No runtime files.
3. Driver: modernc.org/sqlite (pure Go, no cgo), database/sql driver "sqlite".
4. Schema: JSON BLOB per record. monsters(name TEXT PK COLLATE NOCASE, data TEXT);
   users(username TEXT PK, password TEXT). Preserves Monster model as-is.
5. Concurrency: WAL journal mode + busy_timeout via DSN pragmas (concurrent reads,
   serialized writes; atomic txns -> no partial/corrupt records).
6. DB path configurable, default ./data.db. Add data.db (+ -wal/-shm) to .gitignore.
- VERIFY at impl time: exact modernc DSN pragma spelling (_pragma=journal_mode(WAL)).

## Architecture decision (user-confirmed)
- Option A — Minimal swap. New `db` package owns open/migrate/seed of shared
  *sql.DB. data/auth keep package-global idiom backed by *sql.DB. Preserve
  GetMonster/ValidateCredentials signatures; handlers + middleware unchanged; add
  Create*/Update* store methods. Reads become SELECT-on-demand. Tests use temp-DB
  fixtures.
- Conventions: NONE apply — KB has only placeholder conventions/glossary READMEs
  (no real rules/terms defined).

## Section drafts complete (working files written)
- architecture.md, conventions.md, components.md, data_structures.md,
  implementation_detail.md all written under .spektacular/work/<plan>/.
- Implementation sites to recall at impl time: data/store.go (replace map +
  InitMonsters), auth/credentials.go (replace map + LoadCredentials, remove file
  load), main.go (open/migrate/seed instead of file loads), new db/ package,
  go.mod (+modernc.org/sqlite), .gitignore (+data.db,-wal,-shm), embed
  monsters.json + default users (admin:password, user:secret).
- Tests to update for temp-DB fixtures: data/store_test.go,
  auth/credentials_test.go, auth/middleware_test.go, handlers/monsters_test.go.
- dependencies.md + testing_approach.md written.
- Success metrics: spec has NO quantitative metrics; all 5 acceptance criteria
  mapped to AUTOMATED behavioural tests (restart persistence, concurrent-write
  safety, update visibility, create/update/retrieve round-trip, on-demand
  retrieval). No manual-only metrics.

## Milestones (agreed)
- M1: Monsters persist in SQLite. Includes the reusable db foundation (connection
  + WAL, migrate, embedded-seed-on-first-run, configurable path ./data.db) +
  monster store (Get/Create/Update, on-demand, NOCASE) + main wiring for monsters
  + remove monsters.json runtime dep.
- M2: User credentials persist in SQLite. User store seeded from default users,
  on-demand validation, Create/Update, remove users.txt runtime dep. After M2,
  file storage fully replaced.

## Phases (agreed) — see phases_plan.md / phases_context.md
- 1.1 db foundation, 1.2 monster store, 1.3 serve monsters e2e,
  2.1 user store, 2.2 authenticate e2e.
- KEY ARCH NOTE: db package = Open+Migrate only (no models import, no cycle).
  Seeding lives in data/auth packages (they own go:embed + Seed). main wires:
  db.Open -> db.Migrate -> data.Init(conn)+auth.Init(conn) -> data.SeedMonsters()
  +auth.SeedUsers() (package-global *sql.DB via Init, Option A pattern).
- monsters.json + users.txt REMAIN in repo as go:embed seed sources; just no
  longer opened at runtime. This satisfies "replace file storage".
- Config: DB path via env (DATABASE_PATH) fallback ./data.db.
- VERIFY at impl: modernc DSN pragma spelling + driver name "sqlite".

## Assembly + verification done
- All 3 docs assembled + staged to .spektacular/tmp/ and verified: plan (11
  sections), context (7 sections incl. Project References — required by verifier
  but absent from assemble scaffold; added during verification), research (7).
  Phase anchors resolve. Ready for write steps.
