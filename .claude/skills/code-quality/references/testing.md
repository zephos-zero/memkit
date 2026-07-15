# Go Testing Reference

Condensed reference. Full guidance in [../testing/](../testing/).

## The Standard Shape

```go
func TestParseDuration(t *testing.T) {
    tests := []struct {
        name    string
        give    string
        want    time.Duration
        wantErr bool
    }{
        {name: "seconds", give: "30s", want: 30 * time.Second},
        {name: "compound", give: "1h30m", want: 90 * time.Minute},
        {name: "missing unit", give: "30", wantErr: true},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            t.Parallel()

            got, err := ParseDuration(tt.give)

            if tt.wantErr {
                if err == nil {
                    t.Fatalf("ParseDuration(%q) error = nil, want error", tt.give)
                }
                return
            }
            if err != nil {
                t.Fatalf("ParseDuration(%q) error = %v, want nil", tt.give, err)
            }
            if got != tt.want {
                t.Errorf("ParseDuration(%q) = %v, want %v", tt.give, got, tt.want)
            }
        })
    }
}
```

Conventions: slice `tests`, loop var `tt`, fields `give`/`want`, every case has a `name`, every case runs in `t.Run`.

**Keep logic out of the table.** If the subtest body branches on which case it is, split it into two tests. A little duplication beats a decision tree in your test harness.

## Failure Messages

The standard form: `f(input) = got, want want`.

```go
// ❌ Which case? What value? Expected what?
t.Error("failed")
t.Errorf("bad result: %v", got)

// ✅
t.Errorf("ParseDuration(%q) = %v, want %v", give, got, want)
t.Errorf("Parse(%q) error = %v, want nil", give, err)
```

Use `%q` for strings — otherwise `""` and `" "` are invisible.

## Comparing

```go
// ❌ DeepEqual says "not equal" and nothing else
if !reflect.DeepEqual(got, want) {}

// ✅ cmp.Diff points at the field
if diff := cmp.Diff(want, got); diff != "" {
    t.Errorf("Load() mismatch (-want +got):\n%s", diff)
}
```

`cmp.Diff(want, got)` — want **first**, or the `-want +got` legend lies.

```go
cmp.Diff(want, got, cmp.AllowUnexported(Point{}))
cmp.Diff(want, got, cmpopts.IgnoreFields(User{}, "CreatedAt"))
cmp.Diff(want, got, cmpopts.SortSlices(func(a, b User) bool { return a.ID < b.ID }))
cmp.Diff(want, got, cmpopts.EquateApprox(0, 1e-9))
```

## Errors

```go
// ❌ Tests the message, not the behavior
if err.Error() != "not found" {}

// ✅ Sentinel
if !errors.Is(err, tt.wantErr) {
    t.Errorf("Get(%q) error = %v, want %v", tt.give, err, tt.wantErr)
}

// ✅ Typed
var verr *ValidationError
if !errors.As(err, &verr) {
    t.Fatalf("Validate() error = %v, want *ValidationError", err)
}
if verr.Field != "email" {
    t.Errorf("Field = %q, want %q", verr.Field, "email")
}
```

## `Error` vs `Fatal`

- **`Fatal`** — setup, and anything the rest of the test dereferences.
- **`Error`** — independent assertions. One run should report all three broken fields.
- **Never `Fatal` in a goroutine.** It calls `runtime.Goexit`; the test may still pass.

## Helpers

```go
func mustLoad(t *testing.T, path string) *Config {
    t.Helper()   // ← without this, every failure points at THIS line

    cfg, err := Load(path)
    if err != nil {
        t.Fatalf("Load(%q) error = %v", path, err)
    }
    return cfg
}
```

`*testing.T` first. `t.Helper()` first line.

## Cleanup

```go
t.Cleanup(func() { s.Stop() })   // runs after the test AND its subtests, LIFO
dir := t.TempDir()               // auto-removed
ctx := t.Context()               // auto-cancelled (Go 1.24+)
t.Setenv("KEY", "value")         // auto-restored; disallows t.Parallel()
```

`t.Cleanup` composes into helpers in a way `defer` cannot — the helper owns its own teardown.

## Test Doubles

Hand-written structs. Not a mocking framework.

```go
// Stub — canned answers
type stubStore struct {
    getFn func(context.Context, string) (*User, error)
}

func (s stubStore) Get(ctx context.Context, id string) (*User, error) {
    return s.getFn(ctx, id)
}

// Named for behavior — reads better at the call site
type alwaysDeclines struct{}

func (alwaysDeclines) Charge(context.Context, Money) error { return ErrDeclined }

svc := New(alwaysDeclines{})

// Fake — a real, simplified implementation. Needs a mutex for -race + t.Parallel().
type fakeStore struct {
    mu sync.Mutex
    m  map[string]*User
}

// Spy — records calls. Return a COPY.
func (s *spyMailer) Sent() []sentMail {
    s.mu.Lock()
    defer s.mu.Unlock()
    return slices.Clone(s.sent)
}

// Partial — embed the interface, implement one method.
// The other 11 panic if called, which is exactly the signal you want.
type fakeStore struct {
    store.Store   // embedded, nil
    getFn func(context.Context, string) (*User, error)
}
```

A fake must return the **same errors** the real thing does, or your tests pass and production panics.

Shared doubles go in a `<pkg>test` package (`creditcardtest`).

## Prefer the Real Thing

```go
dir := t.TempDir()                              // real filesystem
srv := httptest.NewServer(handler)              // real HTTP
fsys := fstest.MapFS{"cfg.yaml": &fstest.MapFile{Data: b}}   // real fs.FS
```

These can't drift from the contract. A hand-written double can.

## Examples

Compiled, run, **and** rendered on `pkg.go.dev`. The only docs that can't go stale.

```go
func ExampleParseDuration() {
    d, _ := ParseDuration("1h30m")
    fmt.Println(d)
    // Output: 1h30m0s
}

func Example()                    // package
func ExampleClient_Get()          // method
func ExampleClient_Get_timeout()  // named variant
```

`// Output:` is the assertion. Omit it and the example compiles but never runs.
Use `// Unordered output:` for map iteration.

## Independence

Every test must pass alone, in any order, alongside any other.

```bash
go test -shuffle=on ./...   # randomize order
go test -count=1 ./...      # bypass the cache
```

No package-level shared state. Each test builds what it needs.

## Don't Test Implementation Details

```go
// ❌ Reaches into internals; a rename breaks it
if len(c.m) != 1 {}

// ✅ Asserts on the contract
got, ok := c.Get("k")
```

Write tests in `package foo_test` (external) to enforce this — you can only reach the exported API.

## `TestMain`

```go
func TestMain(m *testing.M) {
    goleak.VerifyTestMain(m)   // fail any test that leaks a goroutine
}
```

## Coverage

```bash
go test -race -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
go tool cover -func=coverage.out | awk '$3 == "0.0%"'   # the real signal
```

- `atomic` mode is **required** with `-race`.
- `-coverpkg=./...` or integration-covered packages read as 0%.
- **Coverage finds untested code. It does not measure test quality.** A test with no assertions covers everything and verifies nothing.
- Gate on **patch** coverage, not project total.

## Benchmarks

```go
func BenchmarkParse(b *testing.B) {
    data := setup()
    b.ResetTimer()

    for b.Loop() {          // Go 1.24+: prevents dead-code elimination
        Parse(data)
    }
}
```

```bash
go test -bench=. -benchmem ./...
go test -bench=. -benchmem -count=10 ./... > new.txt
benchstat old.txt new.txt        # `~` means no real change — revert
```

`-count=1` comparisons are noise. Always `benchstat` with `-count=10`.

## Commands

```bash
go test ./...
go test -race ./...
go test -run 'TestParse/missing_unit'
go test -shuffle=on -count=1 ./...
go test -v ./...
go test -fuzz=FuzzParse -fuzztime=60s
```

## Checklist

- [ ] Table-driven: `tests`, `tt`, `give`/`want`, `t.Run`
- [ ] No conditional logic in the subtest body
- [ ] `t.Parallel()` wherever cases are independent
- [ ] Failures say function, input, got, want; strings use `%q`
- [ ] `cmp.Diff(want, got)` for structs
- [ ] `errors.Is`/`As` — never string matching
- [ ] `Fatal` on setup, `Error` on assertions, never `Fatal` in a goroutine
- [ ] Every helper calls `t.Helper()`
- [ ] Doubles are hand-written; fakes are concurrency-safe
- [ ] Real implementations used where fast (`httptest`, `t.TempDir`)
- [ ] Exported API has runnable `Example`s
- [ ] Tests pass with `-shuffle=on` and in isolation
- [ ] `goleak.VerifyTestMain`
- [ ] `-race` in CI
