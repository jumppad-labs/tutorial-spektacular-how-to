package main

import (
	"log"
	"net/http"

	"github.com/jumppad-labs/tutorial-spektacular-how-to/auth"
	"github.com/jumppad-labs/tutorial-spektacular-how-to/data"
	"github.com/jumppad-labs/tutorial-spektacular-how-to/handlers"
)

func main() {
	// Load user credentials from file
	if err := auth.LoadCredentials("users.txt"); err != nil {
		log.Fatalf("Failed to load credentials: %v", err)
	}
	log.Println("Credentials loaded successfully")

	// Initialize monster data
	data.InitMonsters()
	log.Println("Monster data initialized")

	// Register routes with authentication middleware
	http.HandleFunc("/monsters/", auth.RequireAuth(handlers.GetMonsterHandler))

	// Start server
	log.Println("Server starting on :8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatal(err)
	}
}
