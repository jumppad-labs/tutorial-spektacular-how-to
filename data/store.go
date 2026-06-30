package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/models"
)

// Store persists D&D 5e monsters in the embedded SQLite database. It holds the
// shared *sql.DB injected at construction time rather than reaching into
// package-level global state, so each test can run against its own isolated
// database.
type Store struct {
	db *sql.DB
}

// NewStore returns a monster Store backed by the given database handle.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Migrate creates the monsters table if it does not already exist. It is
// idempotent and safe to call on every startup.
func (s *Store) Migrate(ctx context.Context) error {
	const ddl = `CREATE TABLE IF NOT EXISTS monsters (
		name TEXT PRIMARY KEY,
		data TEXT NOT NULL
	)`

	if _, err := s.db.ExecContext(ctx, ddl); err != nil {
		return fmt.Errorf("creating monsters table: %w", err)
	}

	return nil
}

// GetMonster retrieves a monster by name (case-insensitive). It returns
// (nil, nil) when no monster with that name exists, and a non-nil error only
// for a genuine failure — callers map the nil monster to HTTP 404.
func (s *Store) GetMonster(ctx context.Context, name string) (*models.Monster, error) {
	normalizedName := strings.ToLower(name)

	var blob string
	err := s.db.QueryRowContext(ctx, `SELECT data FROM monsters WHERE name = ?`, normalizedName).Scan(&blob)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("querying monster %q: %w", name, err)
	}

	var monster models.Monster
	if err := json.Unmarshal([]byte(blob), &monster); err != nil {
		return nil, fmt.Errorf("decoding monster %q: %w", name, err)
	}

	return &monster, nil
}

// CreateMonster inserts a new monster, persisting it as a JSON blob keyed by
// its lowercased name. The write runs inside a transaction so a failure leaves
// no partial record.
func (s *Store) CreateMonster(ctx context.Context, m *models.Monster) error {
	blob, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("encoding monster %q: %w", m.Name, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `INSERT INTO monsters (name, data) VALUES (?, ?)`, strings.ToLower(m.Name), string(blob)); err != nil {
		return fmt.Errorf("inserting monster %q: %w", m.Name, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing monster %q: %w", m.Name, err)
	}

	return nil
}

// UpdateMonster replaces the stored record for a monster, keyed by its
// lowercased name. The write runs inside a transaction.
func (s *Store) UpdateMonster(ctx context.Context, m *models.Monster) error {
	blob, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("encoding monster %q: %w", m.Name, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE monsters SET data = ? WHERE name = ?`, string(blob), strings.ToLower(m.Name)); err != nil {
		return fmt.Errorf("updating monster %q: %w", m.Name, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing monster %q: %w", m.Name, err)
	}

	return nil
}

// SeedFromFile populates an empty monsters table from monsters.json, falling
// back to a small set of hardcoded monsters when the file is absent or
// unparseable. It is idempotent: if the table already contains any monsters it
// does nothing, so repeated restarts neither duplicate rows nor depend on the
// legacy file after the first run.
func (s *Store) SeedFromFile(ctx context.Context, path string) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM monsters`).Scan(&count); err != nil {
		return fmt.Errorf("counting monsters: %w", err)
	}
	if count > 0 {
		return nil
	}

	monsterList, err := loadMonstersFromFile(path)
	if err != nil {
		log.Printf("Warning: %v. Falling back to hardcoded monsters.", err)
		monsterList = defaultMonsters()
	}

	for i := range monsterList {
		if err := s.CreateMonster(ctx, &monsterList[i]); err != nil {
			return fmt.Errorf("seeding monster %q: %w", monsterList[i].Name, err)
		}
	}

	log.Printf("Seeded %d monsters", len(monsterList))
	return nil
}

// loadMonstersFromFile reads and decodes the monster stat blocks stored in the
// given JSON file.
func loadMonstersFromFile(path string) ([]models.Monster, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("could not open %s: %w", path, err)
	}
	defer file.Close()

	var monsterList []models.Monster
	if err := json.NewDecoder(file).Decode(&monsterList); err != nil {
		return nil, fmt.Errorf("could not parse %s: %w", path, err)
	}

	return monsterList, nil
}

// defaultMonsters provides a small set of hardcoded monsters used as a fallback
// seed when monsters.json is unavailable, preserving the service's behavior on
// a fresh database with no seed file.
func defaultMonsters() []models.Monster {
	return []models.Monster{
		{
			Name:            "Goblin",
			Size:            "Small",
			Type:            "humanoid",
			Alignment:       "neutral evil",
			ArmorClass:      15,
			HitPoints:       7,
			HitDice:         "2d6",
			Speed:           map[string]int{"walk": 30},
			Strength:        8,
			Dexterity:       14,
			Constitution:    10,
			Intelligence:    10,
			Wisdom:          8,
			Charisma:        8,
			Skills:          map[string]int{"stealth": 6},
			Senses:          map[string]int{"darkvision": 60},
			Languages:       []string{"Common", "Goblin"},
			ChallengeRating: "1/4",
			SpecialTraits: []models.Trait{
				{
					Name:        "Nimble Escape",
					Description: "The goblin can take the Disengage or Hide action as a bonus action on each of its turns.",
				},
			},
			Actions: []models.Action{
				{
					Name:        "Scimitar",
					Description: "Melee Weapon Attack: +4 to hit, reach 5 ft., one target. Hit: 5 (1d6 + 2) slashing damage.",
				},
				{
					Name:        "Shortbow",
					Description: "Ranged Weapon Attack: +4 to hit, range 80/320 ft., one target. Hit: 5 (1d6 + 2) piercing damage.",
				},
			},
		},
		{
			Name:            "Orc",
			Size:            "Medium",
			Type:            "humanoid",
			Alignment:       "chaotic evil",
			ArmorClass:      13,
			HitPoints:       15,
			HitDice:         "2d8+6",
			Speed:           map[string]int{"walk": 30},
			Strength:        16,
			Dexterity:       12,
			Constitution:    16,
			Intelligence:    7,
			Wisdom:          11,
			Charisma:        10,
			Skills:          map[string]int{"intimidation": 2},
			Senses:          map[string]int{"darkvision": 60},
			Languages:       []string{"Common", "Orc"},
			ChallengeRating: "1/2",
			SpecialTraits: []models.Trait{
				{
					Name:        "Aggressive",
					Description: "As a bonus action, the orc can move up to its speed toward a hostile creature that it can see.",
				},
			},
			Actions: []models.Action{
				{
					Name:        "Greataxe",
					Description: "Melee Weapon Attack: +5 to hit, reach 5 ft., one target. Hit: 9 (1d12 + 3) slashing damage.",
				},
				{
					Name:        "Javelin",
					Description: "Melee or Ranged Weapon Attack: +5 to hit, reach 5 ft. or range 30/120 ft., one target. Hit: 6 (1d6 + 3) piercing damage.",
				},
			},
		},
		{
			Name:             "Adult Red Dragon",
			Size:             "Huge",
			Type:             "dragon",
			Alignment:        "chaotic evil",
			ArmorClass:       19,
			HitPoints:        256,
			HitDice:          "19d12+133",
			Speed:            map[string]int{"walk": 40, "climb": 40, "fly": 80},
			Strength:         27,
			Dexterity:        10,
			Constitution:     25,
			Intelligence:     16,
			Wisdom:           13,
			Charisma:         21,
			SavingThrows:     map[string]int{"dex": 6, "con": 13, "wis": 7, "cha": 11},
			Skills:           map[string]int{"perception": 13, "stealth": 6},
			DamageImmunities: []string{"fire"},
			Senses:           map[string]int{"blindsight": 60, "darkvision": 120},
			Languages:        []string{"Common", "Draconic"},
			ChallengeRating:  "17",
			SpecialTraits: []models.Trait{
				{
					Name:        "Legendary Resistance (3/Day)",
					Description: "If the dragon fails a saving throw, it can choose to succeed instead.",
				},
			},
			Actions: []models.Action{
				{
					Name:        "Multiattack",
					Description: "The dragon can use its Frightful Presence. It then makes three attacks: one with its bite and two with its claws.",
				},
				{
					Name:        "Bite",
					Description: "Melee Weapon Attack: +14 to hit, reach 10 ft., one target. Hit: 19 (2d10 + 8) piercing damage plus 7 (2d6) fire damage.",
				},
				{
					Name:        "Claw",
					Description: "Melee Weapon Attack: +14 to hit, reach 5 ft., one target. Hit: 15 (2d6 + 8) slashing damage.",
				},
				{
					Name:        "Tail",
					Description: "Melee Weapon Attack: +14 to hit, reach 15 ft., one target. Hit: 17 (2d8 + 8) bludgeoning damage.",
				},
				{
					Name:        "Frightful Presence",
					Description: "Each creature of the dragon's choice that is within 120 feet of the dragon and aware of it must succeed on a DC 19 Wisdom saving throw or become frightened for 1 minute.",
				},
				{
					Name:        "Fire Breath (Recharge 5-6)",
					Description: "The dragon exhales fire in a 60-foot cone. Each creature in that area must make a DC 21 Dexterity saving throw, taking 63 (18d6) fire damage on a failed save, or half as much damage on a successful one.",
				},
			},
			LegendaryActions: []models.Action{
				{
					Name:        "Detect",
					Description: "The dragon makes a Wisdom (Perception) check.",
				},
				{
					Name:        "Tail Attack",
					Description: "The dragon makes a tail attack.",
				},
				{
					Name:        "Wing Attack (Costs 2 Actions)",
					Description: "The dragon beats its wings. Each creature within 10 feet of the dragon must succeed on a DC 22 Dexterity saving throw or take 15 (2d6 + 8) bludgeoning damage and be knocked prone.",
				},
			},
		},
	}
}
