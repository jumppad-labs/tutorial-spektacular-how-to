# Context: 20260529091646-initial-scaffold

## Current State Analysis

This is a **greenfield implementation** starting from an empty repository. No existing Go code, no existing project structure, no existing tests. The implementation will create everything from scratch following Go standard library conventions and best practices.

**Key observations:**
- No `go.mod` file exists yet
- No package directories exist
- No prior Go code to integrate with or modify
- Clean slate allows optimal package structure from the start

## Per-Phase Technical Notes

### Phase 1.1: Initialize Go Module and Project Structure

**Complexity**: Low  
**Token estimate**: ~2k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `go.mod` at project root
   - Initialize with `go mod init github.com/jumppad-labs/tutorial-spektacular-how-to`
   - Set Go version to 1.21 or later
   - Command: `go mod init github.com/jumppad-labs/tutorial-spektacular-how-to`

2. Create directory structure:
   - `models/` - for data structures
   - `data/` - for in-memory storage
   - `auth/` - for authentication logic
   - `handlers/` - for HTTP handlers
   - Commands: `mkdir -p models data auth handlers`

**Implementation notes:**
- Use `go mod init` command to create go.mod
- Create empty directories (no placeholder files needed in Go)
- No code files yet, just structure
- Verify with `go build` (should succeed with no files to build)

---

### Phase 1.2: Implement Monster Data Models

**Complexity**: Low  
**Token estimate**: ~3k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `models/monster.go`
   - Define `Monster` struct with all D&D 5e fields:
     - Basic info: `Name string`, `Size string`, `Type string`, `Alignment string`
     - Combat stats: `ArmorClass int`, `HitPoints int`, `HitDice string`
     - Speed: `Speed map[string]int` for different movement types
     - Ability scores: `Strength int`, `Dexterity int`, `Constitution int`, `Intelligence int`, `Wisdom int`, `Charisma int`
     - Optional: `SavingThrows map[string]int`, `Skills map[string]int`
     - Optional: `DamageVulnerabilities []string`, `DamageResistances []string`, `DamageImmunities []string`, `ConditionImmunities []string`
     - Senses: `Senses map[string]int`
     - Languages: `Languages []string`
     - Challenge: `ChallengeRating string`
     - Optional: `SpecialTraits []Trait`, `Actions []Action`, `LegendaryActions []Action`
   - Add JSON struct tags to all fields (e.g., `json:"name"`)
   - Use `omitempty` for optional fields
   
2. Define `Trait` struct in same file:
   - `Name string` with `json:"name"`
   - `Description string` with `json:"description"`

3. Define `Action` struct in same file:
   - `Name string` with `json:"name"`
   - `Description string` with `json:"description"`

**Implementation notes:**
- Use lowercase JSON field names for consistency
- Optional fields use `omitempty` tag to exclude from JSON when empty
- Keep all model types in single file for simplicity
- No business logic in models—pure data structures

---

### Phase 1.3: Implement In-Memory Data Store

**Complexity**: Medium  
**Token estimate**: ~4k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `data/store.go`
   - Define package-level variable: `var monsters = make(map[string]*models.Monster)`
   - Implement `GetMonster(name string) (*models.Monster, bool)`:
     - Normalize name to lowercase: `strings.ToLower(name)`
     - Look up in monsters map
     - Return monster pointer and true if found, nil and false otherwise
   - Implement `InitMonsters()`:
     - Create 3-5 hardcoded SRD monsters (e.g., Goblin, Orc, Adult Red Dragon)
     - For each monster, create complete Monster struct with all fields
     - Store in map with lowercase name as key: `monsters[strings.ToLower(m.Name)] = &m`

**Implementation notes:**
- Import `strings` for `ToLower()`
- Import `models` package for Monster type
- Hardcode complete stat blocks based on D&D 5e SRD
- Example monsters should have varying complexity (simple Goblin, medium Orc, complex Dragon)
- Store pointers to avoid copying large structs
- Call `InitMonsters()` from main on startup

---

## Milestone 2: Authentication Layer

### Phase 2.1: Implement File-Based Credential Loading

**Complexity**: Medium  
**Token estimate**: ~4k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `auth/credentials.go`
   - Define package-level variable: `var users = make(map[string]string)`
   - Implement `LoadCredentials(filepath string) error`:
     - Open file using `os.Open(filepath)`
     - Return error if file doesn't exist
     - Use `bufio.Scanner` to read file line by line
     - Parse each line expecting format: `username:password`
     - Split on `:` using `strings.Split(line, ":")`
     - Validate line has exactly 2 parts (username and password)
     - Store in users map: `users[username] = password`
     - Skip empty lines and lines starting with `#` (comments)
     - Return error for malformed lines
   - Implement `ValidateCredentials(username, password string) bool`:
     - Look up username in users map
     - Compare stored password with provided password
     - Return true if match, false otherwise
     - Handle empty username/password (return false)

2. Create example `users.txt` file at project root:
   - Format: one user per line as `username:password`
   - Include 2-3 example users:
     ```
     admin:password
     user:secret
     ```

**Implementation notes:**
- Import `os`, `bufio`, `strings` for file I/O
- Use simple string comparison (no hashing for this simple implementation)
- Empty credentials should fail validation
- File parsing should be robust (handle empty lines, comments, malformed lines)
- Return descriptive errors for debugging

**Example implementation:**
```go
package auth

import (
    "bufio"
    "fmt"
    "os"
    "strings"
)

var users = make(map[string]string)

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

func ValidateCredentials(username, password string) bool {
    if username == "" || password == "" {
        return false
    }
    storedPassword, exists := users[username]
    return exists && storedPassword == password
}
```

---

### Phase 2.2: Implement Authentication Middleware

**Complexity**: Medium  
**Token estimate**: ~3k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `auth/middleware.go`
   - Implement `RequireAuth(handler http.HandlerFunc) http.HandlerFunc`:
     - Return a new http.HandlerFunc that:
       - Calls `r.BasicAuth()` to extract username and password
       - If BasicAuth returns ok=false, write 401 response with JSON error
       - If credentials invalid (ValidateCredentials returns false), write 401 response
       - If credentials valid, call the wrapped handler
     - Use `w.Header().Set("Content-Type", "application/json")`
     - Use `w.Header().Set("WWW-Authenticate", "Basic realm=\"Monster API\"")`
     - Use `w.WriteHeader(http.StatusUnauthorized)` for 401
     - Use `json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})` for error body

**Implementation notes:**
- Import `net/http` and `encoding/json`
- Set WWW-Authenticate header for 401 responses
- Keep error messages simple and consistent
- Short-circuit on auth failure (don't call wrapped handler)

---

### Phase 2.3: Add Authentication Unit Tests

**Complexity**: Medium  
**Token estimate**: ~5k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `auth/credentials_test.go`
   - Test `LoadCredentials` with valid file
   - Test `LoadCredentials` with missing file (should return error)
   - Test `LoadCredentials` with malformed file (should return error)
   - Test `LoadCredentials` with empty file (should return error)
   - Test `ValidateCredentials` with valid credentials from loaded file
   - Test `ValidateCredentials` with invalid username (should return false)
   - Test `ValidateCredentials` with invalid password (should return false)
   - Test `ValidateCredentials` with empty credentials (should return false)
   - Use temporary test files created with `os.CreateTemp()` or `t.TempDir()`

2. Create `auth/middleware_test.go`
   - Test `RequireAuth` with missing Authorization header (should return 401)
   - Test `RequireAuth` with invalid credentials (should return 401)
   - Test `RequireAuth` with valid credentials (should call wrapped handler)
   - Use `httptest.NewRecorder()` to capture responses
   - Use `httptest.NewRequest()` to create test requests
   - Set Authorization header with `req.SetBasicAuth(username, password)`

**Implementation notes:**
- Use table-driven tests where appropriate
- Verify both status code and response body
- Test wrapped handler is called by checking a flag or counter
- Import `testing`, `net/http/httptest`, `os`, `path/filepath`
- Create temporary test credential files for file loading tests

**Example test for file loading:**
```go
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
            name:      "malformed line",
            content:   "admin:password\ninvalid\n",
            wantErr:   true,
            wantUsers: 0,
        },
        {
            name:      "empty file",
            content:   "",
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
```

---

## Milestone 3: HTTP API for Monster Retrieval

### Phase 3.1: Implement Monster Retrieval Handler

**Complexity**: Medium  
**Token estimate**: ~4k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `handlers/monsters.go`
   - Implement `GetMonsterHandler(w http.ResponseWriter, r *http.Request)`:
     - Extract monster name from URL path using `strings.TrimPrefix(r.URL.Path, "/monsters/")`
     - Call `data.GetMonster(name)` to retrieve monster
     - If not found, write 404 response with JSON error
     - If found, write 200 response with monster JSON
     - Set Content-Type header to application/json
     - Use `json.NewEncoder(w).Encode()` for JSON serialization

**Implementation notes:**
- Import `data` and `models` packages
- Import `net/http`, `encoding/json`, `strings`
- Handle empty monster name (return 400 or 404)
- Error response format: `{"error": "Monster not found"}`
- Success response is the Monster struct serialized to JSON

---

### Phase 3.2: Wire HTTP Server in Main

**Complexity**: Medium  
**Token estimate**: ~3k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `main.go` at project root
   - Implement `main()` function:
     - Call `auth.LoadCredentials("users.txt")` to load credentials from file
     - Handle error from LoadCredentials (log and exit if fails)
     - Call `data.InitMonsters()` to populate data store
     - Register route: `http.HandleFunc("/monsters/", auth.RequireAuth(handlers.GetMonsterHandler))`
     - Start server: `http.ListenAndServe(":8080", nil)`
     - Add log messages for startup and credential loading

2. Create example `users.txt` file at project root (if not created in Phase 2.1):
   - Format: `username:password` per line
   - Include 2-3 example users

**Implementation notes:**
- Import all necessary packages: `data`, `auth`, `handlers`, `net/http`, `log`
- Use port 8080 (could be made configurable later)
- Fail fast if credentials file cannot be loaded
- No graceful shutdown for simplicity
- Server runs indefinitely until killed

**Example implementation:**
```go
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
    
    // Register routes
    http.HandleFunc("/monsters/", auth.RequireAuth(handlers.GetMonsterHandler))
    
    // Start server
    log.Println("Server starting on :8080")
    if err := http.ListenAndServe(":8080", nil); err != nil {
        log.Fatal(err)
    }
}
```

---

### Phase 3.3: Add Handler Unit Tests

**Complexity**: Medium  
**Token estimate**: ~4k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `handlers/monsters_test.go`
   - Test `GetMonsterHandler` with valid monster name (should return 200 with JSON)
   - Test `GetMonsterHandler` with invalid monster name (should return 404)
   - Test `GetMonsterHandler` with case variations (should return 200 for all)
   - Test JSON response structure matches Monster struct
   - Use `httptest.NewRecorder()` and `httptest.NewRequest()`
   - Initialize test data with `data.InitMonsters()` in test setup

**Implementation notes:**
- Use table-driven tests for different monster names
- Verify response status code, Content-Type header, and JSON body
- Parse JSON response and verify key fields
- Test case-insensitive lookup with "Goblin", "goblin", "GOBLIN"
- Import `testing`, `net/http/httptest`, `encoding/json`

---

## Milestone 4: Test Coverage and Documentation

### Phase 4.1: Add Data Store Unit Tests

**Complexity**: Low  
**Token estimate**: ~3k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `data/store_test.go`
   - Test `GetMonster` with valid monster name (should return monster and true)
   - Test `GetMonster` with invalid monster name (should return nil and false)
   - Test `GetMonster` with case variations (should return same monster)
   - Test all hardcoded monsters are accessible
   - Call `InitMonsters()` in test setup

**Implementation notes:**
- Use table-driven tests for different monster names
- Verify returned monster has expected fields populated
- Test lowercase, uppercase, and mixed case variations
- Verify boolean return value is correct
- Import `testing`, `strings`

---

### Phase 4.2: Create README Documentation

**Complexity**: Low  
**Token estimate**: ~3k tokens  
**Agent strategy**: Single agent, sequential execution

**File changes:**

1. Create `README.md` at project root
   - Project title and description
   - Features section (authenticated API, SRD monsters, case-insensitive lookup, file-based credentials)
   - Prerequisites (Go 1.21+)
   - Setup instructions:
     - Create `users.txt` file with format `username:password` per line
     - Example users.txt content
   - Installation instructions (`git clone`, `cd`, `go build`)
   - Running the server (`go run main.go` or `./tutorial-spektacular-how-to`)
   - API usage section with curl examples:
     - Example with valid auth: `curl -u admin:password http://localhost:8080/monsters/goblin`
     - Example with invalid auth: `curl http://localhost:8080/monsters/goblin`
     - Example with non-existent monster: `curl -u admin:password http://localhost:8080/monsters/unicorn`
   - Testing instructions (`go test ./...`)
   - Available monsters list (Goblin, Orc, etc.)
   - Credentials file format documentation
   - License note (SRD compliance)

**Implementation notes:**
- Use markdown formatting
- Include actual curl commands that work
- List all hardcoded monsters
- Document the users.txt file format clearly
- Mention D&D 5e SRD licensing
- Include security note about plain text passwords
- Keep it concise but complete

**Example README section for credentials:**
```markdown
## Setup

### 1. Create Credentials File

Create a `users.txt` file in the project root with the following format:

```
# Comments start with #
username:password
admin:password
user:secret
```

Each line should contain one user in the format `username:password`. Empty lines and lines starting with `#` are ignored.

**Security Note**: This implementation stores passwords in plain text for simplicity. In a production environment, use proper password hashing (bcrypt, argon2, etc.).
```

---

### Phase 4.3: Verify All Acceptance Criteria

**Complexity**: Low  
**Token estimate**: ~2k tokens  
**Agent strategy**: Single agent, manual verification

**File changes:**

None - this is a verification phase

**Verification steps:**

1. Create `users.txt` file with test credentials
2. Run `go test ./...` and verify all tests pass
3. Start server with `go run main.go`
4. Verify credentials are loaded successfully (check log output)
5. Test authentication with curl:
   - Valid credentials from file should return 200
   - Invalid credentials should return 401
   - Missing credentials should return 401
6. Test monster retrieval:
   - Valid monster name should return complete stat block
   - Invalid monster name should return 404
   - Case variations should all work
7. Verify only SRD monsters are accessible
8. Test credential file error handling:
   - Missing file should prevent server startup
   - Malformed file should prevent server startup
9. Check README instructions work correctly

**Implementation notes:**
- This is primarily manual testing
- Document any issues found
- Verify all spec acceptance criteria are met:
  - ✓ Users can authenticate using username and password from file
  - ✓ Users can search for monsters by name and retrieve their complete stat block
  - ✓ The system will only return monsters from the Creative Commons System Reference Document
  - ✓ Authentication works with valid credentials
  - ✓ Authentication rejects invalid credentials
  - ✓ Monster retrieval returns complete stat blocks
  - ✓ Only SRD monsters are accessible

---

## Testing Strategy

The testing strategy follows Go standard testing practices with a focus on unit tests for each package:

1. **Models package**: No tests needed (pure data structures)
2. **Data package**: Unit tests for GetMonster function covering case-insensitive lookup and not-found scenarios
3. **Auth package**: Unit tests for LoadCredentials (file parsing, error handling) and ValidateCredentials, plus RequireAuth middleware tests
4. **Handlers package**: Unit tests using httptest for HTTP behavior verification
5. **Main package**: No unit tests (integration verified through manual E2E testing)

All tests use table-driven test patterns where appropriate and verify both success and error cases. File-based tests use temporary files to avoid test pollution.

## Project References

- Go standard library documentation: https://pkg.go.dev/std
- D&D 5e System Reference Document: https://dnd.wizards.com/resources/systems-reference-document
- Go HTTP testing: https://pkg.go.dev/net/http/httptest
- Go file I/O: https://pkg.go.dev/os and https://pkg.go.dev/bufio

## Token Management Strategy

| Tier | Token Budget | Agent Strategy |
|------|-------------|----------------|
| Low | ~10k | Single agent, sequential |
| Medium | ~25k | 2-3 parallel agents |
| High | ~50k+ | Parallel analysis, sequential integration |

All phases in this plan are Low or Medium complexity, suitable for single-agent sequential execution.

## Migration Notes

Not applicable - this is a greenfield implementation with no existing code to migrate.

## Performance Considerations

- **In-memory storage**: Fast lookups (O(1) map access) but limited by available RAM
- **Case normalization**: Minimal overhead (single string.ToLower call per lookup)
- **JSON serialization**: Standard library encoder is efficient for small-to-medium payloads
- **File-based credential loading**: One-time cost at startup, no runtime overhead
- **No connection pooling needed**: Standard library HTTP server handles concurrency automatically

For the initial implementation with 3-5 monsters and a small number of users, performance will be excellent. If the monster database or user base grows significantly, consider:
- Lazy loading of monster data
- Response caching
- Compression for large stat blocks
- More efficient credential storage (database, in-memory cache with TTL)
