package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireAuth(t *testing.T) {
	// Setup: Load test credentials
	users = make(map[string]string)
	users["admin"] = "password"
	users["user"] = "secret"

	// Create a test handler that sets a flag when called
	handlerCalled := false
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("success"))
	})

	tests := []struct {
		name           string
		username       string
		password       string
		setAuth        bool
		wantStatus     int
		wantHandlerCall bool
		wantError      bool
	}{
		{
			name:            "valid credentials - admin",
			username:        "admin",
			password:        "password",
			setAuth:         true,
			wantStatus:      http.StatusOK,
			wantHandlerCall: true,
			wantError:       false,
		},
		{
			name:            "valid credentials - user",
			username:        "user",
			password:        "secret",
			setAuth:         true,
			wantStatus:      http.StatusOK,
			wantHandlerCall: true,
			wantError:       false,
		},
		{
			name:            "invalid username",
			username:        "nonexistent",
			password:        "password",
			setAuth:         true,
			wantStatus:      http.StatusUnauthorized,
			wantHandlerCall: false,
			wantError:       true,
		},
		{
			name:            "invalid password",
			username:        "admin",
			password:        "wrongpassword",
			setAuth:         true,
			wantStatus:      http.StatusUnauthorized,
			wantHandlerCall: false,
			wantError:       true,
		},
		{
			name:            "missing authorization header",
			username:        "",
			password:        "",
			setAuth:         false,
			wantStatus:      http.StatusUnauthorized,
			wantHandlerCall: false,
			wantError:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Reset handler called flag
			handlerCalled = false

			// Create request
			req := httptest.NewRequest("GET", "/test", nil)
			if tt.setAuth {
				req.SetBasicAuth(tt.username, tt.password)
			}

			// Create response recorder
			rr := httptest.NewRecorder()

			// Wrap test handler with RequireAuth
			wrappedHandler := RequireAuth(testHandler)

			// Call the wrapped handler
			wrappedHandler(rr, req)

			// Check status code
			if rr.Code != tt.wantStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", rr.Code, tt.wantStatus)
			}

			// Check if wrapped handler was called
			if handlerCalled != tt.wantHandlerCall {
				t.Errorf("wrapped handler called = %v, want %v", handlerCalled, tt.wantHandlerCall)
			}

			// Check Content-Type header
			contentType := rr.Header().Get("Content-Type")
			if contentType != "application/json" {
				t.Errorf("Content-Type = %v, want application/json", contentType)
			}

			// Check WWW-Authenticate header for 401 responses
			if tt.wantStatus == http.StatusUnauthorized {
				wwwAuth := rr.Header().Get("WWW-Authenticate")
				if wwwAuth != `Basic realm="Monster API"` {
					t.Errorf("WWW-Authenticate = %v, want Basic realm=\"Monster API\"", wwwAuth)
				}
			}

			// Check error response body for unauthorized requests
			if tt.wantError {
				var errorResp map[string]string
				if err := json.NewDecoder(rr.Body).Decode(&errorResp); err != nil {
					t.Errorf("failed to decode error response: %v", err)
				}
				if errorResp["error"] != "Unauthorized" {
					t.Errorf("error message = %v, want Unauthorized", errorResp["error"])
				}
			}
		})
	}
}

func TestRequireAuth_HandlerDelegation(t *testing.T) {
	// Setup: Load test credentials
	users = make(map[string]string)
	users["testuser"] = "testpass"

	// Create a test handler that writes specific content
	expectedBody := "handler was called successfully"
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(expectedBody))
	})

	// Create request with valid credentials
	req := httptest.NewRequest("GET", "/test", nil)
	req.SetBasicAuth("testuser", "testpass")

	// Create response recorder
	rr := httptest.NewRecorder()

	// Wrap and call handler
	wrappedHandler := RequireAuth(testHandler)
	wrappedHandler(rr, req)

	// Verify the wrapped handler was called and its response was returned
	if rr.Code != http.StatusOK {
		t.Errorf("status code = %v, want %v", rr.Code, http.StatusOK)
	}

	if rr.Body.String() != expectedBody {
		t.Errorf("body = %v, want %v", rr.Body.String(), expectedBody)
	}
}

func TestRequireAuth_MultipleRequests(t *testing.T) {
	// Setup: Load test credentials
	users = make(map[string]string)
	users["user1"] = "pass1"
	users["user2"] = "pass2"

	callCount := 0
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(http.StatusOK)
	})

	wrappedHandler := RequireAuth(testHandler)

	// Test multiple valid requests
	validRequests := []struct {
		username string
		password string
	}{
		{"user1", "pass1"},
		{"user2", "pass2"},
		{"user1", "pass1"},
	}

	for i, creds := range validRequests {
		req := httptest.NewRequest("GET", "/test", nil)
		req.SetBasicAuth(creds.username, creds.password)
		rr := httptest.NewRecorder()

		wrappedHandler(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("request %d: status code = %v, want %v", i, rr.Code, http.StatusOK)
		}
	}

	// Verify handler was called for each valid request
	if callCount != len(validRequests) {
		t.Errorf("handler called %d times, want %d", callCount, len(validRequests))
	}

	// Test invalid request doesn't increment counter
	req := httptest.NewRequest("GET", "/test", nil)
	req.SetBasicAuth("invalid", "invalid")
	rr := httptest.NewRecorder()

	wrappedHandler(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("invalid request: status code = %v, want %v", rr.Code, http.StatusUnauthorized)
	}

	if callCount != len(validRequests) {
		t.Errorf("handler called %d times after invalid request, want %d", callCount, len(validRequests))
	}
}
