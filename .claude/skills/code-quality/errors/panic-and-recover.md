---
name: panic-and-recover
description: "When panic is correct (only genuinely impossible states) and when to return an error instead; recovering safely, and why a panic in a goroutine kills the process. Use when tempted to panic on bad input or a failed call; the answer is almost always an error."
phase: [implement]
category: code-quality/errors
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Panic and Recover

## Overview

`panic` is not Go's exception mechanism. It exists for one situation: the program has reached a state its author believed impossible, and continuing would be worse than stopping. Anything that can happen at runtime — bad input, a dead network, a missing file — is an `error`, not a panic.

## The Rule

**Panic on programmer errors. Return errors for everything else.**

| Situation | Response |
|-----------|----------|
| Malformed user input | `error` |
| Network failure, timeout | `error` |
| File missing, permission denied | `error` |
| Database constraint violated | `error` |
| Nil argument the API says is required | `panic` (or `error`) |
| Index out of range on your own invariant | `panic` |
| Impossible switch branch | `panic` |
| Invalid constant in package init | `panic` |
| Corrupt internal state | `panic` |

```go
// ❌ Bad - A runtime condition; the caller can absolutely handle this
func ParseAge(s string) int {
    n, err := strconv.Atoi(s)
    if err != nil {
        panic("invalid age")  // now every caller must recover, or die
    }
    return n
}

// ✅ Good
func ParseAge(s string) (int, error) {
    n, err := strconv.Atoi(s)
    if err != nil {
        return 0, fmt.Errorf("parse age %q: %w", s, err)
    }
    return n, nil
}
```

## Legitimate Panics

### Impossible States

If a branch is unreachable given your own invariants, panicking documents that — and tells you immediately when the invariant breaks.

```go
// ✅ Good - The default case cannot happen unless Status gains a variant
// and someone forgets to update this switch. Fail loudly.
func (s Status) String() string {
    switch s {
    case StatusActive:
        return "active"
    case StatusInactive:
        return "inactive"
    default:
        panic(fmt.Sprintf("unknown status: %d", int(s)))
    }
}
```

### Package Initialization

A failure at init means the binary is misbuilt. There is nothing to recover to, and dying at startup is strictly better than dying under load.

```go
// ✅ Good - A malformed regexp literal is a bug, caught the moment the process starts
var emailRE = regexp.MustCompile(`^[^@\s]+@[^@\s]+$`)

// ✅ Good - Same reasoning, hand-rolled
var tmpl = template.Must(template.ParseFS(assets, "templates/*.html"))
```

This is exactly what the `Must*` convention signals: *this panics, and that is fine here.* Never route runtime input through a `Must` function — see [function-naming.md](../naming/function-naming.md).

### API Misuse

Panicking on a contract violation is defensible when returning an error would burden every correct caller.

```go
// ✅ Good - The standard library does this: a negative count is a caller bug
func Repeat(s string, count int) string {
    if count < 0 {
        panic("strings: negative Repeat count")
    }
    ...
}
```

Prefer an error when in doubt. Panicking is only justified when a wrong call is *unambiguously* a bug that testing will catch.

## Never Panic Across a Package Boundary

An exported function that panics forces every caller to defend itself. Panics may travel *within* your package as a control-flow shortcut, but they must be converted to errors before they escape.

```go
// ✅ Good - Internal panic for a deeply recursive parser, converted at the door
package parser

type parseError struct{ msg string }

func (p *parser) fail(format string, args ...any) {
    panic(parseError{fmt.Sprintf(format, args...)})  // unwinds the recursion
}

// Parse is the exported entry point. It never panics.
func Parse(b []byte) (_ *AST, err error) {
    defer func() {
        r := recover()
        if r == nil {
            return
        }
        pe, ok := r.(parseError)
        if !ok {
            panic(r)  // not ours — re-panic; never swallow unknown panics
        }
        err = errors.New(pe.msg)
    }()

    return newParser(b).parseDocument(), nil
}
```

Two details make this safe: the named return `err` lets the deferred function set the result, and the `ok` check **re-panics on anything it didn't throw**. A `recover()` that swallows every panic will happily hide a nil dereference in your own code.

## Recover Correctly

### `recover` Only Works Directly Inside `defer`

```go
// ❌ Bad - recover() returns nil here; it isn't called directly by the deferred func
func bad() {
    defer func() {
        cleanup()
    }()
}

func cleanup() {
    if r := recover(); r != nil {  // never sees the panic
        ...
    }
}

// ✅ Good - recover() is called directly in the deferred closure
func good() {
    defer func() {
        if r := recover(); r != nil {
            log.Error("recovered", "panic", r)
        }
    }()
}
```

### Never Blanket-Recover

```go
// ❌ Bad - Swallows nil dereferences, index errors, and real bugs alike.
// The program limps on in a state you no longer understand.
func handle() {
    defer func() { recover() }()
    ...
}
```

The one broadly-accepted exception is a **server request boundary**, where a panic in one handler shouldn't kill every in-flight request. Even there: log it, capture the stack, and fail that one request.

```go
// ✅ Good - Contain the blast radius, but make the bug extremely visible
func Recoverer(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        defer func() {
            if rec := recover(); rec != nil {
                if rec == http.ErrAbortHandler {
                    panic(rec)  // this one is intentional; let it through
                }
                log.Error("panic in handler",
                    "panic", rec,
                    "stack", string(debug.Stack()),
                    "path", r.URL.Path,
                )
                metrics.PanicsTotal.Inc()
                http.Error(w, "internal error", http.StatusInternalServerError)
            }
        }()
        next.ServeHTTP(w, r)
    })
}
```

`net/http` installs a recoverer like this by default. Adding your own is about *observability* — capturing the stack and incrementing a metric — not about tolerating panics.

## A Panic in a Goroutine Kills the Process

`recover` only works on the goroutine that panicked. A deferred recover in `main` will not save you from a panic in a goroutine `main` spawned.

```go
// ❌ Bad - This recover cannot help; the process dies.
func main() {
    defer func() {
        if r := recover(); r != nil {
            log.Error("recovered", "panic", r)  // never runs
        }
    }()

    go func() {
        panic("boom")  // takes down the whole program
    }()

    select {}
}

// ✅ Good - Every goroutine that can panic guards itself
func (w *Worker) Start() {
    go func() {
        defer func() {
            if r := recover(); r != nil {
                w.log.Error("worker panic",
                    "panic", r,
                    "stack", string(debug.Stack()),
                )
                w.errs <- fmt.Errorf("worker panicked: %v", r)
            }
        }()
        w.loop()
    }()
}
```

This is a strong argument for never spawning bare goroutines. See [goroutine-lifecycle.md](../concurrency/goroutine-lifecycle.md).

## Panics in Tests

Don't panic to fail a test — that aborts the whole test binary and skips every remaining case. Use `t.Fatal`.

```go
// ❌ Bad - Kills the entire run
func TestThing(t *testing.T) {
    got, err := Do()
    if err != nil {
        panic(err)
    }
}

// ✅ Good - Fails this test; the rest still run
func TestThing(t *testing.T) {
    got, err := Do()
    if err != nil {
        t.Fatalf("Do() error = %v", err)
    }
}
```

To assert that code *does* panic:

```go
func TestRepeat_NegativeCount(t *testing.T) {
    defer func() {
        if r := recover(); r == nil {
            t.Error("Repeat(-1) did not panic")
        }
    }()
    Repeat("x", -1)
}
```

## Checklist

- [ ] No `panic` for input validation, I/O, or network failures
- [ ] No exported function panics on well-formed input
- [ ] Internal panics are recovered before crossing the package boundary
- [ ] Every `recover` re-panics on values it did not throw
- [ ] `recover()` is called directly inside the deferred function
- [ ] No blanket `defer func(){ recover() }()`
- [ ] Every long-lived goroutine has its own recover with a stack dump
- [ ] Request-boundary recovery logs the stack and increments a metric
- [ ] Tests use `t.Fatal`, not `panic`

## Related

- [error-handling.md](error-handling.md) — returning errors instead
- [error-types.md](error-types.md) — designing the errors you return
- [goroutine-lifecycle.md](../concurrency/goroutine-lifecycle.md) — panics in goroutines
