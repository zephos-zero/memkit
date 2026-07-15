---
name: error-wrapping
description: "Wrapping with %w (preserves the chain, expands your API contract) vs %v (flattens to text, severs it). The verb is an API decision, not formatting. Use when adding context to a returned error and deciding whether callers may match on the cause."
phase: [design, implement]
category: code-quality/errors
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Error Wrapping

## Overview

`fmt.Errorf` gives you two verbs for an error operand, and the choice between them is an API decision, not a formatting one. `%w` **wraps**: it preserves the original error so callers can match on it. `%v` **flattens**: it renders the error as text and severs the chain. Choosing `%w` by reflex silently expands your public contract.

## `%w` vs `%v`

| | `%w` | `%v` |
|---|------|------|
| Preserves the original | Yes | No |
| `errors.Is` / `errors.As` see through it | Yes | No |
| Callers can depend on the inner error | Yes | No |
| The inner error becomes part of your API | **Yes** | No |
| Use when | Callers must match the cause | Text is all the caller needs |

```go
// %w - The caller can now do errors.Is(err, sql.ErrNoRows)
return fmt.Errorf("load user %q: %w", id, err)

// %v - The caller sees only a message
return fmt.Errorf("load user %q: %v", id, err)
```

## Wrapping Is a Commitment

Once you wrap with `%w`, the inner error is reachable, which means callers *will* match on it — and you can no longer swap out your dependency without breaking them.

```go
// Your package wraps the driver's error:
func (s *Store) User(ctx context.Context, id string) (*User, error) {
    var u User
    err := s.db.QueryRowContext(ctx, q, id).Scan(&u.Name)
    if err != nil {
        return nil, fmt.Errorf("query user %q: %w", id, err)  // %w exposes sql.ErrNoRows
    }
    return &u, nil
}

// So a caller writes this, and it works:
if errors.Is(err, sql.ErrNoRows) { ... }

// Now you migrate from database/sql to pgx. sql.ErrNoRows is never
// returned again. The caller's check silently stops matching — and it
// still compiles. You broke them without a signature change.
```

The fix is to decide, deliberately, what your package promises:

```go
// ✅ Good - Translate at the boundary; promise your own sentinel
var ErrNotFound = errors.New("not found")

func (s *Store) User(ctx context.Context, id string) (*User, error) {
    var u User
    err := s.db.QueryRowContext(ctx, q, id).Scan(&u.Name)
    switch {
    case errors.Is(err, sql.ErrNoRows):
        return nil, fmt.Errorf("user %q: %w", id, ErrNotFound)  // wrap YOUR sentinel
    case err != nil:
        return nil, fmt.Errorf("query user %q: %v", id, err)    // %v: driver detail is not API
    }
    return &u, nil
}
```

Now `errors.Is(err, store.ErrNotFound)` is a documented, stable contract, and the driver stays an implementation detail you can change.

## When to Use `%v`

Use `%v` at **system boundaries** and whenever the inner error is an implementation detail.

```go
// ✅ Good - The caller cannot act on a JSON syntax error's internals
func parseConfig(b []byte) (*Config, error) {
    var c Config
    if err := json.Unmarshal(b, &c); err != nil {
        return nil, fmt.Errorf("parse config: %v", err)
    }
    return &c, nil
}

// ✅ Good - Don't leak internal errors across a service boundary
func (h *Handler) handle(w http.ResponseWriter, r *http.Request) {
    if err := h.svc.Do(r.Context()); err != nil {
        h.log.Error("do", "err", err)          // full chain to the logs
        http.Error(w, "internal error", 500)   // opaque to the client
        return
    }
}
```

## When to Use `%w`

Use `%w` when a caller has a **legitimate reason to branch** on the cause.

```go
// ✅ Good - Callers genuinely need to distinguish these
var (
    ErrNotFound     = errors.New("not found")
    ErrConflict     = errors.New("conflict")
    ErrUnauthorized = errors.New("unauthorized")
)

// Caller:
switch {
case errors.Is(err, store.ErrNotFound):
    http.Error(w, "not found", http.StatusNotFound)
case errors.Is(err, store.ErrConflict):
    http.Error(w, "conflict", http.StatusConflict)
case err != nil:
    http.Error(w, "internal error", http.StatusInternalServerError)
}
```

Also wrap when you're a **transparent middle layer** — retry logic, transactions, middleware — that shouldn't obscure what happened underneath.

```go
// ✅ Good - retry must not hide the underlying cause
func (p Policy) Do(ctx context.Context, f func() error) error {
    var err error
    for attempt := range p.MaxAttempts {
        if err = f(); err == nil {
            return nil
        }
        if !p.retryable(err) {
            return err  // pass through untouched
        }
        ...
    }
    return fmt.Errorf("after %d attempts: %w", p.MaxAttempts, err)
}
```

## Placement: `%w` Goes Last

Put the verb at the end so the chain reads outermost-to-innermost.

```go
// ✅ Good
return fmt.Errorf("charge order %q: %w", orderID, err)
// → charge order "o42": card declined

// ❌ Awkward - The chain reads backwards
return fmt.Errorf("%w: while charging order %q", err, orderID)
// → card declined: while charging order "o42"
```

## Wrapping Multiple Errors

Since Go 1.20, `fmt.Errorf` accepts several `%w` verbs, and `errors.Join` collects a set. `errors.Is` matches against any of them.

```go
// ✅ Good - Two independent causes
return fmt.Errorf("close pipeline: %w; %w", writeErr, flushErr)

// ✅ Good - Accumulate validation failures
func (c *Config) Validate() error {
    var errs []error
    if c.Addr == "" {
        errs = append(errs, errors.New("addr is required"))
    }
    if c.Timeout <= 0 {
        errs = append(errs, errors.New("timeout must be positive"))
    }
    return errors.Join(errs...)  // nil if errs is empty
}
```

`errors.Join` returns `nil` when every element is `nil`, so the accumulate-then-join shape needs no special-casing.

## Don't Wrap Just to Wrap

If you add no information, don't add a layer. A wrap that says only "error" makes the chain longer and no more useful.

```go
// ❌ Bad - Three layers, zero added information
func a() error {
    if err := b(); err != nil {
        return fmt.Errorf("b failed: %w", err)
    }
    return nil
}
func b() error {
    if err := c(); err != nil {
        return fmt.Errorf("c failed: %w", err)
    }
    return nil
}
// → "a failed: b failed: c failed: connection refused"

// ✅ Good - Return it untouched when you have nothing to add
func a() error {
    return b()
}
```

A useful test: would the extra text help someone reading the log at 3am? "b failed" doesn't. `charge order "o42" for 1999 cents` does.

## Checking Wrapped Errors

Always use `errors.Is` / `errors.As`. Never compare with `==`, and never match on strings.

```go
// ❌ Bad - Breaks the moment anyone wraps the error
if err == sql.ErrNoRows { ... }

// ❌ Bad - Matching on message text; breaks on any rewording
if strings.Contains(err.Error(), "not found") { ... }

// ✅ Good - Traverses the whole chain
if errors.Is(err, sql.ErrNoRows) { ... }

// ✅ Good - Extracts a typed error from anywhere in the chain
var verr *ValidationError
if errors.As(err, &verr) {
    log.Warn("invalid input", "field", verr.Field)
}
```

See [error-types.md](error-types.md) for designing the errors on the other side of these checks.

## Decision Flow

```
Does the caller need to programmatically branch on the cause?
├── No  → %v   (or return unwrapped if you add nothing)
└── Yes → Is the cause yours to promise?
          ├── Yes (your sentinel / your type) → %w
          └── No  (a dependency's error)      → translate to your own, then %w
```

## Checklist

- [ ] `%w` only where callers must match; `%v` elsewhere
- [ ] Dependency errors translated at the boundary, not leaked with `%w`
- [ ] Every exported sentinel that callers may match is documented
- [ ] `%w` placed at the end of the format string
- [ ] No layer wraps without adding information
- [ ] All checks use `errors.Is` / `errors.As`, never `==` or string matching
- [ ] `errorlint` enabled in `golangci-lint`

## Related

- [error-handling.md](error-handling.md) — handle each error once
- [error-types.md](error-types.md) — sentinels vs custom types
