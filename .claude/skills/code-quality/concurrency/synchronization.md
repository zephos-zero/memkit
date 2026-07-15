---
name: synchronization
description: "Sharing state safely: mutexes (zero value is ready; never copy one), atomics, sync.Once, copying slices/maps at boundaries, avoiding mutable globals. Use for guarding shared mutable state, which is often simpler than channels for a single field."
phase: [implement]
category: code-quality/concurrency
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Synchronization

## Overview

Go's race detector will find your data races, but only on code paths your tests actually execute. The habits below prevent whole classes of race from being written in the first place — starting with the fact that `sync.Mutex`'s zero value is already usable, so you never need to allocate or initialize one.

## Mutexes

### The Zero Value Is Ready to Use

```go
// ❌ Bad - A pointer to a mutex. Now it can be nil, and it can be copied
// by accident, and you have to remember to initialize it.
type Cache struct {
    mu *sync.Mutex
    m  map[string]string
}

func New() *Cache {
    return &Cache{mu: new(sync.Mutex), m: make(map[string]string)}
}

// ✅ Good - The zero value works. Nothing to initialize, nothing to nil-check.
type Cache struct {
    mu sync.Mutex
    m  map[string]string
}

func New() *Cache {
    return &Cache{m: make(map[string]string)}  // mu is ready as-is
}
```

### Never Embed a Mutex

Embedding promotes `Lock` and `Unlock` into your type's public API — even in an unexported struct, where it still surprises the next reader. Callers can now lock your internals, and your locking strategy is no longer yours to change.

```go
// ❌ Bad - Cache now has exported Lock() and Unlock() methods.
// Anyone can lock it, and you can never switch to an RWMutex or sharding.
type Cache struct {
    sync.Mutex
    m map[string]string
}

cache.Lock()  // callers can do this. They will.

// ✅ Good - The mutex is a named, unexported field. It's an implementation detail.
type Cache struct {
    mu sync.Mutex
    m  map[string]string
}
```

### Keep the Mutex Next to What It Guards

Declare the mutex immediately above its data, and say what it protects when it isn't obvious.

```go
// ✅ Good - The grouping makes the contract visible
type Server struct {
    addr string  // immutable after construction; no lock needed

    mu       sync.Mutex
    conns    map[string]*Conn  // guarded by mu
    shutdown bool              // guarded by mu
}
```

### Always Unlock with `defer`

A `defer` survives early returns and panics. A manual `Unlock` doesn't.

```go
// ❌ Bad - The error path returns while still holding the lock. Deadlock.
func (c *Cache) Get(k string) (string, error) {
    c.mu.Lock()
    v, ok := c.m[k]
    if !ok {
        return "", ErrNotFound  // ← never unlocks
    }
    c.mu.Unlock()
    return v, nil
}

// ✅ Good
func (c *Cache) Get(k string) (string, error) {
    c.mu.Lock()
    defer c.mu.Unlock()

    v, ok := c.m[k]
    if !ok {
        return "", ErrNotFound
    }
    return v, nil
}
```

### Never Copy a Locked Value

A struct containing a mutex must not be copied — the copy gets a snapshot of the lock's state. Use pointer receivers throughout.

```go
// ❌ Bad - Value receiver copies the Cache, mutex and all.
// The lock protects nothing; go vet flags this.
func (c Cache) Get(k string) string {
    c.mu.Lock()  // locking a copy
    defer c.mu.Unlock()
    return c.m[k]
}

// ✅ Good - Pointer receiver
func (c *Cache) Get(k string) string {
    c.mu.Lock()
    defer c.mu.Unlock()
    return c.m[k]
}
```

`go vet`'s `copylocks` analyzer catches this — one more reason `go vet` is not optional.

### Hold the Lock for the Shortest Possible Time

Never do I/O, call out to unknown code, or block on a channel while holding a lock.

```go
// ❌ Bad - Holds the lock across a network call. Every other goroutine waits
// on a remote server it doesn't care about.
func (c *Cache) Refresh(ctx context.Context, k string) error {
    c.mu.Lock()
    defer c.mu.Unlock()

    v, err := c.remote.Fetch(ctx, k)  // ← seconds, under lock
    if err != nil {
        return err
    }
    c.m[k] = v
    return nil
}

// ✅ Good - Fetch outside the lock; take it only to mutate
func (c *Cache) Refresh(ctx context.Context, k string) error {
    v, err := c.remote.Fetch(ctx, k)  // no lock held
    if err != nil {
        return fmt.Errorf("fetch %q: %w", k, err)
    }

    c.mu.Lock()
    defer c.mu.Unlock()
    c.m[k] = v
    return nil
}
```

When the critical section is smaller than the function, scope it with a block or a small helper:

```go
// ✅ Good - An explicit critical section inside a larger function
func (s *Server) handle(ctx context.Context) error {
    var conns []*Conn
    func() {
        s.mu.Lock()
        defer s.mu.Unlock()
        conns = slices.Clone(s.conns)  // copy out, then release
    }()

    for _, c := range conns {  // slow work, no lock held
        c.Ping(ctx)
    }
    return nil
}
```

### `RWMutex` Is Not a Free Upgrade

`sync.RWMutex` only pays off when reads massively outnumber writes *and* the critical sections are long enough to matter. It has more overhead per operation than a plain `Mutex`, so for short critical sections it is often slower. Start with `Mutex`; switch only with a benchmark.

## Atomics

For a single counter or flag, an atomic beats a mutex — less code, no lock.

Use the typed atomics from `sync/atomic` (Go 1.19+), which make misuse impossible. The old function-based API (`atomic.AddInt64(&n, 1)`) lets you accidentally read `n` directly and race.

```go
// ❌ Bad - Nothing stops someone from reading n without the atomic call
type Stats struct {
    n int64
}
atomic.AddInt64(&s.n, 1)
fmt.Println(s.n)  // racy, and compiles fine

// ✅ Good - The type only permits atomic access
type Stats struct {
    requests atomic.Int64
    healthy  atomic.Bool
    config   atomic.Pointer[Config]
}

s.requests.Add(1)
n := s.requests.Load()

s.healthy.Store(true)
if s.healthy.Load() { ... }

s.config.Store(&Config{...})
cfg := s.config.Load()
```

`go.uber.org/atomic` predates the standard typed atomics and offers the same safety plus extras (`atomic.String`, `atomic.Duration`, `atomic.Error`). On Go 1.19+, prefer the standard library unless you need those types.

### Atomics Don't Compose

Two atomic operations are not one atomic operation.

```go
// ❌ Bad - Two goroutines can both see 9 and both write 10.
if s.count.Load() < 10 {
    s.count.Add(1)  // this is a race, made of two safe operations
}

// ✅ Good - CompareAndSwap makes the check-and-set a single step
for {
    n := s.count.Load()
    if n >= 10 {
        break
    }
    if s.count.CompareAndSwap(n, n+1) {
        break
    }
    // lost the race; another goroutine won. Retry.
}

// ✅ Also good - When the logic grows, just use a mutex
s.mu.Lock()
defer s.mu.Unlock()
if s.count < 10 {
    s.count++
}
```

If you need to keep two values consistent with each other, you need a mutex, not two atomics.

## `sync.Once` for Lazy Initialization

```go
// ❌ Bad - Racy double-checked locking, done wrong
var conn *Conn
func Get() *Conn {
    if conn == nil {
        conn = dial()  // two goroutines can both dial
    }
    return conn
}

// ✅ Good
var (
    once sync.Once
    conn *Conn
)

func Get() *Conn {
    once.Do(func() {
        conn = dial()
    })
    return conn
}
```

Go 1.21 adds `sync.OnceValue` and `sync.OnceValues`, which are cleaner when you're caching a result:

```go
// ✅ Good - No package-level mutable state at all
var config = sync.OnceValue(func() *Config {
    return loadConfig()
})

cfg := config()  // computed once, on first call
```

## Copy Slices and Maps at Boundaries

Slices and maps are reference types. Storing one you received — or returning one you hold — hands out a live pointer into your internal state, and the caller can mutate it behind your lock.

```go
// ❌ Bad - The caller retains a reference to our internal slice
func (d *Driver) SetTrips(trips []Trip) {
    d.mu.Lock()
    defer d.mu.Unlock()
    d.trips = trips  // caller can now mutate d.trips without our lock
}

trips := []Trip{t1, t2}
driver.SetTrips(trips)
trips[0] = t3  // ← mutates the driver's state. Race.

// ✅ Good - Copy on the way in
func (d *Driver) SetTrips(trips []Trip) {
    d.mu.Lock()
    defer d.mu.Unlock()
    d.trips = slices.Clone(trips)
}
```

The same applies on the way out:

```go
// ❌ Bad - Hands the caller a live view of internal state
func (s *Stats) Counters() map[string]int {
    s.mu.Lock()
    defer s.mu.Unlock()
    return s.counters  // caller reads/writes this without the lock
}

// ✅ Good - Return a copy
func (s *Stats) Counters() map[string]int {
    s.mu.Lock()
    defer s.mu.Unlock()
    return maps.Clone(s.counters)
}
```

## Avoid Mutable Globals

A package-level `var` that anything can write is shared mutable state with no lock and no owner. Inject dependencies instead.

```go
// ❌ Bad - Global, mutable, and tests that swap it race with each other
var now = time.Now

func (o *Order) Expired() bool {
    return now().After(o.ExpiresAt)  // tests monkey-patch `now`
}

// ✅ Good - The dependency is a field
type Order struct {
    ExpiresAt time.Time
    now       func() time.Time  // defaults to time.Now
}

func (o *Order) Expired() bool {
    return o.now().After(o.ExpiresAt)
}
```

This also makes the tests parallelizable, which the global version never can be.

## Run the Race Detector

Races are invisible until they aren't. `-race` is the only reliable way to find them.

```bash
go test -race ./...
go build -race ./cmd/server   # for staging; ~10x slower, do not ship to prod
```

Wire `-race` into CI. See [race-detector.md](../static-analysis/race-detector.md).

## Checklist

- [ ] Mutexes are values, not pointers; the zero value is used directly
- [ ] Mutexes are never embedded — always a named unexported field
- [ ] The mutex is declared adjacent to the data it guards
- [ ] Every `Lock` has a `defer Unlock`
- [ ] Types with mutexes use pointer receivers only (`go vet` copylocks passes)
- [ ] No I/O, channel ops, or calls into unknown code while holding a lock
- [ ] `RWMutex` only where a benchmark justifies it
- [ ] Atomics use the typed API (`atomic.Int64`, not `atomic.AddInt64`)
- [ ] No check-then-act on atomics — use `CompareAndSwap` or a mutex
- [ ] Slices and maps are copied when stored or returned
- [ ] No mutable package-level state
- [ ] `go test -race` runs in CI

## Related

- [goroutine-lifecycle.md](goroutine-lifecycle.md) — ownership and shutdown
- [channels.md](channels.md) — when a channel is the right tool instead
- [race-detector.md](../static-analysis/race-detector.md) — finding what slipped through
