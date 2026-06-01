package data

import (
	"testing"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/models"
)

func TestGetMonster(t *testing.T) {
	// Initialize the monster store
	InitMonsters()

	tests := []struct {
		name      string
		input     string
		wantFound bool
		wantName  string
	}{
		{
			name:      "valid monster - exact case",
			input:     "Goblin",
			wantFound: true,
			wantName:  "Goblin",
		},
		{
			name:      "valid monster - lowercase",
			input:     "goblin",
			wantFound: true,
			wantName:  "Goblin",
		},
		{
			name:      "valid monster - uppercase",
			input:     "GOBLIN",
			wantFound: true,
			wantName:  "Goblin",
		},
		{
			name:      "valid monster - mixed case",
			input:     "GoBLiN",
			wantFound: true,
			wantName:  "Goblin",
		},
		{
			name:      "valid monster - Orc",
			input:     "Orc",
			wantFound: true,
			wantName:  "Orc",
		},
		{
			name:      "valid monster - Adult Red Dragon",
			input:     "Adult Red Dragon",
			wantFound: true,
			wantName:  "Adult Red Dragon",
		},
		{
			name:      "invalid monster",
			input:     "Unicorn",
			wantFound: false,
			wantName:  "",
		},
		{
			name:      "empty string",
			input:     "",
			wantFound: false,
			wantName:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			monster, found := GetMonster(tt.input)

			if found != tt.wantFound {
				t.Errorf("GetMonster(%q) found = %v, want %v", tt.input, found, tt.wantFound)
			}

			if tt.wantFound {
				if monster == nil {
					t.Errorf("GetMonster(%q) returned nil monster when found = true", tt.input)
					return
				}
				if monster.Name != tt.wantName {
					t.Errorf("GetMonster(%q) monster.Name = %q, want %q", tt.input, monster.Name, tt.wantName)
				}
			} else {
				if monster != nil {
					t.Errorf("GetMonster(%q) returned non-nil monster when found = false", tt.input)
				}
			}
		})
	}
}

func TestInitMonsters(t *testing.T) {
	// Clear the monsters map to test initialization
	monsters = make(map[string]*models.Monster)

	// Initialize monsters
	InitMonsters()

	// Verify at least 3 monsters are available
	if len(monsters) < 3 {
		t.Errorf("InitMonsters() created %d monsters, want at least 3", len(monsters))
	}

	// Verify specific monsters exist
	requiredMonsters := []string{"goblin", "orc", "adult red dragon"}
	for _, name := range requiredMonsters {
		if _, exists := monsters[name]; !exists {
			t.Errorf("InitMonsters() did not create monster %q", name)
		}
	}

	// Verify monsters have required fields populated
	for name, monster := range monsters {
		if monster.Name == "" {
			t.Errorf("Monster %q has empty Name field", name)
		}
		if monster.Size == "" {
			t.Errorf("Monster %q has empty Size field", name)
		}
		if monster.Type == "" {
			t.Errorf("Monster %q has empty Type field", name)
		}
		if monster.ArmorClass == 0 {
			t.Errorf("Monster %q has zero ArmorClass", name)
		}
		if monster.HitPoints == 0 {
			t.Errorf("Monster %q has zero HitPoints", name)
		}
		if len(monster.Actions) == 0 {
			t.Errorf("Monster %q has no Actions", name)
		}
	}
}

func TestCaseInsensitiveLookup(t *testing.T) {
	InitMonsters()

	// Test various case combinations for the same monster
	testCases := []string{
		"Goblin",
		"goblin",
		"GOBLIN",
		"GoBLiN",
		"gObLiN",
	}

	var firstMonster *models.Monster
	for i, testCase := range testCases {
		monster, found := GetMonster(testCase)
		if !found {
			t.Errorf("GetMonster(%q) not found, expected to find Goblin", testCase)
			continue
		}

		if i == 0 {
			firstMonster = monster
		} else {
			// Verify all case variations return the same monster instance
			if monster != firstMonster {
				t.Errorf("GetMonster(%q) returned different monster instance than GetMonster(%q)", testCase, testCases[0])
			}
		}

		// Verify the monster name is always "Goblin" regardless of input case
		if monster.Name != "Goblin" {
			t.Errorf("GetMonster(%q) monster.Name = %q, want %q", testCase, monster.Name, "Goblin")
		}
	}
}
