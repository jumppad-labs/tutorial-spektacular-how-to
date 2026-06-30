# Dependency Injection

All dependencies (database handles, clients, config, loggers) must be passed
explicitly to the code that uses them. Do **not** store shared state in
package-level globals or expose it through accessor functions.

**Disallowed** — a global `*sql.DB` reached through a getter:

```go
// package database
var db *sql.DB              // hidden global state

func Init(dbPath string) error { /* sets db */ }
func GetDB() *sql.DB { return db }   // non-idiomatic accessor

// package data — implicitly couples to the global
func GetMonster(name string) (*models.Monster, bool) {
    row := database.GetDB().QueryRow(...)
    ...
}
```

**Required** — a struct that holds its dependencies, with methods:

```go
// package data
type Store struct {
    db *sql.DB
}

func NewStore(db *sql.DB) *Store {
    return &Store{db: db}
}

func (s *Store) GetMonster(ctx context.Context, name string) (*models.Monster, error) {
    ...
}
```

Construct dependencies once at the composition root (`main`) and pass them
down. This keeps coupling explicit, lets each test create its own isolated
instance (e.g. a fresh `:memory:` database), and permits `t.Parallel()`.

Avoid `Get`-prefixed accessors (Effective Go): name it `DB()` if a reader is
genuinely needed, but prefer injecting the dependency itself.

## Depend on interfaces, not concrete types

Methods and functions should accept the smallest interface that captures what
they actually use, rather than a concrete type. This lets tests substitute a
mock or fake without touching production code.

**Concrete dependency** — hard to test, can only ever be the real `*Store`:

```go
type Handler struct {
    store *Store
}

func (h *Handler) GetMonster(ctx context.Context, name string) (*models.Monster, error) {
    return h.store.GetMonster(ctx, name)
}
```

**Interface dependency** — the handler depends only on the behaviour it needs,
so a test can inject a stub:

```go
type MonsterStore interface {
    GetMonster(ctx context.Context, name string) (*models.Monster, error)
}

type Handler struct {
    store MonsterStore
}
```

Define the interface in the consuming package (where it is used), not alongside
the implementation — Go interfaces are satisfied implicitly, so the concrete
`*Store` needs no changes to satisfy `MonsterStore`. Keep interfaces narrow:
prefer several small, role-specific interfaces over one wide one.

This is the default, not an absolute. A single interface that several consumers
all need can reasonably live in its own package, and occasionally a producer
owns the contract when there is genuinely one well-known abstraction (e.g.
`io.Reader`). Lean consumer-side; don't treat producer-side as forbidden.

## Accept interfaces, return concrete types

The corollary to the above: a constructor like `NewStore` should **return the
concrete type** (`*Store`), not an interface.

```go
func NewStore(db *sql.DB) *Store { ... }   // not: func NewStore(...) MonsterStore
```

Returning the concrete type gives callers the full API and lets *each* of them
declare the narrow interface it actually needs. Returning an interface
prematurely locks every caller into one abstraction and hides methods they may
legitimately want — the "preemptive interface" anti-pattern.

Return an interface only when it is deliberate:

- The constructor must choose among **multiple implementations** at construction
  time (a factory): `func New(cfg Config) Backend`.
- The type is meant to be **opaque** and its only useful contract is the
  interface — as the standard library does with `errors.New` (returns `error`)
  or `net.Pipe` (returns `net.Conn`).

Outside those cases, return the concrete type by default.
