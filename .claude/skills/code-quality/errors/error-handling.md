---
name: error-handling
description: "Core error-handling discipline: handle each error exactly once, never discard silently, guard clauses, and why os.Exit/log.Fatal belong only in main. The most-reviewed area of any Go codebase; start here for error work. For the shape of error values see error-types.md, for wrapping see error-wrapping.md."
phase: [implement]
category: code-quality/errors
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Error Handling

## Overview

Errors are values, and handling one means *deciding what to do about it*. The single most common error-handling bug in Go codebases is not failing to handle an error — it's handling the same error twice, so the same failure appears three times in the logs and the caller still has to deal with it.

## The Central Rule: Handle Each Error Exactly Once

Handling an error means doing exactly one of these:

1. **Return it** (possibly wrapped) — the caller decides.
2. **Handle it** — log it, retry it, fall back, degrade.
3. **Deliberately ignore it** — with an explicit `_` and a comment saying why.

Doing two of these to the same error is a bug.

```go
// ❌ Bad - Logged here AND returned. The caller logs it too.
// One failure, three log lines, no extra information.
func (s *Store) Get(ctx context.Context, id string) (*User, error) {
    u, err := s.db.QueryUser(ctx, id)
    if err != nil {
        log.Printf("failed to query user %s: %v", id, err)
        return nil, err
    }
    return u, nil
}

// ✅ Good - Add context and return. The caller owns the decision.
func (s *Store) Get(ctx context.Context, id string) (*User, error) {
    u, err := s.db.QueryUser(ctx, id)
    if err != nil {
        return nil, fmt.Errorf("query user %q: %w", id, err)
    }
    return u, nil
}

// ✅ Good - Handle it: this is the top of the stack, so log and move on.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    u, err := h.store.Get(r.Context(), chi.URLParam(r, "id"))
    if err != nil {
        h.log.Error("get user", "err", err)
        http.Error(w, "internal error", http.StatusInternalServerError)
        return
    }
    json.NewEncoder(w).Encode(u)
}
```

## Never Discard Errors Silently

```go
// ❌ Bad - The error vanishes
json.Unmarshal(data, &cfg)
f.Close()

// ❌ Bad - Blank identifier with no justification
_, _ = io.Copy(dst, src)

// ✅ Good - Handle it
if err := json.Unmarshal(data, &cfg); err != nil {
    return fmt.Errorf("parse config: %w", err)
}

// ✅ Good - Explicitly ignored, with a reason
// The response body is fully drained above; a Close error here
// cannot affect correctness and would only add log noise.
_ = resp.Body.Close()
```

`errcheck` (bundled in `golangci-lint`) fails the build on unchecked errors, which forces this decision to be made consciously.

### Deferred `Close` on Writers Is Not Free

For anything you *write* to, a failed `Close` can mean lost data — a buffered flush failed, a commit didn't land. Do not discard it.

```go
// ❌ Bad - A failed flush on Close silently corrupts the output file
func writeReport(path string, r *Report) error {
    f, err := os.Create(path)
    if err != nil {
        return err
    }
    defer f.Close()  // error dropped; file may be truncated
    return json.NewEncoder(f).Encode(r)
}

// ✅ Good - Named return lets the deferred Close report failure
func writeReport(path string, r *Report) (err error) {
    f, err := os.Create(path)
    if err != nil {
        return fmt.Errorf("create %q: %w", path, err)
    }
    defer func() {
        if cerr := f.Close(); cerr != nil && err == nil {
            err = fmt.Errorf("close %q: %w", path, cerr)
        }
    }()

    if err := json.NewEncoder(f).Encode(r); err != nil {
        return fmt.Errorf("encode report: %w", err)
    }
    return nil
}
```

For read-only handles, `defer f.Close()` with a dropped error is fine — say so in a comment if `errcheck` is configured strictly.

## Error Messages

Error strings are lowercase, unpunctuated, and get concatenated into a chain. Write them as fragments that read well in the middle of a sentence.

```go
// ❌ Bad - Capitalized and punctuated; reads badly when wrapped
errors.New("Failed to connect to the database.")
// → "handle request: Failed to connect to the database.: dial tcp: refused"

// ✅ Good
errors.New("connect to database")
// → "handle request: connect to database: dial tcp: refused"
```

### Drop "failed to"

Every error is a failure. Saying so in each layer produces a chain that is mostly the word "failed."

```go
// ❌ Bad
return fmt.Errorf("failed to fetch user: %w", err)
// → "failed to handle request: failed to fetch user: failed to query: ..."

// ✅ Good - Each layer adds only new information
return fmt.Errorf("fetch user %q: %w", id, err)
// → "handle request: fetch user \"u123\": query: dial tcp: refused"
```

### Add Information, Not Noise

Wrap only when you have something to add — usually the operation and its inputs.

```go
// ❌ Bad - Adds nothing the caller didn't know
if err := s.db.Ping(ctx); err != nil {
    return fmt.Errorf("error: %w", err)
}

// ❌ Bad - Redundant: the underlying error already says "no such file"
if _, err := os.Open(path); err != nil {
    return fmt.Errorf("could not open the file: %w", err)
}

// ✅ Good - Adds the identifier the caller needs to debug
if err := s.charge(ctx, orderID, amount); err != nil {
    return fmt.Errorf("charge order %q for %d cents: %w", orderID, amount, err)
}
```

Note that `os` errors already contain the path, so `os.Open` failures rarely need the filename added again.

## Guard Clauses: Handle Errors First

Keep the happy path at the leftmost indentation. Errors and special cases return early.

```go
// ❌ Bad - The success path is buried
func process(o *Order) error {
    if o != nil {
        if o.Valid() {
            if o.Total > 0 {
                return submit(o)
            } else {
                return errors.New("non-positive total")
            }
        } else {
            return errors.New("invalid order")
        }
    }
    return errors.New("nil order")
}

// ✅ Good - Errors leave immediately; the happy path reads straight down
func process(o *Order) error {
    if o == nil {
        return errors.New("nil order")
    }
    if !o.Valid() {
        return errors.New("invalid order")
    }
    if o.Total <= 0 {
        return errors.New("non-positive total")
    }
    return submit(o)
}
```

## `os.Exit` and `log.Fatal` Belong Only in `main`

Both skip every deferred function. A `log.Fatal` buried in a library kills the process without flushing buffers, releasing locks, or rolling back transactions — and makes the function untestable, since the test binary exits too.

```go
// ❌ Bad - A library that can kill the program
package store

func New(dsn string) *Store {
    db, err := sql.Open("postgres", dsn)
    if err != nil {
        log.Fatalf("open db: %v", err)  // no defers run; caller has no say
    }
    return &Store{db: db}
}

// ✅ Good - Return the error; let main decide
package store

func New(dsn string) (*Store, error) {
    db, err := sql.Open("postgres", dsn)
    if err != nil {
        return nil, fmt.Errorf("open db: %w", err)
    }
    return &Store{db: db}, nil
}
```

Exit from exactly one place, and structure `main` so deferred cleanup still runs:

```go
// ✅ Good - The run() pattern: one exit, defers honored
func main() {
    if err := run(); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}

func run() error {
    cfg, err := config.Load()
    if err != nil {
        return fmt.Errorf("load config: %w", err)
    }

    st, err := store.New(cfg.DSN)
    if err != nil {
        return fmt.Errorf("init store: %w", err)
    }
    defer st.Close()  // actually runs, because run() returns rather than exiting

    return server.New(cfg, st).ListenAndServe()
}
```

## Type Assertions: Always Use Comma-Ok

A single-value type assertion panics on mismatch. The two-value form never does.

```go
// ❌ Bad - Panics if v is not a string
s := v.(string)

// ✅ Good - Comma-ok; handle the mismatch
s, ok := v.(string)
if !ok {
    return fmt.Errorf("expected string, got %T", v)
}
```

## Logging Is Not Free

`log.Error` is expensive and its output is meant to be actionable. Reserve it for conditions a human should investigate; use debug/verbose levels for everything else — and guard any computation done purely for a log line.

```go
// ❌ Bad - The expensive dump runs even when debug logging is off
log.Debug("state", "dump", expensiveStateDump(s))

// ✅ Good - Guard the computation behind the level check
if log.Enabled(ctx, slog.LevelDebug) {
    log.Debug("state", "dump", expensiveStateDump(s))
}
```

## Checklist

- [ ] Every error is returned, handled, or explicitly ignored with a reason — never two of these
- [ ] No `log.Println(err); return err` pairs
- [ ] Error strings are lowercase, unpunctuated, and free of "failed to"
- [ ] Each wrap adds new information (operation + inputs)
- [ ] `Close` errors on writers are captured
- [ ] Guard clauses keep the happy path unindented
- [ ] `os.Exit` / `log.Fatal` appear only in `main`
- [ ] Type assertions use comma-ok
- [ ] `errcheck` passes

## Related

- [error-wrapping.md](error-wrapping.md) — `%w` vs `%v`
- [error-types.md](error-types.md) — sentinels, custom types, `errors.Is`/`As`
- [panic-and-recover.md](panic-and-recover.md) — when panicking is correct
