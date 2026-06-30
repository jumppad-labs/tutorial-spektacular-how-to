# Research: 20260630074327-sqlite-migration

## Alternatives considered and rejected

### Option A: mattn/go-sqlite3 (cgo driver)

The most popular Go SQLite driver, marginally faster than pure-Go alternatives.

**Rejected**: requires a C toolchain, complicates `go build`/cross-compilation,
hostile to a tutorial repo. User chose the pure-Go driver. (Driver decision; the
repo was previously stdlib-only — `go.mod:1-3`.)

### Option B: zombiezen.com/go/sqlite

An ergonomic wrapper over modernc with a non-`database/sql` API.

**Rejected**: diverges from the idiomatic `database/sql` a tutorial audience
expects; extra concept surface for no benefit here.

### Option C: Normalized relational schema for monsters

Break monster fields into child tables (speeds, actions, traits, saving_throws).

**Rejected**: effectively redesigns the data model, contradicting the non-goal
"No redesign of the monster or user data model; existing fields are preserved
as-is" (`.spektacular/specs/20260630074327-sqlite-migration.md:64-65`), and adds
large mapping/JOIN code for no benefit at this scale.

### Option D: HTTP write endpoints for create/update

Expose the new create/update store methods as POST/PUT routes.

**Rejected**: contradicts the non-goal "No new API capabilities and no changes to
existing request/response shapes"
(`.spektacular/specs/20260630074327-sqlite-migration.md:59-60`). The HTTP surface
stays GET-only (`main.go:24`).

### Option E: One-time migration subcommand / start-empty for seeding

A `migrate` subcommand reading the old files, or shipping an empty DB.

**Rejected**: the subcommand adds a manual step for files being removed anyway;
starting empty would 404 all 47 monsters after migration, failing the acceptance
criterion that previously created monsters stay available
(`.spektacular/specs/20260630074327-sqlite-migration.md:34`). Chosen instead:
seed-on-first-run from embedded data.

### Option F: Repository / dependency-injection refactor

Introduce `MonsterStore`/`UserStore` structs injected into handlers/middleware,
removing package globals.

**Rejected**: would change handler/middleware signatures, `main.go` wiring, and
rewrite all four test files — a large diff for a like-for-like migration with no
functional gain. Kept the package-global "Option A" shape instead.

## Chosen approach — evidence

- `data/store.go:13-49` — current store is a package-global
  `map[string]*Monster` loaded fully at startup via `InitMonsters()`; this is
  what becomes SQLite on-demand `SELECT ... WHERE name = ?`. Satisfies "begin
  serving without first loading all data"
  (`.spektacular/specs/20260630074327-sqlite-migration.md:22-23,42-43`).
- `auth/credentials.go:10-67` — `users` package-global map + `LoadCredentials` /
  `ValidateCredentials`; becomes a `users` table with on-demand lookup.
- `models/monster.go:4-43` — `Monster`/`Trait`/`Action` already JSON-tagged;
  serialize as-is into the blob column (no model change).
- `handlers/monsters.go:13-40` — handler depends only on
  `data.GetMonster(name) (*Monster, bool)`; keep that signature so the handler
  and its tests are unchanged.
- `auth/middleware.go:10-37` — middleware depends only on
  `ValidateCredentials(user, pass) bool`; keep that signature.
- `main.go:12-31` — wiring: `LoadCredentials` + `InitMonsters` become DB open +
  migrate + seed; HTTP registration unchanged.

## Files examined

- `main.go:12-31` — entry point; wires auth + data + HTTP. Replace file loads
  with DB open/migrate/seed; keep route registration identical.
- `data/store.go:13-203` — in-memory monster map, `GetMonster`, `InitMonsters`
  (+47-monster JSON load with hardcoded fallback). Becomes SQLite-backed store.
- `auth/credentials.go:10-67` — in-memory users map, `LoadCredentials`,
  `ValidateCredentials`. Becomes SQLite-backed.
- `auth/middleware.go:10-37` — basic-auth wrapper; unchanged (depends only on
  `ValidateCredentials`).
- `handlers/monsters.go:13-40` — GET `/monsters/{name}`; unchanged if
  `GetMonster` signature is preserved.
- `models/monster.go:4-43` — data model; preserved as-is, serialized to JSON blob.
- `data/store_test.go:9-` — tests call `InitMonsters()` then `GetMonster`; will
  need a temp-DB fixture (e.g. `t.TempDir()` + seed) instead of global init.
- `auth/credentials_test.go` (223 lines) — exercise `LoadCredentials` from temp
  files + `ValidateCredentials`; will need DB-backed fixtures.
- `handlers/monsters_test.go` (227 lines), `auth/middleware_test.go` (226 lines)
  — depend on store/auth globals; need fixture updates.
- `monsters.json` (47 monsters) — becomes embedded seed data.
- `users.txt` (admin:password, user:secret) — becomes embedded/default seed users.
- `go.mod:1-3` — module `github.com/jumppad-labs/tutorial-spektacular-how-to`,
  go 1.26.1, zero require block. Will gain `modernc.org/sqlite`.
- `.gitignore` — only ignores `.bob`; `data.db` (and WAL/SHM sidecars) should be
  added so the local DB isn't committed.

## External references

- `modernc.org/sqlite` — pure-Go SQLite driver; `database/sql` driver name
  `"sqlite"`. Why: chosen driver, no cgo.
- SQLite WAL mode (`PRAGMA journal_mode=WAL`) + `busy_timeout` — why: enables
  concurrent readers with a serialized writer, avoids SQLITE_BUSY; the mechanism
  that satisfies the spec's safe-concurrency requirement.
- modernc DSN pragma syntax (`file:./data.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)`)
  — why: how WAL/busy_timeout are set for this specific driver (differs from
  mattn's `_journal_mode=` form). VERIFY exact pragma query-param spelling
  against the installed driver version during implementation.

## Prior plans / specs consulted

- Plan `20260529091646-initial-scaffold` (via `spektacular plan file read`) —
  established the layered package structure (models/data/auth/handlers/main),
  the stdlib-only / "no external data stores" ethos, case-insensitive lookup,
  file-based credential loading, and the data-layer encapsulation that
  explicitly anticipated "swapping in-memory storage for a database would only
  touch the data layer." This migration realizes that anticipated swap.
- Spec `20260529091646-initial-scaffold` — original scope (read-only monster API).
- Spec `20260630074327-sqlite-migration` — the spec being planned.

## Open assumptions

- **The data layer is the only thing that changes shape.** Assumed `GetMonster`
  and `ValidateCredentials` signatures can be preserved so handlers/middleware
  and their tests stay nearly untouched. If preserving them proves impossible,
  STOP and ask.
- **Seed source.** Assumed the current `monsters.json` (47) + the 2 users in
  `users.txt` are the canonical seed set. If different/initial data is wanted,
  STOP and ask.
- **Default users in seed.** Assumed embedding `admin:password` / `user:secret`
  is acceptable for a tutorial; if real credential handling is wanted, STOP.
- **modernc pragma DSN spelling** is assumed `_pragma=journal_mode(WAL)` style;
  verify against the resolved driver version when wiring the DSN.
- **Passwords stay plaintext** (non-goal: like-for-like, no model redesign) —
  no hashing introduced.

## Rehydration cues

- Re-read spec: `spektacular spec file read 20260630074327-sqlite-migration.md`.
- Re-read prior plan: `spektacular plan file read 20260529091646-initial-scaffold/plan.md`.
- Re-read working context: `.spektacular/context.md` and the per-section files
  under `.spektacular/work/20260630074327-sqlite-migration/`.
- Key code to re-read cold: `data/store.go`, `auth/credentials.go`,
  `handlers/monsters.go`, `auth/middleware.go`, `models/monster.go`, `main.go`.
- Knowledge base is effectively empty (only placeholder conventions/glossary
  READMEs); `spektacular knowledge search <surface>` returns no hits as of
  planning.
