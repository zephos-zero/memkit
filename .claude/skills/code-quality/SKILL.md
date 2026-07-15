---
name: code-quality
description: Go code quality — idioms, errors, concurrency, linting, testing, and refactoring
phase: [design, implement, verify, maintain]
category: skill
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: true
context: inject
version: 2.0.0
---

# Go Code Quality Skills

## Overview

Practices for writing clean, correct, and maintainable Go. These skills cover the idioms that distinguish good Go from code that merely compiles — error handling, goroutine lifecycles, interface design — along with the tooling that enforces them and the refactoring techniques that recover from getting them wrong.

Synthesized from the [Uber Go Style Guide](references/go-uber-style-guide.md) and [Google's Go Best Practices](references/go-google-best-practices.md), both included in full.

## Guiding Principles

> Clear is better than clever. Errors are values. Make the zero value useful.
> The bigger the interface, the weaker the abstraction.
> A little copying is better than a little dependency.

Go's culture favors **explicitness over magic** and **duplication over premature abstraction**. Much of the "clean code" canon was written for large OO codebases and works against Go — see [practices/clean-code-principles.md](practices/clean-code-principles.md) for what transfers and what doesn't.

## Categories

### Errors
The most-reviewed area in any Go codebase:
- **[Error Handling](errors/error-handling.md)** — handle each error exactly once
- **[Error Wrapping](errors/error-wrapping.md)** — `%w` vs `%v`, and why the choice is an API decision
- **[Error Types](errors/error-types.md)** — sentinels, custom types, and the typed-nil trap
- **[Panic and Recover](errors/panic-and-recover.md)** — when panicking is correct

### Concurrency
Where Go's power and its sharpest edges both live:
- **[Goroutine Lifecycle](concurrency/goroutine-lifecycle.md)** — never fire-and-forget
- **[Channels](concurrency/channels.md)** — size 0 or 1; the sender closes
- **[Synchronization](concurrency/synchronization.md)** — mutexes, atomics, copying at boundaries
- **[Context](concurrency/context.md)** — cancellation, deadlines, propagation

### Patterns
Go's type-level idioms:
- **[Interfaces](patterns/interfaces.md)** — accept interfaces, return structs; declare them in the consumer
- **[Typed Boundaries](patterns/typed-boundaries.md)** — never process `map[string]any`; land weak data in a defined type
- **[Receivers and Pointers](patterns/receivers-and-pointers.md)** — method sets and consistency
- **[Struct Initialization](patterns/struct-initialization.md)** — useful zero values
- **[Functional Options](patterns/functional-options.md)** — extensible constructors
- **[Embedding](patterns/embedding.md)** — and why composition is usually better
- **[Utility Functions](patterns/utility-functions.md)** — don't over-extract; isolate helpers in a narrow package

### Naming
- **[Naming Conventions](naming/naming-conventions.md)** — MixedCaps, initialisms, visibility
- **[Package Naming](naming/package-naming.md)** — no `util`, no stutter
- **[Variable Naming](naming/variable-naming.md)** — scope determines length
- **[Function Naming](naming/function-naming.md)** — nouns return, verbs act

### Testing
- **[Table-Driven Tests](testing/table-driven-tests.md)** — the standard shape
- **[Test Doubles](testing/test-doubles.md)** — hand-written fakes over mock frameworks
- **[Test Quality](testing/test-quality.md)** — actionable failures, helpers, examples

### Linting
- **[golangci-lint](linting/golangci-lint.md)** — the runner and which linters earn their keep
- **[go vet](linting/go-vet.md)** — high-signal analyzers, `copylocks` above all
- **[Formatting](linting/gofmt.md)** — `gofumpt` + `goimports`; nothing to debate
- **[Pre-Commit Hooks](linting/pre-commit-hooks.md)** — fast, and never the only gate

### Static Analysis
- **[staticcheck](static-analysis/staticcheck.md)** — the deep analyzer
- **[Race Detector](static-analysis/race-detector.md)** — `-race` and `goleak`
- **[Code Coverage](static-analysis/code-coverage.md)** — what it measures, and what it doesn't
- **[SonarQube](static-analysis/sonarqube.md)** — reporting layer, not a detector

### Performance
Everything here is conditional on a profile:
- **[Benchmarking](performance/benchmarking.md)** — measure first, `benchstat` always
- **[Hot Path](performance/hot-path.md)** — micro-optimizations, once you've earned them
- **[Memory Allocation](performance/memory-allocation.md)** — escape analysis and the GC

### Refactoring
- **[Code Smells](refactoring/code-smells.md)** — the Go-specific catalogue
- **[When to Refactor](refactoring/when-to-refactor.md)** — churn × complexity
- **[Extract Function](refactoring/extract-function.md)** — separate pure logic from I/O
- **[Refactoring Techniques](refactoring/refactoring-techniques.md)** — the mechanical moves

### Documentation
- **[Godoc](documentation/godoc.md)** — document the non-obvious
- **[Code Comments](documentation/code-comments.md)** — why, never what
- **[README Standards](documentation/readme-standards.md)** — and ADRs

### Practices
- **[Clean Code Principles](practices/clean-code-principles.md)** — what transfers to Go
- **[Code Review Checklist](practices/code-review-checklist.md)** — humans review what machines can't
- **[Technical Debt](practices/technical-debt.md)** — interest, not aesthetics
- **[Boy Scout Rule](practices/boy-scout-rule.md)** — bounded opportunistic cleanup

## Reaching for the Right File — Guidance, Not a Decision Tree

Most of the time the task points straight at a directory: writing error returns → `errors/`, touching a goroutine or channel → `concurrency/`, naming things → `naming/`, wiring CI checks → `linting/` and `static-analysis/`. Let the work choose the category, and lean on each file's `description` — it states what the file covers and when to skip it. Use the table below only when the starting point is less obvious.

| Symptom / task | Start in… | and usually also read… |
|---|---|---|
| A function or type feels wrong but compiles | `refactoring/code-smells.md` | the specific `patterns/` or `errors/` file it names |
| Deciding whether an abstraction is worth it | `patterns/interfaces.md` | `practices/clean-code-principles.md` |
| External data (JSON, env, `map[string]any`) entering the program | `patterns/typed-boundaries.md` | `errors/error-types.md` |
| A concurrency bug that won't reproduce | `static-analysis/race-detector.md` | the matching primitive in `concurrency/` |
| "This is slow" | `performance/benchmarking.md` — first, always | `performance/hot-path.md`, *only after* a profile |
| A test that fails uninformatively | `testing/test-quality.md` | `testing/table-driven-tests.md` |

Two things stay true regardless of which file you open:

- **The categories overlap, and that's fine.** An interface decision touches `patterns/interfaces.md`, `naming/`, and `testing/test-doubles.md` at once. When two files look relevant, read both — the cost of an extra file is trivial next to shipping the bug the other one would have caught.
- **The Rules That Prevent the Most Damage (below) are the always-on baseline.** They hold whether or not you opened the matching file. If a change touches errors, goroutines, mutexes, interfaces, or `map[string]any`, those rules are in force.

## The Rules That Prevent the Most Damage

If you internalize nothing else:

| Rule | Why |
|------|-----|
| **Handle each error exactly once** | Not logged *and* returned |
| **Every goroutine has a stop condition and a waiter** | Never fire-and-forget |
| **Channels are size 0 or 1** | Any other number is a guess |
| **Never embed or copy a mutex** | A copied lock protects nothing |
| **Never return a concrete pointer as an interface** | The typed-nil trap ships to production |
| **Never process `map[string]any`** | Land it in a defined type. Hardcoded keys are unchecked, untested, silent-failure paths |
| **`ctx` first, propagated, `defer cancel()`** | Retrofitting context is a breaking change |
| **Don't create an interface with one implementation** | Indirection, not abstraction |
| **`os.Exit` / `log.Fatal` only in `main`** | Both skip every `defer` |
| **Copy slices and maps at boundaries** | Otherwise callers mutate your state |
| **Run `-race` in CI** | Concurrency bugs don't reproduce on demand |

## Quality Signals

Go-appropriate thresholds. Treat them as conversation starters, not gates — Go functions are legitimately longer than in other languages because explicit error handling costs three lines per call.

| Signal | Good | Warning | Bad |
|--------|------|---------|-----|
| Cyclomatic complexity | < 10 | 10–20 | > 20 |
| Cognitive complexity | < 15 | 15–25 | > 25 |
| Function length | < 60 lines | 60–100 | > 100 |
| Nesting depth | < 3 | 3–4 | > 4 |
| Parameters | ≤ 3 | 4–5 | > 5 |
| Interface methods | 1–3 | 4–6 | > 6 |
| Coverage (business logic) | > 85% | 70–85% | < 70% |
| Coverage (overall) | ~75–80% | 60–75% | < 60% |
| `allocs/op` in a hot path | Measured | Guessed | Unmeasured |

**Coverage finds untested code. It does not measure test quality** — a test with no assertions covers everything and verifies nothing.

## Tool Stack

| Tool | Purpose | Config |
|------|---------|--------|
| `gofumpt` | Formatting (strict `gofmt`) | none — that's the point |
| `goimports` | Import grouping | `-local <module>` |
| `go vet` | High-signal bug analyzers | built in |
| `golangci-lint` | The linter runner | [`assets/.golangci.yml`](assets/.golangci.yml) |
| `staticcheck` | Deep static analysis | via golangci-lint |
| `go test -race` | Data races | built in |
| `goleak` | Goroutine leaks | `TestMain` |
| `go-cmp` | Test diffs | — |
| `benchstat` | Benchmark comparison | — |
| `lefthook` | Git hooks | `lefthook.yml` |
| `pprof` | CPU/memory profiling | built in |

## Quick Setup

```bash
# Tools
go install mvdan.cc/gofumpt@latest
go install golang.org/x/tools/cmd/goimports@latest
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.1.6
go install github.com/evilmartians/lefthook@latest
go install golang.org/x/perf/cmd/benchstat@latest

# Test dependencies
go get github.com/google/go-cmp/cmp
go get go.uber.org/goleak

# Config
cp <skill>/assets/.golangci.yml .golangci.yml
# → set formatters.settings.goimports.local-prefixes to your module path

lefthook install
```

```go
// One line per package — fails any test that leaks a goroutine.
func TestMain(m *testing.M) {
    goleak.VerifyTestMain(m)
}
```

## Quality Gate

```yaml
# .github/workflows/ci.yml
- run: test -z "$(gofumpt -l .)"                    # formatted
- run: go mod tidy && git diff --exit-code go.mod   # tidy
- run: go vet ./...                                 # vet clean
- run: golangci-lint run                            # lint clean
- run: go test -race -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...
```

On a legacy codebase, ratchet rather than drown:

```bash
golangci-lint run --new-from-rev=origin/main   # only newly-introduced findings
```

The existing backlog stays; no new debt lands; the [Boy Scout Rule](practices/boy-scout-rule.md) burns down the rest.

## References

| Reference | Contents |
|-----------|----------|
| [go-uber-style-guide.md](references/go-uber-style-guide.md) | The complete Uber Go Style Guide |
| [go-google-best-practices.md](references/go-google-best-practices.md) | The complete Google Go Best Practices |
| [errors.md](references/errors.md) | Error handling cheat sheet |
| [concurrency.md](references/concurrency.md) | Concurrency cheat sheet |
| [testing.md](references/testing.md) | Testing cheat sheet |
| [practices.md](references/practices.md) | Clean code cheat sheet |
| [refactoring.md](references/refactoring.md) | Refactoring cheat sheet |
| [linting.md](references/linting.md) | Tooling commands and configs |

## Related Skills

- [architecture](../architecture/) — structural quality **above** the package boundary

### The boundary between this skill set and `architecture`

> **`architecture/` — what are the boxes, and how do they talk.** Bounded contexts, service boundaries, distributed patterns, ADRs, trade-offs.
> **`code-quality/` (this set) — what goes inside a box, in Go.** Packages, interfaces, errors, concurrency, types, testing, naming.

**Where they overlap, this set wins.** It is Go-specific; `architecture` is stack-agnostic advice illustrated in Go. Two files there carry ⚠️ notes where they collide with Go idiom — `layered-architecture.md` (construct-named packages) and `repository.md` (producer-declared, 6-method interface). See [practices/clean-code-principles.md](practices/clean-code-principles.md) → *"What Doesn't Transfer to Go."*

The Uber and Google guides no longer exist as standalone skills; this skill set is their home. Both are preserved in full under [references/](references/).
