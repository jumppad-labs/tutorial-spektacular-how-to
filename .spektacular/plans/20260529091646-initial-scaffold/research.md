# Research: 20260529091646-initial-scaffold

## Alternatives considered and rejected

### Alternative 1: Use external web framework (gin, echo, chi)
**Rejected**: Spec explicitly requires "Use only Go standard library with no external dependencies". While frameworks would simplify routing and middleware, they violate the constraint.

### Alternative 2: Use external database (SQLite, PostgreSQL)
**Rejected**: Spec explicitly states "Must not use any external data stores" and "Store monster data in-memory (no external database)".

### Alternative 3: Use JWT or OAuth for authentication
**Rejected**: Spec specifies "Use simple basic authentication for user credential validation". Basic auth is simpler and sufficient for the requirements.

## Chosen approach — evidence

This is a **greenfield implementation** — no existing Go code in the repository. The project will be built from scratch using only Go standard library.

### HTTP Server
- `net/http` package provides `http.Server`, `http.Handler`, `http.HandlerFunc` for building HTTP APIs
- `http.ListenAndServe()` for starting the server
- Standard library reference: https://pkg.go.dev/net/http

### Basic Authentication
- `net/http` provides `Request.BasicAuth()` method to extract username/password from Authorization header
- Returns username, password, and ok boolean
- Standard library reference: https://pkg.go.dev/net/http#Request.BasicAuth

### JSON Encoding
- `encoding/json` package for marshaling monster stat blocks to JSON responses
- `json.NewEncoder(w).Encode(data)` for writing JSON to response
- Standard library reference: https://pkg.go.dev/encoding/json

### In-Memory Data Storage
- Go map (`map[string]Monster`) for storing monster data indexed by name
- Case-insensitive lookup can be achieved by normalizing keys to lowercase
- No external dependencies needed

### D&D 5e SRD Monster Stat Block Structure
Based on D&D 5e System Reference Document, a monster stat block includes:
- Name
- Size, Type, Alignment
- Armor Class
- Hit Points (with dice formula)
- Speed
- Ability Scores (STR, DEX, CON, INT, WIS, CHA)
- Saving Throws (optional)
- Skills (optional)
- Damage Vulnerabilities/Resistances/Immunities (optional)
- Condition Immunities (optional)
- Senses
- Languages
- Challenge Rating
- Special Traits (optional)
- Actions
- Legendary Actions (optional)

## Files examined

None — this is a greenfield project with no existing Go code.

## External references

- Go net/http package documentation: https://pkg.go.dev/net/http — HTTP server and basic auth support
- Go encoding/json package documentation: https://pkg.go.dev/encoding/json — JSON marshaling for API responses
- D&D 5e System Reference Document: https://dnd.wizards.com/resources/systems-reference-document — Monster stat block format and SRD monster list

## Prior plans / specs consulted

- `spektacular plan file list` returned empty — no prior plans exist
- This is the initial scaffold spec

## Confirmed decisions

**User confirmed the following approach:**
1. **User credentials**: Hardcoded map of username/password pairs
2. **Monster data**: Hardcoded subset of SRD monsters in the code
3. **API endpoint**: Single endpoint `GET /monsters/{name}`
4. **Case sensitivity**: Case-insensitive monster name lookups
5. **Error responses**: Standard HTTP status codes (401 for auth failure, 404 for monster not found) with simple JSON error messages

## Rehydration cues

To rebuild context from cold:
1. Read spec: `spektacular spec file read 20260529091646-initial-scaffold.md`
2. Read this research.md
3. Review Go stdlib docs for net/http and encoding/json
4. Review D&D 5e SRD for monster stat block structure

## Key discoveries summary

- **Greenfield project**: No existing code, building from scratch
- **Go stdlib sufficient**: net/http provides everything needed for HTTP server and basic auth
- **Simple architecture**: HTTP server → auth middleware → monster lookup handler → JSON response
- **In-memory storage**: Go map is sufficient for storing monster data
- **SRD compliance**: Must only include monsters from D&D 5e SRD to meet licensing constraint
- **Case-insensitive lookup**: Normalize monster names to lowercase for better UX
