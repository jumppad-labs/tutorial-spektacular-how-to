# Feature: 20260605141835-sqllite-migration

## Overview

Today the monster and user records are kept in plain text files. This feature moves that data into a proper datastore so the system can safely handle simultaneous updates from multiple concurrent operations without relying on direct file writes. The teams that operate and extend the service benefit, because data updates become more reliable, consistent, and able to scale as usage grows.

## Requirements

- The system must persist monsters and users across service restarts.
- The system must allow multiple threads to update monster and user data safely without corruption.
- The system must return the latest committed monster and user data to readers.
- The system must support creating, updating, and retrieving monster and user records.
- The system must query the datastore on demand instead of loading all monster and user data into memory at startup.

## Constraints

- Must use an embedded datastore — specifically SQLite — requiring no separate database server or additional infrastructure to deploy or operate the service.
- Must fully replace the existing file-based storage; the legacy data files (`monsters.json`, `users.txt`) must no longer serve as the system's source of truth.
- The location of the database file must be configurable at deployment time rather than hard-coded.
- The migration must carry over all existing monster and user records from the current data files into SQLite without data loss.

## Acceptance Criteria

- When the service restarts, previously created monsters and users are still available.
- When multiple updates happen at the same time, all successful changes are preserved without corrupted records.
- When a monster or user record is updated, the next read returns the updated values.
- When a client creates, updates, or retrieves a monster or user record, the operation succeeds and returns the expected data.
- When the service starts, it does not require preloading all monster and user data before serving requests, and requested records are returned from the datastore on demand.

## Technical Approach

No technical direction has been decided beyond the captured constraints; the detailed design is left for the plan workflow to propose.

## Success Metrics

Success will be validated through manual testing rather than quantitative metrics. The migration is considered working well when manual testing confirms that records persist across service restarts, concurrent updates complete without corrupted or lost data, and reads return the latest committed values.

## Non-Goals

- **Delete operations are out of scope.** Only create, update, and retrieve are required for monster and user records; deletion is not part of this migration.
- **No new features.** This is a strictly like-for-like migration that preserves current behaviour — no functional additions beyond moving storage to SQLite.
- **Retaining or dual-writing the legacy files is out of scope.** `monsters.json` and `users.txt` will no longer act as the system's source of truth; SQLite becomes the sole datastore.
- **Other database backends are out of scope.** Only the embedded SQLite datastore is in scope; no client/server databases or alternative engines.
