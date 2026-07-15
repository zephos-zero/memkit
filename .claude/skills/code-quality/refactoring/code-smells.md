---
name: code-smells
description: "The Go-specific smell catalogue: which classic OO smells don't apply and which Go adds (interface pollution, map[string]any, naked returns, and more), plus detection. Use to name what's wrong before refactoring, or during review."
phase: [verify, maintain]
category: code-quality/refactoring
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Code Smells

## Overview

Code smells are symptoms, not bugs. The code works; it's just harder to change than it should be. Go has its own catalogue — some of the classic OO smells don't apply, and Go adds several the object-oriented literature never had to name.

## Go-Specific Smells

### 1. The `util` Package

The most common structural smell in Go codebases. A package named `util`, `common`, `helpers`, or `shared` describes nothing, so it attracts everything.

```go
// ❌ Smell - What's in here? Anything. Forever. And everything imports it.
package util

func FormatDuration(d time.Duration) string
func ParseIPRange(s string) ([]net.IP, error)
func RetryWithBackoff(f func() error) error
func SanitizeHTML(s string) string

// ✅ Fix - Split by what the code is actually about
package durationfmt  // durationfmt.Format
package iprange      // iprange.Parse
package retry        // retry.WithBackoff
package sanitize     // sanitize.HTML
```

The tell: you can't describe the package without the word "and."

### 2. Interface Pollution

An interface with exactly one implementation, defined next to that implementation, is indirection with no purpose.

```go
// ❌ Smell - One interface, one impl, one caller. Pure ceremony.
type UserRepository interface {
    Get(ctx context.Context, id string) (*User, error)
}

type postgresUserRepository struct{ db *sql.DB }

func NewUserRepository(db *sql.DB) UserRepository {
    return &postgresUserRepository{db: db}
}

// ✅ Fix - Just the struct. Add an interface when a consumer needs one,
// and define it in the consumer's package.
type UserRepository struct{ db *sql.DB }

func NewUserRepository(db *sql.DB) *UserRepository { ... }
```

See [interfaces.md](../patterns/interfaces.md).

### 3. Ignored Errors

```go
// ❌ Smell - The error vanishes. Every one of these is a latent bug.
json.Unmarshal(data, &cfg)
f.Close()
_, _ = io.Copy(dst, src)

// ✅ Fix - Handle, or explicitly ignore with a reason
if err := json.Unmarshal(data, &cfg); err != nil {
    return fmt.Errorf("parse config: %w", err)
}

// The body is fully drained above; a Close error cannot affect correctness.
_ = resp.Body.Close()
```

`errcheck` finds all of these mechanically.

### 4. Log-and-Return

One failure, three log lines, and the caller still has to handle it.

```go
// ❌ Smell - Handled twice
if err != nil {
    log.Printf("failed to get user: %v", err)
    return nil, err
}

// ✅ Fix - Add context and return. The caller decides.
if err != nil {
    return nil, fmt.Errorf("get user %q: %w", id, err)
}
```

See [error-handling.md](../errors/error-handling.md).

### 5. Fire-and-Forget Goroutines

```go
// ❌ Smell - When does it stop? Who waits for it? Nobody knows.
func (s *Service) Start() {
    go s.poll()
}

// ✅ Fix - An explicit lifecycle
func (s *Service) Start(ctx context.Context) {
    s.wg.Add(1)
    go func() {
        defer s.wg.Done()
        s.poll(ctx)
    }()
}

func (s *Service) Stop() {
    s.cancel()
    s.wg.Wait()
}
```

See [goroutine-lifecycle.md](../concurrency/goroutine-lifecycle.md).

### 6. Arbitrary Channel Buffers

```go
// ❌ Smell - Where did 100 come from? What happens at 101?
ch := make(chan Item, 100)

// ✅ Fix - Zero or one, or justify the number in a comment
ch := make(chan Item)      // synchronization point; applies backpressure
ch := make(chan Result, 1) // lets the sender finish if we time out
```

### 7. Naked Parameters

```go
// ❌ Smell - What do these mean at the call site?
printInfo("page", true, false)

// ✅ Fix - A type makes it self-documenting
printInfo("page", Owner, Private)
```

### 8. `interface{}` / `any` Sprawl

```go
// ❌ Smell - Types abandoned; every caller type-asserts
func Process(items []any) []any

// ✅ Fix - Generics
func Process[T any](items []T) []T
```

### 9. Untyped Decoding

Weak data that never lands in a defined type. Every hardcoded key is a field the compiler cannot check.

```go
// ❌ Smell - A renamed field silently yields the zero value; a type change panics.
// None of it is visible to go vet, staticcheck, or a reviewer.
var m map[string]any
json.Unmarshal(b, &m)

name, _ := m["user"].(map[string]any)["name"].(string)
age := int(m["age"].(float64))   // JSON numbers are float64. Surprise.

// ✅ Fix - Define the shape. The compiler and go vet now work for you.
type userDTO struct {
    Name string `json:"name"`
    Age  int    `json:"age"`
}

var d userDTO
if err := json.Unmarshal(b, &d); err != nil {
    return fmt.Errorf("decode user: %w", err)
}
```

"There's no type for this shape" is a reason to *write* the type, not to reach for the map. See [typed-boundaries.md](../patterns/typed-boundaries.md).

### 10. Thin Wrappers and Helper Sprawl

A function longer than the thing it wraps, and the `util` package that eventually collects them.

```go
// ❌ Smell - The wrapper is longer than its call site, and it hides the format
// string from go vet's printf analyzer.
func DatabaseErr(s string) { fmt.Printf("database err: %s", s) }

func isEmpty(s string) bool { return s == "" }

// ✅ Fix - Inline it
fmt.Printf("database err: %s", err)

if s == "" { ... }
```

Many callers does **not** redeem a thin wrapper. For helpers that *do* survive — `ptr()`, `nullIfEmpty()` — collapse the family with generics (`func Ptr[T any](v T) *T`), then isolate what's left in a narrow, deletable package. Never `util`. See [utility-functions.md](../patterns/utility-functions.md).

## Classic Smells, in Go

### 11. Long Function

```go
// ❌ Smell - 90 lines doing six things
func ProcessOrder(ctx context.Context, o *Order) error {
    // validate (10 lines)
    // calculate totals (15 lines)
    // apply discounts (20 lines)
    // check inventory (10 lines)
    // charge payment (15 lines)
    // send notification (10 lines)
}

// ✅ Fix - Extract, and let the top level read as a summary
func ProcessOrder(ctx context.Context, o *Order) error {
    if err := validate(o); err != nil {
        return fmt.Errorf("validate order %q: %w", o.ID, err)
    }

    total := applyDiscounts(computeTotals(o), o.Customer)

    if err := reserveInventory(ctx, o.Items); err != nil {
        return fmt.Errorf("reserve inventory: %w", err)
    }
    if err := charge(ctx, o.Customer, total); err != nil {
        return fmt.Errorf("charge customer %q: %w", o.Customer.ID, err)
    }
    return notify(ctx, o)
}
```

Go tolerates somewhat longer functions than most languages — explicit error handling adds three lines per call. Judge by *number of concerns*, not line count.

### 12. Long Parameter List

```go
// ❌ Smell
func NewServer(addr string, timeout time.Duration, retries int,
    logger *slog.Logger, tls *tls.Config, tracer trace.Tracer) (*Server, error)

// ✅ Fix - Functional options
func NewServer(addr string, opts ...Option) (*Server, error)
```

See [functional-options.md](../patterns/functional-options.md).

### 13. Primitive Obsession

```go
// ❌ Smell - Every string is interchangeable with every other string.
// Swap two arguments and it still compiles.
func Transfer(fromAccount, toAccount string, amountCents int64, currency string) error

// ✅ Fix - Types the compiler can check
type AccountID string

type Money struct {
    Cents    int64
    Currency Currency
}

func Transfer(from, to AccountID, amount Money) error
```

Go's defined types make this cheap — `type AccountID string` costs nothing at runtime and makes a whole class of bug impossible.

### 14. Stuttering Names

```go
// ❌ Smell - order.OrderService, order.NewOrderService, order.OrderStatus
package order

type OrderService struct{}
func NewOrderService() *OrderService
type OrderStatus int

// ✅ Fix - order.Service, order.New, order.Status
package order

type Service struct{}
func New() *Service
type Status int
```

### 15. Deep Nesting

```go
// ❌ Smell - The happy path is four levels in
func process(o *Order) error {
    if o != nil {
        if o.Valid() {
            if o.Total > 0 {
                return submit(o)
            } else {
                return errNonPositive
            }
        } else {
            return errInvalid
        }
    }
    return errNil
}

// ✅ Fix - Guard clauses; the happy path stays at the left margin
func process(o *Order) error {
    if o == nil {
        return errNil
    }
    if !o.Valid() {
        return errInvalid
    }
    if o.Total <= 0 {
        return errNonPositive
    }
    return submit(o)
}
```

### 16. Duplicate Code

```go
// ❌ Smell - The same validation, twice, drifting apart already
// user/service.go
func validateEmail(s string) bool { return emailRE.MatchString(s) }

// contact/service.go
func isValidEmail(s string) bool { return emailRE.MatchString(s) }

// ✅ Fix - One home
package validate

func Email(s string) bool { return emailRE.MatchString(s) }
```

But beware the opposite mistake: two pieces of code that *look* the same but change for different reasons should stay separate. Coupling them via a shared helper means every future change has to serve two masters. **Duplication is cheaper than the wrong abstraction.**

### 17. God Struct

```go
// ❌ Smell - Does everything, depends on everything, testable by nobody
type Manager struct {
    db      *sql.DB
    cache   *redis.Client
    mailer  *smtp.Client
    s3      *s3.Client
    metrics *prom.Registry
    // ... 40 methods
}

// ✅ Fix - Split by responsibility; each one is now independently testable
type UserStore struct{ db *sql.DB }
type UserNotifier struct{ mailer Mailer }
type AvatarStore struct{ s3 Uploader }
```

The tell: it needs six mocks to test.

### 18. Magic Values

```go
// ❌ Smell
if u.Age >= 18 {}
if o.Total > 100_00 {}
time.Sleep(86400 * time.Second)

// ✅ Fix - Named, and typed where possible
const (
    minimumAge           = 18
    freeShippingCents    = 100_00
    sessionMaxAge        = 24 * time.Hour
)

type Status int

const (
    StatusActive Status = iota
    StatusSuspended
)
```

### 19. Mutable Globals

```go
// ❌ Smell - Shared mutable state with no lock and no owner.
// Tests that swap it race with each other and can't run in parallel.
var now = time.Now

// ✅ Fix - Inject it
type Order struct {
    now func() time.Time  // defaults to time.Now
}
```

## Detection

Most of these are found mechanically. Fix the tooling before you start reading code.

| Smell | Found by |
|-------|----------|
| Ignored errors | `errcheck` |
| Deep nesting / no early return | `revive` (`early-return`, `indent-error-flow`) |
| Copied mutex | `go vet` (`copylocks`) |
| Log-and-return | Review; grep for `log.*err.*\n.*return err` |
| Stuttering names | `revive`, `staticcheck` (ST1003) |
| Dead code | `unused` |
| Duplication | `dupl` |
| Cognitive complexity | SonarQube |
| Goroutine leaks | `goleak` |
| Mixed receivers | `recvcheck` |
| Interface pollution | Review — no linter catches this |

## Quick Reference

| Smell | Indicator | Fix |
|-------|-----------|-----|
| `util` package | Junk-drawer name | Split by domain |
| Interface pollution | 1 interface, 1 impl | Delete the interface |
| Ignored error | `_ =` or no check | Handle it |
| Log-and-return | Both, on one error | Wrap and return |
| Fire-and-forget | Bare `go f()` | Explicit lifecycle |
| Arbitrary buffer | `make(chan T, 100)` | 0, 1, or justify |
| Naked params | `f(x, true, false)` | Named types |
| `any` sprawl | `[]any` | Generics |
| Untyped decoding | `map[string]any` + hardcoded keys | Define a type |
| Thin wrapper | Body shorter than the call site | Inline it |
| Helper sprawl | `ptrString`, `ptrInt`, … | Generics, then a narrow package |
| Long function | Many concerns | Extract |
| Long params | 4+ args | Functional options |
| Primitive obsession | `string` everywhere | Defined types |
| Stutter | `order.OrderService` | `order.Service` |
| Deep nesting | 3+ levels | Guard clauses |
| God struct | 6 mocks to test | Split |
| Magic values | Bare literals | Named constants |
| Mutable global | Package-level `var` | Inject |

## Related

- [refactoring-techniques.md](refactoring-techniques.md) — the mechanical fixes
- [when-to-refactor.md](when-to-refactor.md) — deciding whether to act
- [extract-function.md](extract-function.md) — the most common fix
