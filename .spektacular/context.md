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
