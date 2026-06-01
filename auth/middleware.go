package auth

import (
	"encoding/json"
	"net/http"
)

// RequireAuth wraps an HTTP handler to enforce basic authentication
// Returns 401 Unauthorized if credentials are missing or invalid
func RequireAuth(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Extract username and password from Authorization header
		username, password, ok := r.BasicAuth()
		
		// Set headers for authentication response
		w.Header().Set("Content-Type", "application/json")
		
		// Check if basic auth credentials were provided
		if !ok {
			w.Header().Set("WWW-Authenticate", `Basic realm="Monster API"`)
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		
		// Validate credentials
		if !ValidateCredentials(username, password) {
			w.Header().Set("WWW-Authenticate", `Basic realm="Monster API"`)
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}
		
		// Credentials are valid, call the wrapped handler
		handler(w, r)
	}
}
