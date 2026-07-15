---
name: go-vet
description: "go vet: the toolchain's high-signal analyzers (printf, copylocks, and more) where a finding is usually a real bug, not a style opinion. Use to understand what vet catches and why it belongs in the build rather than being optional."
phase: [verify]
category: code-quality/linting
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# go vet

## Overview

`go vet` ships with the toolchain and reports constructs that compile but are almost certainly wrong. It is tuned for a very low false-positive rate, which means **a `go vet` finding is usually a real bug**, not a style opinion. Treat it as part of the build.

It already runs automatically during `go test`. A `vet` failure will fail your tests before a single test runs.

## Run

```bash
go vet ./...
go vet -copylocks ./...        # a single analyzer
go test ./...                  # runs a subset of vet automatically
go test -vet=all ./...         # run every analyzer during test
go test -vet=off ./...         # disable (don't)
```

## The Analyzers That Matter

### `copylocks` — Copying a Mutex

The highest-severity thing `vet` finds. A copied mutex is a *different* mutex, so the lock silently protects nothing, and no test will reliably reproduce the race.

```go
type Cache struct {
    mu sync.Mutex
    m  map[string]string
}

// ❌ vet: "Get passes lock by value: Cache contains sync.Mutex"
func (c Cache) Get(k string) string {   // value receiver copies the mutex
    c.mu.Lock()
    defer c.mu.Unlock()
    return c.m[k]
}

// ✅
func (c *Cache) Get(k string) string { ... }
```

It catches every copy path, not just receivers:

```go
func process(c Cache) {}      // ❌ "passes lock by value"
c2 := c1                      // ❌ "assignment copies lock value"
list := []Cache{c1}           // ❌ copies
```

### `printf` — Format String Bugs

```go
// ❌ vet: "Printf format %d has arg name of wrong type string"
fmt.Printf("count: %d\n", name)

// ❌ vet: "Printf call needs 1 arg but has 2 args"
fmt.Printf("user: %s\n", name, id)

// ❌ vet: "Errorf call has error-wrapping directive %w" (on a non-error)
fmt.Errorf("failed: %w", "some string")
```

This only works if `vet` can *see* the format string. Two things break it:

```go
// ❌ vet cannot analyze a non-constant format string
msg := "count: %d"
fmt.Printf(msg, "wrong type")   // no warning; the bug ships

// ✅ Declare it as a constant
const msg = "count: %d"
fmt.Printf(msg, n)              // vet checks this
```

And for your own wrappers:

```go
// ❌ vet has no idea this is printf-style, so format bugs go unchecked
func (l *Logger) Info(format string, args ...any)

// ✅ The trailing `f` is what tells vet to check it
func (l *Logger) Infof(format string, args ...any)
```

See [function-naming.md](../naming/function-naming.md).

### `lostcancel` — Leaked Contexts

```go
// ❌ vet: "the cancel function is not used on all paths (possible context leak)"
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
result, err := doWork(ctx)
if err != nil {
    return err   // cancel never called
}
cancel()

// ✅
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
defer cancel()
```

### `loopclosure` — Captured Loop Variables

Largely historical: Go 1.22 made loop variables per-iteration, which fixed the underlying footgun. It still fires on pre-1.22 module targets.

```go
// ❌ Pre-Go 1.22: every goroutine sees the final value of v
for _, v := range values {
    go func() {
        fmt.Println(v)   // vet: "loop variable v captured by func literal"
    }()
}

// ✅ Go 1.22+ (with `go 1.22` in go.mod): correct as written
```

Check your `go.mod` — the semantics follow the declared language version, not your toolchain.

### `httpresponse` — Deferring Before the Error Check

```go
// ❌ vet: "using resp before checking for errors"
// On error, resp is nil, and resp.Body panics.
resp, err := http.Get(url)
defer resp.Body.Close()
if err != nil {
    return err
}

// ✅ Check first, then defer
resp, err := http.Get(url)
if err != nil {
    return err
}
defer resp.Body.Close()
```

### `composites` — Unkeyed Struct Literals

```go
// ❌ vet: "composite literal uses unkeyed fields"
// Add a field to image.Point upstream and this silently breaks.
p := image.Point{1, 2}

// ✅
p := image.Point{X: 1, Y: 2}
```

Only fires for structs from *other* packages, since reordering your own is under your control.

### `unusedresult` — Discarding a Pure Function's Result

```go
// ❌ vet: "result of fmt.Sprintf call not used"
// Strings are immutable — these do nothing at all.
fmt.Sprintf("hello %s", name)
strings.ToUpper(s)
errors.New("oops")

// ✅
msg := fmt.Sprintf("hello %s", name)
s = strings.ToUpper(s)
```

### Others Worth Knowing

| Analyzer | Catches |
|----------|---------|
| `atomic` | `x = atomic.AddInt64(&x, 1)` — a race with itself |
| `nilfunc` | Comparing a function to nil pointlessly |
| `shift` | Shifting by more bits than the type has |
| `stringintconv` | `string(42)` → `"*"`, almost never intended |
| `structtag` | Malformed struct tags (a typo'd `json:` silently does nothing) |
| `unmarshal` | Passing a non-pointer to `json.Unmarshal` |
| `tests` | Malformed `TestXxx` / `BenchmarkXxx` signatures |
| `ifaceassert` | Impossible interface assertions |
| `sortslice` | `sort.Slice` on a non-slice |

`structtag` deserves a mention — a mistyped tag is completely silent at runtime:

```go
// ❌ vet: "struct field tag not compatible with reflect.StructTag.Get"
// The space after `json:` makes the tag inert. Field serializes as "Name".
Name string `json: "name"`

// ✅
Name string `json:"name"`
```

### `fieldalignment` — Not On By Default

```bash
go vet -vettool=$(which fieldalignment) ./...
```

Reports structs whose fields waste bytes on padding. Real, but noisy — worth running only on types you allocate by the million. See [memory-allocation.md](../performance/memory-allocation.md).

### `shadow` — Not On By Default

```bash
go install golang.org/x/tools/go/analysis/passes/shadow/cmd/shadow@latest
go vet -vettool=$(which shadow) ./...
```

Catches the accidental-`:=` bug:

```go
// ❌ The inner err is a NEW variable. The outer one stays nil.
var err error
if cfg.Verbose {
    client, err := newClient()   // shadows both client and err
    _ = client
}
return err   // always nil
```

It has a meaningful false-positive rate, which is why it's opt-in. It's still worth enabling — `golangci-lint`'s `govet` runs it when you turn on `enable-all`.

## In `golangci-lint`

`govet` runs as a linter, so you get it in the same pass:

```yaml
linters:
  enable:
    - govet
  settings:
    govet:
      enable-all: true
      disable:
        - fieldalignment   # too noisy for general use
```

That turns on `shadow` too. See [golangci-lint.md](golangci-lint.md).

## CI

`go test` runs a subset of `vet` already, so a plain `go test ./...` gives you some coverage for free. Be explicit anyway:

```yaml
- name: Vet
  run: go vet ./...
```

Never use `-vet=off`. If `vet` is failing, it found something.

## Checklist

- [ ] `go vet ./...` runs in CI and fails the build
- [ ] `-vet=off` appears nowhere
- [ ] `govet` with `enable-all` is on in `golangci-lint`
- [ ] `shadow` is enabled
- [ ] Format strings are constants so `printf` can analyze them
- [ ] Printf-style wrappers are named with a trailing `f`
- [ ] `copylocks` is clean — no type with a mutex has a value receiver
- [ ] Struct tags are `vet`-clean (no stray spaces)

## Related

- [golangci-lint.md](golangci-lint.md) — running `vet` alongside everything else
- [staticcheck.md](../static-analysis/staticcheck.md) — the deeper analyzer
- [synchronization.md](../concurrency/synchronization.md) — the bugs `copylocks` prevents
