---
name: test-quality
description: "What separates a good test from one that merely covers: actionable failure messages, Error vs Fatal, t.Helper(), t.Cleanup, examples, and not testing implementation details. Use when a test fails uninformatively or asserts on internals."
phase: [implement]
category: code-quality/testing
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Test Quality

## Overview

A test's real job starts the moment it fails. A failure that says `FAIL: got false, want true` costs an engineer twenty minutes of bisecting and print statements. A failure that says exactly which function, which input, and which field is wrong costs them thirty seconds. Write for that moment.

## Failure Messages Must Be Actionable

A good message answers three questions without opening the test file: **what was called, what came back, and what was expected.**

```go
// ❌ Bad - Tells you nothing. Which case? What value? What was expected?
if got != want {
    t.Error("failed")
    t.Error("test failed")
    t.Errorf("bad result: %v", got)
}

// ✅ Good - Function, input, got, want
if got != want {
    t.Errorf("ParseDuration(%q) = %v, want %v", give, got, want)
}
```

The standard Go phrasing is `f(input) = got, want expected`. Follow it; every Go engineer parses it instantly.

```go
// ✅ Good - The established forms
t.Errorf("Sum(%v) = %d, want %d", give, got, want)
t.Errorf("Parse(%q) error = %v, want nil", give, err)
t.Errorf("Parse(%q) error = nil, want %v", give, wantErr)
t.Errorf("Client.Get() status = %d, want %d", got.StatusCode, http.StatusOK)
```

Use `%q` for strings — it quotes them, so trailing whitespace and empty strings are visible.

```go
// ❌ Bad - Is that an empty string? A space? You can't tell.
t.Errorf("Name() = %s, want %s", got, want)
// → Name() = , want

// ✅ Good
t.Errorf("Name() = %q, want %q", got, want)
// → Name() = "", want "ada"
```

### Show a Diff for Structs

```go
// ❌ Bad - Two walls of struct text; you diff them by eye
t.Errorf("got %+v, want %+v", got, want)

// ✅ Good - cmp.Diff points at the field
if diff := cmp.Diff(want, got); diff != "" {
    t.Errorf("Load() mismatch (-want +got):\n%s", diff)
}
```

## `Error` vs `Fatal`

`t.Error` records the failure and keeps going. `t.Fatal` records it and stops the test immediately.

```go
// ✅ Good - Fatal when continuing is pointless or would panic
u, err := Load(path)
if err != nil {
    t.Fatalf("Load(%q) error = %v, want nil", path, err)  // u is nil below
}

// ✅ Good - Error when you want to see every failing assertion at once
if got := u.Name; got != "ada" {
    t.Errorf("Name = %q, want %q", got, "ada")
}
if got := u.Email; got != "ada@example.com" {
    t.Errorf("Email = %q, want %q", got, "ada@example.com")
}
```

Rule of thumb: **`Fatal` on setup and on anything the rest of the test dereferences; `Error` on independent assertions.** One run should tell you about all three broken fields, not just the first.

### Never Call `Fatal` from a Goroutine

`t.Fatal` calls `runtime.Goexit`, which only ends *that* goroutine — the test itself carries on and may pass.

```go
// ❌ Bad - Fatal in a goroutine doesn't fail the test properly
go func() {
    if err := do(); err != nil {
        t.Fatal(err)  // exits the goroutine; the test may still pass
    }
}()

// ✅ Good - Error is safe from any goroutine
go func() {
    if err := do(); err != nil {
        t.Errorf("do() error = %v", err)
        return
    }
}()
```

## Helpers Must Call `t.Helper()`

Without it, failures are reported at the line *inside* the helper, so every failure points at the same useless line.

```go
// ❌ Bad - Every failure reports helpers.go:12, not the calling test
func mustLoad(t *testing.T, path string) *Config {
    cfg, err := Load(path)
    if err != nil {
        t.Fatalf("Load(%q) error = %v", path, err)
    }
    return cfg
}

// ✅ Good - Failures are attributed to the caller's line
func mustLoad(t *testing.T, path string) *Config {
    t.Helper()  // ← this line

    cfg, err := Load(path)
    if err != nil {
        t.Fatalf("Load(%q) error = %v", path, err)
    }
    return cfg
}
```

`t.Helper()` goes first in the function, and `*testing.T` goes first in the parameter list.

## Clean Up with `t.Cleanup`

`t.Cleanup` runs after the test *and its subtests* finish, in LIFO order. It composes into helpers in a way `defer` cannot.

```go
// ✅ Good - The helper owns its own teardown; the caller doesn't have to know
func newTestServer(t *testing.T) *Server {
    t.Helper()

    s := New(":0")
    if err := s.Start(); err != nil {
        t.Fatalf("Start() error = %v", err)
    }
    t.Cleanup(func() {
        if err := s.Stop(); err != nil {
            t.Errorf("Stop() error = %v", err)
        }
    })
    return s
}

// The test is now one line, and cannot forget to clean up:
func TestServer(t *testing.T) {
    s := newTestServer(t)
    ...
}
```

Prefer the built-ins where they exist — they're already cleanup-aware:

```go
dir := t.TempDir()        // removed automatically
ctx := t.Context()        // cancelled automatically (Go 1.24+)
t.Setenv("KEY", "value")  // restored automatically; disallows t.Parallel()
```

## Runnable Examples

`Example` functions are compiled, executed, *and* rendered in godoc. They are the only documentation that cannot go stale.

```go
// ✅ Good - Documentation the compiler checks
func ExampleParseDuration() {
    d, err := ParseDuration("1h30m")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(d)
    // Output: 1h30m0s
}
```

The `// Output:` comment is the assertion — the test fails if stdout doesn't match. Omit it and the example is compiled but not run.

Naming determines where it appears in the docs:

```go
func Example()                  // package-level
func ExampleParseDuration()     // for the ParseDuration function
func ExampleClient_Get()        // for the Client.Get method
func ExampleClient_Get_timeout() // a named variant, lowercase suffix
```

Use `// Unordered output:` when order isn't deterministic (map iteration):

```go
func ExampleTags() {
    for _, tag := range Tags() {
        fmt.Println(tag)
    }
    // Unordered output:
    // alpha
    // beta
}
```

## Parallelism

`t.Parallel()` shortens the suite and surfaces races. Mark every test that can be parallel.

```go
func TestParse(t *testing.T) {
    t.Parallel()
    ...
}
```

Parallel tests must not share mutable state, must not depend on ordering, and must not use `t.Setenv` (which panics if the test is parallel, because the environment is process-global).

Control the degree with `-p` and `-parallel`:

```bash
go test -parallel 8 ./...
```

## Don't Test Implementation Details

Assert on observable behavior. A test coupled to *how* a function works fails on every refactor that changed nothing a user could see.

```go
// ❌ Bad - Asserts on internal state. Rename the field, break the test.
func TestCache_Put(t *testing.T) {
    c := New()
    c.Put("k", "v")

    if len(c.m) != 1 {  // reaching into the implementation
        t.Errorf("internal map size = %d, want 1", len(c.m))
    }
}

// ✅ Good - Asserts on the contract
func TestCache_Put(t *testing.T) {
    c := New()
    c.Put("k", "v")

    got, ok := c.Get("k")
    if !ok {
        t.Fatal("Get(\"k\") not found, want found")
    }
    if got != "v" {
        t.Errorf("Get(\"k\") = %q, want %q", got, "v")
    }
}
```

Writing tests in an **external test package** (`package foo_test`) enforces this mechanically — you can only reach the exported API.

```go
// user/store_test.go
package user_test  // not `package user`

import "github.com/acme/app/internal/user"
```

When a test genuinely needs an internal, expose it deliberately through `export_test.go`:

```go
// user/export_test.go — only compiled under `go test`
package user

// ParseInternal exposes parse for testing.
var ParseInternal = parse
```

## Test Independence

Every test must pass alone, in any order, and alongside any other test.

```go
// ❌ Bad - Package-level state shared between tests. Order-dependent,
// impossible to parallelize, and fails in isolation.
var testStore = NewStore()

func TestPut(t *testing.T) { testStore.Put("k", "v") }
func TestGet(t *testing.T) {
    if _, ok := testStore.Get("k"); !ok {  // depends on TestPut running first
        t.Error("not found")
    }
}

// ✅ Good - Each test builds what it needs
func TestGet(t *testing.T) {
    t.Parallel()

    s := NewStore()
    s.Put("k", "v")

    got, ok := s.Get("k")
    ...
}
```

Verify with:

```bash
go test -shuffle=on ./...   # randomize order
go test -count=1 ./...      # bypass the result cache
```

## `TestMain` for Package-Wide Setup

```go
func TestMain(m *testing.M) {
    // Fail any test that leaks a goroutine.
    goleak.VerifyTestMain(m)
}
```

If you need setup *and* leak detection:

```go
func TestMain(m *testing.M) {
    flag.Parse()
    if err := setup(); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }

    code := m.Run()

    teardown()
    os.Exit(code)
}
```

## Checklist

- [ ] Failure messages follow `f(input) = got, want want`
- [ ] Strings are printed with `%q`
- [ ] Structs are compared with `cmp.Diff(want, got)` and a `(-want +got)` legend
- [ ] `t.Fatal` on setup; `t.Error` on independent assertions
- [ ] No `t.Fatal` inside a goroutine
- [ ] Every helper calls `t.Helper()` and takes `*testing.T` first
- [ ] Cleanup uses `t.Cleanup`, `t.TempDir`, `t.Context`, `t.Setenv`
- [ ] Exported API has runnable `Example` functions with `// Output:`
- [ ] `t.Parallel()` on every test that can take it
- [ ] Tests assert on behavior, not internal state
- [ ] Tests pass with `-shuffle=on` and in isolation
- [ ] `goleak.VerifyTestMain` guards the package

## Related

- [table-driven-tests.md](table-driven-tests.md) — the standard test shape
- [test-doubles.md](test-doubles.md) — fakes and stubs
- [code-coverage.md](../static-analysis/code-coverage.md) — measuring, and its limits
- [godoc.md](../documentation/godoc.md) — examples as documentation
