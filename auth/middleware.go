package auth

import (
	"context"
	"encoding/json"
	"net/http"
)

// CredentialValidator is the narrow contract RequireAuth needs to authenticate a
// request. It is declared on the consumer side so any store exposing
// ValidateCredentials (e.g. *auth.Store) satisfies it implicitly.
type CredentialValidator interface {
	ValidateCredentials(ctx context.Context, username, password string) (bool, error)
}

// RequireAuth wraps an HTTP handler to enforce basic authentication against the
// injected credential validator.
// Returns 401 Unauthorized if credentials are missing or invalid.
func RequireAuth(validator CredentialValidator, handler http.HandlerFunc) http.HandlerFunc {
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

		// Validate credentials, propagating the request context
		valid, err := validator.ValidateCredentials(r.Context(), username, password)
		if err != nil || !valid {
			w.Header().Set("WWW-Authenticate", `Basic realm="Monster API"`)
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
			return
		}

		// Credentials are valid, call the wrapped handler
		handler(w, r)
	}
}
