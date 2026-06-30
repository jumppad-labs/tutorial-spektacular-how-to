# Test Plan: 20260630074327-sqlite-migration

The spec defines **no quantitative success metrics** (no latency/throughput/capacity
targets). Success is confirmed by a manual end-to-end walkthrough of the acceptance
criteria against a running service, which the plan's `## Testing Approach` flagged as
**Manual — captured in the implementation test plan**. All other acceptance criteria
are covered by automated tests (`go test ./...`): store round-trip, case-insensitive
lookup, not-found contract, update visibility, seed-if-empty idempotency, persistence
across reopen, concurrent writes, HTTP 200/404/401 behavior.

## Manual procedure — end-to-end acceptance walkthrough

**What to verify:** the migrated service behaves like-for-like and the data is durable
and file-independent once the database is populated.

**Who / when:** run by the implementer/operator pre-release, against a build of the
service. (Executed and passed during this implementation run on 2026-06-30.)

**Setup**

```
go build -o monsterapi .
# Fresh database at a chosen location; run from the repo root so the seed
# sources (monsters.json, users.txt) are present on first start.
DATA_DB_PATH=/tmp/smoke/data.db ./monsterapi
```

Expected startup log: `Seeded N monsters`, `Seeded 2 users`, `Server starting on :8080`.

**Steps and expected results** (server on `http://localhost:8080`)

1. Existing monster, valid credentials →
   `curl -u admin:password http://localhost:8080/monsters/Goblin`
   → **HTTP 200** with the full JSON stat block.
2. Case-insensitive lookup →
   `curl -u admin:password http://localhost:8080/monsters/GOBLIN`
   → **HTTP 200**, `"name":"Goblin"`.
3. Unknown monster →
   `curl -u admin:password http://localhost:8080/monsters/Unicorn`
   → **HTTP 404**, body `{"error":"Monster not found"}`.
4. Missing credentials →
   `curl -i http://localhost:8080/monsters/Goblin`
   → **HTTP 401**, header `WWW-Authenticate: Basic realm="Monster API"`, body `{"error":"Unauthorized"}`.
5. Invalid credentials →
   `curl -u admin:wrongpass http://localhost:8080/monsters/Goblin`
   → **HTTP 401**.
6. Second seeded user →
   `curl -u user:secret http://localhost:8080/monsters/Orc`
   → **HTTP 200**.

**Persistence + file-independence (restart)**

7. Stop the server. Restart it from a directory that contains **no** `monsters.json`
   and **no** `users.txt`, pointing at the already-populated database:
   ```
   cd /tmp/smoke && DATA_DB_PATH=/tmp/smoke/data.db /path/to/monsterapi
   ```
   Expected: startup log shows `Monster store ready` / `Credential store ready` with
   **no** `Seeded …` lines (tables already populated; seed-if-empty is a no-op).
8. Repeat steps 1, 3, 5, 6 → identical results (**200 / 404 / 401 / 200**).

**Pass condition:** all eight steps produce the expected status codes and bodies, and
step 7 starts cleanly with no re-seed and no dependency on the flat files — confirming
restart persistence, safe like-for-like behavior, configurable DB location, and that
neither `monsters.json` nor `users.txt` is read while serving or required once the
database is populated.
