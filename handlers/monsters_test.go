package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/models"
)

// fakeStore is an in-test implementation of the handlers.MonsterStore
// interface. It lets us exercise the 200/404/500 paths deterministically
// without a real database. Lookups are case-insensitive (monsters are keyed
// by lowercased name) so the case-insensitivity behaviour can be verified.
type fakeStore struct {
	monsters map[string]*models.Monster // keyed by lowercased name
	err      error                      // if set, GetMonster returns it
}

func (f *fakeStore) GetMonster(ctx context.Context, name string) (*models.Monster, error) {
	if f.err != nil {
		return nil, f.err
	}
	m, ok := f.monsters[strings.ToLower(name)]
	if !ok {
		return nil, nil
	}
	return m, nil
}

// newTestStore returns a fakeStore populated with a few fully-formed monsters
// keyed by lowercased name.
func newTestStore() *fakeStore {
	monsters := []*models.Monster{goblin(), orc(), adultRedDragon()}
	m := make(map[string]*models.Monster, len(monsters))
	for _, mon := range monsters {
		m[strings.ToLower(mon.Name)] = mon
	}
	return &fakeStore{monsters: m}
}

func goblin() *models.Monster {
	return &models.Monster{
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
		Skills:          map[string]int{"Stealth": 6},
		Senses:          map[string]int{"darkvision": 60, "passive_perception": 9},
		Languages:       []string{"Common", "Goblin"},
		ChallengeRating: "1/4",
		SpecialTraits: []models.Trait{
			{Name: "Nimble Escape", Description: "The goblin can take the Disengage or Hide action as a bonus action on each of its turns."},
		},
		Actions: []models.Action{
			{Name: "Scimitar", Description: "Melee Weapon Attack: +4 to hit, reach 5 ft., one target. Hit: 5 (1d6 + 2) slashing damage."},
		},
	}
}

func orc() *models.Monster {
	return &models.Monster{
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
		Skills:          map[string]int{"Intimidation": 2},
		Senses:          map[string]int{"darkvision": 60, "passive_perception": 10},
		Languages:       []string{"Common", "Orc"},
		ChallengeRating: "1/2",
		Actions: []models.Action{
			{Name: "Greataxe", Description: "Melee Weapon Attack: +5 to hit, reach 5 ft., one target. Hit: 9 (1d12 + 3) slashing damage."},
		},
	}
}

func adultRedDragon() *models.Monster {
	return &models.Monster{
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
		SavingThrows:     map[string]int{"DEX": 6, "CON": 13, "WIS": 7, "CHA": 11},
		Skills:           map[string]int{"Perception": 13, "Stealth": 6},
		DamageImmunities: []string{"fire"},
		Senses:           map[string]int{"blindsight": 60, "darkvision": 120, "passive_perception": 23},
		Languages:        []string{"Common", "Draconic"},
		ChallengeRating:  "17",
		Actions: []models.Action{
			{Name: "Bite", Description: "Melee Weapon Attack: +14 to hit, reach 10 ft., one target. Hit: 19 (2d10 + 8) piercing damage plus 7 (2d6) fire damage."},
			{Name: "Fire Breath", Description: "The dragon exhales fire in a 60-foot cone."},
		},
		LegendaryActions: []models.Action{
			{Name: "Detect", Description: "The dragon makes a Wisdom (Perception) check."},
		},
	}
}

// TestGetMonsterHandler covers status codes, Content-Type and the monster
// name / error body across valid, case-varied, unknown and empty-name paths.
func TestGetMonsterHandler(t *testing.T) {
	t.Parallel()

	store := newTestStore()

	tests := []struct {
		name            string
		path            string
		wantStatus      int
		wantMonsterName string
		wantError       bool
	}{
		{
			name:            "valid monster - Goblin",
			path:            "/monsters/Goblin",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Goblin",
		},
		{
			name:            "valid monster - lowercase",
			path:            "/monsters/goblin",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Goblin",
		},
		{
			name:            "valid monster - uppercase",
			path:            "/monsters/GOBLIN",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Goblin",
		},
		{
			name:            "valid monster - Orc",
			path:            "/monsters/Orc",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Orc",
		},
		{
			name:            "valid monster - Adult Red Dragon (URL-encoded)",
			path:            "/monsters/Adult%20Red%20Dragon",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Adult Red Dragon",
		},
		{
			name:       "invalid monster",
			path:       "/monsters/Unicorn",
			wantStatus: http.StatusNotFound,
			wantError:  true,
		},
		{
			name:       "empty monster name",
			path:       "/monsters/",
			wantStatus: http.StatusNotFound,
			wantError:  true,
		},
		{
			name:       "just monsters path",
			path:       "/monsters",
			wantStatus: http.StatusNotFound,
			wantError:  true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest("GET", tt.path, nil)
			rr := httptest.NewRecorder()

			h := NewMonsterHandler(store)
			h(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", rr.Code, tt.wantStatus)
			}

			if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %v, want application/json", ct)
			}

			if tt.wantError {
				var errorResp map[string]string
				if err := json.NewDecoder(rr.Body).Decode(&errorResp); err != nil {
					t.Errorf("failed to decode error response: %v", err)
				}
				if errorResp["error"] != "Monster not found" {
					t.Errorf("error message = %v, want 'Monster not found'", errorResp["error"])
				}
				return
			}

			var monster models.Monster
			if err := json.NewDecoder(rr.Body).Decode(&monster); err != nil {
				t.Errorf("failed to decode monster response: %v", err)
			}
			if monster.Name != tt.wantMonsterName {
				t.Errorf("monster.Name = %v, want %v", monster.Name, tt.wantMonsterName)
			}
			if monster.Size == "" {
				t.Error("monster.Size is empty")
			}
			if monster.Type == "" {
				t.Error("monster.Type is empty")
			}
			if monster.ArmorClass == 0 {
				t.Error("monster.ArmorClass is zero")
			}
			if monster.HitPoints == 0 {
				t.Error("monster.HitPoints is zero")
			}
			if len(monster.Actions) == 0 {
				t.Error("monster.Actions is empty")
			}
		})
	}
}

// TestGetMonsterHandler_SameStatBlock asserts an existing monster is returned
// with status 200 and a body that deep-equals the stored stat block (Phase 1.2
// acceptance criterion 1: same JSON stat block as before).
func TestGetMonsterHandler_SameStatBlock(t *testing.T) {
	t.Parallel()

	want := goblin()
	store := &fakeStore{monsters: map[string]*models.Monster{"goblin": want}}

	req := httptest.NewRequest("GET", "/monsters/Goblin", nil)
	rr := httptest.NewRecorder()

	h := NewMonsterHandler(store)
	h(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %v", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %v, want application/json", ct)
	}

	var got models.Monster
	if err := json.NewDecoder(rr.Body).Decode(&got); err != nil {
		t.Fatalf("failed to decode monster response: %v", err)
	}

	if !reflect.DeepEqual(&got, want) {
		t.Errorf("returned stat block does not match stored monster\n got:  %+v\n want: %+v", got, *want)
	}
}

// TestGetMonsterHandler_JSONFormat asserts the 200 response decodes to a
// Monster with all key fields populated (ported from the original test).
func TestGetMonsterHandler_JSONFormat(t *testing.T) {
	t.Parallel()

	store := newTestStore()

	req := httptest.NewRequest("GET", "/monsters/Goblin", nil)
	rr := httptest.NewRecorder()

	h := NewMonsterHandler(store)
	h(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %v", rr.Code)
	}

	var monster models.Monster
	if err := json.NewDecoder(rr.Body).Decode(&monster); err != nil {
		t.Fatalf("failed to decode JSON response: %v", err)
	}

	if monster.Name == "" {
		t.Error("Name field is empty")
	}
	if monster.Size == "" {
		t.Error("Size field is empty")
	}
	if monster.Type == "" {
		t.Error("Type field is empty")
	}
	if monster.Alignment == "" {
		t.Error("Alignment field is empty")
	}
	if monster.ChallengeRating == "" {
		t.Error("ChallengeRating field is empty")
	}
	if monster.Speed == nil {
		t.Error("Speed map is nil")
	}
	if monster.Senses == nil {
		t.Error("Senses map is nil")
	}
	if monster.Languages == nil {
		t.Error("Languages slice is nil")
	}
	if monster.Actions == nil {
		t.Error("Actions slice is nil")
	}
}

// TestGetMonsterHandler_CaseInsensitive asserts that varied casing of the same
// monster name all resolve to the canonically-cased monster (ported).
func TestGetMonsterHandler_CaseInsensitive(t *testing.T) {
	t.Parallel()

	store := newTestStore()

	testCases := []string{
		"/monsters/Goblin",
		"/monsters/goblin",
		"/monsters/GOBLIN",
		"/monsters/GoBLiN",
	}

	for _, path := range testCases {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest("GET", path, nil)
			rr := httptest.NewRecorder()

			h := NewMonsterHandler(store)
			h(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("path %s returned status %v, want %v", path, rr.Code, http.StatusOK)
			}

			var monster models.Monster
			if err := json.NewDecoder(rr.Body).Decode(&monster); err != nil {
				t.Errorf("failed to decode response for %s: %v", path, err)
			}

			if monster.Name != "Goblin" {
				t.Errorf("path %s returned monster.Name = %v, want Goblin", path, monster.Name)
			}
		})
	}
}

// TestGetMonsterHandler_NotFound asserts an unknown monster returns 404 with
// the existing error body (Phase 1.2 acceptance criterion 2).
func TestGetMonsterHandler_NotFound(t *testing.T) {
	t.Parallel()

	store := newTestStore()

	req := httptest.NewRequest("GET", "/monsters/Unicorn", nil)
	rr := httptest.NewRecorder()

	h := NewMonsterHandler(store)
	h(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %v", rr.Code)
	}

	var errorResp map[string]string
	if err := json.NewDecoder(rr.Body).Decode(&errorResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errorResp["error"] != "Monster not found" {
		t.Errorf("error message = %v, want 'Monster not found'", errorResp["error"])
	}
}

// TestGetMonsterHandler_EmptyName asserts that an empty monster name (both
// "/monsters/" and "/monsters") returns 404 with the standard error body.
func TestGetMonsterHandler_EmptyName(t *testing.T) {
	t.Parallel()

	store := newTestStore()

	for _, path := range []string{"/monsters/", "/monsters"} {
		path := path
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest("GET", path, nil)
			rr := httptest.NewRecorder()

			h := NewMonsterHandler(store)
			h(rr, req)

			if rr.Code != http.StatusNotFound {
				t.Errorf("path %s returned status %v, want 404", path, rr.Code)
			}

			var errorResp map[string]string
			if err := json.NewDecoder(rr.Body).Decode(&errorResp); err != nil {
				t.Errorf("failed to decode error response for %s: %v", path, err)
			}
			if errorResp["error"] != "Monster not found" {
				t.Errorf("path %s error message = %v, want 'Monster not found'", path, errorResp["error"])
			}
		})
	}
}

// TestGetMonsterHandler_StoreError asserts that when the store returns an
// error the handler responds 500 with the internal-error body (new behaviour
// introduced in Phase 1.2).
func TestGetMonsterHandler_StoreError(t *testing.T) {
	t.Parallel()

	store := &fakeStore{err: errFakeStore}

	req := httptest.NewRequest("GET", "/monsters/Goblin", nil)
	rr := httptest.NewRecorder()

	h := NewMonsterHandler(store)
	h(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %v", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %v, want application/json", ct)
	}

	var errorResp map[string]string
	if err := json.NewDecoder(rr.Body).Decode(&errorResp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if errorResp["error"] != "Internal server error" {
		t.Errorf("error message = %v, want 'Internal server error'", errorResp["error"])
	}
}

// errFakeStore is a sentinel error returned by fakeStore to drive the 500 path.
var errFakeStore = &storeError{}

type storeError struct{}

func (*storeError) Error() string { return "fake store failure" }
