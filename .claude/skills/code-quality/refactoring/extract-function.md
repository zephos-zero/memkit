---
name: extract-function
description: "The Extract Function refactoring, triggered by mixed levels of abstraction rather than length: separating pure logic from I/O, naming, error handling. Use when one function reads at two altitudes. The single most valuable refactoring in Go."
phase: [maintain]
category: code-quality/refactoring
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Extract Function

## Overview

Extract Function is the most-used refactoring there is, and the one that most improves a Go codebase. The trigger is not length — it's **mixed levels of abstraction**. A function that says "validate the order, then loop over items summing prices, then charge the customer" is telling you where to cut: the middle step is a level below its neighbors.

## When to Extract

### The Comment Test

A comment inside a function that labels a *section* is a function name waiting to happen.

```go
// ❌ Before - Each comment names a step
func ProcessOrder(ctx context.Context, o *Order) error {
    // validate the order
    if len(o.Items) == 0 {
        return errNoItems
    }
    if o.CustomerID == "" {
        return errNoCustomer
    }

    // calculate the total
    var total int64
    for _, item := range o.Items {
        total += item.PriceCents * int64(item.Quantity)
    }
    total += total * taxRate / 100

    // charge the customer
    ...
}

// ✅ After - The names replace the comments
func ProcessOrder(ctx context.Context, o *Order) error {
    if err := validate(o); err != nil {
        return fmt.Errorf("validate order %q: %w", o.ID, err)
    }

    total := computeTotal(o)

    if err := charge(ctx, o.CustomerID, total); err != nil {
        return fmt.Errorf("charge customer %q: %w", o.CustomerID, err)
    }
    return nil
}

func validate(o *Order) error {
    if len(o.Items) == 0 {
        return errNoItems
    }
    if o.CustomerID == "" {
        return errNoCustomer
    }
    return nil
}

func computeTotal(o *Order) int64 {
    var subtotal int64
    for _, item := range o.Items {
        subtotal += item.PriceCents * int64(item.Quantity)
    }
    return subtotal + subtotal*taxRate/100
}
```

`ProcessOrder` now reads as a summary. Each step is one level of abstraction, and each extracted function is independently testable.

### Other Triggers

| Trigger | Signal |
|---------|--------|
| Section comments | The comment is the function name |
| Mixed abstraction | A loop body next to a domain call |
| Duplication | The same block in two places |
| Deep nesting | An inner block that can stand alone |
| "And" in the name | `validateAndSave` is two functions |
| Hard to name | The function does too much to have one name |
| Needs a test but can't | The logic is buried in an I/O function |

That last one is the strongest signal in practice. If you want to test the total calculation but it's welded to a database call, extract it — and now you can test it with no database at all.

## How to Extract

### 1. Extract Pure Logic First

The highest-value extraction pulls computation out of I/O. The result is a pure function: no context, no database, no error paths from the network — trivially testable.

```go
// ❌ Before - The pricing logic can only be tested with a live database
func (s *Service) Quote(ctx context.Context, id string) (int64, error) {
    o, err := s.db.Order(ctx, id)
    if err != nil {
        return 0, fmt.Errorf("load order %q: %w", id, err)
    }

    var total int64
    for _, item := range o.Items {
        price := item.PriceCents * int64(item.Quantity)
        if item.Quantity >= bulkThreshold {
            price = price * (100 - bulkDiscountPct) / 100
        }
        total += price
    }
    if o.Customer.Tier == TierGold {
        total = total * (100 - goldDiscountPct) / 100
    }
    return total, nil
}

// ✅ After - The rules are a pure function; the method is just plumbing
func (s *Service) Quote(ctx context.Context, id string) (int64, error) {
    o, err := s.db.Order(ctx, id)
    if err != nil {
        return 0, fmt.Errorf("load order %q: %w", id, err)
    }
    return quote(o), nil
}

// quote computes the total for o, applying bulk and tier discounts.
func quote(o *Order) int64 {
    var total int64
    for _, item := range o.Items {
        total += itemPrice(item)
    }
    return applyTierDiscount(total, o.Customer.Tier)
}

func itemPrice(i Item) int64 {
    price := i.PriceCents * int64(i.Quantity)
    if i.Quantity >= bulkThreshold {
        price = price * (100 - bulkDiscountPct) / 100
    }
    return price
}

func applyTierDiscount(total int64, t Tier) int64 {
    if t != TierGold {
        return total
    }
    return total * (100 - goldDiscountPct) / 100
}
```

Now the discount rules — the part with actual business risk — are testable with a table and zero setup:

```go
func TestQuote(t *testing.T) {
    tests := []struct {
        name string
        give *Order
        want int64
    }{
        {name: "bulk discount", give: ..., want: 900},
        {name: "gold tier",     give: ..., want: 800},
    }
    ...
}
```

### 2. Return, Don't Mutate

An extracted function that returns a value is easier to reason about and to test than one that mutates its argument.

```go
// ❌ Worse - Mutates in place; the caller can't tell what changed
func normalize(o *Order) {
    o.Email = strings.ToLower(strings.TrimSpace(o.Email))
    o.Currency = strings.ToUpper(o.Currency)
}

// ✅ Better - Explicit
func normalize(o Order) Order {
    o.Email = strings.ToLower(strings.TrimSpace(o.Email))
    o.Currency = strings.ToUpper(o.Currency)
    return o   // o is a copy; the original is untouched
}
```

Mutation is fine when the struct is large or the mutation *is* the point — just make it deliberate rather than accidental.

### 3. Keep the Parameter List Short

If the extracted function needs six parameters, you extracted the wrong boundary.

```go
// ❌ Smell - Six params means this cut is in the wrong place
func computeTotal(items []Item, tier Tier, region string, taxRate int,
    couponPct int, isFirstOrder bool) int64

// ✅ Fix - Pass the thing they all came from
func computeTotal(o *Order) int64

// ✅ Or group them into a real concept
type Pricing struct {
    Tier     Tier
    TaxRate  int
    Coupon   int
}

func computeTotal(items []Item, p Pricing) int64
```

### 4. Make It a Method When It Belongs to the Data

If the extracted function's parameters are all fields of one type, it's a method.

```go
// ❌ Before - A function that only ever operates on one Order
func totalWeight(o *Order) int { ... }

// ✅ After - It's behavior of an Order
func (o *Order) TotalWeight() int { ... }
```

## Naming the Extraction

The name is the whole point of the refactoring. A badly-named extraction is worse than no extraction, because now the reader has to jump *and* decode.

```go
// ❌ Bad - Says nothing; you have to go read it anyway
func helper(o *Order) int64
func process(o *Order) int64
func doStuff(o *Order) int64
func calculate(o *Order) int64

// ✅ Good - The name is a summary, so the caller doesn't need to jump
func computeTotal(o *Order) int64
func applyBulkDiscount(price int64, qty int) int64
func isEligibleForFreeShipping(o *Order) bool
```

If you can't name it, you extracted the wrong thing. Go back and find a boundary that has a name.

Follow Go's conventions: nouns for functions that return values (`total()`, not `calculateTotal()` on a method), verbs for actions. See [function-naming.md](../naming/function-naming.md).

## Handling Errors in Extractions

Wrap at the extraction boundary so the chain stays informative.

```go
// ✅ Good - Each layer adds the identifier it knows
func ProcessOrder(ctx context.Context, o *Order) error {
    if err := reserve(ctx, o.Items); err != nil {
        return fmt.Errorf("reserve inventory for order %q: %w", o.ID, err)
    }
    return nil
}

func reserve(ctx context.Context, items []Item) error {
    for _, it := range items {
        if err := reserveOne(ctx, it); err != nil {
            return fmt.Errorf("reserve sku %q: %w", it.SKU, err)
        }
    }
    return nil
}
// → "reserve inventory for order \"o42\": reserve sku \"ABC\": out of stock"
```

Don't wrap at every level just because you can — only where you add information. See [error-wrapping.md](../errors/error-wrapping.md).

## Anti-Patterns

### Extracting Too Small

```go
// ❌ Bad - The abstraction costs more than it saves. Now you have to
// jump to a definition to learn something you already knew.
func isPositive(n int64) bool { return n > 0 }
func isEmpty(s string) bool   { return s == "" }

if isPositive(o.Total) && !isEmpty(o.ID) {}

// ✅ Good - It was already clear
if o.Total > 0 && o.ID != "" {}
```

Extract when the name adds *meaning*, not when it merely adds indirection. `isEligibleForFreeShipping(o)` earns its place; `isPositive(n)` does not.

### Extracting a Thin Wrapper

A close cousin: wrapping a single stdlib call in a function that is *longer than the thing it wraps*.

```go
// ❌ Bad - The wrapper is longer than its own call site, and it hides the
// format string from `go vet`'s printf analyzer, so bad verbs now ship silently.
func DatabaseErr(s string) {
    fmt.Printf("database err: %s", s)
}

// ✅ Good - Say it at the call site
fmt.Printf("database err: %s", err)
```

**Many callers does not redeem a thin wrapper.** Twenty uses of `isEmpty(s)` is twenty places that could have written `s == ""` — nothing was being duplicated, because no *knowledge* was being duplicated. Only characters were.

See [utility-functions.md](../patterns/utility-functions.md) for the full treatment, including where the helpers that *do* survive this test should live.

### Extracting Things That Aren't Cohesive

```go
// ❌ Bad - "Step 2" is not a concept. This is just a slice of lines.
func processOrderStep2(o *Order, ctx context.Context, db *sql.DB, i int) error
```

If the extraction takes an index or a step number, you cut along the wrong axis. Find the *concept*, not the line range.

### Extracting Prematurely

A function called from exactly one place, that will only ever be called from one place, and whose name adds nothing, is just a jump. Inline it. The Rule of Three applies here too — see [when-to-refactor.md](when-to-refactor.md).

## Mechanics: Do It Safely

1. **Ensure tests pass first.** You cannot refactor without a safety net.
2. **Let the tool do it.** `gopls` has *Extract function* (in VS Code: select, then `Ctrl+.` → "Extract to function"). It gets the parameters and returns right, which is where hand-extraction goes wrong.
3. **Run the tests.** They should pass with no changes — behavior didn't change.
4. **Then rename.** The tool's `newFunction` name is a placeholder; the name is the actual value of the refactoring.
5. **Commit separately.** A pure refactor commit is trivially reviewable. Mixing it with a behavior change means neither gets reviewed properly.

```bash
go test ./...        # green before
# extract
go test ./...        # green after — no test changes should be needed
git commit -m "refactor: extract computeTotal from ProcessOrder"
```

If a test needed changing, you didn't refactor — you changed behavior.

## Checklist

- [ ] Tests pass before starting
- [ ] The extraction has a name that adds meaning
- [ ] Section comments were replaced by function names
- [ ] Pure logic is separated from I/O
- [ ] Each function sits at a single level of abstraction
- [ ] The extracted function has few parameters (≤3)
- [ ] It's a method if it operates on one type's fields
- [ ] Errors are wrapped with the context this layer knows
- [ ] Tests pass afterward, **unchanged**
- [ ] The refactor is its own commit

## Related

- [refactoring-techniques.md](refactoring-techniques.md) — the other moves
- [code-smells.md](code-smells.md) — what triggers this
- [when-to-refactor.md](when-to-refactor.md) — whether to do it at all
- [function-naming.md](../naming/function-naming.md) — naming the result
