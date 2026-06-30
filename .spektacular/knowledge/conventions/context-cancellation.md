# Context Cancellation

Any function that performs I/O or otherwise blocks — database queries, HTTP
calls, file operations — must accept a `context.Context` as its first
parameter and thread it through to the underlying call.

- Use the `...Context` variants of `database/sql`: `QueryRowContext`,
  `QueryContext`, `ExecContext`, `PrepareContext`, `BeginTx`.
- Propagate the request's context from the HTTP handler (`r.Context()`) all
  the way down, so client disconnects and timeouts cancel in-flight work.
- Never start a new root context (`context.Background()` /
  `context.TODO()`) in the middle of a call chain when a caller's context is
  available.

```go
func (s *Store) GetMonster(ctx context.Context, name string) (*models.Monster, error) {
    row := s.db.QueryRowContext(ctx, `SELECT ... WHERE LOWER(name) = LOWER(?)`, name)
    ...
}

// handler
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
    m, err := h.store.GetMonster(r.Context(), name)
    ...
}
```

This pairs naturally with dependency injection: injected dependencies make it
easy to thread a context through method calls rather than reaching into global
state that has no request scope