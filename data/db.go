package data

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// OpenDB opens the embedded SQLite database at the given path and returns a
// ready-to-use handle. The database is opened in WAL journal mode with a
// busy timeout so concurrent readers and a single writer proceed without
// "database is locked" errors. The returned handle is shared by all stores
// (monsters and users) — it is opened once at the composition root in main
// and passed down via NewStore.
//
// path is a SQLite file path (e.g. "./data.db") or ":memory:" for an
// in-memory database used in tests.
func OpenDB(path string) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(on)", path)

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening sqlite database %q: %w", path, err)
	}

	if err := db.PingContext(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("pinging sqlite database %q: %w", path, err)
	}

	return db, nil
}
