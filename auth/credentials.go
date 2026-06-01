package auth

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

var users = make(map[string]string)

// LoadCredentials reads user credentials from a file and stores them in memory
// File format: username:password (one per line)
// Lines starting with # are treated as comments
// Empty lines are ignored
func LoadCredentials(filepath string) error {
	file, err := os.Open(filepath)
	if err != nil {
		return fmt.Errorf("failed to open credentials file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.Split(line, ":")
		if len(parts) != 2 {
			return fmt.Errorf("malformed line %d: expected format 'username:password'", lineNum)
		}

		username := strings.TrimSpace(parts[0])
		password := strings.TrimSpace(parts[1])

		if username == "" || password == "" {
			return fmt.Errorf("malformed line %d: username and password cannot be empty", lineNum)
		}

		users[username] = password
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading credentials file: %w", err)
	}

	if len(users) == 0 {
		return fmt.Errorf("no valid users found in credentials file")
	}

	return nil
}

// ValidateCredentials checks if the provided username and password match stored credentials
func ValidateCredentials(username, password string) bool {
	if username == "" || password == "" {
		return false
	}
	storedPassword, exists := users[username]
	return exists && storedPassword == password
}
