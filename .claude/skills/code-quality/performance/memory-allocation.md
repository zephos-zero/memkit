---
name: memory-allocation
description: "Allocation rate as the real GC cost: stack vs heap, escape analysis, slice backing arrays, struct field ordering, reading memory profiles. Use when allocs/op shows up in a profile. Not a license to pre-optimize."
phase: [maintain]
category: code-quality/performance
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Memory and Allocation

## Overview

Go's garbage collector is genuinely good — sub-millisecond pause times, concurrent, and it will handle almost anything you throw at it. The cost that actually shows up in profiles is not the *collection*; it's the **allocation rate**. Fewer allocations means less GC work, better cache locality, and less pressure. `allocs/op` is the number to watch.

As always: profile first. See [benchmarking.md](benchmarking.md).

## Stack vs Heap

Go decides where a value lives via **escape analysis**, not by whether you wrote `new`. A value that provably dies with its function goes on the stack — free to allocate, free to reclaim. A value the compiler cannot prove dies goes to the heap, where the GC must eventually collect it.

```bash
go build -gcflags='-m' ./... 2>&1 | grep -E 'escapes to heap|moved to heap'
```

```go
// Stack — dies with the function
func process() {
    u := User{Name: "ada"}
    use(u)
}

// Heap — the pointer outlives the function
func newUser() *User {
    u := User{Name: "ada"}
    return &u          // "moved to heap: u"
}
```

### What Forces an Escape

```go
// 1. Returning a pointer
func f() *T { t := T{}; return &t }

// 2. Storing in an interface (the value is boxed)
var v any = 42                  // 42 escapes

// 3. Capture by a closure that outlives the call
func f() func() int {
    n := 0
    return func() int { n++; return n }  // n escapes
}

// 4. Sending on a channel
ch <- &t

// 5. Storing into a heap-allocated structure
s = append(s, &t)

// 6. A size the compiler can't determine at compile time
n := userInput()
buf := make([]byte, n)          // escapes; size unknown

// 7. Passing to something the compiler can't see through
// (notably: variadic ...any, i.e. every fmt.Printf argument)
fmt.Println(t)                  // t escapes
```

That last one is why `fmt.Println` in a hot loop is more expensive than it looks: every argument is boxed into an `any` and escapes.

**Do not fight escape analysis by reflex.** A short-lived heap object is cheap, and contorting your API to keep something on the stack is usually a bad trade. This is diagnostic information for when a profile has already pointed you here.

## The Allocations That Actually Matter

In practice, four patterns account for most avoidable allocation in Go code.

### 1. Slice Growth

Every `append` past capacity allocates a new backing array and copies. Growing a slice to n elements costs O(log n) allocations and O(n) copying.

```go
// ❌ ~20 allocations to reach 1M elements, copying ~2M elements total
var out []int
for i := range 1_000_000 {
    out = append(out, i)
}

// ✅ 1 allocation, 0 copies
out := make([]int, 0, 1_000_000)
for i := range 1_000_000 {
    out = append(out, i)
}
```

### 2. Map Growth

Worse than slices: growth means rehashing every key.

```go
// ✅ Size it up front whenever you can
m := make(map[string]User, len(users))
```

### 3. String Concatenation

Quadratic. Each `+=` allocates a whole new string and copies everything.

```go
// ❌ O(n²) allocation and copying
var s string
for _, p := range parts {
    s += p
}

// ✅ O(n)
var b strings.Builder
b.Grow(size)
for _, p := range parts {
    b.WriteString(p)
}
```

### 4. Interface Boxing

Putting a non-pointer value into an `any` allocates, because the interface needs somewhere to point.

```go
// ❌ One allocation per element
var vals []any
for i := range n {
    vals = append(vals, i)   // int boxed into any → allocates
}

// ✅ No boxing
var vals []int
```

Generics let you keep the concrete type through a generic function, avoiding the box entirely.

## Slices Retain Their Backing Array

A subslice keeps the *entire* original array alive. Slice one element out of a 100MB buffer and hold onto it, and you're holding 100MB.

```go
// ❌ Bad - The 100MB `data` cannot be collected while `head` is alive
func firstLine(data []byte) []byte {
    i := bytes.IndexByte(data, '\n')
    return data[:i]        // shares data's backing array
}

// ✅ Good - Copy out what you need; the original becomes collectable
func firstLine(data []byte) []byte {
    i := bytes.IndexByte(data, '\n')
    return slices.Clone(data[:i])
}
```

The same leak applies when removing elements from a slice of pointers — the removed pointer is still in the backing array.

```go
// ❌ Bad - The last element is still referenced by the array; it can't be GC'd
func remove(s []*User, i int) []*User {
    return append(s[:i], s[i+1:]...)   // s[len(s)-1] still points at a User
}

// ✅ Good - Zero the vacated slot
func remove(s []*User, i int) []*User {
    copy(s[i:], s[i+1:])
    s[len(s)-1] = nil    // let the GC have it
    return s[:len(s)-1]
}

// ✅ Best - The standard library handles this correctly
s = slices.Delete(s, i, i+1)
```

## Struct Field Ordering

Go aligns struct fields, and a bad ordering wastes bytes on padding. This only matters when you have millions of instances.

```go
// ❌ 24 bytes: bool(1) + 7 padding + int64(8) + bool(1) + 7 padding
type Bad struct {
    a bool
    b int64
    c bool
}

// ✅ 16 bytes: int64(8) + bool(1) + bool(1) + 6 padding
type Good struct {
    b int64
    a bool
    c bool
}
```

Rule: **order fields from largest to smallest**. `fieldalignment` (in `golangci-lint`'s `govet`) will flag these.

Don't reorder for this reason unless you're genuinely allocating millions of the struct. Grouping related fields together is worth more to the next reader than 8 bytes.

## Reading Memory Profiles

```bash
go test -bench=. -memprofile=mem.out ./pkg
go tool pprof -http=:8080 mem.out
```

Two indices, two different questions:

```bash
-sample_index=alloc_space   # everything ever allocated → GC pressure / churn
-sample_index=alloc_objects # count of allocations → what to reduce
-sample_index=inuse_space   # currently held → memory leaks
-sample_index=inuse_objects # objects currently held
```

- Chasing **allocation churn** (high `allocs/op`, GC using CPU)? Use `alloc_objects`.
- Chasing a **leak** (RSS climbing without bound)? Use `inuse_space`.

## GC Tuning

Reach for this only after you've reduced allocations, not instead of doing so.

```bash
GOGC=200        # collect when the heap doubles the live set (default 100).
                # Less frequent GC, more memory used.

GOMEMLIMIT=4GiB # A soft memory ceiling (Go 1.19+). The GC works harder as
                # you approach it. This is the good one.
```

`GOMEMLIMIT` is the right lever in a container: set it a little below your cgroup limit and the GC will do its best to keep you under, rather than getting OOM-killed.

```go
// Or set it in code
import "runtime/debug"

func main() {
    debug.SetMemoryLimit(4 << 30)  // 4 GiB
}
```

Never call `runtime.GC()` in production code. If you think you need it, you have an allocation problem the GC is correctly reporting.

## Watch for Leaks

Go has a GC, so "leak" means *something is still referenced that shouldn't be*.

| Leak | Cause | Fix |
|------|-------|-----|
| Goroutine leak | Blocked forever on a channel | [goroutine-lifecycle.md](../concurrency/goroutine-lifecycle.md) |
| Slice retention | Subslice pins a huge backing array | `slices.Clone` |
| Map that only grows | Cache with no eviction | TTL / LRU / periodic reset |
| Unstopped ticker | `time.NewTicker` without `Stop()` | `defer t.Stop()` |
| Unbounded queue | Buffered channel that never drains | Bound it; apply backpressure |
| Finalizer chains | `SetFinalizer` keeping objects alive | Don't use finalizers |

The goroutine leak is by far the most common, and each leaked goroutine holds its entire stack and everything it references.

```bash
# Confirm in production
go tool pprof http://localhost:6060/debug/pprof/goroutine
```

If the goroutine count grows monotonically, that's your leak. `goleak` catches these in tests before they ship — see [test-quality.md](../testing/test-quality.md).

## Checklist

- [ ] A memory profile identified the allocation site before any change
- [ ] Slices and maps are preallocated with a known capacity
- [ ] `strings.Builder` replaces `+=` string concatenation in loops
- [ ] No interface boxing of values in hot loops
- [ ] Subslices of large buffers are cloned when retained
- [ ] Removed pointer elements are zeroed (or `slices.Delete` is used)
- [ ] Caches have an eviction policy
- [ ] Tickers and timers are stopped
- [ ] `goleak` guards against goroutine leaks in tests
- [ ] `GOMEMLIMIT` is set in containers
- [ ] No `runtime.GC()` calls in production code
- [ ] Struct field alignment considered only for high-cardinality types

## Related

- [benchmarking.md](benchmarking.md) — measuring allocations
- [hot-path.md](hot-path.md) — reducing them
- [goroutine-lifecycle.md](../concurrency/goroutine-lifecycle.md) — the most common leak
