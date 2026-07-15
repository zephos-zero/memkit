# Go Error Handling Reference

Condensed reference. Full guidance in [../errors/](../errors/).

## The Central Rule

**Handle each error exactly once.** Return it, handle it, or explicitly ignore it — never two of these.

```go
// ❌ Logged AND returned. One failure, three log lines.
if err != nil {
    log.Printf("failed to get user: %v", err)
    return nil, err
}

// ✅ Add context, return. The caller decides.
if err != nil {
    return nil, fmt.Errorf("get user %q: %w", id, err)
}
```

## `%w` vs `%v`

| | `%w` | `%v` |
|--|------|------|
| Preserves the cause | Yes | No |
| `errors.Is`/`As` see through | Yes | No |
| **Inner error becomes your API** | **Yes** | No |
| Use when | Callers must match | Text is enough |

```
Does the caller need to branch on the cause?
├── No  → %v (or return unwrapped if you add nothing)
└── Yes → Is the cause yours to promise?
          ├── Yes → %w
          └── No  → translate to your own sentinel, then %w
```

```go
// ❌ Leaks the driver into your API. Migrate off database/sql and every
// caller's errors.Is(err, sql.ErrNoRows) silently stops matching.
return fmt.Errorf("query user %q: %w", id, err)

// ✅ Translate at the boundary
switch {
case errors.Is(err, sql.ErrNoRows):
    return nil, fmt.Errorf("user %q: %w", id, ErrNotFound)  // your sentinel
case err != nil:
    return nil, fmt.Errorf("query user %q: %v", id, err)    // detail, not API
}
```

## Error Messages

```go
// ❌ Capitalized, punctuated, and "failed to" in every layer
errors.New("Failed to connect to the database.")
// → "failed to handle: failed to fetch: failed to query: refused"

// ✅ Lowercase, unpunctuated, each layer adds new info
fmt.Errorf("fetch user %q: %w", id, err)
// → "handle request: fetch user \"u1\": query: dial tcp: refused"
```

Wrap only when you add information. `%w` goes **last** in the format string.

## Choosing an Error Design

```
Does the caller need to branch on this error?
├── No ─────────────────► errors.New / fmt.Errorf
└── Yes ─► Need data from it?
           ├── No  ─────► Sentinel:    var ErrFoo = errors.New("foo")
           └── Yes ─────► Custom type: type FooError struct{ ... }
```

Most errors are the first case. Don't build machinery nobody uses.

### Sentinel

```go
// ErrNotFound is returned when the key does not exist.
// Callers should match it with errors.Is.
var ErrNotFound = errors.New("not found")

return fmt.Errorf("get %q: %w", key, ErrNotFound)
```

Named `Err…`. Documented. Few.

### Custom Type

```go
type ValidationError struct {
    Field string
    Msg   string
}

func (e *ValidationError) Error() string { ... }  // pointer receiver
func (e *ValidationError) Unwrap() error { return e.Err }  // if it holds a cause

var verr *ValidationError
if errors.As(err, &verr) {
    http.Error(w, verr.Msg, http.StatusBadRequest)
}
```

Named `…Error`. Pointer receiver.

## The Typed-Nil Trap

```go
// ❌ Returns a NON-NIL error even on success.
func do() error {
    var e *ValidationError    // nil pointer
    if bad {
        e = &ValidationError{}
    }
    return e   // (*ValidationError)(nil) — an interface with a type is NOT nil
}

if err := do(); err != nil {
    // ALWAYS fires. Prints "<nil>".
}

// ✅ Return an untyped nil literal
func do() error {
    if bad {
        return &ValidationError{}
    }
    return nil
}
```

**Never declare a concrete error pointer and return it.** Same trap applies to any interface.

## Checking

```go
// ❌ Breaks the moment anyone wraps
if err == sql.ErrNoRows {}

// ❌ Breaks on any rewording, anywhere
if strings.Contains(err.Error(), "not found") {}

// ✅
if errors.Is(err, ErrNotFound) {}

var verr *ValidationError
if errors.As(err, &verr) {}
```

`err.Error()` is for humans. It is not an interface.

## Multiple Errors

```go
return fmt.Errorf("close: %w; %w", writeErr, flushErr)   // Go 1.20+

// Accumulate — errors.Join returns nil if all are nil
var errs []error
if c.Addr == "" {
    errs = append(errs, errors.New("addr is required"))
}
return errors.Join(errs...)
```

## Deferred Close on a Writer

A failed `Close` on something you wrote to means **lost data**.

```go
// ✅ Named return lets the deferred Close report failure
func write(path string, r *Report) (err error) {
    f, err := os.Create(path)
    if err != nil {
        return fmt.Errorf("create %q: %w", path, err)
    }
    defer func() {
        if cerr := f.Close(); cerr != nil && err == nil {
            err = fmt.Errorf("close %q: %w", path, cerr)
        }
    }()

    return json.NewEncoder(f).Encode(r)
}
```

Read-only handles: `defer f.Close()` is fine.

## `os.Exit` / `log.Fatal`

**Only in `main`.** Both skip every `defer`.

```go
func main() {
    if err := run(); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}

func run() error {
    st, err := store.New(dsn)
    if err != nil {
        return fmt.Errorf("init store: %w", err)
    }
    defer st.Close()   // actually runs — run() returns rather than exiting
    ...
}
```

## Panic

**Panic on programmer errors. Return errors for everything else.**

| Situation | Response |
|-----------|----------|
| Bad input, network, file, DB | `error` |
| Impossible switch branch | `panic` |
| Package init failure | `panic` (`MustCompile`) |
| Corrupt internal state | `panic` |

Never panic across a package boundary. If you use panic internally for control flow, recover at the exported entry point — and **re-panic on anything you didn't throw**:

```go
func Parse(b []byte) (_ *AST, err error) {
    defer func() {
        r := recover()
        if r == nil {
            return
        }
        pe, ok := r.(parseError)
        if !ok {
            panic(r)   // not ours — never swallow unknown panics
        }
        err = errors.New(pe.msg)
    }()
    ...
}
```

A panic in a **goroutine kills the process** — a `recover` in `main` cannot save you. Every long-lived goroutine recovers for itself.

## Guard Clauses

```go
// ✅ Errors leave first; the happy path never indents
func process(o *Order) error {
    if o == nil {
        return errNil
    }
    if !o.Valid() {
        return errInvalid
    }
    return submit(o)
}
```

## Type Assertions

```go
s := v.(string)          // ❌ panics on mismatch
s, ok := v.(string)      // ✅ comma-ok
```

## Linters

```yaml
linters:
  enable:
    - errcheck     # unchecked errors
    - errorlint    # %v/%w misuse; == instead of errors.Is
    - nilerr       # return nil when err != nil
    - nilnil       # returning (nil, nil)
    - wrapcheck    # unwrapped errors from external packages (opinionated)
  settings:
    errcheck:
      check-type-assertions: true
```

## Checklist

- [ ] Each error handled exactly once
- [ ] No `log(err); return err`
- [ ] Lowercase, unpunctuated, no "failed to"
- [ ] Every wrap adds information
- [ ] `%w` only where callers must match
- [ ] Dependency errors translated, not leaked
- [ ] `errors.Is`/`As` — never `==`, never string matching
- [ ] No concrete error pointer returned as `error`
- [ ] `Close` errors on writers captured
- [ ] `os.Exit` only in `main`
- [ ] Comma-ok on every type assertion
