package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/data"
)

// GetMonsterHandler handles GET requests for monster stat blocks
// URL format: /monsters/{name}
func GetMonsterHandler(w http.ResponseWriter, r *http.Request) {
	// Set Content-Type header
	w.Header().Set("Content-Type", "application/json")

	// Extract monster name from URL path
	monsterName := strings.TrimPrefix(r.URL.Path, "/monsters/")
	
	// Handle empty monster name
	if monsterName == "" || monsterName == "/" {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "Monster not found"})
		return
	}

	// Query the data store
	monster, found := data.GetMonster(monsterName)
	
	if !found {
		// Monster not found - return 404
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "Monster not found"})
		return
	}

	// Monster found - return 200 with JSON stat block
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(monster)
}
