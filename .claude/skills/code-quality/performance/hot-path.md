---
name: hot-path
description: "Micro-optimizations that only pay off on a measured hot path: strconv over fmt, preallocation, strings.Builder, sync.Pool, avoiding interface boxing. Use only after benchmarking.md proves the bottleneck; applying these blind trades readability for nothing."
phase: [maintain]
category: code-quality/performance
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Hot Path Optimization

## Overview

**Everything in this file is conditional on a profile.** These techniques trade readability for speed, and applying them to code that runs a hundred times a day is a pure loss. Read [benchmarking.md](benchmarking.md) first, find your actual bottleneck, and then come back.

A hot path is code in a tight loop, a per-request path at high QPS, or a function your CPU profile puts near the top. Almost nothing else qualifies.

## `strconv` over `fmt`

`fmt.Sprint` family functions go through reflection and an interface conversion. `strconv` does not.

```go
// ❌ Slow - Reflection, interface boxing, and an allocation
s := fmt.Sprint(n)          // ~90 ns/op, 2 allocs
s := fmt.Sprintf("%d", n)   // ~100 ns/op, 2 allocs

// ✅ Fast - Direct conversion
s := strconv.Itoa(n)              // ~20 ns/op, 1 alloc
s := strconv.FormatInt(n, 10)     // same
s := strconv.FormatFloat(f, 'f', 2, 64)
s := strconv.FormatBool(b)
s := strconv.Quote(str)
```

Roughly a 4–5x difference. It matters in a loop and nowhere else — `fmt.Sprintf` in an error path or a log line is completely fine and more readable.

## Avoid Repeated String↔Byte Conversions

`[]byte(s)` and `string(b)` each copy. In a loop, hoist the conversion out.

```go
// ❌ Slow - Allocates and copies on every iteration
for i := range 1_000_000 {
    w.Write([]byte("prefix: "))   // new allocation each time
}

// ✅ Fast - Convert once, reuse
var prefix = []byte("prefix: ")   // package level

for i := range 1_000_000 {
    w.Write(prefix)
}
```

The compiler already optimizes some of these away — `string(b)` used only as a map key, or in a comparison, doesn't allocate — but it can't do it when the value escapes.

## Preallocate Slices and Maps

The single highest-value optimization in most Go code, because growth means repeated allocation *and* copying.

```go
// ❌ Slow - ~log2(n) reallocations, each copying everything so far
var out []Result
for _, u := range users {
    out = append(out, transform(u))
}

// ✅ Fast - One allocation
out := make([]Result, 0, len(users))
for _, u := range users {
    out = append(out, transform(u))
}
```

Same for maps, where growth also means rehashing every key:

```go
// ✅ Fast
m := make(map[string]User, len(users))
```

Watch the length-vs-capacity trap:

```go
// ❌ Bad - Length n, so append starts AFTER n zero values.
// Result is 2n long, half of it zeroed.
out := make([]Result, len(users))
for _, u := range users {
    out = append(out, transform(u))
}

// ✅ Good - Capacity n, length 0
out := make([]Result, 0, len(users))

// ✅ Good - Length n, indexed assignment
out := make([]Result, len(users))
for i, u := range users {
    out[i] = transform(u)
}
```

## `strings.Builder` for Concatenation

String concatenation in a loop is O(n²): every `+=` allocates a new string and copies the whole thing.

```go
// ❌ Slow - Quadratic. Genuinely catastrophic for large n.
var s string
for _, part := range parts {
    s += part
}

// ✅ Fast - Linear, amortized
var b strings.Builder
b.Grow(estimatedSize)  // one allocation, if you can estimate
for _, part := range parts {
    b.WriteString(part)
}
s := b.String()  // no copy: Builder hands over its buffer
```

`strings.Builder` contains a no-copy guard, so it must be used by pointer if passed around, and it cannot be copied after first use.

For a simple join, the standard library is already optimal:

```go
// ✅ Fast and clearer
s := strings.Join(parts, ", ")
```

## Reuse Buffers with `sync.Pool`

For objects allocated and discarded on every request, a pool trades GC pressure for a little complexity.

```go
// ✅ Good - The classic buffer pool
var bufPool = sync.Pool{
    New: func() any {
        return new(bytes.Buffer)
    },
}

func handle(w http.ResponseWriter, r *http.Request) {
    buf := bufPool.Get().(*bytes.Buffer)
    defer func() {
        buf.Reset()        // ← must reset before returning it
        bufPool.Put(buf)
    }()

    buf.WriteString("...")
    w.Write(buf.Bytes())
}
```

Three rules, all of which are easy to get wrong:

1. **Always `Reset()` before `Put`.** Otherwise the next user gets your leftover data — a genuine security bug if it's a response buffer.
2. **Never retain a reference after `Put`.** The pool may hand it to another goroutine immediately.
3. **The GC can empty the pool at any time.** `New` must be able to produce a valid object.

`sync.Pool` is only worth it for objects that are large, expensive to construct, or allocated at very high frequency. For a small struct, the allocator is already fast, and the pool will be slower.

## Avoid Interface Boxing in Loops

Putting a value in an `any` allocates if it doesn't fit in a pointer word.

```go
// ❌ Slow - Every append boxes the int into an interface: one alloc each
var vals []any
for i := range n {
    vals = append(vals, i)
}

// ✅ Fast - No boxing
var vals []int
for i := range n {
    vals = append(vals, i)
}

// ✅ Fast - Generics keep the concrete type
func Map[T, U any](in []T, f func(T) U) []U {
    out := make([]U, 0, len(in))
    for _, v := range in {
        out = append(out, f(v))
    }
    return out
}
```

## Range Copies; Index Doesn't

`for _, v := range` copies each element. For a large struct in a hot loop, that copy shows up.

```go
type Record struct {  // 500 bytes
    ...
}

// ❌ Slow - Copies 500 bytes per iteration
for _, r := range records {
    total += r.Amount
}

// ✅ Fast - No copy
for i := range records {
    total += records[i].Amount
}
```

Only reach for this on large elements in a genuinely hot loop. For small structs the copy is free, and `for _, v := range` is far more readable.

## Don't Defer in a Tight Loop

`defer` has real (if small) overhead, and defers accumulate until the *function* returns — not the loop iteration.

```go
// ❌ Bad - Both slow AND a resource leak: all 10,000 files stay open
// until processAll returns.
func processAll(paths []string) error {
    for _, p := range paths {
        f, err := os.Open(p)
        if err != nil {
            return err
        }
        defer f.Close()  // ← accumulates; runs at function exit
        process(f)
    }
    return nil
}

// ✅ Good - Scope each defer to its own function
func processAll(paths []string) error {
    for _, p := range paths {
        if err := processOne(p); err != nil {
            return fmt.Errorf("process %s: %w", p, err)
        }
    }
    return nil
}

func processOne(path string) error {
    f, err := os.Open(path)
    if err != nil {
        return err
    }
    defer f.Close()  // runs when processOne returns

    return process(f)
}
```

The leak here is the real bug; the performance is a footnote. **Never `defer` inside a loop.**

## Guard Expensive Logging

Computing a value only to throw it away because the log level is off is pure waste.

```go
// ❌ Bad - expensiveDump() runs even when debug logging is disabled
log.Debug("state", "dump", expensiveDump(s))

// ✅ Good
if log.Enabled(ctx, slog.LevelDebug) {
    log.Debug("state", "dump", expensiveDump(s))
}
```

Structured loggers evaluate their arguments eagerly — the level check inside the logger happens *after* your function has already run.

## What Not to Do

| Anti-optimization | Why it's wrong |
|-------------------|----------------|
| Rewriting clear code "for speed" without a profile | You made it worse and slower |
| `sync.Pool` for small structs | The allocator is faster than the pool |
| Avoiding all allocations everywhere | The GC is good; readability isn't recoverable |
| Micro-optimizing outside the hot path | Zero benefit, permanent cost |
| Unsafe pointer tricks | Real risk, near-zero reward |
| Fighting escape analysis by reflex | Short-lived heap objects are cheap |

## Checklist

Every one of these presupposes a profile:

- [ ] A CPU or memory profile identified this code as hot
- [ ] `strconv` replaces `fmt` in tight loops only
- [ ] Fixed string↔byte conversions are hoisted out of loops
- [ ] Slices and maps are preallocated with a known size
- [ ] `strings.Builder` (or `strings.Join`) replaces `+=` in loops
- [ ] `sync.Pool` objects are `Reset()` before `Put`, and never retained
- [ ] No interface boxing in hot loops — generics instead
- [ ] Large structs are ranged by index, not by value
- [ ] No `defer` inside a loop, anywhere, hot or not
- [ ] Expensive log arguments are guarded by a level check
- [ ] `benchstat` confirms the change is real (not `~`)

## Related

- [benchmarking.md](benchmarking.md) — measure first
- [memory-allocation.md](memory-allocation.md) — allocation and the GC
- [struct-initialization.md](../patterns/struct-initialization.md) — preallocation
