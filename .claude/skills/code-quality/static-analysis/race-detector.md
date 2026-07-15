---
name: race-detector
description: "The -race dynamic detector (no false positives; a report is a real race) and goleak for goroutine leaks. Use when writing or debugging concurrent code. Static analysis cannot find races, so run -race in CI."
phase: [verify]
category: code-quality/static-analysis
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Race Detector and Leak Detection

## Overview

Static analysis cannot find data races — proving the absence of one is undecidable in general. Go instead ships a *dynamic* detector that instruments memory access and reports races it actually observes at runtime. It has **no false positives**: if it reports a race, you have a race.

The catch is the mirror image: it only sees code that actually runs. A race on a path your tests never exercise is a race it will never find. So `-race` is only as good as your test coverage of concurrent paths.

## Run It

```bash
go test -race ./...          # the important one
go run -race ./cmd/server
go build -race ./cmd/server  # for a staging deploy
```

**Put `-race` in CI.** It is the single highest-value flag in the Go toolchain, and a race that reaches production manifests as impossible-looking corruption at 3am.

The cost: roughly **10x slower** and **5–10x more memory**. That's fine for tests and staging. Don't ship a `-race` binary to production.

## Reading the Output

```
WARNING: DATA RACE
Write at 0x00c000126010 by goroutine 8:
  main.(*Counter).Inc()
      /app/counter.go:14 +0x3c

Previous read at 0x00c000126010 by goroutine 7:
  main.(*Counter).Value()
      /app/counter.go:19 +0x2e

Goroutine 8 (running) created at:
  main.main()
      /app/main.go:22 +0x8c
```

Read it as four facts: **what** the conflicting access was (write at `counter.go:14`), **what** it conflicted with (read at `counter.go:19`), and **where each goroutine was created**. The creation sites are usually what tells you which two code paths are actually colliding.

A race is reported when two goroutines access the same address, at least one writes, and there's no happens-before relationship between them.

## The Races It Finds

### Unguarded Shared State

```go
// ❌ RACE
type Counter struct{ n int }

func (c *Counter) Inc()       { c.n++ }      // write
func (c *Counter) Value() int { return c.n } // read

// ✅ Mutex
type Counter struct {
    mu sync.Mutex
    n  int
}

func (c *Counter) Inc() {
    c.mu.Lock()
    defer c.mu.Unlock()
    c.n++
}

// ✅ Atomic — simpler for a single counter
type Counter struct {
    n atomic.Int64
}

func (c *Counter) Inc()         { c.n.Add(1) }
func (c *Counter) Value() int64 { return c.n.Load() }
```

`c.n++` is not one operation — it's a load, an add, and a store. Two goroutines interleaving there lose increments.

### Concurrent Map Access

Go's runtime has a *separate*, always-on check for this one:

```
fatal error: concurrent map writes
```

That's not the race detector — it's the runtime, and it kills the process immediately even without `-race`. Concurrent map *writes* are always fatal; a concurrent read+write is a race the detector will find.

```go
// ✅ Guard it
type Cache struct {
    mu sync.Mutex
    m  map[string]string
}

// ✅ Or use sync.Map — but only for its two specific access patterns:
// (1) write-once, read-many, or (2) disjoint key sets per goroutine.
// For anything else, a plain map + mutex is faster and clearer.
var m sync.Map
```

### Escaping Slices and Maps

```go
// ❌ RACE - The caller keeps a reference to the internal slice and can
// mutate it without ever taking the lock.
func (d *Driver) SetTrips(trips []Trip) {
    d.mu.Lock()
    defer d.mu.Unlock()
    d.trips = trips
}

// ✅ Copy at the boundary
func (d *Driver) SetTrips(trips []Trip) {
    d.mu.Lock()
    defer d.mu.Unlock()
    d.trips = slices.Clone(trips)
}
```

See [synchronization.md](../concurrency/synchronization.md).

### A Copied Mutex

```go
// ❌ RACE - The value receiver copies the mutex, so each call locks a
// different mutex and the lock protects nothing.
func (c Cache) Get(k string) string {
    c.mu.Lock()
    defer c.mu.Unlock()
    return c.m[k]
}
```

`go vet`'s `copylocks` catches this statically — you don't need to wait for `-race`. See [go-vet.md](../linting/go-vet.md).

### `WaitGroup` Misuse

```go
// ❌ RACE - Add() runs inside the goroutine, so Wait() can return before
// the goroutine even starts.
for _, item := range items {
    go func() {
        wg.Add(1)
        defer wg.Done()
        process(item)
    }()
}
wg.Wait()

// ✅ Add before the go statement
for _, item := range items {
    wg.Add(1)
    go func() {
        defer wg.Done()
        process(item)
    }()
}
wg.Wait()
```

## Make Tests Actually Trigger Races

The detector needs the racy code to *run concurrently*. A test that calls your methods sequentially will find nothing.

```go
// ❌ Won't find anything - No concurrency
func TestCounter(t *testing.T) {
    c := &Counter{}
    for range 100 {
        c.Inc()
    }
}

// ✅ Hammers it from many goroutines
func TestCounter_Concurrent(t *testing.T) {
    c := &Counter{}

    var wg sync.WaitGroup
    for range 100 {
        wg.Add(1)
        go func() {
            defer wg.Done()
            c.Inc()
        }()
    }
    wg.Wait()

    if got := c.Value(); got != 100 {
        t.Errorf("Value() = %d, want 100", got)
    }
}
```

`t.Parallel()` across your test suite also surfaces races between tests that share state, essentially for free.

Increase the odds with repeated runs:

```bash
go test -race -count=10 ./...
go test -race -cpu=1,2,4,8 ./...   # different GOMAXPROCS shake out different interleavings
```

## Goroutine Leaks: `goleak`

The race detector finds *corruption*. It won't tell you that a goroutine never exited. `go.uber.org/goleak` does.

```go
// ✅ One line, guards every test in the package
func TestMain(m *testing.M) {
    goleak.VerifyTestMain(m)
}
```

```go
// ✅ Or per-test
func TestServer(t *testing.T) {
    defer goleak.VerifyNone(t)

    s := New()
    s.Start()
    defer s.Stop()   // remove this and the test now fails, as it should
}
```

The fastest way to find the leaks you already have: add `goleak` to a package and see which tests light up.

Ignore known-benign background goroutines explicitly:

```go
func TestMain(m *testing.M) {
    goleak.VerifyTestMain(m,
        // http.Transport keeps idle connections warm; not our leak.
        goleak.IgnoreTopFunction("net/http.(*persistConn).readLoop"),
        goleak.IgnoreTopFunction("net/http.(*persistConn).writeLoop"),
    )
}
```

Keep that ignore list short. Every entry is a place you've decided not to look.

## Finding Leaks in Production

```go
import _ "net/http/pprof"

go func() {
    log.Println(http.ListenAndServe("localhost:6060", nil))  // localhost only
}()
```

```bash
go tool pprof http://localhost:6060/debug/pprof/goroutine
(pprof) top
```

A goroutine count that climbs monotonically and never comes back down is a leak. The `top` view names the function they're all stuck in, which is usually enough to find the missing `ctx.Done()` case.

Export the count as a metric so you find out before a customer does:

```go
runtime.NumGoroutine()
```

## CI

```yaml
- name: Test with race detector
  run: go test -race -count=1 ./...
  timeout-minutes: 20   # -race is ~10x slower; give it room
```

If `-race` makes your suite unbearably slow, run the fast suite on every push and the `-race` suite nightly and on `main` — but *do* run it. A concurrency bug found in CI costs an hour; the same bug found in production costs a weekend.

## Checklist

- [ ] `go test -race ./...` runs in CI
- [ ] Concurrent code has tests that actually run it concurrently
- [ ] `t.Parallel()` is used wherever tests permit it
- [ ] `-race` is never used for a production binary
- [ ] `goleak.VerifyTestMain` guards every package with goroutines
- [ ] The `goleak` ignore list is short and justified
- [ ] `go vet` copylocks passes (catches copied mutexes without needing `-race`)
- [ ] Goroutine count is exported as a metric in production
- [ ] `net/http/pprof` is bound to localhost only

## Related

- [synchronization.md](../concurrency/synchronization.md) — the bugs it finds
- [goroutine-lifecycle.md](../concurrency/goroutine-lifecycle.md) — the leaks `goleak` finds
- [go-vet.md](../linting/go-vet.md) — catching copied mutexes statically
