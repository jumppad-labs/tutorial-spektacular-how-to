package models

// Monster represents a D&D 5e monster stat block from the System Reference Document
type Monster struct {
	Name                  string         `json:"name"`
	Size                  string         `json:"size"`
	Type                  string         `json:"type"`
	Alignment             string         `json:"alignment"`
	ArmorClass            int            `json:"armor_class"`
	HitPoints             int            `json:"hit_points"`
	HitDice               string         `json:"hit_dice"`
	Speed                 map[string]int `json:"speed"`
	Strength              int            `json:"strength"`
	Dexterity             int            `json:"dexterity"`
	Constitution          int            `json:"constitution"`
	Intelligence          int            `json:"intelligence"`
	Wisdom                int            `json:"wisdom"`
	Charisma              int            `json:"charisma"`
	SavingThrows          map[string]int `json:"saving_throws,omitempty"`
	Skills                map[string]int `json:"skills,omitempty"`
	DamageVulnerabilities []string       `json:"damage_vulnerabilities,omitempty"`
	DamageResistances     []string       `json:"damage_resistances,omitempty"`
	DamageImmunities      []string       `json:"damage_immunities,omitempty"`
	ConditionImmunities   []string       `json:"condition_immunities,omitempty"`
	Senses                map[string]int `json:"senses"`
	Languages             []string       `json:"languages"`
	ChallengeRating       string         `json:"challenge_rating"`
	SpecialTraits         []Trait        `json:"special_traits,omitempty"`
	Actions               []Action       `json:"actions"`
	LegendaryActions      []Action       `json:"legendary_actions,omitempty"`
}

// Trait represents a special trait or ability of a monster
type Trait struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Action represents an action a monster can take
type Action struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}
