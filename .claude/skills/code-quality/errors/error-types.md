---
name: error-types
description: "Designing error values: plain vs sentinel vs custom type, errors.Is/errors.As, the typed-nil trap, errors as enums. The choice hinges on whether the caller must branch on the failure. Use when a caller needs to react to a specific error; otherwise a plain error is the whole answer."
phase: [design, implement]
category: code-quality/errors
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Error Types

## Overview

Before designing an error, answer one question: **does the caller need to act differently depending on what went wrong?** If not, a plain `errors.New` or `fmt.Errorf` is the whole answer. If so, you owe them either a sentinel or a typed error — and whichever you choose becomes part of your public API.

## The Decision

```
Does the caller need to branch on this error?
├── No ─────────────────────────────► errors.New / fmt.Errorf
└── Yes ─► Do they need data from it?
           ├── No  ──────────────────► Sentinel:    var ErrFoo = errors.New("foo")
           └── Yes ──────────────────► Custom type: type FooError struct{ ... }
```

Most errors land in the first bucket. Don't build machinery nobody uses.

## Plain Errors

The default. No caller can match on these, which is exactly right when there's nothing to match.

```go
// ✅ Good - Static message
var errShuttingDown = errors.New("server is shutting down")

// ✅ Good - Dynamic message, one-off
return fmt.Errorf("port %d out of range", port)
```

Declare static errors once at package level rather than allocating a fresh one at every call. Note the `err` prefix on unexported sentinels — this is the one exception to the `_` prefix rule for unexported globals.

```go
// ❌ Bad - Allocates on every call, and can't be matched
func check(s string) error {
    if s == "" {
        return errors.New("empty string")
    }
    return nil
}

// ✅ Good
var errEmpty = errors.New("empty string")

func check(s string) error {
    if s == "" {
        return errEmpty
    }
    return nil
}
```

## Sentinel Errors

A sentinel is a package-level `error` value that callers compare against with `errors.Is`. Use one when the *fact* of a specific failure matters but no additional data does.

```go
package store

// ErrNotFound is returned when the requested key does not exist.
// Callers should match it with errors.Is.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned when a write would violate a uniqueness
// constraint. The write did not occur; retrying will not help.
var ErrConflict = errors.New("conflict")

func (s *Store) Get(ctx context.Context, key string) ([]byte, error) {
    v, ok := s.m[key]
    if !ok {
        return nil, fmt.Errorf("get %q: %w", key, ErrNotFound)
    }
    return v, nil
}
```

Callers:

```go
v, err := s.Get(ctx, key)
switch {
case errors.Is(err, store.ErrNotFound):
    return defaultValue, nil       // recoverable: use a default
case err != nil:
    return nil, err                // unexpected: propagate
}
```

Three rules for sentinels:

1. **Name them `Err…`** — `ErrNotFound`, not `NotFoundError` (that suffix is for *types*).
2. **Document them.** An exported sentinel is a promise; say what triggers it and what the caller should do.
3. **Keep them few.** Every sentinel is API surface you must keep returning forever.

Sentinels carry no context, which is their limitation:

```go
// The caller knows "not found" — but not found *where*? With what key?
// You cannot attach that to a sentinel without a custom type.
var ErrNotFound = errors.New("not found")
```

## Custom Error Types

When callers need **data** from the error — a field name, a retry-after duration, an HTTP status — define a type.

```go
// ✅ Good - The caller can read Field and Value off the error
type ValidationError struct {
    Field string
    Value any
    Msg   string
}

func (e *ValidationError) Error() string {
    return fmt.Sprintf("invalid %s: %s (got %v)", e.Field, e.Msg, e.Value)
}
```

Extract it with `errors.As`, which searches the whole chain:

```go
var verr *ValidationError
if errors.As(err, &verr) {
    // Now you have structured access, even if err was wrapped several times.
    http.Error(w, verr.Msg, http.StatusBadRequest)
    metrics.ValidationFailure.WithLabelValues(verr.Field).Inc()
    return
}
```

### Implement `Unwrap` When You Hold a Cause

If your type wraps another error, expose it so `errors.Is`/`As` can see through.

```go
// ✅ Good - Both a typed error and a transparent link in the chain
type QueryError struct {
    Query string
    Err   error   // the underlying cause
}

func (e *QueryError) Error() string {
    return fmt.Sprintf("query %q: %v", e.Query, e.Err)
}

func (e *QueryError) Unwrap() error { return e.Err }
```

Now both of these work on the same value:

```go
var qerr *QueryError
errors.As(err, &qerr)                  // → the Query string
errors.Is(err, context.DeadlineExceeded) // → sees through Unwrap to the cause
```

### Implement `Is` for Custom Matching

Rarely needed, but useful when equality isn't identity:

```go
type HTTPError struct {
    Code int
}

func (e *HTTPError) Error() string { return http.StatusText(e.Code) }

// Is reports whether target is an HTTPError with the same code.
func (e *HTTPError) Is(target error) bool {
    t, ok := target.(*HTTPError)
    return ok && t.Code == e.Code
}

// Now this matches any 404, regardless of which instance:
if errors.Is(err, &HTTPError{Code: 404}) { ... }
```

### Use Pointer Receivers

Define `Error()` on `*T`, not `T`. With a value receiver, both `T` and `*T` satisfy `error`, and `errors.As` targets get confusing fast.

```go
// ✅ Good
func (e *ValidationError) Error() string { ... }
return &ValidationError{Field: "email"}

// ❌ Risky - Now ValidationError and *ValidationError are both errors
func (e ValidationError) Error() string { ... }
```

## The Typed-Nil Trap

This is the single nastiest error bug in Go. A nil *pointer* stored in an `error` interface is **not** a nil interface.

```go
// ❌ Bad - Returns a non-nil error even on success
func do() error {
    var e *ValidationError  // nil pointer
    if somethingWrong {
        e = &ValidationError{Field: "name"}
    }
    return e  // if e is nil, this is (*ValidationError)(nil) — NOT nil!
}

if err := do(); err != nil {
    // This ALWAYS fires. err holds a type (*ValidationError) with a nil value,
    // and an interface is only nil when BOTH type and value are nil.
    log.Fatal(err)  // prints "<nil>"
}
```

Never declare a concrete error pointer and return it directly. Return `error`, and return a literal `nil`:

```go
// ✅ Good
func do() error {
    if somethingWrong {
        return &ValidationError{Field: "name"}
    }
    return nil  // an honest nil interface
}
```

`golangci-lint`'s `nilnil` and `nilerr` checkers catch some of these; the discipline above prevents all of them.

## Never Match on Strings

```go
// ❌ Bad - Breaks on any rewording, in any dependency, forever
if strings.Contains(err.Error(), "not found") { ... }
if err.Error() == "connection refused" { ... }
```

`err.Error()` is for humans and logs. It is not a stable interface. If you find yourself reaching for string matching, the package you're calling failed to give you a sentinel or a type — and the fix is to add one, not to parse prose.

## Errors as Enums

When one error has a small closed set of causes, a typed code beats a fleet of sentinels.

```go
type ErrorCode int

const (
    CodeUnknown ErrorCode = iota
    CodeNotFound
    CodeConflict
    CodeRateLimited
)

type APIError struct {
    Code       ErrorCode
    Message    string
    RetryAfter time.Duration  // meaningful only for CodeRateLimited
}

func (e *APIError) Error() string { return e.Message }

// Caller gets structured, exhaustive handling:
var aerr *APIError
if errors.As(err, &aerr) {
    switch aerr.Code {
    case CodeRateLimited:
        time.Sleep(aerr.RetryAfter)
        return retry()
    case CodeNotFound:
        return nil, nil
    default:
        return nil, err
    }
}
```

## Checklist

- [ ] Most errors are plain `fmt.Errorf` — no sentinel, no type
- [ ] Sentinels exist only where callers actually branch, and are named `Err…`
- [ ] Custom types exist only where callers need data, and are named `…Error`
- [ ] Every exported sentinel and error type is documented as part of the API
- [ ] Custom types implement `Unwrap` when they hold a cause
- [ ] `Error()` is on a pointer receiver
- [ ] No function returns a concrete error pointer type (typed-nil trap)
- [ ] No string matching on `err.Error()`
- [ ] Static errors are package-level, not allocated per call

## Related

- [error-handling.md](error-handling.md) — handle each error once
- [error-wrapping.md](error-wrapping.md) — `%w` vs `%v`
- [panic-and-recover.md](panic-and-recover.md) — when not to return an error at all
