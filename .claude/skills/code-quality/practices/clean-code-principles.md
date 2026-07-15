---
name: clean-code-principles
description: "Which clean-code canon transfers to Go and which works against it: clarity over cleverness, DRY but not too dry, useful zero values, a little copying beats a little dependency, and the `What Doesn't Transfer to Go` table. Read before applying OO-flavored advice to Go."
phase: [design, implement]
category: code-quality/practices
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Clean Code Principles

## Overview

Most "clean code" advice was written for large object-oriented codebases, and a chunk of it actively works against Go. Go's culture prizes **clarity over cleverness, explicitness over magic, and duplication over premature abstraction**. What follows keeps the principles that transfer and is honest about the ones that don't.

## Clarity Beats Cleverness

> Clear is better than clever. — Rob Pike, *Go Proverbs*

```go
// ❌ Clever - Reflection, a DSL, and total type-opacity
func Apply(v any, ops ...func(reflect.Value)) any

// ✅ Clear - Boring, obvious, and the compiler checks it
func ApplyDiscount(price int64, pct int) int64 {
    return price * int64(100-pct) / 100
}
```

The reader of your code is a tired engineer at 3am with a production incident. Optimize for them.

## Explicit Beats Implicit

Go has no exceptions, no implicit conversions, no method overloading, and no default arguments — on purpose. Don't reintroduce them.

```go
// ❌ Implicit - Panics as flow control; the caller can't see what can fail
func MustGet(id string) *User {
    u, err := Get(id)
    if err != nil {
        panic(err)
    }
    return u
}

// ✅ Explicit - The signature tells you it can fail
func Get(id string) (*User, error)
```

Verbose error handling is the price of explicitness, and it's a price Go decided is worth paying. Don't fight it with clever wrappers.

## Functions Should Do One Thing

```go
// ❌ Bad - Three concerns, and you can't test the pricing without a DB
func ProcessOrder(ctx context.Context, o *Order) error {
    // validate (10 lines)
    // compute totals (15 lines)
    // charge and notify (20 lines)
}

// ✅ Good - Each step is one concern, and each is testable alone
func ProcessOrder(ctx context.Context, o *Order) error {
    if err := validate(o); err != nil {
        return fmt.Errorf("validate order %q: %w", o.ID, err)
    }

    total := computeTotal(o)

    if err := charge(ctx, o.CustomerID, total); err != nil {
        return fmt.Errorf("charge customer %q: %w", o.CustomerID, err)
    }
    return notify(ctx, o)
}
```

**Go functions are legitimately longer than in other languages** — three lines of error handling per call adds up. Judge by *number of concerns*, not by line count. A 60-line function doing one thing is fine; a 20-line function doing three is not.

## Single Level of Abstraction

```go
// ❌ Mixed - A raw loop sitting between two domain-level calls
func ProcessOrder(ctx context.Context, o *Order) error {
    validate(o)

    var total int64                                 // ← drops a level
    for _, item := range o.Items {
        total += item.PriceCents * int64(item.Quantity)
    }

    return charge(ctx, o.CustomerID, total)
}

// ✅ Consistent - Every line reads at the same altitude
func ProcessOrder(ctx context.Context, o *Order) error {
    validate(o)
    total := computeTotal(o)
    return charge(ctx, o.CustomerID, total)
}
```

## Separate Pure Logic from I/O

The highest-value structural habit in Go. Pure functions need no context, no mocks, and no setup — so the business rules, which is where the real risk lives, become trivially testable.

```go
// ✅ Good - The plumbing is thin; the rules are pure
func (s *Service) Quote(ctx context.Context, id string) (int64, error) {
    o, err := s.db.Order(ctx, id)   // I/O
    if err != nil {
        return 0, fmt.Errorf("load order %q: %w", id, err)
    }
    return quote(o), nil            // pure
}

// quote applies bulk and tier discounts. No context, no database, no mocks.
func quote(o *Order) int64 { ... }
```

## Fail Fast

```go
// ❌ Bad - Validates after doing the expensive work
func Charge(ctx context.Context, amount int64, c *Card) error {
    // ... 40 lines of setup and network calls ...
    if amount <= 0 {
        return errInvalidAmount   // too late
    }
}

// ✅ Good - Cheap checks first
func Charge(ctx context.Context, amount int64, c *Card) error {
    if amount <= 0 {
        return fmt.Errorf("amount must be positive, got %d", amount)
    }
    if err := c.Validate(); err != nil {
        return fmt.Errorf("invalid card: %w", err)
    }
    // ... now do the work
}
```

## DRY — But Not Too Dry

Don't Repeat Yourself is about **knowledge**, not about characters. Two functions that look alike but change for different reasons are not duplication, and merging them creates a coupling that will hurt.

```go
// These LOOK identical. They are not duplication.
// User validation follows our signup policy; order validation follows a
// payment-provider spec. They will diverge. Merging them means every
// future change to either has to satisfy both.
func validateUser(u *User) error {
    if u.Email == "" {
        return errors.New("email required")
    }
    return nil
}

func validateOrder(o *Order) error {
    if o.Email == "" {
        return errors.New("email required")
    }
    return nil
}
```

> Duplication is far cheaper than the wrong abstraction. — Sandi Metz

Apply the Rule of Three: abstract on the *third* occurrence, when you can finally see what actually varies. See [when-to-refactor.md](../refactoring/when-to-refactor.md).

## YAGNI

```go
// ❌ Premature - One implementation, one caller, an interface, and a
// factory. All of it speculative.
type PaymentProcessor interface {
    Process(context.Context, Payment) error
    Refund(context.Context, Payment) error
    Void(context.Context, Payment) error
    Recurring(context.Context, Payment) error
}

type PaymentProcessorFactory struct{}

// ✅ Build what you need now
type StripeProcessor struct{ key string }

func (p *StripeProcessor) Process(ctx context.Context, pay Payment) error
```

Interface pollution is the most common form of YAGNI violation in Go. An interface with one implementation is pure indirection — add it when a *consumer* needs it, and define it there. See [interfaces.md](../patterns/interfaces.md).

## The Zero Value Should Be Useful

A distinctively Go principle, and one with real payoff: a type whose zero value works needs no constructor, composes into other structs for free, and can't be half-initialized.

```go
// ✅ These all work at their zero value
var buf bytes.Buffer   // ready to Write
var mu sync.Mutex      // ready to Lock
var wg sync.WaitGroup  // ready to Add
var users []User       // ready to append

// ✅ Design yours the same way
type Policy struct {
    MaxAttempts int            // 0 → default of 3
    Backoff     time.Duration  // 0 → default of 100ms
}

var p Policy               // valid, usable, sensible defaults
p := Policy{MaxAttempts: 5}  // or override just what you care about
```

Provide a constructor only when the type genuinely cannot be valid at zero — a nil map that would panic on write, a required connection. See [struct-initialization.md](../patterns/struct-initialization.md).

## Return Early, Nest Little

```go
// ❌ Bad
if o != nil {
    if o.Valid() {
        return submit(o)
    }
    return errInvalid
}
return errNil

// ✅ Good - The happy path never indents
if o == nil {
    return errNil
}
if !o.Valid() {
    return errInvalid
}
return submit(o)
```

## A Little Copying Beats a Little Dependency

> A little copying is better than a little dependency. — *Go Proverbs*

Pulling in a module for one twenty-line helper costs you a supply-chain risk, a version to track, a security surface, and a transitive dependency tree. Copy the function (with attribution and its license, if required) and move on.

```go
// ❌ A whole module for one function
import "github.com/some/tiny-lib"  // 40 transitive deps, one maintainer

// ✅ Twenty lines you own, understand, and can debug
func chunk[T any](s []T, size int) [][]T { ... }
```

This is not an argument against dependencies in general — it's an argument against *trivial* ones.

## What Doesn't Transfer to Go

Be skeptical when advice from other ecosystems arrives unexamined.

| Common advice | In Go |
|---------------|-------|
| "Functions ≤ 20 lines" | Too aggressive. Error handling is verbose by design. Count *concerns*. |
| "Program to an interface" | Only where a consumer needs one. One impl = delete the interface. |
| "Getters and setters everywhere" | No. Export the field, or expose `Name()` without `Get`. |
| "Avoid all duplication" | Wrong abstraction is worse. Rule of Three. |
| "Use DI containers" | No. Wire it in `main`. Go doesn't need a framework for this. |
| "Layered architecture (models/, services/)" | Organize by domain, not by construct. |
| "Exceptions for errors" | Go has no exceptions. Return errors. |
| "Inheritance hierarchies" | Go has no inheritance. Embedding is not it. |
| "100% coverage" | Coverage finds untested code. It doesn't measure quality. |
| "Fluent/builder APIs" | Functional options are the Go idiom. |

## The Go Proverbs

Worth internalizing; each one is a design principle compressed.

- Clear is better than clever.
- Errors are values.
- Don't just check errors, handle them gracefully.
- A little copying is better than a little dependency.
- The bigger the interface, the weaker the abstraction.
- Make the zero value useful.
- `interface{}` says nothing.
- Don't communicate by sharing memory; share memory by communicating.
- Concurrency is not parallelism.
- Channels orchestrate; mutexes serialize.
- Documentation is for users.

## Checklist

- [ ] Clear over clever; no reflection or DSL where a plain function works
- [ ] Functions do one thing — measured in concerns, not lines
- [ ] Every function stays at one level of abstraction
- [ ] Pure logic is separated from I/O
- [ ] Cheap validation happens first
- [ ] Duplication is tolerated until the third occurrence
- [ ] No interface with a single implementation and no consumer needing a fake
- [ ] Zero values are useful; constructors exist only where invariants demand
- [ ] Guard clauses keep the happy path unindented
- [ ] No trivial dependencies
- [ ] Non-Go advice was examined before being applied

## Related

- [code-review-checklist.md](code-review-checklist.md) — enforcing these in review
- [code-smells.md](../refactoring/code-smells.md) — what violating them looks like
- [interfaces.md](../patterns/interfaces.md) — the most-violated principle here
