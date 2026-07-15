---
name: receivers-and-pointers
description: "Pointer vs value receivers as a correctness choice (a value copy loses mutations and defeats an embedded mutex), consistency within a type, method sets, nil receivers. Use when defining methods or choosing how to pass a parameter. Performance is not the deciding factor."
phase: [design, implement]
category: code-quality/patterns
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Receivers and Pointers

## Overview

Go's receiver choice looks like a performance question and is actually a correctness question. A value receiver gets a *copy*, so mutations are lost and embedded mutexes are silently defeated. Decide by semantics first; optimize only with a benchmark.

## The Decision

```
Does the method mutate the receiver?
├── Yes ──────────────────────────────────► pointer receiver
└── No ─► Does the type contain a mutex,
          sync.WaitGroup, or other no-copy type?
          ├── Yes ─────────────────────────► pointer receiver
          └── No ─► Is the type large (a big struct/array)?
                    ├── Yes ───────────────► pointer receiver
                    └── No ─► Is it a small immutable value
                              (time.Time, a Point, an enum)?
                              ├── Yes ─────► value receiver
                              └── No ──────► pointer receiver (default)
```

**When in doubt, use a pointer receiver.** It's the safer default and the more common choice in real code.

## Be Consistent Within a Type

Never mix receiver kinds on one type. Mixing produces a type whose method set depends on whether you're holding a `T` or a `*T`, which is a reliable source of confusion and of interface-satisfaction bugs.

```go
// ❌ Bad - Mixed. Counter satisfies Stringer; *Counter satisfies both.
// Now every caller has to think about which one they're holding.
func (c Counter) String() string { return strconv.Itoa(c.n) }
func (c *Counter) Inc()          { c.n++ }

// ✅ Good - All pointer receivers
func (c *Counter) String() string { return strconv.Itoa(c.n) }
func (c *Counter) Inc()           { c.n++ }
```

`golangci-lint`'s `recvcheck` linter flags mixed receivers.

## Mutation Requires a Pointer

A value receiver operates on a copy. Mutating it is a no-op the compiler will not warn you about.

```go
// ❌ Bad - Increments a copy; c.n is unchanged for the caller
func (c Counter) Inc() {
    c.n++
}

var c Counter
c.Inc()
c.Inc()
fmt.Println(c.n)  // 0

// ✅ Good
func (c *Counter) Inc() {
    c.n++
}
```

## Never Copy a Type Containing a Mutex

This is the highest-severity version of the same bug. A copied mutex is a *different* mutex, so the lock protects nothing.

```go
type Cache struct {
    mu sync.Mutex
    m  map[string]string
}

// ❌ Bad - Value receiver copies the Cache and its mutex.
// Two goroutines calling Get() lock two different mutexes.
func (c Cache) Get(k string) string {
    c.mu.Lock()          // locking a copy — protects nothing
    defer c.mu.Unlock()
    return c.m[k]
}

// ✅ Good
func (c *Cache) Get(k string) string {
    c.mu.Lock()
    defer c.mu.Unlock()
    return c.m[k]
}
```

`go vet`'s `copylocks` analyzer catches this — and it catches it in parameters and assignments too:

```go
// ❌ Bad - go vet: "passes lock by value"
func process(c Cache) {}

var c1 Cache
c2 := c1  // ❌ go vet: "assignment copies lock value"
```

The same applies to any type containing `sync.Mutex`, `sync.RWMutex`, `sync.WaitGroup`, `sync.Once`, `sync.Cond`, `atomic.*`, or a `strings.Builder`.

## Value Receivers Are Right For Small Immutable Values

```go
// ✅ Good - A Point is small, immutable, and copying is the natural semantics
type Point struct{ X, Y float64 }

func (p Point) Add(q Point) Point {
    return Point{p.X + q.X, p.Y + q.Y}
}

func (p Point) String() string {
    return fmt.Sprintf("(%g, %g)", p.X, p.Y)
}

// ✅ Good - An enum
type Status int

func (s Status) String() string { ... }
func (s Status) Valid() bool    { ... }
```

The standard library uses value receivers on `time.Time` and `time.Duration` for exactly this reason: they're small, immutable values, and copying one is meaningless overhead-wise but meaningful semantically.

## Method Sets and Interface Satisfaction

This is the rule that surprises people.

```go
type Counter struct{ n int }

func (c *Counter) Inc()          {}  // pointer receiver
func (c Counter) String() string {}  // value receiver

// Method set of  Counter: { String }
// Method set of *Counter: { String, Inc }
```

So:

```go
type Incrementer interface{ Inc() }

var _ Incrementer = &Counter{}  // ✅ *Counter has Inc
var _ Incrementer = Counter{}   // ❌ compile error: Counter lacks Inc
```

**A `*T` satisfies any interface that `T` does, plus more. A `T` does not satisfy interfaces needing pointer-receiver methods.**

This bites when you store values in a slice or a map:

```go
// ❌ Bad - Doesn't compile: Counter (the value) lacks Inc
counters := []Incrementer{Counter{}, Counter{}}

// ✅ Good
counters := []Incrementer{&Counter{}, &Counter{}}
```

### Addressability

Go auto-takes the address for you when calling a pointer method on an *addressable* value — but map elements and function returns are not addressable.

```go
c := Counter{}
c.Inc()      // ✅ compiles: Go rewrites this as (&c).Inc()

m := map[string]Counter{"a": {}}
m["a"].Inc() // ❌ compile error: m["a"] is not addressable

// ✅ Good - Store pointers in the map
m := map[string]*Counter{"a": {}}
m["a"].Inc()

// ✅ Or read out, mutate, write back
c := m["a"]
c.Inc()
m["a"] = c
```

## Nil Receivers Are Valid

A method on a pointer receiver can be called on a nil pointer. This is legal and occasionally useful — but it means a method can be entered with a nil receiver, so guard when it matters.

```go
// ✅ Good - A nil *List is a valid empty list
type List struct {
    head *node
}

func (l *List) Len() int {
    if l == nil {
        return 0
    }
    return l.head.count()
}

var l *List
fmt.Println(l.Len())  // 0 — no panic
```

## Receiver Naming

One or two letters, an abbreviation of the type, and **the same on every method**.

```go
// ❌ Bad - Inconsistent, and this/self are not Go
func (server *Server) Start() error
func (s *Server) Stop() error
func (this *Server) Addr() string
func (self *Server) Port() int

// ✅ Good
func (s *Server) Start() error
func (s *Server) Stop() error
func (s *Server) Addr() string
func (s *Server) Port() int
```

`stylecheck`'s ST1016 enforces consistency.

## Function Parameters Follow the Same Logic

The receiver rules generalize to ordinary parameters.

```go
// ✅ Good - Small, read-only: pass by value
func Distance(a, b Point) float64

// ✅ Good - Mutates: pass a pointer
func Normalize(v *Vector)

// ✅ Good - Large struct: pass a pointer to avoid the copy
func Render(cfg *Config) error

// ✅ Good - Already a reference type: pass by value
func Sum(nums []int) int             // slices are headers; no need for *[]int
func Lookup(m map[string]int) int    // maps are already references
func Send(ch chan<- Item)            // channels too
```

Never take a pointer to a slice, map, or channel unless you need to *reassign* the header itself — which is rare and usually a design smell.

```go
// ❌ Bad - Almost never what you want
func appendAll(dst *[]int, src []int) {
    *dst = append(*dst, src...)
}

// ✅ Good - Return the new slice, like append does
func appendAll(dst, src []int) []int {
    return append(dst, src...)
}
```

## Performance Is Not the Reason

The copy cost of a value receiver is trivial for small types, and pointer receivers can *cost* you by forcing a heap allocation via escape analysis. Choose by semantics; if it's genuinely hot, benchmark.

```bash
go test -bench=. -benchmem ./...
```

See [benchmarking.md](../performance/benchmarking.md).

## Checklist

- [ ] Every method on a type uses the same receiver kind
- [ ] Mutating methods use pointer receivers
- [ ] Types containing a mutex/WaitGroup/atomic use pointer receivers everywhere
- [ ] `go vet` copylocks passes (no lock copied by value or in a parameter)
- [ ] Value receivers only on small immutable types (enums, points, durations)
- [ ] Slices of interfaces hold pointers when the methods have pointer receivers
- [ ] Maps hold pointers when elements need mutation
- [ ] Receiver names are 1–2 letters and identical across methods
- [ ] No `this` or `self`
- [ ] No `*[]T`, `*map[K]V`, or `*chan T` parameters without a real reason

## Related

- [interfaces.md](interfaces.md) — method sets and satisfaction
- [synchronization.md](../concurrency/synchronization.md) — why copying a mutex breaks
- [struct-initialization.md](struct-initialization.md) — constructing the values
