---
name: context
description: "context.Context: ctx first and always propagated, defer cancel(), checking ctx.Done(), deadlines over timeouts, values for request scope only. Use for cancellation and deadlines across a call tree. Retrofitting context later is a breaking change, so thread it early."
phase: [design, implement]
category: code-quality/concurrency
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Context

## Overview

`context.Context` carries a cancellation signal, a deadline, and request-scoped values across API boundaries. It is the mechanism that lets one cancelled request unwind an entire tree of goroutines, database queries, and outbound calls — but only if every function in that tree actually accepts and forwards it.

## First Parameter, Always Named `ctx`

```go
// ❌ Bad - Not first, not named ctx, stored in a struct
func Fetch(url string, ctx context.Context) error
func Fetch(c context.Context, url string) error

type Client struct {
    ctx context.Context  // never do this
}

// ✅ Good
func Fetch(ctx context.Context, url string) error
func (c *Client) Get(ctx context.Context, key string) ([]byte, error)
```

**Never store a `Context` in a struct.** A context describes the lifetime of *one operation*, and a struct outlives any single call. Storing it means every method shares one cancellation scope — usually the one from whichever call happened to construct the object.

The exception is a struct that *is* a single request, which is rare and should be obvious.

## Propagate, Don't Create

A function that receives a context passes it down. Creating a fresh `context.Background()` mid-tree severs cancellation for everything below it.

```go
// ❌ Bad - The caller's cancellation stops here. This query runs to completion
// even after the client has disconnected and the request has been abandoned.
func (s *Store) Get(ctx context.Context, id string) (*User, error) {
    return s.db.QueryContext(context.Background(), q, id)  // ← severed
}

// ✅ Good - Cancellation flows through
func (s *Store) Get(ctx context.Context, id string) (*User, error) {
    return s.db.QueryContext(ctx, q, id)
}
```

`context.Background()` belongs in exactly two places: `main` and the top of a request handler that isn't given one. `context.TODO()` marks a spot where a context should be threaded but hasn't been yet — it's a to-do, not a default.

## Always Cancel

Every `WithCancel`, `WithTimeout`, and `WithDeadline` returns a `cancel` function that **must** be called, even on the success path. Failing to call it leaks the context and its timer until the parent is cancelled.

```go
// ❌ Bad - Leaks the context's resources
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
result, err := doWork(ctx)
if err != nil {
    return err  // cancel never called
}
return result

// ✅ Good - defer runs on every path
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
defer cancel()

return doWork(ctx)
```

`go vet`'s `lostcancel` check catches this. Calling `cancel` after the work has already finished is a no-op and completely safe — so just always `defer` it.

## Check `ctx.Done()` in Loops

A context can only cancel work that bothers to look.

```go
// ❌ Bad - Cancellation is ignored; this runs all 10,000 items regardless
func processAll(ctx context.Context, items []Item) error {
    for _, item := range items {
        if err := process(item); err != nil {
            return err
        }
    }
    return nil
}

// ✅ Good - Bail out promptly
func processAll(ctx context.Context, items []Item) error {
    for _, item := range items {
        select {
        case <-ctx.Done():
            return ctx.Err()
        default:
        }

        if err := process(ctx, item); err != nil {
            return fmt.Errorf("process %s: %w", item.ID, err)
        }
    }
    return nil
}
```

Long-running loops that block on a channel should put `ctx.Done()` in the same `select` rather than polling:

```go
// ✅ Good
for {
    select {
    case <-ctx.Done():
        return ctx.Err()
    case item := <-in:
        handle(item)
    }
}
```

## Deadlines Beat Timeouts

Set the deadline once, at the edge, and let it propagate. Every layer re-applying its own timeout produces a total budget nobody can compute.

```go
// ❌ Bad - Each layer adds 5s. The real worst case is 15s, and no one knows it.
func handler(w http.ResponseWriter, r *http.Request) {
    ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
    defer cancel()
    svc.Do(ctx)
}

func (s *Service) Do(ctx context.Context) error {
    ctx, cancel := context.WithTimeout(ctx, 5*time.Second)  // resets the budget
    defer cancel()
    return s.store.Query(ctx)
}

// ✅ Good - One deadline at the edge; inner layers inherit what's left
func handler(w http.ResponseWriter, r *http.Request) {
    ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
    defer cancel()
    svc.Do(ctx)  // Do inherits the remaining budget
}
```

`context.WithTimeout` on an already-shorter deadline is harmless — the earlier deadline wins — so an inner timeout is fine when it's genuinely *tighter* than the caller's. It's the reset-to-a-longer-value that's the bug.

## `ctx.Err()` Distinguishes Cancel from Timeout

```go
if err := doWork(ctx); err != nil {
    switch {
    case errors.Is(err, context.DeadlineExceeded):
        // We ran out of time. Retrying might help.
        metrics.Timeouts.Inc()
    case errors.Is(err, context.Canceled):
        // The caller went away. Don't retry, don't alert.
        return nil
    default:
        return err
    }
}
```

Treating a client disconnect (`Canceled`) as an error is a common source of log noise and false alerts.

## Context Values Are for Request Scope Only

`context.WithValue` is for data that crosses API boundaries *without* being part of the API — a request ID, a trace span, an auth principal. It is not a way to avoid parameters.

```go
// ❌ Bad - These are function arguments. Pass them.
ctx = context.WithValue(ctx, "userID", id)
ctx = context.WithValue(ctx, "limit", 50)
ctx = context.WithValue(ctx, "db", conn)   // dependencies go in the struct

// ✅ Good - Cross-cutting, set by middleware, read by infrastructure
ctx = context.WithValue(ctx, requestIDKey{}, uuid.NewString())
```

If a function *needs* the value to work, it belongs in the signature where the compiler can enforce it. Anything retrieved from a context must be optional.

### Use an Unexported Key Type

A `string` key can collide with any other package's `string` key. An unexported struct type cannot collide with anything.

```go
// ❌ Bad - Any package using the key "userID" collides with you
ctx = context.WithValue(ctx, "userID", id)

// ✅ Good - The key type is unexported; collision is impossible
type userIDKey struct{}

func WithUserID(ctx context.Context, id string) context.Context {
    return context.WithValue(ctx, userIDKey{}, id)
}

// UserID returns the user ID stored in ctx, if any.
func UserID(ctx context.Context) (string, bool) {
    id, ok := ctx.Value(userIDKey{}).(string)
    return id, ok
}
```

Always expose typed accessors like this rather than making callers do the type assertion themselves.

## Don't Pass a `nil` Context

```go
// ❌ Bad - Panics on ctx.Done()
doWork(nil)

// ✅ Good - Use TODO when you don't have one yet
doWork(context.TODO())
```

## Testing with Context

```go
// ✅ Good - The test's context is cancelled on cleanup automatically (Go 1.24+)
func TestFetch(t *testing.T) {
    ctx := t.Context()

    got, err := Fetch(ctx, "http://example.test")
    ...
}

// ✅ Good - Explicitly test cancellation behavior
func TestFetch_Cancelled(t *testing.T) {
    ctx, cancel := context.WithCancel(context.Background())
    cancel()  // cancel before calling

    _, err := Fetch(ctx, "http://example.test")
    if !errors.Is(err, context.Canceled) {
        t.Errorf("Fetch() error = %v, want context.Canceled", err)
    }
}
```

## Checklist

- [ ] `ctx context.Context` is the first parameter of every function that does I/O
- [ ] No `Context` is stored in a struct field
- [ ] Contexts are propagated, never replaced with `Background()` mid-tree
- [ ] Every `WithCancel`/`WithTimeout`/`WithDeadline` has a `defer cancel()`
- [ ] `go vet` `lostcancel` passes
- [ ] Loops and blocking operations select on `ctx.Done()`
- [ ] The deadline is set once, at the edge
- [ ] `context.Canceled` is distinguished from `context.DeadlineExceeded`
- [ ] `WithValue` is used only for request-scoped, optional metadata
- [ ] Context keys are unexported struct types with typed accessors
- [ ] No `nil` contexts

## Related

- [goroutine-lifecycle.md](goroutine-lifecycle.md) — cancellation drives shutdown
- [channels.md](channels.md) — `select` with `ctx.Done()`
- [error-wrapping.md](../errors/error-wrapping.md) — matching `context.Canceled`
