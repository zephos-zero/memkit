---
name: goroutine-lifecycle
description: "Goroutine ownership: every goroutine needs a predictable stop condition and a waiter; no fire-and-forget, no spawning in init(), recover in long-lived ones, leak detection in tests. Use whenever you write `go f()`. The single highest-leverage concurrency file."
phase: [design, implement]
category: code-quality/concurrency
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Goroutine Lifecycle

## Overview

`go f()` is one keyword, which makes it far too easy to start work you have no plan to stop. The rule that prevents almost every concurrency bug in production Go: **every goroutine must have a predictable stop time, and somebody must be able to wait for it.**

Never fire-and-forget.

## The Two Questions

Before writing `go`, answer both:

1. **When does it stop?** There must be a condition — a closed channel, a cancelled context, a finished loop — that provably ends it.
2. **Who waits for it?** Someone must be able to block until it has actually exited.

If you can't answer both, you have a leak.

```go
// ❌ Bad - Fire and forget. When does this stop? Who waits? Nobody knows.
func (s *Service) Start() {
    go s.poll()  // runs until the process dies
}

func (s *Service) poll() {
    for {
        s.refresh()
        time.Sleep(time.Minute)
    }
}
```

That goroutine cannot be stopped, cannot be waited on, and survives every test that calls `Start()` — accumulating one leaked goroutine per test.

```go
// ✅ Good - Explicit lifecycle: Start begins it, Stop ends it and waits.
type Service struct {
    stop chan struct{}
    done chan struct{}
}

func New() *Service {
    return &Service{
        stop: make(chan struct{}),
        done: make(chan struct{}),
    }
}

func (s *Service) Start() {
    go func() {
        defer close(s.done)  // signals "I have exited"
        s.poll()
    }()
}

func (s *Service) poll() {
    ticker := time.NewTicker(time.Minute)
    defer ticker.Stop()

    for {
        select {
        case <-s.stop:
            return
        case <-ticker.C:
            s.refresh()
        }
    }
}

// Stop signals the poller to exit and blocks until it has.
func (s *Service) Stop() {
    close(s.stop)
    <-s.done
}
```

## Prefer Context for Cancellation

A `context.Context` composes: cancelling a parent cancels every child, so shutdown propagates through the whole tree for free.

```go
// ✅ Good - Context in, errgroup waits, one cancel unwinds everything
func (s *Service) Run(ctx context.Context) error {
    g, ctx := errgroup.WithContext(ctx)

    g.Go(func() error { return s.pollConfig(ctx) })
    g.Go(func() error { return s.consumeQueue(ctx) })
    g.Go(func() error { return s.serveHTTP(ctx) })

    return g.Wait()  // returns the first error; ctx is cancelled on any failure
}

func (s *Service) pollConfig(ctx context.Context) error {
    t := time.NewTicker(time.Minute)
    defer t.Stop()

    for {
        select {
        case <-ctx.Done():
            return ctx.Err()
        case <-t.C:
            if err := s.refresh(ctx); err != nil {
                s.log.Warn("refresh config", "err", err)
            }
        }
    }
}
```

`golang.org/x/sync/errgroup` is the default answer for "run N things, stop on the first failure, wait for all of them."

## Never Spawn Goroutines in `init()`

`init()` runs at import time. A goroutine started there has no owner, no shutdown, and exists in every binary and every test that transitively imports the package — including ones that never use it.

```go
// ❌ Bad - Every importer of this package silently gets a background goroutine
func init() {
    go refreshCacheForever()
}

// ✅ Good - An object with an explicit lifecycle the caller controls
type Cache struct{ ... }

func New() *Cache          { ... }
func (c *Cache) Start(ctx context.Context) { ... }
func (c *Cache) Stop()     { ... }
```

The same applies to `init()` generally: no I/O, no network, no global mutation, no dependence on ordering. If it can fail or block, it doesn't belong in `init`.

## Wait for Completion

### `sync.WaitGroup` for N Goroutines

```go
// ✅ Good
func processAll(items []Item) {
    var wg sync.WaitGroup
    for _, item := range items {
        wg.Add(1)                 // Add BEFORE the go statement
        go func() {
            defer wg.Done()       // Done in a defer, so a panic still decrements
            process(item)         // Go 1.22+: loop var is per-iteration
        }()
    }
    wg.Wait()
}
```

Two classic mistakes:

```go
// ❌ Bad - Add inside the goroutine. Wait may return before it even runs.
go func() {
    wg.Add(1)
    defer wg.Done()
    process(item)
}()

// ❌ Bad - Passing the WaitGroup by value copies it; Done() decrements a copy
func worker(wg sync.WaitGroup) {  // must be *sync.WaitGroup
    defer wg.Done()
}
```

### `errgroup` When Goroutines Can Fail

```go
// ✅ Good - Collects the first error and cancels the rest
func fetchAll(ctx context.Context, urls []string) ([]Result, error) {
    g, ctx := errgroup.WithContext(ctx)
    results := make([]Result, len(urls))

    g.SetLimit(10)  // bound concurrency

    for i, url := range urls {
        g.Go(func() error {
            r, err := fetch(ctx, url)
            if err != nil {
                return fmt.Errorf("fetch %s: %w", url, err)
            }
            results[i] = r  // distinct index per goroutine: no lock needed
            return nil
        })
    }

    if err := g.Wait(); err != nil {
        return nil, err
    }
    return results, nil
}
```

Writing to `results[i]` from many goroutines is safe because each writes a *different* element. Appending to a shared slice would not be.

### `chan struct{}` for a Single Goroutine

```go
// ✅ Good - Close the channel to signal completion
done := make(chan struct{})

go func() {
    defer close(done)
    doWork()
}()

<-done  // blocks until doWork returns
```

## Common Leaks

### Blocked Send on an Unreceived Channel

```go
// ❌ Bad - If the caller returns early, this goroutine blocks on send forever
func query(ctx context.Context) (Result, error) {
    ch := make(chan Result)  // unbuffered

    go func() {
        ch <- expensiveQuery()  // blocks forever if nobody receives
    }()

    select {
    case r := <-ch:
        return r, nil
    case <-ctx.Done():
        return Result{}, ctx.Err()  // ← leaks the goroutine above
    }
}

// ✅ Good - A buffer of 1 lets the send complete even with no receiver
func query(ctx context.Context) (Result, error) {
    ch := make(chan Result, 1)  // buffered

    go func() {
        ch <- expensiveQuery()  // never blocks; the buffer accepts it
    }()

    select {
    case r := <-ch:
        return r, nil
    case <-ctx.Done():
        return Result{}, ctx.Err()  // goroutine still finishes and exits
    }
}
```

This is the canonical use of a size-1 buffer. See [channels.md](channels.md).

### Range Over a Channel Nobody Closes

```go
// ❌ Bad - The receiver blocks forever if no one closes ch
func consume(ch <-chan Item) {
    for item := range ch {  // never terminates
        process(item)
    }
}

// ✅ Good - The producer owns the channel and closes it when done
func produce(items []Item) <-chan Item {
    ch := make(chan Item)
    go func() {
        defer close(ch)  // the sender always closes
        for _, it := range items {
            ch <- it
        }
    }()
    return ch
}
```

**The sender closes, never the receiver.** Closing from the receive side races with sends and panics.

### Ticker Never Stopped

```go
// ❌ Bad - The ticker's own goroutine and its channel are never released
t := time.NewTicker(time.Second)
for range t.C {
    if done() {
        return  // ticker leaks
    }
}

// ✅ Good
t := time.NewTicker(time.Second)
defer t.Stop()
```

## Detect Leaks in Tests

`go.uber.org/goleak` fails any test that finishes with stray goroutines. Add it once per package and it guards every test in that package forever.

```go
// ✅ Good - One line in TestMain covers the whole package
func TestMain(m *testing.M) {
    goleak.VerifyTestMain(m)
}
```

Or per-test:

```go
func TestService(t *testing.T) {
    defer goleak.VerifyNone(t)

    s := New()
    s.Start()
    defer s.Stop()  // omit this and the test now fails, as it should
    ...
}
```

This is the fastest way to find the leaks you already have: add `goleak` and watch which tests light up.

## Always Recover in Long-Lived Goroutines

A panic in any goroutine kills the entire process — a deferred `recover` in `main` cannot save you.

```go
// ✅ Good
func (w *Worker) Start(ctx context.Context) {
    go func() {
        defer func() {
            if r := recover(); r != nil {
                w.log.Error("worker panic",
                    "panic", r,
                    "stack", string(debug.Stack()),
                )
            }
        }()
        w.loop(ctx)
    }()
}
```

See [panic-and-recover.md](../errors/panic-and-recover.md).

## Checklist

- [ ] Every goroutine has a defined stop condition
- [ ] Every goroutine can be waited on (`WaitGroup`, `errgroup`, or a done channel)
- [ ] No goroutines in `init()`
- [ ] Background work is exposed as `Start`/`Stop`, not started implicitly
- [ ] `wg.Add` is called before `go`, and `wg.Done` is deferred
- [ ] `WaitGroup` is passed by pointer, never by value
- [ ] Channels are closed by the sender, exactly once
- [ ] Result channels in `select`-with-timeout are buffered (size 1)
- [ ] Tickers and timers are stopped with `defer`
- [ ] Long-lived goroutines recover from panics
- [ ] `goleak` runs in `TestMain`

## Related

- [channels.md](channels.md) — sizing and closing
- [synchronization.md](synchronization.md) — mutexes and atomics
- [context.md](context.md) — cancellation and deadlines
