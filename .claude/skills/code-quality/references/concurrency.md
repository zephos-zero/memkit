# Go Concurrency Reference

Condensed reference. Full guidance in [../concurrency/](../concurrency/).

## The Two Questions

Before writing `go`, answer both:

1. **When does it stop?**
2. **Who waits for it?**

Can't answer both? You have a leak. **Never fire-and-forget.**

```go
// ❌ Runs until the process dies. Untestable, unstoppable.
func (s *Service) Start() {
    go s.poll()
}

// ✅ Explicit lifecycle
func (s *Service) Start(ctx context.Context) {
    s.wg.Add(1)
    go func() {
        defer s.wg.Done()
        s.poll(ctx)
    }()
}

func (s *Service) Stop() {
    s.cancel()
    s.wg.Wait()   // blocks until it has actually exited
}
```

## Never Spawn Goroutines in `init()`

No owner, no shutdown, and it runs in every binary and test that transitively imports the package.

## Waiting

```go
// N goroutines
var wg sync.WaitGroup
for _, item := range items {
    wg.Add(1)              // BEFORE the go statement
    go func() {
        defer wg.Done()    // deferred, so a panic still decrements
        process(item)      // Go 1.22+: loop var is per-iteration
    }()
}
wg.Wait()

// Goroutines that can fail — the default answer
g, ctx := errgroup.WithContext(ctx)
g.SetLimit(10)             // bound concurrency
for i, url := range urls {
    g.Go(func() error {
        r, err := fetch(ctx, url)
        results[i] = r     // distinct index per goroutine: no lock needed
        return err
    })
}
err := g.Wait()            // first error; ctx cancelled on any failure

// One goroutine
done := make(chan struct{})
go func() {
    defer close(done)
    work()
}()
<-done
```

Pass `WaitGroup` by **pointer**. A copy's `Done()` decrements nothing.

## Channels: Size 0 or 1

Any other size needs a written justification.

```go
ch := make(chan Item)        // ✅ synchronization point; real backpressure
ch := make(chan Result, 1)   // ✅ the canonical "one result, maybe no receiver"
ch := make(chan Item, 100)   // ❌ where did 100 come from? what happens at 101?
```

### The Size-1 Case (Prevents the Most Common Leak)

```go
// ✅ The goroutine can always send and exit, even on timeout
func query(ctx context.Context) (Result, error) {
    ch := make(chan Result, 1)   // ← the 1 is load-bearing

    go func() {
        ch <- expensiveQuery()   // never blocks; the buffer takes it
    }()

    select {
    case r := <-ch:
        return r, nil
    case <-ctx.Done():
        return Result{}, ctx.Err()   // unbuffered → goroutine blocks forever here
    }
}
```

## Channel Rules

```go
func consume(ch <-chan Item)   // receive-only: cannot send or close
func produce(ch chan<- Item)   // send-only

// The SENDER closes. Always. Exactly once. In a defer.
func produce(ch chan<- Item, items []Item) {
    defer close(ch)
    for _, it := range items {
        ch <- it
    }
}

// Multiple senders: a WaitGroup + one closer goroutine
go func() {
    wg.Wait()
    close(out)
}()

// Signals: struct{} is zero bytes. Closing broadcasts to ALL receivers.
done := make(chan struct{})
close(done)

// A nil channel blocks forever — use it to disable a select case
for a != nil || b != nil {
    select {
    case v, ok := <-a:
        if !ok { a = nil; continue }   // disable this case
    case v, ok := <-b:
        if !ok { b = nil; continue }
    }
}
```

Never let a receiver close. Never send on a closed channel (panic).

## Mutexes

```go
// ✅ The zero value works. Not a pointer. Not embedded. Named field.
type Cache struct {
    mu sync.Mutex
    m  map[string]string   // guarded by mu
}

func (c *Cache) Get(k string) string {   // POINTER receiver, always
    c.mu.Lock()
    defer c.mu.Unlock()                  // defer survives early returns
    return c.m[k]
}
```

| Rule | Why |
|------|-----|
| Zero value, not a pointer | Nothing to initialize, nothing to nil-check |
| **Never embed** | Promotes `Lock`/`Unlock` into your public API |
| Pointer receivers only | A value receiver copies the mutex → protects nothing |
| Always `defer Unlock` | Early returns and panics |
| No I/O under lock | Everyone waits on your network call |
| Declare next to what it guards | The contract becomes visible |

`go vet`'s `copylocks` catches the copy. It's the highest-severity thing vet finds.

`RWMutex` is **not** a free upgrade — higher per-op overhead. Benchmark first.

## Atomics

```go
// ✅ Typed API (Go 1.19+) — misuse is impossible
type Stats struct {
    requests atomic.Int64
    healthy  atomic.Bool
    config   atomic.Pointer[Config]
}

s.requests.Add(1)
n := s.requests.Load()

// ❌ Old function API lets you read the field directly and race
atomic.AddInt64(&s.n, 1)
fmt.Println(s.n)   // racy, compiles fine
```

**Atomics don't compose.** Two atomic ops are not one atomic op:

```go
// ❌ Both goroutines can see 9 and both write 10
if s.count.Load() < 10 {
    s.count.Add(1)
}

// ✅ CompareAndSwap, or just use a mutex
for {
    n := s.count.Load()
    if n >= 10 || s.count.CompareAndSwap(n, n+1) {
        break
    }
}
```

## Copy Slices and Maps at Boundaries

Reference types hand out live pointers into your state.

```go
// ❌ The caller can mutate d.trips without ever taking the lock
func (d *Driver) SetTrips(t []Trip) {
    d.mu.Lock()
    defer d.mu.Unlock()
    d.trips = t
}

// ✅
d.trips = slices.Clone(t)

// Same on the way out
return maps.Clone(s.counters)
```

## Context

```go
func Fetch(ctx context.Context, url string) error   // FIRST param, named ctx
```

| Rule | |
|------|--|
| First parameter, always `ctx` | |
| **Never store in a struct** | It describes one operation's lifetime |
| Propagate; never `Background()` mid-tree | Severs cancellation below it |
| **Always `defer cancel()`** | `go vet` `lostcancel` catches this |
| Select on `ctx.Done()` in loops | Cancellation only cancels code that looks |
| Set the deadline **once**, at the edge | Layered timeouts have an uncomputable budget |
| `WithValue` for request-scoped metadata only | Not for dependencies or arguments |
| Unexported struct key types | A `string` key collides with every other package |

```go
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
defer cancel()   // safe even after the work completes

// Distinguish the two failure modes
switch {
case errors.Is(err, context.DeadlineExceeded):
    metrics.Timeouts.Inc()      // ran out of time; retry may help
case errors.Is(err, context.Canceled):
    return nil                  // caller went away; don't alert
}

// Context keys
type userIDKey struct{}

func WithUserID(ctx context.Context, id string) context.Context {
    return context.WithValue(ctx, userIDKey{}, id)
}

func UserID(ctx context.Context) (string, bool) {
    id, ok := ctx.Value(userIDKey{}).(string)
    return id, ok
}
```

## Common Leaks

| Leak | Fix |
|------|-----|
| Blocked send, receiver timed out | Buffer the channel (size 1) |
| `range` over a never-closed channel | The sender closes, in a `defer` |
| Ticker never stopped | `defer t.Stop()` |
| Goroutine with no stop condition | `ctx.Done()` in the loop |
| `wg.Add` inside the goroutine | `Add` before `go` |
| `defer` inside a loop | Extract the body to a function |

## A Panic in a Goroutine Kills the Process

`recover` only works on the goroutine that panicked.

```go
go func() {
    defer func() {
        if r := recover(); r != nil {
            log.Error("worker panic", "panic", r, "stack", string(debug.Stack()))
        }
    }()
    w.loop(ctx)
}()
```

## Detection

```bash
go test -race ./...              # data races — no false positives
go test -race -count=10 ./...    # shake out interleavings
go test -race -cpu=1,2,4,8 ./...
```

```go
// Goroutine leaks — one line, guards the whole package
func TestMain(m *testing.M) {
    goleak.VerifyTestMain(m)
}
```

```bash
# In production
go tool pprof http://localhost:6060/debug/pprof/goroutine
```

A monotonically climbing goroutine count is a leak.

## Don't Reach for Channels First

Channels transfer ownership and coordinate. For plain shared state, a mutex is simpler and faster. For a counter, an atomic is simpler still.

> Channels orchestrate; mutexes serialize.

## Checklist

- [ ] Every goroutine has a stop condition and something that waits for it
- [ ] No goroutines in `init()`
- [ ] `wg.Add` before `go`; `wg.Done` deferred; `WaitGroup` passed by pointer
- [ ] Channels are size 0 or 1 (or justified)
- [ ] Result channels in `select`+timeout are buffered
- [ ] The sender closes, in a `defer`, exactly once
- [ ] Mutexes: value, not embedded, pointer receivers, `defer Unlock`
- [ ] No I/O while holding a lock
- [ ] Typed atomics; no check-then-act
- [ ] Slices/maps copied when stored or returned
- [ ] `ctx` first, propagated, `defer cancel()`, selected on in loops
- [ ] Long-lived goroutines recover from panics
- [ ] `go test -race` in CI; `goleak` in `TestMain`
