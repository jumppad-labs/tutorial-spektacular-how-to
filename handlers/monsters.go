package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/models"
)

// MonsterStore is the narrow read contract GetMonsterHandler needs. It is
// declared on the consumer side so any store exposing GetMonster (e.g.
// *data.Store) satisfies it implicitly.
type MonsterStore interface {
	GetMonster(ctx context.Context, name string) (*models.Monster, error)
}

// NewMonsterHandler returns an http.HandlerFunc that serves monster stat blocks
// from the injected store.
// URL format: /monsters/{name}
func NewMonsterHandler(store MonsterStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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

		// Query the data store, propagating the request context
		monster, err := store.GetMonster(r.Context(), monsterName)
		if err != nil {
			// Genuine failure - return 500
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "Internal server error"})
			return
		}

		if monster == nil {
			// Monster not found - return 404
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "Monster not found"})
			return
		}

		// Monster found - return 200 with JSON stat block
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(monster)
	}
}
