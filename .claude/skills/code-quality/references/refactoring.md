# Go Refactoring Reference

Condensed reference. Full guidance in [../refactoring/](../refactoring/).

## When

| Refactor | Don't refactor |
|----------|----------------|
| About to add a feature here, and the shape fights you | No tests exist |
| Third duplication (Rule of Three) | Mid-feature |
| You just debugged it (context is loaded) | Deadline is tomorrow |
| High churn × high complexity | The code is stable and untouched |
| The test needs six mocks | It's being deleted next quarter |
| You can't write a test for it | Just to match your preference |

> Make the change easy, then make the easy change. — Kent Beck

**Stable, ugly, untouched code is not debt.** It charges no interest. Leave it.

```bash
# Find where refactoring actually pays
git log --since="6 months ago" --name-only --pretty=format: \
  | grep '\.go$' | sort | uniq -c | sort -rn | head -20
```

| | Low churn | High churn |
|--|-----------|------------|
| Simple | Leave it | Leave it |
| Complex | **Leave it** | **Refactor** |

## Mechanics

1. Tests green **before**.
2. One transformation at a time.
3. Let `gopls` do it (rename, extract, change signature).
4. Tests green **after — unmodified**. If you had to edit a test, you changed behavior.
5. Commit refactors **separately** from behavior changes.

```bash
go test ./...    # green
# one refactoring
go test ./...    # still green, tests untouched
git commit -m "refactor: extract computeTotal from ProcessOrder"
```

## Go Code Smells

| Smell | Fix |
|-------|-----|
| `util` / `common` package | Split by domain: `retry`, `sanitize` |
| Interface with one impl | Delete the interface |
| Ignored error | Handle it (`errcheck`) |
| Log-and-return | Wrap and return; the caller decides |
| Fire-and-forget goroutine | Explicit `Start`/`Stop` lifecycle |
| `make(chan T, 100)` | 0, 1, or justify it |
| Naked bool params | A named type |
| `[]any` | Generics |
| Long function | Extract |
| 4+ params | Functional options |
| `string` for domain concepts | Defined types |
| `order.OrderService` | `order.Service` |
| Deep nesting | Guard clauses |
| God struct (6 mocks to test) | Split by responsibility |
| Magic values | Named constants, typed enums |
| Mutable global | Inject the dependency |

## Extract Function

**Trigger**: mixed levels of abstraction. A section comment inside a function is a function name waiting to happen.

```go
// ❌ Before — each comment names a step
func ProcessOrder(ctx context.Context, o *Order) error {
    // validate
    if len(o.Items) == 0 { return errNoItems }
    // compute the total
    var total int64
    for _, i := range o.Items {
        total += i.PriceCents * int64(i.Quantity)
    }
    // charge
    ...
}

// ✅ After — the names replace the comments
func ProcessOrder(ctx context.Context, o *Order) error {
    if err := validate(o); err != nil {
        return fmt.Errorf("validate order %q: %w", o.ID, err)
    }
    total := computeTotal(o)
    return charge(ctx, o.CustomerID, total)
}
```

**The highest-value extraction pulls pure logic out of I/O.** The business rules become testable with a table and zero setup.

```go
func (s *Service) Quote(ctx context.Context, id string) (int64, error) {
    o, err := s.db.Order(ctx, id)   // I/O
    if err != nil {
        return 0, fmt.Errorf("load order %q: %w", id, err)
    }
    return quote(o), nil            // pure — no context, no mocks
}
```

**If you can't name it, you extracted the wrong thing.** `helper()`, `process()`, `doStuff()` mean you cut along the wrong boundary. So does a parameter list of six.

Don't extract things like `isPositive(n)` — extract when the name adds *meaning*, not just indirection.

## Simplifying Conditionals

```go
// Guard clauses — the single most valuable Go refactoring
if o == nil {
    return errNil
}
if !o.Valid() {
    return errInvalid
}
return submit(o)

// No else after return
if err != nil {
    return err
}
return process(v)

// Collapse an if/else that sets one variable
rate := 0.10
if isPremium {
    rate = 0.05
}

// Decompose a complex condition
canAccess := u.IsAdmin() || u.HasPremium()
canView := r.IsPublic() || r.IsOwnedBy(u)
if canAccess && canView {}

// Tagless switch over an if-chain
switch {
case errors.Is(err, ErrNotFound):
    return http.StatusNotFound
case errors.Is(err, ErrConflict):
    return http.StatusConflict
case err != nil:
    return http.StatusInternalServerError
}
```

## Replace Conditional with Polymorphism

```go
// ❌ Before
func Price(v Vehicle) int64 {
    switch v.Type {
    case "car":   return 100 + v.Doors*10
    case "truck": return 200 + v.Tons*50
    }
}

// ✅ After — each type owns its rule
type Vehicle interface{ Price() int64 }

type Car struct{ Doors int64 }
func (c Car) Price() int64 { return 100 + c.Doors*10 }
```

**Not reflexively.** A switch in *one* place is clearer. Do this when the same switch appears in three or four places.

## Organizing Data

```go
// Primitive → defined type. Free in Go, and the compiler catches swapped args.
type AccountID string
type Money struct {
    Cents    int64
    Currency Currency
}

func Transfer(from, to AccountID, amount Money) error
// not: Transfer(from, to string, cents int64, currency string)

// Data clump → parameter object
type DateRange struct {
    Start, End time.Time
    Location   *time.Location
}

func Invoiced(r DateRange) int64

// Magic values → typed enum
type Status int

const (
    StatusUnknown Status = iota
    StatusActive
)

//go:generate stringer -type=Status
```

## Moving Features

```go
// Function → method (all params are one type's fields)
func TotalWeight(o *Order) int   →   func (o *Order) TotalWeight() int

// Move method to where the data lives (feature envy)
// Processor reaching into Order and Customer → each computes what it owns

// Hide a delegate
order.Customer().Profile().Name()   →   order.CustomerName()
```

## Simplifying Signatures

```go
// Many params → functional options
func New(addr string, opts ...Option) (*Client, error)

// Split query from command
func (c *Counter) Value() int   // query
func (c *Counter) Inc()         // command
// not: NextAndIncrement()

// Add context (do this EARLY — it's a breaking change)
func (s *Store) Get(ctx context.Context, id string) (*User, error)
```

## Incremental Migration

Never big-bang. Every step ships green.

```go
// 1. Add the new API alongside the old
func (s *Store) Get(id string) (*User, error) {
    return s.GetContext(context.Background(), id)
}

// 2. Deprecate — staticcheck SA1019 now flags every caller
// Deprecated: Use GetContext. Get will be removed in v3.
func (s *Store) Get(id string) (*User, error)

// 3. Migrate callers, package by package, over several PRs.
// 4. Delete in the next major version.
```

## No Tests? Characterize First

Pin the *current* behavior — bugs and all — so a refactor that changes it fails loudly.

```go
func TestComputeTotal_Characterization(t *testing.T) {
    got := computeTotal(legacyFixture())
    if got != 104_97 {   // whatever it returns today
        t.Errorf("computeTotal() = %d, want %d", got, 104_97)
    }
}
```

## Verify Equivalence with a Fuzz Test

The highest-confidence refactoring check available, and it's cheap:

```go
func FuzzEquivalence(f *testing.F) {
    f.Fuzz(func(t *testing.T, cents int64, qty int) {
        if old, new := computeOld(cents, qty), computeNew(cents, qty); old != new {
            t.Errorf("divergence: old=%d new=%d (cents=%d qty=%d)", old, new, cents, qty)
        }
    })
}
```

```bash
go test -fuzz=FuzzEquivalence -fuzztime=60s
```

## Boy Scout Rule — Bounded

Clean what you were **already touching**. Not the file. Not the package.

✅ Rename an unclear variable, add a missing error wrap, replace a magic number, delete commented-out code, add a doc comment, flatten nesting.

❌ Restructure the package, rename a widely-used exported type, swap the logging library, reformat a file you barely touched.

**Test**: would a reviewer still be able to find the actual change in the diff?

Always a **separate commit**. If cleanup exceeds ~30% of the diff, it becomes its own PR.

The rule works because it automatically targets high-churn code — the files you keep opening are the ones that get cleaned, and the file nobody has opened since 2019 stays ugly, which is correct.

## Verify

```bash
go test ./...          # green, and tests were NOT modified
go test -race ./...
go vet ./...
golangci-lint run
```

**If a test had to change, you didn't refactor — you changed behavior.**
