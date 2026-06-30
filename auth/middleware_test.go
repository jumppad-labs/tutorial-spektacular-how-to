package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeValidator is an in-test CredentialValidator whose result is fixed,
// allowing each middleware test to drive RequireAuth down a specific branch
// without touching a real credential store.
type fakeValidator struct {
	valid bool
	err   error
}

func (f fakeValidator) ValidateCredentials(ctx context.Context, username, password string) (bool, error) {
	return f.valid, f.err
}

func TestRequireAuth(t *testing.T) {
	t.Parallel()

	const wwwAuthenticate = `Basic realm="Monster API"`

	tests := []struct {
		name            string
		validator       fakeValidator
		setAuth         bool
		wantStatus      int
		wantHandlerCall bool
	}{
		{
			name:            "valid credentials - handler called, 200",
			validator:       fakeValidator{valid: true},
			setAuth:         true,
			wantStatus:      http.StatusOK,
			wantHandlerCall: true,
		},
		{
			name:            "invalid credentials - 401",
			validator:       fakeValidator{valid: false},
			setAuth:         true,
			wantStatus:      http.StatusUnauthorized,
			wantHandlerCall: false,
		},
		{
			name:            "missing credentials - 401",
			validator:       fakeValidator{valid: true}, // never consulted; no auth header
			setAuth:         false,
			wantStatus:      http.StatusUnauthorized,
			wantHandlerCall: false,
		},
		{
			name:            "validator error - 401",
			validator:       fakeValidator{valid: true, err: errors.New("db down")},
			setAuth:         true,
			wantStatus:      http.StatusUnauthorized,
			wantHandlerCall: false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handlerCalled := false
			testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handlerCalled = true
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("success"))
			})

			req := httptest.NewRequest("GET", "/test", nil)
			if tt.setAuth {
				req.SetBasicAuth("admin", "password")
			}

			rr := httptest.NewRecorder()

			wrappedHandler := RequireAuth(tt.validator, testHandler)
			wrappedHandler(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("status code = %v, want %v", rr.Code, tt.wantStatus)
			}

			if handlerCalled != tt.wantHandlerCall {
				t.Errorf("wrapped handler called = %v, want %v", handlerCalled, tt.wantHandlerCall)
			}

			if contentType := rr.Header().Get("Content-Type"); contentType != "application/json" {
				t.Errorf("Content-Type = %v, want application/json", contentType)
			}

			if tt.wantStatus == http.StatusUnauthorized {
				if wwwAuth := rr.Header().Get("WWW-Authenticate"); wwwAuth != wwwAuthenticate {
					t.Errorf("WWW-Authenticate = %v, want %v", wwwAuth, wwwAuthenticate)
				}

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

// TestRequireAuth_HandlerDelegation verifies that, on valid credentials, the
// wrapped handler runs and its own status code and body are written through to
// the client unchanged (pass-through identical to pre-migration behavior).
func TestRequireAuth_HandlerDelegation(t *testing.T) {
	t.Parallel()

	expectedBody := "handler was called successfully"
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(expectedBody))
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.SetBasicAuth("testuser", "testpass")

	rr := httptest.NewRecorder()

	wrappedHandler := RequireAuth(fakeValidator{valid: true}, testHandler)
	wrappedHandler(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status code = %v, want %v", rr.Code, http.StatusOK)
	}

	if rr.Body.String() != expectedBody {
		t.Errorf("body = %v, want %v", rr.Body.String(), expectedBody)
	}
}
