---
name: table-driven-tests
description: "The default shape of a Go test: cases in a table, one runnable subtest each, give/want naming, parallel subtests, keeping logic out of the table. Use when testing anything with multiple input/output cases, which is most functions."
phase: [implement]
category: code-quality/testing
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Table-Driven Tests

## Overview

Table-driven tests are the default shape of a Go test. They separate the *cases* from the *logic that exercises them*, so adding a case is one line, and every case gets an independently-named, independently-runnable subtest.

## The Canonical Form

```go
func TestParseDuration(t *testing.T) {
    tests := []struct {
        name    string
        give    string
        want    time.Duration
        wantErr bool
    }{
        {
            name: "seconds",
            give: "30s",
            want: 30 * time.Second,
        },
        {
            name: "compound",
            give: "1h30m",
            want: 90 * time.Minute,
        },
        {
            name:    "missing unit",
            give:    "30",
            wantErr: true,
        },
        {
            name:    "empty",
            give:    "",
            wantErr: true,
        },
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

The conventions that make this recognizable to any Go reader:

- The slice is named **`tests`**; the loop variable is **`tt`**.
- Input fields are prefixed **`give`**; expected outputs **`want`**.
- Every case has a **`name`**, and it's the first field.
- Each case runs in a **`t.Run`** subtest.

## Why `give` / `want`

The prefixes make it unambiguous which fields are inputs and which are assertions — which matters as soon as a table has more than a couple of columns.

```go
// ✅ Good - You can tell inputs from expectations at a glance
tests := []struct {
    name      string
    giveUser  User
    giveOrder Order
    want      Money
    wantErr   error
}{...}
```

## Subtests Are Not Optional

`t.Run` buys you four things that a bare loop does not:

```bash
# 1. Failures name the exact case
--- FAIL: TestParseDuration/missing_unit

# 2. You can run one case
go test -run 'TestParseDuration/missing_unit'

# 3. One case failing with t.Fatal doesn't abort the others

# 4. Cases can run in parallel
```

```go
// ❌ Bad - No subtests. A t.Fatal kills every remaining case, and a
// failure message doesn't say which input produced it.
for _, tt := range tests {
    got, err := ParseDuration(tt.give)
    if err != nil {
        t.Fatalf("unexpected error: %v", err)  // stops the whole test
    }
    if got != tt.want {
        t.Errorf("got %v, want %v", got, tt.want)  // which case?!
    }
}
```

## Parallel Subtests

`t.Parallel()` inside the subtest lets cases run concurrently. Since Go 1.22 the loop variable is per-iteration, so the old `tt := tt` capture is no longer needed.

```go
// ✅ Good - Go 1.22+
for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        t.Parallel()
        ...
    })
}

// ⚠️ Required only on Go 1.21 and earlier
for _, tt := range tests {
    tt := tt  // capture the loop variable
    t.Run(tt.name, func(t *testing.T) {
        t.Parallel()
        ...
    })
}
```

Cases must be independent for this to be safe — no shared mutable state, no reliance on ordering.

## Keep Logic Out of the Table

The body of the subtest should be the *same* for every case. The moment you branch on which case you're in, the table has stopped earning its keep.

```go
// ❌ Bad - Conditional logic per case. This is a switch statement wearing
// a table costume, and each branch is untested scaffolding.
for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        if tt.name == "with cache" {
            c.warm()
            got := c.Get(tt.give)
            ...
        } else if tt.setupFn != nil {
            tt.setupFn(c)
            ...
        } else {
            ...
        }
    })
}

// ✅ Good - Two tables, or two tests. Each body is straight-line.
func TestCache_Get_Cold(t *testing.T) { ... }
func TestCache_Get_Warm(t *testing.T) { ... }
```

A little duplication between two honest tests beats one table with a decision tree in it. Test code is read far more than it is written, and a test you have to *debug* has failed at its job.

### Hooks Are the Escape Hatch

When cases genuinely need different setup, a function field is acceptable — but keep it small.

```go
// ✅ Acceptable - The variation is data, and the body stays straight-line
tests := []struct {
    name  string
    setup func(*testing.T, *Store)
    give  string
    want  string
}{
    {
        name:  "existing key",
        setup: func(t *testing.T, s *Store) { s.Put("k", "v") },
        give:  "k",
        want:  "v",
    },
    {
        name: "missing key",
        give: "k",
        want: "",
    },
}

for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        s := NewStore()
        if tt.setup != nil {
            tt.setup(t, s)
        }
        got := s.Get(tt.give)
        if got != tt.want {
            t.Errorf("Get(%q) = %q, want %q", tt.give, got, tt.want)
        }
    })
}
```

## Comparing Results

For anything beyond a primitive, use `go-cmp`. Its diffs are what turn a failing test into a fixed test.

```go
import "github.com/google/go-cmp/cmp"

// ❌ Bad - reflect.DeepEqual tells you "not equal" and nothing else
if !reflect.DeepEqual(got, tt.want) {
    t.Errorf("got %v, want %v", got, tt.want)
}

// ✅ Good - cmp.Diff shows exactly which field differs
if diff := cmp.Diff(tt.want, got); diff != "" {
    t.Errorf("Parse() mismatch (-want +got):\n%s", diff)
}
```

`cmp.Diff(want, got)` — want first. The `-want +got` legend in the message must match that order or the diff reads backwards.

Useful options:

```go
// Compare unexported fields
cmp.Diff(want, got, cmp.AllowUnexported(Point{}))

// Ignore volatile fields
cmp.Diff(want, got, cmpopts.IgnoreFields(User{}, "CreatedAt"))

// Sort before comparing
cmp.Diff(want, got, cmpopts.SortSlices(func(a, b User) bool { return a.ID < b.ID }))

// Tolerate float imprecision
cmp.Diff(want, got, cmpopts.EquateApprox(0, 1e-9))
```

## Testing Errors

Match errors semantically. Never compare error strings.

```go
// ❌ Bad - Brittle: any rewording breaks the test, and it tests the message
// rather than the behavior
if err.Error() != "not found" {
    t.Errorf(...)
}

// ✅ Good - Sentinel
tests := []struct {
    name    string
    give    string
    wantErr error   // nil means "expect success"
}{
    {name: "ok", give: "k", wantErr: nil},
    {name: "missing", give: "nope", wantErr: ErrNotFound},
}

for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        _, err := s.Get(tt.give)
        if !errors.Is(err, tt.wantErr) {
            t.Errorf("Get(%q) error = %v, want %v", tt.give, err, tt.wantErr)
        }
    })
}

// ✅ Good - Typed error, checking the payload
var verr *ValidationError
if !errors.As(err, &verr) {
    t.Fatalf("Validate() error = %v, want *ValidationError", err)
}
if verr.Field != "email" {
    t.Errorf("Field = %q, want %q", verr.Field, "email")
}
```

## Map-Based Tables

A `map[string]struct{...}` drops the `name` field, at the cost of randomized iteration order. That randomization is arguably a feature — it catches inter-case dependencies — but it makes failures harder to reproduce.

```go
// ✅ Also fine
tests := map[string]struct {
    give string
    want int
}{
    "single digit": {give: "1", want: 1},
    "multi digit":  {give: "42", want: 42},
}

for name, tt := range tests {
    t.Run(name, func(t *testing.T) { ... })
}
```

The slice form is more common; prefer it unless you specifically want the shuffling.

## Checklist

- [ ] Slice named `tests`, loop variable `tt`
- [ ] Fields prefixed `give` / `want`
- [ ] Every case has a `name`, and runs inside `t.Run`
- [ ] `t.Parallel()` where cases are independent
- [ ] No conditional logic inside the subtest body
- [ ] `cmp.Diff(want, got)` for non-primitive comparisons
- [ ] Errors matched with `errors.Is` / `errors.As`, never by string
- [ ] Failure messages name the function, the input, the got, and the want

## Related

- [test-quality.md](test-quality.md) — actionable failures, helpers, examples
- [test-doubles.md](test-doubles.md) — fakes and stubs
- [error-types.md](../errors/error-types.md) — the errors you're asserting on
