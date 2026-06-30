package auth

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
)

// Store persists user credentials in the embedded SQLite database. It holds the
// shared *sql.DB injected at construction time (the same handle used by the
// monster store) rather than reaching into package-level global state, so each
// test can run against its own isolated database.
type Store struct {
	db *sql.DB
}

// NewStore returns a credential Store backed by the given database handle.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Migrate creates the users table if it does not already exist. It is
// idempotent and safe to call on every startup.
func (s *Store) Migrate(ctx context.Context) error {
	const ddl = `CREATE TABLE IF NOT EXISTS users (
		username TEXT PRIMARY KEY,
		password TEXT NOT NULL
	)`

	if _, err := s.db.ExecContext(ctx, ddl); err != nil {
		return fmt.Errorf("creating users table: %w", err)
	}

	return nil
}

// ValidateCredentials reports whether the username/password pair matches a
// stored credential. Passwords are compared in plain text (like-for-like with
// the legacy users.txt behavior). An absent user is not an error: it returns
// (false, nil). A non-nil error is returned only for a genuine failure.
func (s *Store) ValidateCredentials(ctx context.Context, username, password string) (bool, error) {
	if username == "" || password == "" {
		return false, nil
	}

	var storedPassword string
	err := s.db.QueryRowContext(ctx, `SELECT password FROM users WHERE username = ?`, username).Scan(&storedPassword)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("querying user %q: %w", username, err)
	}

	return storedPassword == password, nil
}

// CreateUser inserts a new credential. The write runs inside a transaction so a
// failure leaves no partial record.
func (s *Store) CreateUser(ctx context.Context, username, password string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `INSERT INTO users (username, password) VALUES (?, ?)`, username, password); err != nil {
		return fmt.Errorf("inserting user %q: %w", username, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing user %q: %w", username, err)
	}

	return nil
}

// UpdateUser replaces the stored password for a user. The write runs inside a
// transaction.
func (s *Store) UpdateUser(ctx context.Context, username, password string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE users SET password = ? WHERE username = ?`, password, username); err != nil {
		return fmt.Errorf("updating user %q: %w", username, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing user %q: %w", username, err)
	}

	return nil
}

// SeedFromFile populates an empty users table from the given credentials file
// (username:password per line, # comments and blank lines ignored). It is
// idempotent: if the table already contains any users it does nothing, so
// repeated restarts neither duplicate rows nor depend on the legacy file after
// the first run. A missing file is not fatal — it is logged and skipped — but a
// malformed file is reported as an error.
func (s *Store) SeedFromFile(ctx context.Context, path string) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return fmt.Errorf("counting users: %w", err)
	}
	if count > 0 {
		return nil
	}

	creds, err := parseCredentialsFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("Warning: credentials file %s not found; no users seeded", path)
			return nil
		}
		return err
	}

	for _, c := range creds {
		if err := s.CreateUser(ctx, c.username, c.password); err != nil {
			return fmt.Errorf("seeding user %q: %w", c.username, err)
		}
	}

	log.Printf("Seeded %d users", len(creds))
	return nil
}

// credential is a parsed username/password pair from a credentials file.
type credential struct {
	username string
	password string
}

// parseCredentialsFile reads and validates a credentials file, preserving the
// legacy format rules: username:password per line, lines starting with # are
// comments, blank lines are ignored, and surrounding whitespace is trimmed. A
// line that is not exactly one username:password pair (or has an empty field)
// is reported as a malformed-file error.
func parseCredentialsFile(path string) ([]credential, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var creds []credential
	scanner := bufio.NewScanner(file)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.Split(line, ":")
		if len(parts) != 2 {
			return nil, fmt.Errorf("malformed line %d: expected format 'username:password'", lineNum)
		}

		username := strings.TrimSpace(parts[0])
		password := strings.TrimSpace(parts[1])

		if username == "" || password == "" {
			return nil, fmt.Errorf("malformed line %d: username and password cannot be empty", lineNum)
		}

		creds = append(creds, credential{username: username, password: password})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading credentials file: %w", err)
	}

	return creds, nil
}
