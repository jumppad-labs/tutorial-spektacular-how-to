package auth

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCredentials(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		wantErr   bool
		wantUsers int
	}{
		{
			name:      "valid file",
			content:   "admin:password\nuser:secret\n",
			wantErr:   false,
			wantUsers: 2,
		},
		{
			name:      "with comments",
			content:   "# Comment\nadmin:password\n\nuser:secret\n",
			wantErr:   false,
			wantUsers: 2,
		},
		{
			name:      "with whitespace",
			content:   "  admin : password  \n  user : secret  \n",
			wantErr:   false,
			wantUsers: 2,
		},
		{
			name:      "malformed line - no colon",
			content:   "admin:password\ninvalid\n",
			wantErr:   true,
			wantUsers: 0,
		},
		{
			name:      "malformed line - too many colons",
			content:   "admin:pass:word\n",
			wantErr:   true,
			wantUsers: 0,
		},
		{
			name:      "malformed line - empty username",
			content:   ":password\n",
			wantErr:   true,
			wantUsers: 0,
		},
		{
			name:      "malformed line - empty password",
			content:   "admin:\n",
			wantErr:   true,
			wantUsers: 0,
		},
		{
			name:      "empty file",
			content:   "",
			wantErr:   true,
			wantUsers: 0,
		},
		{
			name:      "only comments",
			content:   "# Comment 1\n# Comment 2\n",
			wantErr:   true,
			wantUsers: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Reset users map
			users = make(map[string]string)

			// Create temp file
			tmpfile, err := os.CreateTemp("", "users-*.txt")
			if err != nil {
				t.Fatal(err)
			}
			defer os.Remove(tmpfile.Name())

			if _, err := tmpfile.Write([]byte(tt.content)); err != nil {
				t.Fatal(err)
			}
			if err := tmpfile.Close(); err != nil {
				t.Fatal(err)
			}

			// Test LoadCredentials
			err = LoadCredentials(tmpfile.Name())
			if (err != nil) != tt.wantErr {
				t.Errorf("LoadCredentials() error = %v, wantErr %v", err, tt.wantErr)
			}

			if !tt.wantErr && len(users) != tt.wantUsers {
				t.Errorf("loaded %d users, want %d", len(users), tt.wantUsers)
			}
		})
	}
}

func TestLoadCredentials_MissingFile(t *testing.T) {
	// Reset users map
	users = make(map[string]string)

	// Try to load non-existent file
	err := LoadCredentials("/nonexistent/path/to/users.txt")
	if err == nil {
		t.Error("LoadCredentials() expected error for missing file, got nil")
	}
}

func TestValidateCredentials(t *testing.T) {
	// Setup: Load test credentials
	users = make(map[string]string)
	tmpfile, err := os.CreateTemp("", "users-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	content := "admin:password\nuser:secret\n"
	if _, err := tmpfile.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	if err := LoadCredentials(tmpfile.Name()); err != nil {
		t.Fatalf("Failed to load test credentials: %v", err)
	}

	tests := []struct {
		name     string
		username string
		password string
		want     bool
	}{
		{
			name:     "valid credentials - admin",
			username: "admin",
			password: "password",
			want:     true,
		},
		{
			name:     "valid credentials - user",
			username: "user",
			password: "secret",
			want:     true,
		},
		{
			name:     "invalid username",
			username: "nonexistent",
			password: "password",
			want:     false,
		},
		{
			name:     "invalid password",
			username: "admin",
			password: "wrongpassword",
			want:     false,
		},
		{
			name:     "empty username",
			username: "",
			password: "password",
			want:     false,
		},
		{
			name:     "empty password",
			username: "admin",
			password: "",
			want:     false,
		},
		{
			name:     "both empty",
			username: "",
			password: "",
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ValidateCredentials(tt.username, tt.password)
			if got != tt.want {
				t.Errorf("ValidateCredentials(%q, %q) = %v, want %v", tt.username, tt.password, got, tt.want)
			}
		})
	}
}

func TestLoadCredentials_Integration(t *testing.T) {
	// Test loading the example users.txt file if it exists
	usersFile := filepath.Join("..", "users.txt")
	if _, err := os.Stat(usersFile); os.IsNotExist(err) {
		t.Skip("users.txt not found, skipping integration test")
	}

	// Reset users map
	users = make(map[string]string)

	err := LoadCredentials(usersFile)
	if err != nil {
		t.Fatalf("Failed to load users.txt: %v", err)
	}

	// Verify at least the example users are loaded
	if len(users) < 2 {
		t.Errorf("Expected at least 2 users in users.txt, got %d", len(users))
	}

	// Verify example credentials work
	if !ValidateCredentials("admin", "password") {
		t.Error("Expected admin:password to be valid")
	}
	if !ValidateCredentials("user", "secret") {
		t.Error("Expected user:secret to be valid")
	}
}
