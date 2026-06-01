package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/data"
	"github.com/jumppad-labs/tutorial-spektacular-how-to/models"
)

func TestGetMonsterHandler(t *testing.T) {
	// Setup: Initialize monster data
	data.InitMonsters()

	tests := []struct {
		name           string
		path           string
		wantStatus     int
		wantMonsterName string
		wantError      bool
	}{
		{
			name:            "valid monster - Goblin",
			path:            "/monsters/Goblin",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Goblin",
			wantError:       false,
		},
		{
			name:            "valid monster - lowercase",
			path:            "/monsters/goblin",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Goblin",
			wantError:       false,
		},
		{
			name:            "valid monster - uppercase",
			path:            "/monsters/GOBLIN",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Goblin",
			wantError:       false,
		},
		{
			name:            "valid monster - Orc",
			path:            "/monsters/Orc",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Orc",
			wantError:       false,
		},
		{
			name:            "valid monster - Adult Red Dragon",
			path:            "/monsters/Adult%20Red%20Dragon",
			wantStatus:      http.StatusOK,
			wantMonsterName: "Adult Red Dragon",
			wantError:       false,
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
		t.Run(tt.name, func(t *testing.T) {
			// Create request
			req := httptest.NewRequest("GET", tt.path, nil)
			
			// Create response recorder
			rr := httptest.NewRecorder()

			// Call handler
			GetMonsterHandler(rr, req)

			// Check status code
			if rr.Code != tt.wantStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", rr.Code, tt.wantStatus)
			}

			// Check Content-Type header
			contentType := rr.Header().Get("Content-Type")
			if contentType != "application/json" {
				t.Errorf("Content-Type = %v, want application/json", contentType)
			}

			// Check response body
			if tt.wantError {
				// Verify error response
				var errorResp map[string]string
				if err := json.NewDecoder(rr.Body).Decode(&errorResp); err != nil {
					t.Errorf("failed to decode error response: %v", err)
				}
				if errorResp["error"] != "Monster not found" {
					t.Errorf("error message = %v, want 'Monster not found'", errorResp["error"])
				}
			} else {
				// Verify success response
				var monster models.Monster
				if err := json.NewDecoder(rr.Body).Decode(&monster); err != nil {
					t.Errorf("failed to decode monster response: %v", err)
				}
				if monster.Name != tt.wantMonsterName {
					t.Errorf("monster.Name = %v, want %v", monster.Name, tt.wantMonsterName)
				}
				// Verify monster has required fields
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
			}
		})
	}
}

func TestGetMonsterHandler_JSONFormat(t *testing.T) {
	// Setup: Initialize monster data
	data.InitMonsters()

	// Create request for a known monster
	req := httptest.NewRequest("GET", "/monsters/Goblin", nil)
	rr := httptest.NewRecorder()

	// Call handler
	GetMonsterHandler(rr, req)

	// Verify response is valid JSON
	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %v", rr.Code)
	}

	// Decode and verify JSON structure
	var monster models.Monster
	if err := json.NewDecoder(rr.Body).Decode(&monster); err != nil {
		t.Fatalf("failed to decode JSON response: %v", err)
	}

	// Verify all required fields are present and have expected types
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

func TestGetMonsterHandler_CaseInsensitive(t *testing.T) {
	// Setup: Initialize monster data
	data.InitMonsters()

	// Test various case combinations for the same monster
	testCases := []string{
		"/monsters/Goblin",
		"/monsters/goblin",
		"/monsters/GOBLIN",
		"/monsters/GoBLiN",
	}

	for _, path := range testCases {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest("GET", path, nil)
			rr := httptest.NewRecorder()

			GetMonsterHandler(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("path %s returned status %v, want %v", path, rr.Code, http.StatusOK)
			}

			var monster models.Monster
			if err := json.NewDecoder(rr.Body).Decode(&monster); err != nil {
				t.Errorf("failed to decode response for %s: %v", path, err)
			}

			// All case variations should return the same monster with original capitalization
			if monster.Name != "Goblin" {
				t.Errorf("path %s returned monster.Name = %v, want Goblin", path, monster.Name)
			}
		})
	}
}
