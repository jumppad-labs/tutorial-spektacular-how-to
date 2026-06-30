package auth

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/data"
)

// newTestStore returns a credential Store backed by a fresh in-memory database
// with the users table already migrated. The underlying handle is closed when
// the test ends. Each test gets its own isolated database, so callers may run
// in parallel.
func newTestStore(t *testing.T) *Store {
	t.Helper()

	db, err := data.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB(:memory:) error = %v", err)
	}
	t.Cleanup(func() { db.Close() })

	store := NewStore(db)
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	return store
}

// TestValidateCredentials_RoundTrip (AC1) verifies a credential written via
// CreateUser validates with the correct pair, and that a password changed via
// UpdateUser is immediately visible: the old password fails and the new one
// succeeds.
func TestValidateCredentials_RoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	if err := store.CreateUser(ctx, "admin", "password"); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	ok, err := store.ValidateCredentials(ctx, "admin", "password")
	if err != nil {
		t.Fatalf("ValidateCredentials() error = %v", err)
	}
	if !ok {
		t.Errorf("ValidateCredentials(admin, password) = false, want true")
	}

	// Update the password and confirm the change is visible.
	if err := store.UpdateUser(ctx, "admin", "newpass"); err != nil {
		t.Fatalf("UpdateUser() error = %v", err)
	}

	ok, err = store.ValidateCredentials(ctx, "admin", "password")
	if err != nil {
		t.Fatalf("ValidateCredentials(old) error = %v", err)
	}
	if ok {
		t.Errorf("ValidateCredentials(admin, password) = true after update, want false")
	}

	ok, err = store.ValidateCredentials(ctx, "admin", "newpass")
	if err != nil {
		t.Fatalf("ValidateCredentials(new) error = %v", err)
	}
	if !ok {
		t.Errorf("ValidateCredentials(admin, newpass) = false after update, want true")
	}
}

// TestValidateCredentials_Invalid (AC2) verifies that wrong, unknown, and empty
// credentials all fail validation without raising an error.
func TestValidateCredentials_Invalid(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	if err := store.CreateUser(ctx, "admin", "password"); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	tests := []struct {
		name     string
		username string
		password string
	}{
		{name: "wrong password", username: "admin", password: "wrongpassword"},
		{name: "unknown username", username: "nonexistent", password: "password"},
		{name: "empty username", username: "", password: "password"},
		{name: "empty password", username: "admin", password: ""},
		{name: "both empty", username: "", password: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, err := store.ValidateCredentials(ctx, tt.username, tt.password)
			if err != nil {
				t.Errorf("ValidateCredentials(%q, %q) err = %v, want nil", tt.username, tt.password, err)
			}
			if ok {
				t.Errorf("ValidateCredentials(%q, %q) = true, want false", tt.username, tt.password)
			}
		})
	}
}

// TestSeedFromFile (AC3) verifies seeding an empty store from a credentials
// file populates and authenticates those users, that re-seeding is a no-op (no
// duplicate-insert error), that a missing file is not fatal and seeds nothing,
// and that a malformed file is reported as an error.
func TestSeedFromFile(t *testing.T) {
	t.Parallel()

	t.Run("seed and idempotency", func(t *testing.T) {
		t.Parallel()

		store := newTestStore(t)
		ctx := context.Background()

		path := filepath.Join(t.TempDir(), "users.txt")
		content := "# comment\nadmin:password\n\nuser:secret\n"
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		if err := store.SeedFromFile(ctx, path); err != nil {
			t.Fatalf("SeedFromFile() (first) error = %v", err)
		}

		for _, c := range []struct{ user, pass string }{{"admin", "password"}, {"user", "secret"}} {
			ok, err := store.ValidateCredentials(ctx, c.user, c.pass)
			if err != nil {
				t.Fatalf("ValidateCredentials(%q) error = %v", c.user, err)
			}
			if !ok {
				t.Errorf("ValidateCredentials(%q, %q) = false, want true after seed", c.user, c.pass)
			}
		}

		before := countUsers(t, store)
		if before != 2 {
			t.Errorf("user count after seed = %d, want 2", before)
		}

		// A second seed of a non-empty store must be a clean no-op. If the
		// empty-check guard were broken, the PRIMARY KEY dup insert would error.
		if err := store.SeedFromFile(ctx, path); err != nil {
			t.Fatalf("SeedFromFile() (second) error = %v", err)
		}

		after := countUsers(t, store)
		if after != before {
			t.Errorf("user count after re-seed = %d, want %d (no duplicates)", after, before)
		}

		// Credentials still validate exactly as before.
		ok, err := store.ValidateCredentials(ctx, "admin", "password")
		if err != nil {
			t.Fatalf("ValidateCredentials() error = %v", err)
		}
		if !ok {
			t.Errorf("ValidateCredentials(admin, password) = false after re-seed, want true")
		}
	})

	t.Run("missing file is not fatal", func(t *testing.T) {
		t.Parallel()

		store := newTestStore(t)
		ctx := context.Background()

		missing := filepath.Join(t.TempDir(), "does-not-exist.txt")
		if err := store.SeedFromFile(ctx, missing); err != nil {
			t.Errorf("SeedFromFile(missing) error = %v, want nil", err)
		}

		if n := countUsers(t, store); n != 0 {
			t.Errorf("user count after seeding missing file = %d, want 0", n)
		}
	})

	t.Run("malformed file errors", func(t *testing.T) {
		t.Parallel()

		store := newTestStore(t)
		ctx := context.Background()

		path := filepath.Join(t.TempDir(), "bad.txt")
		if err := os.WriteFile(path, []byte("nocolon\n"), 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		if err := store.SeedFromFile(ctx, path); err == nil {
			t.Errorf("SeedFromFile(malformed) error = nil, want non-nil")
		}
	})
}

// TestPersistenceAcrossReopen (AC4) verifies a credential written to a
// file-backed database still validates after the database is closed and
// reopened.
func TestPersistenceAcrossReopen(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()

	db, err := data.OpenDB(path)
	if err != nil {
		t.Fatalf("OpenDB(%q) error = %v", path, err)
	}
	store := NewStore(db)
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if err := store.CreateUser(ctx, "admin", "password"); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("db.Close() error = %v", err)
	}

	db2, err := data.OpenDB(path)
	if err != nil {
		t.Fatalf("reopen OpenDB(%q) error = %v", path, err)
	}
	t.Cleanup(func() { db2.Close() })
	store2 := NewStore(db2)
	if err := store2.Migrate(ctx); err != nil { // Migrate is idempotent.
		t.Fatalf("Migrate() (reopen) error = %v", err)
	}

	ok, err := store2.ValidateCredentials(ctx, "admin", "password")
	if err != nil {
		t.Fatalf("ValidateCredentials() (reopen) error = %v", err)
	}
	if !ok {
		t.Errorf("credential did not survive reopen: ValidateCredentials(admin, password) = false, want true")
	}
}

// TestConcurrentUpdates (AC5) verifies that many simultaneous credential writes
// against a file-backed database all succeed without "database is locked"
// errors, lost writes, or corrupted records.
func TestConcurrentUpdates(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "concurrent.db")
	ctx := context.Background()

	db, err := data.OpenDB(path)
	if err != nil {
		t.Fatalf("OpenDB(%q) error = %v", path, err)
	}
	t.Cleanup(func() { db.Close() })
	store := NewStore(db)
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	// Seed a shared user that concurrent goroutines will repeatedly update to a
	// deterministic final password.
	const sharedUser = "shared"
	const finalPassword = "final"
	if err := store.CreateUser(ctx, sharedUser, "initial"); err != nil {
		t.Fatalf("CreateUser(shared) error = %v", err)
	}

	const n = 40

	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		errs   []error
		record = func(err error) {
			if err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}
	)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// Each goroutine creates a distinct user...
			record(store.CreateUser(ctx, fmt.Sprintf("user-%02d", i), fmt.Sprintf("pass-%02d", i)))
			// ...and updates the shared user to the same deterministic value.
			record(store.UpdateUser(ctx, sharedUser, finalPassword))
		}(i)
	}
	wg.Wait()

	for _, err := range errs {
		t.Errorf("concurrent write error = %v", err)
	}

	// Every distinct user must validate against its written password.
	for i := 0; i < n; i++ {
		user := fmt.Sprintf("user-%02d", i)
		pass := fmt.Sprintf("pass-%02d", i)
		ok, err := store.ValidateCredentials(ctx, user, pass)
		if err != nil {
			t.Errorf("ValidateCredentials(%q) error = %v", user, err)
			continue
		}
		if !ok {
			t.Errorf("user %q does not validate after concurrent writes", user)
		}
	}

	// The shared user must validate against the deterministic final password
	// every goroutine wrote (no corruption / lost record).
	ok, err := store.ValidateCredentials(ctx, sharedUser, finalPassword)
	if err != nil {
		t.Errorf("ValidateCredentials(shared) error = %v", err)
	}
	if !ok {
		t.Errorf("shared user does not validate against final password after concurrent updates")
	}

	// Total row count must be the distinct users plus the shared one (no dups).
	if got := countUsers(t, store); got != n+1 {
		t.Errorf("user count after concurrent writes = %d, want %d", got, n+1)
	}
}

// countUsers returns the number of rows in the users table. The test lives in
// package auth, so it may query the store's database handle directly.
func countUsers(t *testing.T, s *Store) int {
	t.Helper()

	var count int
	if err := s.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		t.Fatalf("counting users: %v", err)
	}
	return count
}
