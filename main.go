package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/auth"
	"github.com/jumppad-labs/tutorial-spektacular-how-to/data"
	"github.com/jumppad-labs/tutorial-spektacular-how-to/handlers"
)

func main() {
	ctx := context.Background()

	// Resolve the database location (configurable, defaults to ./data.db)
	dbPath := os.Getenv("DATA_DB_PATH")
	if dbPath == "" {
		dbPath = "./data.db"
	}

	// Open the shared SQLite database handle
	db, err := data.OpenDB(dbPath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()
	log.Printf("Database opened at %s", dbPath)

	// Construct the monster store, create its schema, and seed it if empty
	monsterStore := data.NewStore(db)
	if err := monsterStore.Migrate(ctx); err != nil {
		log.Fatalf("Failed to migrate monster schema: %v", err)
	}
	if err := monsterStore.SeedFromFile(ctx, "monsters.json"); err != nil {
		log.Fatalf("Failed to seed monsters: %v", err)
	}
	log.Println("Monster store ready")

	// Construct the credential store over the shared handle, create its schema,
	// and seed it from users.txt if empty
	authStore := auth.NewStore(db)
	if err := authStore.Migrate(ctx); err != nil {
		log.Fatalf("Failed to migrate user schema: %v", err)
	}
	if err := authStore.SeedFromFile(ctx, "users.txt"); err != nil {
		log.Fatalf("Failed to seed users: %v", err)
	}
	log.Println("Credential store ready")

	// Register routes with authentication middleware
	http.HandleFunc("/monsters/", auth.RequireAuth(authStore, handlers.NewMonsterHandler(monsterStore)))

	// Start server
	log.Println("Server starting on :8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatal(err)
	}
}
