---
name: code-coverage
description: "What coverage measures (which lines ran) and what it does not (whether they were verified); modes, cross-package coverage, sensible targets, and why it's a poor target. Use to find untested code, not as a quality gate or a number to chase."
phase: [verify]
category: code-quality/static-analysis
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Code Coverage

## Overview

Coverage tells you which lines ran. It does not tell you whether they were *tested* — a test with no assertions covers everything and verifies nothing. Use coverage to find code nobody exercises, which is a genuine and useful signal. Do not use it as a proxy for quality, and be very careful about turning it into a target.

## Measure

```bash
go test -cover ./...
go test -coverprofile=coverage.out ./...

go tool cover -func=coverage.out          # per-function summary
go tool cover -html=coverage.out          # annotated source, in a browser
go tool cover -html=coverage.out -o cov.html
```

The HTML view is the one that's actually useful — it shows you, line by line, what never ran.

```
$ go tool cover -func=coverage.out
github.com/acme/billing/store.go:15:  New         100.0%
github.com/acme/billing/store.go:23:  Get          85.7%
github.com/acme/billing/store.go:41:  Put           0.0%   ← nobody tests Put
total:                                (statements)  78.3%
```

## Coverage Modes

```bash
go test -covermode=set ./...     # default: did the statement run? (bool)
go test -covermode=count ./...   # how many times did it run?
go test -covermode=atomic ./...  # count, safe under -race
```

Use **`atomic` whenever you combine `-race` with coverage** — `count` mode races on its own counters.

```bash
go test -race -covermode=atomic -coverprofile=coverage.out ./...
```

## Cross-Package Coverage

By default, a package's coverage only counts statements executed by *its own* tests. That badly under-reports code exercised by integration tests elsewhere.

```bash
# ✅ Count every package's coverage, from every package's tests
go test -coverpkg=./... -coverprofile=coverage.out ./...
```

Without `-coverpkg`, a package covered entirely by an integration test in another package reads as 0%.

## What Coverage Is Good For

**Finding untested code.** That's it, and it's genuinely valuable:

```bash
# Which functions have zero coverage?
go tool cover -func=coverage.out | awk '$3 == "0.0%"'
```

A function at 0% is a function nobody has ever run in a test. That's worth knowing. Whether the project sits at 78% or 82% is not.

## What Coverage Is Not Good For

### It Does Not Measure Assertion Quality

```go
// 100% coverage. Zero value. This test cannot fail.
func TestProcess(t *testing.T) {
    Process(Order{})   // every line runs; nothing is checked
}
```

The line ran. Nobody checked what it did.

### Chasing a Number Produces Worse Tests

The moment coverage becomes a target, people write tests that raise the number rather than tests that catch bugs — asserting on getters, testing generated code, covering error branches with `if err != nil { t.Skip() }`.

> When a measure becomes a target, it ceases to be a good measure. — Goodhart's Law

### The Last 20% Is Mostly Not Worth It

Getting from 80% to 95% usually means testing error paths that can't occur, `String()` methods, and generated code. That effort finds fewer bugs than a single new integration test would.

## Sensible Targets

| Code | Target | Why |
|------|--------|-----|
| Core business logic | 85–95% | This is where bugs hurt |
| Libraries / public APIs | 80–90% | Other people depend on it |
| HTTP handlers, wiring | 60–75% | Integration tests cover more of the real risk |
| `main`, cmd/, config | 0–40% | Little logic; test it end-to-end instead |
| Generated code | Exclude | Not yours |
| **Overall project** | **~75–80%** | Above this, you're optimizing the metric |

Treat the target as a **floor that must not drop**, never a goal to maximize.

## Excluding Code

Go has no `// coverage:ignore` pragma — deliberately. Instead:

**1. Filter the profile.** Drop generated files before reporting:

```bash
go test -coverprofile=coverage.out ./...
grep -v -E '\.pb\.go|_generated\.go|/mocks/' coverage.out > coverage.filtered.out
go tool cover -func=coverage.filtered.out
```

**2. Keep untestable code out of testable packages.** If `main.go` is three lines of wiring, it doesn't drag anything down.

```go
// ✅ main is trivial and needs no test; run() holds the logic and does
func main() {
    if err := run(); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}

func run() error {
    // testable
}
```

## CI

Enforce a floor, and report the diff on pull requests.

```yaml
- name: Test with coverage
  run: go test -race -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...

- name: Enforce coverage floor
  run: |
    total=$(go tool cover -func=coverage.out | grep '^total:' | awk '{print $3}' | tr -d '%')
    echo "Total coverage: ${total}%"
    if (( $(echo "$total < 75" | bc -l) )); then
      echo "Coverage ${total}% is below the 75% floor"
      exit 1
    fi

- name: Upload to Codecov
  uses: codecov/codecov-action@v4
  with:
    files: ./coverage.out
```

```yaml
# codecov.yml — fail on a regression, not on an absolute number
coverage:
  status:
    project:
      default:
        target: auto        # compare against the base commit
        threshold: 1%       # allow 1% of noise
    patch:
      default:
        target: 80%         # new code should be well-tested
```

The `patch` target is the more useful of the two: it asks *"is the code in this PR tested?"* rather than *"is the whole repo above a number?"* A codebase improves steadily if every new patch is well-covered, regardless of where the legacy code sits.

## Coverage from Integration Tests

Go 1.20+ can collect coverage from a running binary, which lets you count what your end-to-end tests actually exercise.

```bash
# Build an instrumented binary
go build -cover -o server ./cmd/server

# Run it; coverage is written on exit
GOCOVERDIR=./covdata ./server &
run-integration-tests.sh
kill %1

# Convert to a standard profile
go tool covdata textfmt -i=./covdata -o=coverage.out
go tool cover -func=coverage.out

# Merge with unit-test coverage
go tool covdata merge -i=./covdata,./unitcov -o=./merged
```

This closes the biggest blind spot in Go coverage reporting — handlers and wiring that unit tests never touch but integration tests hammer.

## Mutation Testing Is the Real Answer

If you want to know whether your tests are *good* rather than merely *present*, mutation testing is the honest measure: it changes your code (flips a `>` to `>=`, deletes a line) and checks whether a test fails. A surviving mutant is a real gap that coverage will happily report as 100%.

```bash
go install github.com/gtramontina/ooze@latest
```

It's slow, so it's not a per-commit tool — but running it once on a critical package is illuminating, and often humbling.

## Checklist

- [ ] Coverage is collected with `-covermode=atomic` when `-race` is on
- [ ] `-coverpkg=./...` is set so cross-package coverage counts
- [ ] Generated code is filtered out of the report
- [ ] CI enforces a floor that cannot drop
- [ ] The **patch** coverage target matters more than the project total
- [ ] Nobody is rewarded for raising the number
- [ ] Zero-coverage functions are triaged (they're the real signal)
- [ ] Integration coverage is collected via `go build -cover`
- [ ] Test quality is judged by assertions, not by percentage

## Related

- [test-quality.md](../testing/test-quality.md) — what makes a test worth having
- [table-driven-tests.md](../testing/table-driven-tests.md) — covering cases efficiently
- [race-detector.md](race-detector.md) — running coverage under `-race`
