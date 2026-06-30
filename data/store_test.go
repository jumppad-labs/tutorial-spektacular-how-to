package data

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/models"
)

// newTestStore returns a Store backed by a fresh in-memory database with the
// schema already migrated. The underlying handle is closed when the test ends.
func newTestStore(t *testing.T) *Store {
	t.Helper()

	db, err := OpenDB(":memory:")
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

// fullyPopulatedMonster returns a monster exercising every nested field (maps,
// slices, traits, actions, legendary actions) so JSON round-tripping is fully
// tested.
func fullyPopulatedMonster(name string) *models.Monster {
	return &models.Monster{
		Name:                  name,
		Size:                  "Huge",
		Type:                  "dragon",
		Alignment:             "chaotic evil",
		ArmorClass:            19,
		HitPoints:             256,
		HitDice:               "19d12+133",
		Speed:                 map[string]int{"walk": 40, "climb": 40, "fly": 80},
		Strength:              27,
		Dexterity:             10,
		Constitution:          25,
		Intelligence:          16,
		Wisdom:                13,
		Charisma:              21,
		SavingThrows:          map[string]int{"dex": 6, "con": 13, "wis": 7, "cha": 11},
		Skills:                map[string]int{"perception": 13, "stealth": 6},
		DamageVulnerabilities: []string{"cold"},
		DamageResistances:     []string{"bludgeoning"},
		DamageImmunities:      []string{"fire"},
		ConditionImmunities:   []string{"frightened"},
		Senses:                map[string]int{"blindsight": 60, "darkvision": 120},
		Languages:             []string{"Common", "Draconic"},
		ChallengeRating:       "17",
		SpecialTraits: []models.Trait{
			{Name: "Legendary Resistance (3/Day)", Description: "If the dragon fails a saving throw, it can choose to succeed instead."},
		},
		Actions: []models.Action{
			{Name: "Bite", Description: "Melee Weapon Attack: +14 to hit."},
			{Name: "Claw", Description: "Melee Weapon Attack: +14 to hit."},
		},
		LegendaryActions: []models.Action{
			{Name: "Detect", Description: "The dragon makes a Wisdom (Perception) check."},
		},
	}
}

// TestRoundTrip verifies a fully-populated monster, once written, is retrieved
// with every field intact through the JSON blob round-trip.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	want := fullyPopulatedMonster("Adult Red Dragon")
	if err := store.CreateMonster(ctx, want); err != nil {
		t.Fatalf("CreateMonster() error = %v", err)
	}

	got, err := store.GetMonster(ctx, want.Name)
	if err != nil {
		t.Fatalf("GetMonster() error = %v", err)
	}
	if got == nil {
		t.Fatalf("GetMonster(%q) returned nil, want a monster", want.Name)
	}

	if !reflect.DeepEqual(want, got) {
		t.Errorf("round-trip mismatch:\n want = %+v\n got  = %+v", want, got)
		// Report the specific fields that differ for easier debugging.
		wv, gv := reflect.ValueOf(*want), reflect.ValueOf(*got)
		for i := 0; i < wv.NumField(); i++ {
			if !reflect.DeepEqual(wv.Field(i).Interface(), gv.Field(i).Interface()) {
				t.Errorf("field %s: want %v, got %v", wv.Type().Field(i).Name, wv.Field(i).Interface(), gv.Field(i).Interface())
			}
		}
	}
}

// TestCaseInsensitiveLookup verifies a monster created with one casing is found
// regardless of the casing used to query it, and that the stored Name casing is
// preserved.
func TestCaseInsensitiveLookup(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	created := fullyPopulatedMonster("Goblin")
	if err := store.CreateMonster(ctx, created); err != nil {
		t.Fatalf("CreateMonster() error = %v", err)
	}

	cases := []string{"Goblin", "goblin", "GOBLIN", "GoBLiN", "gObLiN"}
	for _, input := range cases {
		t.Run(input, func(t *testing.T) {
			got, err := store.GetMonster(ctx, input)
			if err != nil {
				t.Fatalf("GetMonster(%q) error = %v", input, err)
			}
			if got == nil {
				t.Fatalf("GetMonster(%q) returned nil, want Goblin", input)
			}
			if got.Name != "Goblin" {
				t.Errorf("GetMonster(%q) Name = %q, want %q", input, got.Name, "Goblin")
			}
		})
	}
}

// TestGetMonsterNotFound verifies the not-found contract: a missing record
// yields (nil, nil) rather than an error.
func TestGetMonsterNotFound(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	cases := []struct {
		name  string
		input string
	}{
		{name: "never created", input: "Unicorn"},
		{name: "empty string", input: ""},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.GetMonster(ctx, tt.input)
			if err != nil {
				t.Errorf("GetMonster(%q) err = %v, want nil", tt.input, err)
			}
			if got != nil {
				t.Errorf("GetMonster(%q) monster = %+v, want nil", tt.input, got)
			}
		})
	}
}

// TestUpdateMonster verifies that values written by UpdateMonster are visible to
// the next read.
func TestUpdateMonster(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	m := fullyPopulatedMonster("Goblin")
	if err := store.CreateMonster(ctx, m); err != nil {
		t.Fatalf("CreateMonster() error = %v", err)
	}

	m.HitPoints = 99
	m.ArmorClass = 22
	m.ChallengeRating = "5"
	if err := store.UpdateMonster(ctx, m); err != nil {
		t.Fatalf("UpdateMonster() error = %v", err)
	}

	got, err := store.GetMonster(ctx, "Goblin")
	if err != nil {
		t.Fatalf("GetMonster() error = %v", err)
	}
	if got == nil {
		t.Fatalf("GetMonster() returned nil after update")
	}
	if got.HitPoints != 99 {
		t.Errorf("HitPoints = %d, want 99", got.HitPoints)
	}
	if got.ArmorClass != 22 {
		t.Errorf("ArmorClass = %d, want 22", got.ArmorClass)
	}
	if got.ChallengeRating != "5" {
		t.Errorf("ChallengeRating = %q, want %q", got.ChallengeRating, "5")
	}
}

// TestSeedFromFileFallbackAndIdempotency verifies that seeding an empty store
// with an absent seed file populates the hardcoded fallback monsters, and that
// seeding again does not duplicate or error.
func TestSeedFromFileFallbackAndIdempotency(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()

	// A path guaranteed not to exist forces the hardcoded fallback seed.
	missingPath := filepath.Join(t.TempDir(), "does-not-exist.json")

	if err := store.SeedFromFile(ctx, missingPath); err != nil {
		t.Fatalf("SeedFromFile() (first) error = %v", err)
	}

	fallback := []string{"Goblin", "Orc", "Adult Red Dragon"}
	for _, name := range fallback {
		got, err := store.GetMonster(ctx, name)
		if err != nil {
			t.Fatalf("GetMonster(%q) error = %v", name, err)
		}
		if got == nil {
			t.Errorf("after seeding, monster %q not found", name)
		}
	}

	before := countMonsters(t, store)
	if before != len(fallback) {
		t.Errorf("seeded monster count = %d, want %d", before, len(fallback))
	}

	// Seeding a non-empty store must be a no-op.
	if err := store.SeedFromFile(ctx, missingPath); err != nil {
		t.Fatalf("SeedFromFile() (second) error = %v", err)
	}

	after := countMonsters(t, store)
	if after != before {
		t.Errorf("monster count after re-seed = %d, want %d (no duplicates)", after, before)
	}
}

// TestPersistenceAcrossReopen verifies a file-backed monster survives closing
// and reopening the database.
func TestPersistenceAcrossReopen(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	want := fullyPopulatedMonster("Orc")

	db, err := OpenDB(path)
	if err != nil {
		t.Fatalf("OpenDB(%q) error = %v", path, err)
	}
	store := NewStore(db)
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if err := store.CreateMonster(ctx, want); err != nil {
		t.Fatalf("CreateMonster() error = %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("db.Close() error = %v", err)
	}

	db2, err := OpenDB(path)
	if err != nil {
		t.Fatalf("reopen OpenDB(%q) error = %v", path, err)
	}
	t.Cleanup(func() { db2.Close() })
	store2 := NewStore(db2)
	if err := store2.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() (reopen) error = %v", err)
	}

	got, err := store2.GetMonster(ctx, want.Name)
	if err != nil {
		t.Fatalf("GetMonster() (reopen) error = %v", err)
	}
	if got == nil {
		t.Fatalf("monster %q did not survive reopen", want.Name)
	}
	if !reflect.DeepEqual(want, got) {
		t.Errorf("monster changed across reopen:\n want = %+v\n got  = %+v", want, got)
	}
}

// TestConcurrentWrites verifies that many simultaneous writes against a
// file-backed database all succeed without "database is locked" errors, lost
// writes, or corrupted records.
func TestConcurrentWrites(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "concurrent.db")
	ctx := context.Background()

	db, err := OpenDB(path)
	if err != nil {
		t.Fatalf("OpenDB(%q) error = %v", path, err)
	}
	t.Cleanup(func() { db.Close() })
	store := NewStore(db)
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	// Seed a monster that concurrent goroutines will repeatedly update.
	const sharedName = "Shared"
	if err := store.CreateMonster(ctx, fullyPopulatedMonster(sharedName)); err != nil {
		t.Fatalf("CreateMonster(shared) error = %v", err)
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
			// Each goroutine inserts a distinct monster...
			m := fullyPopulatedMonster(fmt.Sprintf("Monster-%02d", i))
			m.HitPoints = i
			record(store.CreateMonster(ctx, m))

			// ...and updates the shared monster.
			upd := fullyPopulatedMonster(sharedName)
			upd.HitPoints = i
			record(store.UpdateMonster(ctx, upd))
		}(i)
	}
	wg.Wait()

	for _, err := range errs {
		t.Errorf("concurrent write error = %v", err)
	}

	// Every distinct monster must be present and decode to a consistent record.
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("Monster-%02d", i)
		got, err := store.GetMonster(ctx, name)
		if err != nil {
			t.Errorf("GetMonster(%q) error = %v", name, err)
			continue
		}
		if got == nil {
			t.Errorf("monster %q missing after concurrent writes", name)
			continue
		}
		if got.HitPoints != i {
			t.Errorf("monster %q HitPoints = %d, want %d", name, got.HitPoints, i)
		}
		if len(got.Actions) != 2 {
			t.Errorf("monster %q has %d actions, want 2 (corrupt record?)", name, len(got.Actions))
		}
	}

	// The shared monster must still decode cleanly to one of the written values.
	shared, err := store.GetMonster(ctx, sharedName)
	if err != nil {
		t.Errorf("GetMonster(shared) error = %v", err)
	} else if shared == nil {
		t.Errorf("shared monster missing after concurrent updates")
	} else if shared.HitPoints < 0 || shared.HitPoints >= n {
		t.Errorf("shared monster HitPoints = %d, want a value written by some goroutine (0..%d)", shared.HitPoints, n-1)
	}
}

// countMonsters returns the number of rows in the monsters table. The test
// lives in package data, so it may query the store's database handle directly
// to assert seed counts without adding production-only helpers.
func countMonsters(t *testing.T, s *Store) int {
	t.Helper()

	var count int
	if err := s.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM monsters`).Scan(&count); err != nil {
		t.Fatalf("counting monsters: %v", err)
	}
	return count
}
