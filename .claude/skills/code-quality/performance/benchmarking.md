---
name: benchmarking
description: "Measure before optimizing: writing benchmarks, keeping setup out of the timer, benchstat, profiling, escape analysis, tracking regressions in CI. Read this first before any performance work; everything in performance/ is conditional on a profile."
phase: [maintain]
category: code-quality/performance
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Benchmarking

## Overview

Every rule in the `performance/` directory is conditional on one thing: **you have measured, and this code is actually hot.** Go's tooling for that is exceptionally good and built into the standard library, so there is no excuse for guessing.

Optimization applied without measurement makes code harder to read and, often, slower.

## Writing a Benchmark

```go
func BenchmarkParseDuration(b *testing.B) {
    for b.Loop() {          // Go 1.24+
        ParseDuration("1h30m")
    }
}

// Pre-1.24 form, still everywhere:
func BenchmarkParseDuration(b *testing.B) {
    for range b.N {
        ParseDuration("1h30m")
    }
}
```

`b.Loop()` is preferred on Go 1.24+: it prevents the compiler from optimizing away the call, and it excludes setup from the timing automatically.

Run it:

```bash
go test -bench=. -benchmem ./...
```

```
BenchmarkParseDuration-8   28419230   42.1 ns/op   16 B/op   1 allocs/op
                        │         │         │           │            │
                        │         │         │           │            └─ allocations per op
                        │         │         │           └───────────── bytes per op
                        │         │         └───────────────────────── time per op
                        │         └─────────────────────────────────── iterations run
                        └───────────────────────────────────────────── GOMAXPROCS
```

`-benchmem` is not optional. Allocations are usually the thing you can actually fix, and `allocs/op` is the most actionable number on the line.

## Keep Setup Out of the Timer

```go
// ❌ Bad - Timing the setup along with the thing you care about
func BenchmarkProcess(b *testing.B) {
    for range b.N {
        data := generateLargeInput()  // dominates the measurement
        Process(data)
    }
}

// ✅ Good - Setup once, then reset
func BenchmarkProcess(b *testing.B) {
    data := generateLargeInput()
    b.ResetTimer()

    for b.Loop() {
        Process(data)
    }
}

// ✅ Good - Setup inside the loop, but excluded
func BenchmarkProcess(b *testing.B) {
    for b.Loop() {
        b.StopTimer()
        data := generateLargeInput()
        b.StartTimer()

        Process(data)
    }
}
```

`b.Loop()` handles the first case for you — code before the loop isn't timed.

## Don't Let the Compiler Delete Your Benchmark

If a result is unused, the optimizer may remove the call entirely and you'll benchmark an empty loop.

```go
// ❌ Bad - Result discarded; may compile to nothing. Suspiciously fast.
func BenchmarkFib(b *testing.B) {
    for range b.N {
        Fib(20)  // dead code
    }
}

// ✅ Good - Sink the result into a package-level var the compiler can't prove unused
var result int

func BenchmarkFib(b *testing.B) {
    var r int
    for range b.N {
        r = Fib(20)
    }
    result = r
}
```

`b.Loop()` (Go 1.24+) makes this unnecessary — it keeps the call alive by construction.

A benchmark reporting sub-nanosecond times is almost always this bug.

## Table-Driven Benchmarks

```go
func BenchmarkEncode(b *testing.B) {
    sizes := []int{10, 100, 1000, 10000}

    for _, size := range sizes {
        b.Run(fmt.Sprintf("size=%d", size), func(b *testing.B) {
            data := make([]byte, size)
            b.SetBytes(int64(size))  // reports MB/s
            b.ReportAllocs()

            for b.Loop() {
                Encode(data)
            }
        })
    }
}
```

`b.SetBytes` adds a throughput column, which is what you want for anything processing a stream.

## Compare with `benchstat`

A single benchmark run is noise. `benchstat` runs the statistics for you and tells you whether a change is real.

```bash
go install golang.org/x/perf/cmd/benchstat@latest

# Capture the baseline (multiple runs!)
git stash
go test -bench=. -benchmem -count=10 ./... > old.txt

# Capture the change
git stash pop
go test -bench=. -benchmem -count=10 ./... > new.txt

benchstat old.txt new.txt
```

```
name              old time/op    new time/op    delta
ParseDuration-8     42.1ns ± 2%    28.3ns ± 1%   -32.78%  (p=0.000 n=10+10)

name              old alloc/op   new alloc/op   delta
ParseDuration-8      16.0B ± 0%      0.0B       -100.00%  (p=0.000 n=10+10)
```

`-count=10` is the point. With `-count=1` you're comparing two samples of a noisy process, and the `delta` is meaningless. If `benchstat` prints `~` instead of a percentage, the change is within noise — you did nothing.

Quiet the machine before you measure: close everything, disable turbo/power management if you can, and don't trust results from a laptop on battery or a shared CI box.

## Profiling

Benchmarks tell you *that* something is slow. Profiles tell you *where*.

```bash
# Collect
go test -bench=BenchmarkProcess -cpuprofile=cpu.out -memprofile=mem.out ./pkg

# Explore
go tool pprof -http=:8080 cpu.out
```

The web UI's **Flame Graph** and **Top** views are where you should start. In the terminal:

```
(pprof) top10        # heaviest functions
(pprof) list Process # annotated source, line by line
(pprof) web          # call graph as SVG
```

### Memory Profiles

```bash
go tool pprof -http=:8080 mem.out
```

Two views that answer different questions:

```bash
-sample_index=alloc_space   # total allocated ever → GC pressure
-sample_index=inuse_space   # currently held → memory leaks
```

Use `alloc_space` when chasing allocation churn, `inuse_space` when chasing a leak.

### Profiling a Live Server

```go
import _ "net/http/pprof"  // registers handlers on DefaultServeMux

func main() {
    go func() {
        // Never expose this port publicly.
        log.Println(http.ListenAndServe("localhost:6060", nil))
    }()
    ...
}
```

```bash
go tool pprof -http=:8080 http://localhost:6060/debug/pprof/profile?seconds=30
go tool pprof -http=:8080 http://localhost:6060/debug/pprof/heap
go tool pprof -http=:8080 http://localhost:6060/debug/pprof/goroutine  # find leaks
```

The `goroutine` profile is the fastest way to confirm a suspected goroutine leak in production — if the count climbs monotonically, you have one.

## Escape Analysis

To see why something allocates:

```bash
go build -gcflags='-m' ./... 2>&1 | grep 'escapes to heap'
```

```
./main.go:12:6: moved to heap: buf
./main.go:18:13: ... argument does not escape
```

A value "escapes to heap" when the compiler cannot prove it dies with the function — typically because it's returned, stored in an interface, captured by a closure that outlives the call, or passed to something the compiler can't see through.

```go
// Escapes: the pointer outlives the function
func newUser() *User {
    u := User{}   // moved to heap
    return &u
}

// Doesn't escape: dies with the call, so it's stack-allocated
func process() {
    u := User{}
    use(u)
}
```

Don't fight escape analysis by reflex. A heap allocation the GC collects immediately is cheap; readability is not.

## Track Regressions in CI

```yaml
# .github/workflows/bench.yml
- name: Benchmark
  run: go test -bench=. -benchmem -count=10 ./... | tee new.txt

- name: Compare against main
  run: |
    git checkout main
    go test -bench=. -benchmem -count=10 ./... > old.txt
    git checkout -
    benchstat old.txt new.txt
```

Shared CI runners are noisy, so treat this as a smoke alarm for large regressions, not a precision instrument. Anything under ~10% on CI hardware is probably noise.

## The Order of Operations

1. **Ship it correct.** A correct, readable implementation is the baseline.
2. **Profile under a realistic load.** Not a microbenchmark of what you *assume* is hot.
3. **Find the actual bottleneck.** It is very often I/O, a missing index, an N+1 query, or a lock — not your Go code.
4. **Fix the algorithm.** O(n²) → O(n log n) beats every micro-optimization in this directory combined.
5. **Then, and only then**, reach for [hot-path.md](hot-path.md) and [memory-allocation.md](memory-allocation.md).
6. **Measure again with `benchstat`.** If it says `~`, revert your change.

## Checklist

- [ ] A benchmark exists before any optimization is attempted
- [ ] `-benchmem` is always on
- [ ] Setup is excluded from the timer (`b.Loop()` or `b.ResetTimer()`)
- [ ] Results are sunk so the compiler can't delete the call
- [ ] Comparisons use `-count=10` and `benchstat`, never a single run
- [ ] A `~` from benchstat is treated as "no change" and the diff is reverted
- [ ] A CPU/memory profile identified the bottleneck before any code changed
- [ ] Algorithmic fixes were exhausted before micro-optimizations
- [ ] `net/http/pprof` is bound to localhost only

## Related

- [hot-path.md](hot-path.md) — what to do once you've measured
- [memory-allocation.md](memory-allocation.md) — reducing allocs/op
