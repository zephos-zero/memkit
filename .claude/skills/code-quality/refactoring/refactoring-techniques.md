---
name: refactoring-techniques
description: "The mechanical, behavior-preserving moves: simplifying conditionals, replace-conditional-with-polymorphism, reshaping signatures, removing interface pollution. Use when you know what to change and need the safe steps. Tests must pass unchanged before and after."
phase: [maintain]
category: code-quality/refactoring
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Refactoring Techniques

## Overview

A refactoring is a behavior-preserving transformation. The test suite must pass before and after, **unchanged** — if you had to touch a test, you changed behavior, and that's a different activity with different risks.

These are the moves that come up most in Go.

## Simplifying Conditionals

### Guard Clauses

The single most valuable transformation in Go, because explicit error handling makes nesting accumulate fast.

```go
// ❌ Before - The happy path is buried four levels deep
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

// ✅ After - Errors leave immediately; the happy path is at the left margin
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

`revive`'s `early-return` and `indent-error-flow` rules flag these automatically.

### Remove the `else` After a Return

```go
// ❌ Before
if err != nil {
    return err
} else {
    return process(v)
}

// ✅ After - The else is unreachable-by-construction noise
if err != nil {
    return err
}
return process(v)
```

### Collapse an if/else That Sets One Variable

```go
// ❌ Before
var rate float64
if isPremium {
    rate = 0.05
} else {
    rate = 0.10
}

// ✅ After
rate := 0.10
if isPremium {
    rate = 0.05
}
```

### Decompose a Complex Condition

```go
// ❌ Before - You have to parse the boolean algebra to know what it means
if (u.Role == "admin" || u.Sub == "premium") &&
    (r.Public || r.OwnerID == u.ID) && !r.Archived {
}

// ✅ After - The names carry the meaning
canAccess := u.IsAdmin() || u.HasPremium()
canView := r.IsPublic() || r.IsOwnedBy(u)

if canAccess && canView && !r.Archived {
}
```

### Switch Instead of an if/else Chain

```go
// ❌ Before
if s == StatusActive {
    ...
} else if s == StatusPending {
    ...
} else if s == StatusClosed {
    ...
}

// ✅ After - And the compiler can help you find missing cases
switch s {
case StatusActive:
    ...
case StatusPending:
    ...
case StatusClosed:
    ...
default:
    return fmt.Errorf("unknown status: %v", s)
}
```

A tagless `switch` also cleans up a chain of unrelated conditions:

```go
// ✅ Good
switch {
case errors.Is(err, ErrNotFound):
    return http.StatusNotFound
case errors.Is(err, ErrConflict):
    return http.StatusConflict
case err != nil:
    return http.StatusInternalServerError
default:
    return http.StatusOK
}
```

## Replace Conditional with Polymorphism

Go's version is an interface, not a class hierarchy.

```go
// ❌ Before - Every new type means editing this switch, and probably
// three others just like it elsewhere
func Price(v Vehicle) int64 {
    switch v.Type {
    case "car":
        return 100 + v.Doors*10
    case "truck":
        return 200 + v.Tons*50
    case "bike":
        return 50
    default:
        panic("unknown vehicle")
    }
}

// ✅ After - Each type owns its own rule
type Vehicle interface {
    Price() int64
}

type Car struct{ Doors int64 }
func (c Car) Price() int64 { return 100 + c.Doors*10 }

type Truck struct{ Tons int64 }
func (t Truck) Price() int64 { return 200 + t.Tons*50 }

type Bike struct{}
func (Bike) Price() int64 { return 50 }
```

**Do not apply this reflexively.** A switch in *one* place is fine and often clearer — it keeps the logic together where you can see it all at once. Reach for the interface when the same switch appears in three or four places, because that's the point where adding a type means a shotgun edit.

## Organizing Data

### Replace a Primitive with a Defined Type

Cheap in Go — no runtime cost — and it turns a class of bug into a compile error.

```go
// ❌ Before - Swap the first two arguments; it still compiles
func Transfer(fromAccount, toAccount string, cents int64, currency string) error

Transfer(to, from, 100, "USD")  // silently backwards

// ✅ After - The compiler catches it
type AccountID string
type Currency string

type Money struct {
    Cents    int64
    Currency Currency
}

func Transfer(from, to AccountID, amount Money) error
```

### Introduce a Parameter Object

```go
// ❌ Before - The same four arguments, everywhere
func Invoiced(start, end time.Time, tz *time.Location, inclusive bool) int64
func Received(start, end time.Time, tz *time.Location, inclusive bool) int64
func Overdue(start, end time.Time, tz *time.Location, inclusive bool) int64

// ✅ After - It was a concept all along
type DateRange struct {
    Start, End time.Time
    Location   *time.Location
    Inclusive  bool
}

func (r DateRange) Contains(t time.Time) bool { ... }

func Invoiced(r DateRange) int64
func Received(r DateRange) int64
func Overdue(r DateRange) int64
```

The clue is that the arguments always travel together — that's a data clump, and it's a type.

### Replace Magic Values with a Typed Enum

```go
// ❌ Before - Any string is accepted; typos are runtime bugs
const StatusActive = "active"

func SetStatus(s string)  // SetStatus("actvie") compiles fine

// ✅ After - Typed, exhaustive, and it prints itself
type Status int

const (
    StatusUnknown Status = iota
    StatusActive
    StatusSuspended
)

//go:generate stringer -type=Status

func SetStatus(s Status)
```

## Moving Features

### Move a Function to a Method

When a function's parameters are all fields of one type, it belongs on that type.

```go
// ❌ Before
func TotalWeight(o *Order) int { ... }

// ✅ After
func (o *Order) TotalWeight() int { ... }
```

### Move a Method to Where the Data Lives

The Go equivalent of "feature envy": a method that mostly touches *another* type's fields belongs on that type.

```go
// ❌ Before - Processor reaches deep into Order and Customer
func (p *Processor) Shipping(o *Order) int64 {
    var weight int
    for _, i := range o.Items {
        weight += i.Weight
    }
    zone := zoneFor(o.Customer.Address.Country)
    base := int64(10)
    if o.Customer.Premium {
        base = 5
    }
    return int64(weight)*zone.Rate + base
}

// ✅ After - Each type computes what it owns
func (o *Order) TotalWeight() int {
    var w int
    for _, i := range o.Items {
        w += i.Weight
    }
    return w
}

func (c *Customer) ShippingBase() int64 {
    if c.Premium {
        return 5
    }
    return 10
}

func (p *Processor) Shipping(o *Order) int64 {
    zone := zoneFor(o.Customer.Address.Country)
    return int64(o.TotalWeight())*zone.Rate + o.Customer.ShippingBase()
}
```

### Hide a Delegate

```go
// ❌ Before - The caller has to know the internal structure to get a name
name := order.Customer().Profile().Name()

// ✅ After - Order exposes what the caller actually wants
name := order.CustomerName()
```

## Simplifying Function Signatures

### Replace Parameters with Functional Options

```go
// ❌ Before
func New(addr string, timeout time.Duration, retries int, log *slog.Logger) *Client

// ✅ After
func New(addr string, opts ...Option) (*Client, error)
```

See [functional-options.md](../patterns/functional-options.md).

### Split a Query from a Command

A function that both mutates and returns is easy to misuse — you can't call it just to look.

```go
// ❌ Before - Does two things; calling it to read has a side effect
func (c *Counter) NextAndIncrement() int {
    v := c.n
    c.n++
    return v
}

// ✅ After
func (c *Counter) Value() int { return c.n }
func (c *Counter) Inc()       { c.n++ }
```

Go's `Pop()`-style APIs are a legitimate exception — mutating *is* the operation there.

### Introduce a Context Parameter

```go
// ❌ Before - Uncancellable, untimeoutable
func (s *Store) Get(id string) (*User, error)

// ✅ After
func (s *Store) Get(ctx context.Context, id string) (*User, error)
```

Adding `ctx` is a breaking change, so do it early. See [context.md](../concurrency/context.md).

## Removing Interface Pollution

```go
// ❌ Before - One interface, one implementation, defined by the producer
type UserRepository interface {
    Get(ctx context.Context, id string) (*User, error)
}

type postgresUserRepository struct{ db *sql.DB }

func NewUserRepository(db *sql.DB) UserRepository {
    return &postgresUserRepository{db}
}

// ✅ After - Concrete type from the producer...
package store

type UserRepository struct{ db *sql.DB }

func NewUserRepository(db *sql.DB) *UserRepository { ... }

// ...and the consumer declares the tiny interface it actually needs
package notify

type userGetter interface {
    Get(ctx context.Context, id string) (*user.User, error)
}
```

## Mechanics

1. **Green before.** Tests pass.
2. **One transformation at a time.** Not "extract and rename and reorder."
3. **Let `gopls` do it.** Rename, extract, and change-signature are all automated, and the tool is more reliable than you are at updating every call site.
4. **Green after — with no test changes.** If you had to touch a test, you changed behavior.
5. **Commit refactors separately from behavior changes.** This is the one that matters most for review: a diff that's purely mechanical can be skimmed; a diff that mixes a rename with a logic change hides the logic change.

```bash
go test ./...                # green
# one refactoring
go test ./...                # still green, tests untouched
git commit -m "refactor: move TotalWeight to Order"
```

## Quick Reference

| Technique | When |
|-----------|------|
| Guard clauses | Nested conditionals |
| Remove `else` after return | `if/else` where the `if` returns |
| Decompose conditional | A boolean expression you have to parse |
| Switch over if-chain | Three or more branches on one value |
| Polymorphism | The *same* switch in 3+ places |
| Defined type | A primitive with domain meaning |
| Parameter object | Arguments that always travel together |
| Typed enum | Magic strings or ints |
| Function → method | All params are one type's fields |
| Move method | It touches another type more than its own |
| Functional options | 3+ args, or any optional ones |
| Split query/command | A function that mutates *and* returns |
| Add context | Any I/O without cancellation |
| Delete the interface | One impl, no consumer needs a fake |

## Related

- [extract-function.md](extract-function.md) — the most common move
- [code-smells.md](code-smells.md) — what triggers these
- [when-to-refactor.md](when-to-refactor.md) — whether to do it now
