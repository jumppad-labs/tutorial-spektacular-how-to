# Changelog

## 20260630074327-sqlite-migration

Monster and user data now live in an embedded SQLite database instead of flat files, so records persist across restarts and can be updated safely while the service is handling other requests. On first run the database is created automatically and populated from the existing monster and credentials files; after that the service no longer needs those files to run. The database location is configurable (defaulting to `./data.db`). The API itself is unchanged — the same monster lookups, responses, and login behavior as before.

## 20260529091646-initial-scaffold

Implemented a complete Go-based REST API for accessing Dungeons & Dragons 5e monster stat blocks from the System Reference Document. Users can now authenticate with basic auth credentials stored in a file and retrieve complete monster information (including stats, abilities, and actions) by name through a simple HTTP endpoint. The API supports case-insensitive monster lookups and returns full JSON stat blocks for SRD monsters including Goblin, Orc, and Adult Red Dragon. Built using only Go's standard library with comprehensive unit test coverage.
