# Feature: 20260630074327-sqlite-migration

## Overview

Today the service keeps its monsters and users in plain text files. This work
migrates that data into a proper datastore so the system can safely handle
updates arriving simultaneously, instead of a storage approach where concurrent
updates can collide or corrupt data.

The benefit is more reliable and scalable data updates. The teams operating the
service and the developers extending it gain a storage foundation that holds up
under concurrent access, reducing the risk of lost or inconsistent data.

## Requirements

- The system must persist monsters and users across service restarts.
- The system must allow concurrent updates to monster and user data safely
  without corruption.
- The system must return the latest committed monster and user data to readers.
- The system must support creating, updating, and retrieving monster and user
  records.
- The system must begin serving requests without first loading all monster and
  user data, and must fetch records as requested.

## Constraints

- Must use SQLite as the embedded datastore (no separate database server
  process).
- Must replace the existing file-based storage (`monsters.json`, `users.txt`).
- The database file location must be configurable, defaulting to `./data.db`.

## Acceptance Criteria

- When the service restarts, previously created monsters and users are still
  available.
- When multiple updates happen at the same time, all successful changes are
  preserved without corrupted records.
- When a monster or user record is updated, the next read returns the updated
  values.
- When a client creates, updates, or retrieves a monster or user record, the
  operation succeeds and returns the expected data.
- When the service starts, it begins serving requests without first loading all
  monster and user data, and any requested record is returned correctly.

## Technical Approach

No technical direction has been decided beyond the captured constraints; the
detailed design is left for the plan workflow to propose.

## Success Metrics

No quantitative success metrics have been defined. Success will be confirmed by
manual testing against the acceptance criteria.

## Non-Goals

- Deleting monster or user records is out of scope; this work covers create,
  update, and retrieve only.
- No new API capabilities and no changes to existing request/response shapes;
  this is a like-for-like storage migration.
- No performance or scaling targets beyond safe concurrent access; tuning and
  optimization are out of scope.
- No redesign of the monster or user data model; existing fields are preserved
  as-is.
