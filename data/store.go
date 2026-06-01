package data

import (
	"encoding/json"
	"log"
	"os"
	"strings"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/models"
)

// monsters stores the in-memory collection of D&D 5e monsters
var monsters = make(map[string]*models.Monster)

// GetMonster retrieves a monster by name (case-insensitive)
// Returns the monster pointer and true if found, nil and false otherwise
func GetMonster(name string) (*models.Monster, bool) {
	normalizedName := strings.ToLower(name)
	monster, exists := monsters[normalizedName]
	return monster, exists
}

// InitMonsters populates the in-memory store by loading monsters from monsters.json
func InitMonsters() {
	// Try to load from monsters.json file
	file, err := os.Open("monsters.json")
	if err != nil {
		log.Printf("Warning: Could not open monsters.json: %v. Falling back to hardcoded monsters.", err)
		initHardcodedMonsters()
		return
	}
	defer file.Close()

	var monsterList []models.Monster
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&monsterList); err != nil {
		log.Printf("Warning: Could not parse monsters.json: %v. Falling back to hardcoded monsters.", err)
		initHardcodedMonsters()
		return
	}

	// Load monsters into the map with lowercase keys
	for i := range monsterList {
		m := &monsterList[i]
		monsters[strings.ToLower(m.Name)] = m
	}
	
	log.Printf("Loaded %d monsters from monsters.json", len(monsters))
}

// initHardcodedMonsters provides fallback hardcoded monsters if JSON file is unavailable
func initHardcodedMonsters() {
	log.Println("Using hardcoded monster data")
	
	// Goblin - Simple monster
	goblin := models.Monster{
		Name:         "Goblin",
		Size:         "Small",
		Type:         "humanoid",
		Alignment:    "neutral evil",
		ArmorClass:   15,
		HitPoints:    7,
		HitDice:      "2d6",
		Speed:        map[string]int{"walk": 30},
		Strength:     8,
		Dexterity:    14,
		Constitution: 10,
		Intelligence: 10,
		Wisdom:       8,
		Charisma:     8,
		Skills:       map[string]int{"stealth": 6},
		Senses:       map[string]int{"darkvision": 60},
		Languages:    []string{"Common", "Goblin"},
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
	}
	monsters[strings.ToLower(goblin.Name)] = &goblin

	// Orc - Medium complexity monster
	orc := models.Monster{
		Name:         "Orc",
		Size:         "Medium",
		Type:         "humanoid",
		Alignment:    "chaotic evil",
		ArmorClass:   13,
		HitPoints:    15,
		HitDice:      "2d8+6",
		Speed:        map[string]int{"walk": 30},
		Strength:     16,
		Dexterity:    12,
		Constitution: 16,
		Intelligence: 7,
		Wisdom:       11,
		Charisma:     10,
		Skills:       map[string]int{"intimidation": 2},
		Senses:       map[string]int{"darkvision": 60},
		Languages:    []string{"Common", "Orc"},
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
	}
	monsters[strings.ToLower(orc.Name)] = &orc

	// Adult Red Dragon - Complex monster with legendary actions
	dragon := models.Monster{
		Name:         "Adult Red Dragon",
		Size:         "Huge",
		Type:         "dragon",
		Alignment:    "chaotic evil",
		ArmorClass:   19,
		HitPoints:    256,
		HitDice:      "19d12+133",
		Speed:        map[string]int{"walk": 40, "climb": 40, "fly": 80},
		Strength:     27,
		Dexterity:    10,
		Constitution: 25,
		Intelligence: 16,
		Wisdom:       13,
		Charisma:     21,
		SavingThrows: map[string]int{"dex": 6, "con": 13, "wis": 7, "cha": 11},
		Skills:       map[string]int{"perception": 13, "stealth": 6},
		DamageImmunities: []string{"fire"},
		Senses:       map[string]int{"blindsight": 60, "darkvision": 120},
		Languages:    []string{"Common", "Draconic"},
		ChallengeRating: "17",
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
	}
	monsters[strings.ToLower(dragon.Name)] = &dragon
}
