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

---

# Implement run (started 2026-06-30)

## read_plan gate — PASSED
- First-phase invocation (no `## Changelog` in plan.md yet).
- Structural validation OK: all 10 required sections present (+ extra `## Conventions`).
- Phase links 1.1/1.2/2.1/2.2 resolve to matching `### Phase N.M:` in context.md.
- Drift check CLEAN: every file/symbol/line ref verified against working tree —
  data/store.go:13/17/24/52, auth/credentials.go:10/16/61, auth/middleware.go:10/13/27,
  handlers/monsters.go:13/28/39, main.go:14/20/24, models/monster.go:4/34/40 all match.
  go.mod has no require block. monsters.json + users.txt present.

## Implement decisions / substitutions
- None yet — proceeding per plan as written.

## User Q&A (implement)
- Chose plan "20260630074327-sqlite-migration" to implement.

## analyze — Phase 1.1 (Monster store + DB foundation), Medium, single-agent
- Touchpoints confirmed (no drift): data/store.go (global map :13, GetMonster :17,
  InitMonsters :24+decode :34-46, initHardcodedMonsters :52-203),
  data/store_test.go (TestGetMonster, TestInitMonsters pokes map :96, TestCaseInsensitiveLookup),
  models/monster.go (Monster :4 / Trait :34 / Action :40, unchanged).
- Conventions (always-applied) confirm exact target shape: Store{db *sql.DB}, NewStore
  returns concrete *Store, ctx-first methods using ...Context variants, consumer-side
  narrow interfaces. context-cancellation.md example even uses GetMonster signature.
- Phase 1.1 deliverables: data/db.go OpenDB (WAL+busy_timeout DSN), monsters table DDL,
  Store with GetMonster/CreateMonster/UpdateMonster (ctx-first, JSON blob, lowercased
  name PK), SeedFromFile/seedIfEmpty (read monsters.json, in-code Goblin/Orc/Dragon
  fallback retained), reworked store_test.go (:memory: per test, t.Parallel, round-trip,
  case-insensitive, not-found (nil,nil), seed idempotency, persistence via TempDir,
  concurrency). Nothing wired into main yet (that's 1.2).
- GetMonster not-found contract: return (nil, nil) on sql.ErrNoRows.

## implement — Phase 1.1 DONE (production code)
- Added modernc.org/sqlite v1.53.0 (first external dep). go.mod now has require block.
- New data/db.go: OpenDB(path) -> *sql.DB. DSN:
  file:<path>?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(on)
  Blank import _ "modernc.org/sqlite" lives here (registers driver "sqlite"). PingContext check.
- Rewrote data/store.go: Store{db}, NewStore, Migrate(ctx) (CREATE TABLE IF NOT EXISTS
  monsters(name TEXT PRIMARY KEY, data TEXT NOT NULL)), GetMonster/CreateMonster(INSERT)/
  UpdateMonster(UPDATE) all ctx-first + tx for writes, SeedFromFile(ctx,path) seed-if-empty
  (COUNT==0 guard) reading monsters.json via loadMonstersFromFile, defaultMonsters()
  in-code Goblin/Orc/Dragon fallback retained.
- IMPORTANT phase-split reality: module-wide `go build ./...` FAILS after 1.1 because
  handlers/monsters.go:28 (data.GetMonster) and main.go:20 (data.InitMonsters) still call
  the removed old API. This is expected — Phase 1.2 wires them. `go build ./data/` passes.
  Test step for 1.1 should run `go test ./data/` in isolation, not `./...`.
- store_test.go must be reworked in the test step (old version references removed
  global map / InitMonsters / free GetMonster).

## test — Phase 1.1 DONE
- data/store_test.go fully replaced (stdlib testing, table-driven, no testify, per-test
  isolated DB via newTestStore helper, t.Parallel everywhere). Tests: RoundTrip,
  CaseInsensitiveLookup, GetMonsterNotFound (nil,nil), UpdateMonster, SeedFromFile
  fallback+idempotency, PersistenceAcrossReopen (file DB), ConcurrentWrites (40 goroutines).
- `go test ./data/ -race` PASSES. gofmt clean.
- OPEN QUESTION RESOLVED: WAL + busy_timeout(5000) alone handles concurrent writes with
  NO "database is locked" errors. SetMaxOpenConns(1) NOT needed. (Concurrency test ~2s,
  writes serialize via busy timeout but all succeed.) Carry this forward to 2.1 user store
  — same DSN config works for concurrency.

## PHASE 1.1 COMPLETE (verify green, plan checkboxes [x], changelog entry added)
- 3 phases remain: 1.2 (wire monsters to API), 2.1 (user store), 2.2 (wire auth).
- Paused after 1.1 to ask user whether to continue (not in autonomous mode).
- Reminder for 1.2: handler maps GetMonster (nil,nil)->404, err->500; main must
  os.Getenv("DATA_DB_PATH") default ./data.db, OpenDB -> Migrate -> SeedFromFile ->
  NewStore -> inject; declare handlers.MonsterStore interface consumer-side; remove
  data.InitMonsters call. After 1.2 the module builds again (go build ./... green).

## analyze — Phase 1.2 (Wire monsters through API), Medium, single-agent
- Drift check clean: handlers/monsters.go (free GetMonsterHandler :13, URL parse :18,
  empty->404 :21-24, data.GetMonster :28, !found->404 :30-35, 200 encode :37-39);
  main.go (LoadCredentials :14, InitMonsters :20, route :24); handlers/monsters_test.go
  (data.InitMonsters :15/:143/:195) — all confirmed.
- Decision: handler form = `func NewMonsterHandler(store MonsterStore) http.HandlerFunc`
  (closure constructor; minimal surface, easy to register + inject in tests). Declare
  `type MonsterStore interface { GetMonster(ctx context.Context, name string) (*models.Monster, error) }`
  in handlers package (consumer-side). Map: (nil,nil)->404 existing body, err->500, value->200.
- main.go 1.2 changes: keep auth.LoadCredentials("users.txt") for now (2.2 swaps it);
  add os.Getenv("DATA_DB_PATH") default "./data.db"; db,_:=data.OpenDB(path) fatal on err;
  store:=data.NewStore(db); store.Migrate(ctx); store.SeedFromFile(ctx,"monsters.json");
  defer db.Close(); register http.HandleFunc("/monsters/", auth.RequireAuth(handlers.NewMonsterHandler(store))).
  Use context.Background() for startup migrate/seed.
- handlers/monsters_test.go reworked in test step (inject :memory: store or fake).

## implement — Phase 1.2 DONE (production code)
- handlers/monsters.go: now defines MonsterStore interface (ctx-first GetMonster) +
  NewMonsterHandler(store) http.HandlerFunc closure. Free GetMonsterHandler REMOVED.
  err->500, monster==nil->404, else 200. Imports context + models (no longer imports data).
- main.go: context.Background() ctx; keeps auth.LoadCredentials (2.2 swaps); DATA_DB_PATH
  env default ./data.db; data.OpenDB->defer Close; monsterStore=data.NewStore; Migrate;
  SeedFromFile("monsters.json"); register auth.RequireAuth(handlers.NewMonsterHandler(store)).
- `go build ./...` GREEN module-wide again. gofmt clean.
- handlers/monsters_test.go still references removed free GetMonsterHandler + data.InitMonsters
  -> MUST be reworked in test step to inject a MonsterStore (fake or :memory: data.Store).

## test — Phase 1.2 DONE
- handlers/monsters_test.go replaced: in-test fakeStore implements MonsterStore. Tests:
  table-driven valid/case-insensitive/%20-decode/404/empty, SameStatBlock (DeepEqual),
  JSONFormat, NotFound, EmptyName, StoreError->500. t.Parallel. go test ./handlers/ -race PASS.
- AC#3 of Phase 1.2 (DATA_DB_PATH config default ./data.db, serve-without-loading-all,
  monsters.json no longer read while serving) NOT unit-testable at handler level — deferred
  to manual test plan (test_plan step). Covered by design: NewStore reads single row on demand;
  monsters.json only read at SeedFromFile (startup, empty-table only).

## verify — Phase 1.2 GREEN (in-scope)
- go build ./..., go test ./... -race, go vet ./... all PASS.
- gofmt -l flags auth/middleware.go + auth/middleware_test.go — PRE-EXISTING (untouched by
  me, auth out of scope until 2.1/2.2). TODO: run gofmt -w on auth files when rewriting them
  in Phase 2.1/2.2 so module-wide gofmt ends clean.

## PHASE 1.2 COMPLETE — MILESTONE 1 DONE (monsters served from SQLite)
- plan: Phase 1.2 [x]; criteria 1&2 [x], 3/4/5 left [ ] (manual smoke pass). Changelog added.
- 2 phases remain (both Milestone 2 = users): 2.1 user credential store, 2.2 wire auth.
- USER AUTHORIZED AUTONOMOUS MODE for 2.1 + 2.2: run both phases back-to-back WITHOUT
  pausing at update_changelog; end with the manual smoke pass. (Answered after 1.2.)
- Reminder 2.1 (mirror of 1.1 on auth pkg): reuse SAME shared *sql.DB (data.OpenDB) — do
  NOT open a second handle. auth.Store{db}, NewStore, Migrate (users(username TEXT PK,
  password TEXT NOT NULL)), ValidateCredentials(ctx,u,p)(bool,error) [sql.ErrNoRows->(false,nil),
  plaintext compare], CreateUser/UpdateUser (tx), SeedFromFile(ctx,"users.txt") seed-if-empty
  reusing existing username:password / #-comment / blank-line parsing. WAL+busy_timeout proven
  enough (no SetMaxOpenConns needed). gofmt -w auth files while editing.
- Reminder 2.2: auth.CredentialValidator interface (consumer-side in auth pkg),
  RequireAuth takes injected validator (signature change), main injects authStore;
  remove auth.LoadCredentials/global users map; then run end-to-end manual smoke pass
  (covers the deferred 1.2 criteria 3/4/5 + 2.2 final criterion).

## analyze — Phase 2.1 (User credential store), Medium, single-agent
- Drift clean: auth/credentials.go (global users :10, LoadCredentials :16 w/ parse rules
  username:password split-2 / #-comment / blank-skip / TrimSpace / both-non-empty / errors
  on malformed + "no valid users", ValidateCredentials :61 plaintext :66). middleware.go:27
  calls free ValidateCredentials; main.go:18 calls LoadCredentials. users.txt = admin:password,
  user:secret (+ # comments).
- KEY DEVIATION (decided): legacy global+LoadCredentials+free ValidateCredentials are REMOVED
  in 2.2, NOT 2.1 — because middleware.go (same package) still calls the free func, so removing
  in 2.1 would break the auth package build and block `go test ./auth/`. In 2.1 the new Store
  COEXISTS with legacy (method (*Store).ValidateCredentials(ctx,...) (bool,error) vs free
  ValidateCredentials(...) bool — legal, different namespaces/sigs). Net end-state after 2.2
  matches the plan. credentials_test.go (legacy tests) stays green in 2.1; removed/updated in 2.2.
- 2.1 implementation: NEW file auth/store.go — Store{db *sql.DB}, NewStore, Migrate
  (users(username TEXT PRIMARY KEY, password TEXT NOT NULL)), ValidateCredentials(ctx,u,p)
  (bool,error) [empty u/p->(false,nil); ErrNoRows->(false,nil); plaintext compare],
  CreateUser/UpdateUser (tx INSERT/UPDATE), SeedFromFile(ctx,path) seed-if-empty (COUNT==0)
  reusing parse rules via new parseCredentials helper; file-absent->warn+nil, malformed->error.
  Reuse data.OpenDB's shared *sql.DB (no second handle). gofmt -w auth files after.

## implement — Phase 2.1 DONE (production code)
- New file auth/store.go: Store{db}, NewStore, Migrate (users table), ValidateCredentials
  (ctx, bool/error, empty->false, ErrNoRows->false, plaintext), CreateUser/UpdateUser (tx),
  SeedFromFile (seed-if-empty, file-absent->warn+nil, malformed->error) + parseCredentialsFile
  helper + credential struct. Legacy credentials.go (global users, LoadCredentials, free
  ValidateCredentials) LEFT INTACT — removed in 2.2.
- go build ./... GREEN. gofmt -l . FULLY CLEAN now (normalized pre-existing auth/middleware.go
  + auth/middleware_test.go whitespace too — no logic change, just gofmt -w).
- auth/store.go uses driver via shared *sql.DB; data.OpenDB already blank-imports modernc driver.
  Tests can use data.OpenDB(":memory:") OR open directly — but auth test importing data is fine
  (no import cycle: data doesn't import auth). Test sub-agent should reuse data.OpenDB for the
  WAL/busy_timeout config consistency, or replicate. Prefer importing data.OpenDB.
- credentials_test.go (legacy) still passes in 2.1; will be removed/reworked in 2.2.

## test — Phase 2.1 DONE
- New auth/store_test.go (package auth): RoundTrip+update visibility, Invalid (false,nil no err),
  SeedFromFile (seed/idempotent/missing-file-nil/malformed-error), PersistenceAcrossReopen (file DB),
  ConcurrentUpdates (40 goroutines, count==n+1). Uses data.OpenDB. t.Parallel. credentials_test.go
  untouched (still green). go test ./auth/ -race PASS. build green, gofmt clean. No lock errors.

## PHASE 2.1 COMPLETE (verify green, all 5 criteria [x], changelog added)
- 1 phase left: 2.2 wire auth. Autonomous -> proceeding without pause.
- 2.2 MUST: (1) auth/middleware.go declare CredentialValidator interface (consumer-side);
  RequireAuth(v CredentialValidator, handler http.HandlerFunc) http.HandlerFunc — call
  v.ValidateCredentials(r.Context(),u,p); err->401 (or 500) keeping existing JSON body +
  WWW-Authenticate; r.BasicAuth flow unchanged. (2) main.go: authStore:=auth.NewStore(db)
  (SAME db handle); authStore.Migrate(ctx); authStore.SeedFromFile(ctx,"users.txt"); replace
  auth.LoadCredentials("users.txt") + RequireAuth(handlerFn) -> RequireAuth(authStore, handlerFn);
  remove credentials-loaded log/fatal. (3) DELETE legacy auth/credentials.go global users map +
  LoadCredentials + free ValidateCredentials. (4) UPDATE/REMOVE auth/credentials_test.go (refs
  removed symbols) — handled in test step. (5) middleware_test.go rework to inject fake/:memory:
  CredentialValidator. (6) end-to-end manual smoke pass (covers deferred 1.2 criteria 3/4/5 +
  2.2 final criterion) — likely in test_plan/manual step.
- Watch: parseCredentialsFile now lives in store.go; deleting credentials.go is fine (parsing
  preserved in store.go). Ensure nothing else refs the deleted free funcs (only middleware.go +
  main.go + credentials_test.go do).

## analyze — Phase 2.2 (Wire auth to store), Low, single-agent (direct)
- Drift clean (all touchpoints freshly read): middleware.go RequireAuth(handler) :10, free
  ValidateCredentials call :27, BasicAuth :13, 401 body+WWW-Authenticate :19-31. main.go (post-1.2)
  has auth.LoadCredentials("users.txt") block + monsterStore wiring + RequireAuth(NewMonsterHandler).
  credentials.go = legacy to delete. grep confirms ONLY middleware.go/main.go/credentials_test.go
  ref legacy free funcs.
- Plan as recorded above. Proceeding to implement directly (Low complexity).

## implement — Phase 2.2 DONE (production code)
- auth/middleware.go: added CredentialValidator interface (consumer-side); RequireAuth now
  takes (validator CredentialValidator, handler http.HandlerFunc); calls
  validator.ValidateCredentials(r.Context(),u,p); err||!valid -> 401 (existing body +
  WWW-Authenticate). BasicAuth flow unchanged.
- DELETED auth/credentials.go entirely (legacy global users map + LoadCredentials + free
  ValidateCredentials gone). parseCredentialsFile lives in store.go so parsing preserved.
- main.go: removed LoadCredentials block; moved credential setup AFTER db open; authStore :=
  auth.NewStore(db) (shared handle) + Migrate + SeedFromFile(ctx,"users.txt");
  RequireAuth(authStore, handlers.NewMonsterHandler(monsterStore)).
- go build ./... GREEN. gofmt clean.
- TEST STEP must: (1) DELETE auth/credentials_test.go (subjects removed; Store.ValidateCredentials
  already covered by store_test.go) — OR repurpose, but cleanest is delete. (2) rework
  auth/middleware_test.go to inject a fake/:memory: CredentialValidator into RequireAuth
  (3 call sites at old :95/:158/:183) — assert valid->pass-through, missing/invalid->401 body.

## test — Phase 2.2 DONE
- DELETED auth/credentials_test.go (legacy subjects removed; coverage in store_test.go).
- Reworked auth/middleware_test.go: fakeValidator{valid,err}; tests valid->200 pass-through,
  invalid->401, missing->401, validator-error->401, handler delegation. t.Parallel, stdlib.
- go build ./... + go test ./... -race ALL PASS (auth/data/handlers). gofmt clean.
- Minor coverage note (non-blocking): parseCredentialsFile malformed variants (too-many-colons,
  empty user/pass, empty file, only-comments) not individually asserted but hit the same
  len(parts)!=2 / empty-field branches already exercised by store_test.go's malformed case +
  the legacy behavior is preserved. Capture as optional manual/test-plan note.

## MANUAL SMOKE PASS DONE (end-to-end, real server) — ALL CRITERIA NOW [x]
- Built binary, ran with DATA_DB_PATH=<temp>/data.db from repo root: seeded 10 monsters + 2
  users. curl results: Goblin+admin:password->200, GOBLIN->200 (case-insensitive), Unicorn->404
  {"error":"Monster not found"}, no-creds->401 + WWW-Authenticate: Basic realm="Monster API",
  admin:wrongpass->401, user:secret+Orc->200. DB file created at custom path (config proven).
- Restarted from a dir with NO monsters.json/users.txt against the populated DB: Dragon->200,
  user:secret->200, admin:nope->401, log shows NO re-seed (just "store ready"). Proves:
  persistence across restart, files NOT read while serving, files NOT required after populated.
- Flipped ALL Phase 2.2 criteria [x] AND retroactively Phase 1.2 criteria 3/4/5 [x] (verified by
  this smoke pass). Plan now has 0 unchecked boxes. Smoke artifacts cleaned up; no stray data.db
  in repo root.
- IMPLEMENTATION COMPLETE — all 4 phases done. Remaining workflow steps: update_repo_changelog,
  then any test_plan/finish steps.

## update_repo_changelog DONE
- Prepended user-facing "## 20260630074327-sqlite-migration" section to repo-root CHANGELOG.md.
- Next: test_plan step (capture manual acceptance walkthrough — already executed above as smoke pass).

## test_plan DONE
- Wrote test-plan.md to plan store: no quantitative metrics; documented the manual
  end-to-end acceptance walkthrough (8 steps, already executed + passed in smoke pass).
- Advancing to finished. ALL WORK DONE.
