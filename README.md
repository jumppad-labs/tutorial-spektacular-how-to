# D&D 5e Monster API

A Go-based REST API that provides authenticated access to Dungeons & Dragons 5e monster stat blocks from the System Reference Document (SRD). Users authenticate with basic auth credentials and can retrieve complete monster information by name through a simple HTTP endpoint.

## Features

- **Authenticated API**: Basic authentication with file-based credential management
- **SRD Monster Data**: Access to D&D 5e monster stat blocks from the System Reference Document
- **Case-Insensitive Lookup**: Query monsters by name regardless of capitalization
- **JSON Responses**: Complete stat blocks returned in JSON format
- **Standard Library Only**: Built using only Go's standard library with no external dependencies

## Prerequisites

- Go 1.21 or later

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

### 2. Build the Application

```bash
go build
```

This creates an executable named `tutorial-spektacular-how-to`.

### 3. Run the Server

```bash
go run main.go
```

Or run the compiled binary:

```bash
./tutorial-spektacular-how-to
```

The server will start on port 8080 and display startup messages:

```
Credentials loaded successfully
Monster data initialized
Server starting on :8080
```

## API Usage

### Retrieve a Monster

Make a GET request to `/monsters/{name}` with basic authentication:

```bash
# Get a monster (case-insensitive)
curl -u admin:password http://localhost:8080/monsters/goblin

# Try different capitalizations
curl -u admin:password http://localhost:8080/monsters/Goblin
curl -u admin:password http://localhost:8080/monsters/GOBLIN

# Get a more complex monster
curl -u admin:password http://localhost:8080/monsters/orc

# Get a dragon (URL-encode spaces)
curl -u admin:password http://localhost:8080/monsters/Adult%20Red%20Dragon
```

### Example Response

```json
{
  "name": "Goblin",
  "size": "Small",
  "type": "humanoid",
  "alignment": "neutral evil",
  "armor_class": 15,
  "hit_points": 7,
  "hit_dice": "2d6",
  "speed": {
    "walk": 30
  },
  "strength": 8,
  "dexterity": 14,
  "constitution": 10,
  "intelligence": 10,
  "wisdom": 8,
  "charisma": 8,
  "skills": {
    "stealth": 6
  },
  "senses": {
    "darkvision": 60
  },
  "languages": ["Common", "Goblin"],
  "challenge_rating": "1/4",
  "special_traits": [
    {
      "name": "Nimble Escape",
      "description": "The goblin can take the Disengage or Hide action as a bonus action on each of its turns."
    }
  ],
  "actions": [
    {
      "name": "Scimitar",
      "description": "Melee Weapon Attack: +4 to hit, reach 5 ft., one target. Hit: 5 (1d6 + 2) slashing damage."
    },
    {
      "name": "Shortbow",
      "description": "Ranged Weapon Attack: +4 to hit, range 80/320 ft., one target. Hit: 5 (1d6 + 2) piercing damage."
    }
  ]
}
```

### Error Responses

**Missing or Invalid Credentials (401 Unauthorized)**:
```bash
curl http://localhost:8080/monsters/goblin
# Response: {"error":"Unauthorized"}
```

**Monster Not Found (404 Not Found)**:
```bash
curl -u admin:password http://localhost:8080/monsters/unicorn
# Response: {"error":"Monster not found"}
```

## Available Monsters

The API loads monsters from the `monsters.json` file, which currently includes 10 SRD monsters:

- **Goblin** - Small humanoid, CR 1/8-1/4
- **Kobold** - Small humanoid, CR 1/8
- **Orc** - Medium humanoid, CR 1/2
- **Skeleton** - Medium undead, CR 1/4
- **Zombie** - Medium undead, CR 1/4
- **Wolf** - Medium beast, CR 1/4
- **Giant Rat** - Small beast, CR 1/8
- **Owlbear** - Large monstrosity, CR 3
- **Beholder** - Large aberration, CR 13
- **Adult Red Dragon** - Huge dragon, CR 17 (with legendary actions)

**Note**: If `monsters.json` is not found, the API will automatically fall back to a hardcoded set of 3 monsters (Goblin, Orc, Adult Red Dragon).

## Testing

Run the test suite:

```bash
# Run all tests
go test ./...

# Run tests with verbose output
go test -v ./...

# Run tests for a specific package
go test ./auth -v
go test ./data -v
go test ./handlers -v
```

All tests use Go's standard testing framework with table-driven test patterns.

## Project Structure

```
.
├── main.go              # Application entry point
├── users.txt            # User credentials file
├── auth/                # Authentication package
│   ├── credentials.go   # Credential loading and validation
│   ├── middleware.go    # HTTP authentication middleware
│   └── *_test.go        # Unit tests
├── data/                # Data storage package
│   ├── store.go         # In-memory monster store
│   └── *_test.go        # Unit tests
├── handlers/            # HTTP handlers package
│   ├── monsters.go      # Monster retrieval handler
│   └── *_test.go        # Unit tests
└── models/              # Data models package
    └── monster.go       # Monster data structures
```

## License & Attribution

This project uses monster data from the Dungeons & Dragons 5th Edition System Reference Document (SRD), which is available under the Open Gaming License (OGL). The SRD is provided by Wizards of the Coast.

**D&D 5e System Reference Document**: https://dnd.wizards.com/resources/systems-reference-document

## Development

### Adding New Monsters

To add new monsters, edit `data/store.go` and add new monster definitions to the `InitMonsters()` function following the existing pattern.

### Modifying Authentication

User credentials are managed through the `users.txt` file. To add or remove users, simply edit this file and restart the server.

### Running the Server on a Different Port

Currently, the server runs on port 8080. To change this, modify the port in `main.go`:

```go
http.ListenAndServe(":8080", nil)  // Change 8080 to your desired port
```

## Troubleshooting

**Server fails to start with "Failed to load credentials"**:
- Ensure `users.txt` exists in the same directory as the executable
- Check that the file format is correct (`username:password` per line)
- Verify the file is readable

**"Monster not found" for valid monsters**:
- Check the spelling of the monster name
- Remember that spaces in URLs must be encoded as `%20`
- Monster names are case-insensitive

**Authentication always fails**:
- Verify credentials in `users.txt` match what you're using
- Ensure there are no extra spaces in the credentials file
- Check that the Authorization header is being sent correctly
