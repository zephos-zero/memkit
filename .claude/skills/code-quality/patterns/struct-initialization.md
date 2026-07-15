---
name: struct-initialization
description: "Constructing structs: always field-named, omit zero values, zero values useful enough to need no constructor, slice/map init, when a constructor earns its place. Use when designing a type's construction story. A useful zero value is a high-leverage API decision."
phase: [design, implement]
category: code-quality/patterns
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Struct Initialization

## Overview

Go gives every type a zero value, and a type whose zero value is *useful* needs no constructor at all. `sync.Mutex`, `bytes.Buffer`, and `var s []T` all work immediately. Designing for that is one of the highest-leverage things you can do for an API.

## Always Use Field Names

Positional struct literals break silently when a field is added or reordered. Named fields never do.

```go
type User struct {
    Name  string
    Email string
    Admin bool
}

// ❌ Bad - Positional. Add a field, or swap two, and every literal is
// silently wrong (or fails to compile, if you're lucky).
u := User{"ada", "ada@example.com", true}

// ✅ Good - Named. Immune to reordering and to new fields.
u := User{
    Name:  "ada",
    Email: "ada@example.com",
    Admin: true,
}
```

`go vet`'s `composites` check enforces this for structs from other packages. The only sanctioned exception is a test table with three or fewer fields, where the shape is obvious at a glance:

```go
// ✅ Acceptable - A 3-field test table
tests := []struct {
    give string
    want int
}{
    {"1", 1},
    {"22", 22},
}
```

## Omit Zero-Value Fields

Specifying a field's zero value adds noise without adding information.

```go
// ❌ Bad - Which of these are meaningful, and which are just defaults?
u := User{
    Name:     "ada",
    Email:    "ada@example.com",
    Admin:    false,
    Age:      0,
    Tags:     nil,
    Manager:  nil,
}

// ✅ Good - Only what's actually being set
u := User{
    Name:  "ada",
    Email: "ada@example.com",
}
```

State a zero value explicitly only when it is *semantically load-bearing* — a deliberate override of a non-zero default, or a value the reader would otherwise assume was set:

```go
// ✅ Good - The explicit false documents that we mean it
cfg := Config{
    Addr:    ":8080",
    Verbose: false,  // deliberately off, even though the CLI defaults it on
}
```

## Empty Structs: `var` vs `{}`

Use `var` for a zero-valued struct. Use `&T{}` when you need a pointer.

```go
// ✅ Good
var u User          // zero value
u := User{}         // also fine, but `var` is preferred for pure zero values
up := &User{}       // pointer to a zero value
up := new(User)     // identical to &User{}; &User{} is more idiomatic
```

Prefer `&T{}` over `new(T)` — it's the same thing, and it reads consistently with the literal form you use everywhere else.

## Slices and Maps

### `nil` Slices Are Usable

A nil slice behaves exactly like an empty one for `len`, `cap`, `range`, and `append`. Declare with `var` and skip the initialization.

```go
// ❌ Bad - Allocates for nothing
users := []User{}

// ✅ Good - nil, but fully usable
var users []User

users = append(users, u)  // works on nil
fmt.Println(len(users))   // works on nil
for _, u := range users {}  // works on nil (zero iterations)
```

Check emptiness with `len`, never against `nil`:

```go
// ❌ Bad - Misses the empty-but-non-nil case
if users == nil { ... }

// ✅ Good - Correct for both nil and empty
if len(users) == 0 { ... }
```

And **return nil, not an empty slice**, for "no results":

```go
// ✅ Good
func (s *Store) Search(q string) []User {
    if q == "" {
        return nil
    }
    ...
}
```

The one exception is JSON: `nil` marshals to `null` while `[]User{}` marshals to `[]`. If your API contract requires an empty array, initialize explicitly and say why:

```go
// ✅ Good - The API contract requires [] rather than null
items := []Item{}  // must marshal as [], not null
```

### Maps Must Be Made

Unlike slices, a nil map **panics on write**.

```go
// ❌ Bad - Panics on assignment
var m map[string]int
m["a"] = 1  // panic: assignment to entry in nil map

// ✅ Good
m := make(map[string]int)
m["a"] = 1
```

Reads from a nil map are safe, which is why this bug hides so well:

```go
var m map[string]int
fmt.Println(m["a"])   // 0 — no panic
fmt.Println(len(m))   // 0 — no panic
for k := range m {}   // no panic
m["a"] = 1            // PANIC
```

Use `make` when populating programmatically, and a literal when you have the data:

```go
// ✅ Good - make for empty, with a size hint if known
m := make(map[string]int, len(users))

// ✅ Good - a literal for fixed data
m := map[string]int{
    "a": 1,
    "b": 2,
}
```

### Capacity Hints

When you know the final size, tell `make`. It avoids repeated reallocation and copying as the slice grows.

```go
// ❌ Bad - Grows through log2(n) reallocations
var out []Result
for _, u := range users {
    out = append(out, transform(u))
}

// ✅ Good - One allocation
out := make([]Result, 0, len(users))
for _, u := range users {
    out = append(out, transform(u))
}
```

Note `make([]Result, 0, len(users))` — length zero, capacity `len(users)`. The common mistake:

```go
// ❌ Bad - Length len(users), so append adds AFTER len(users) zero values.
// The result is twice as long as intended, half of it zeroed.
out := make([]Result, len(users))
for _, u := range users {
    out = append(out, transform(u))  // appends past the zeros
}

// ✅ Good - If you set the length, index into it
out := make([]Result, len(users))
for i, u := range users {
    out[i] = transform(u)
}
```

## Constructors

### Design for a Useful Zero Value First

If the zero value works, callers need no constructor and your type composes into other structs for free.

```go
// ✅ Good - The zero value is a working buffer
var buf bytes.Buffer
buf.WriteString("hello")

// ✅ Good - The zero Policy is a sensible default policy
type Policy struct {
    MaxAttempts int            // 0 means "use the default of 3"
    Backoff     time.Duration  // 0 means "use the default of 100ms"
}

func (p Policy) maxAttempts() int {
    if p.MaxAttempts == 0 {
        return 3
    }
    return p.MaxAttempts
}

// Callers can do either of these:
var p Policy                        // all defaults
p := Policy{MaxAttempts: 5}         // one override
```

### Use a Constructor When Invariants Must Hold

When a type *cannot* be valid at zero — it needs a connection, a non-empty map, a validated field — provide `New` and make the zero value unusable rather than subtly broken.

```go
// ✅ Good - The map must exist, so a constructor is mandatory
type Cache struct {
    mu sync.Mutex
    m  map[string]entry  // nil map would panic on write
}

func New() *Cache {
    return &Cache{
        m: make(map[string]entry),
    }
}
```

### Validate in the Constructor

```go
// ✅ Good - Invalid configurations cannot be constructed
func NewServer(addr string, opts ...Option) (*Server, error) {
    if addr == "" {
        return nil, errors.New("addr is required")
    }

    s := &Server{
        addr:    addr,
        timeout: defaultTimeout,
        log:     slog.Default(),
    }
    for _, opt := range opts {
        opt.apply(s)
    }

    if s.timeout <= 0 {
        return nil, fmt.Errorf("timeout must be positive, got %v", s.timeout)
    }
    return s, nil
}
```

Once a constructor takes more than about three arguments — or any optional ones — reach for functional options. See [functional-options.md](functional-options.md).

## Declaration Grouping

Group related declarations; separate unrelated ones.

```go
// ✅ Good - One group per concern
const (
    defaultTimeout = 5 * time.Second
    defaultRetries = 3
)

var (
    ErrNotFound = errors.New("not found")
    ErrConflict = errors.New("conflict")
)

// ❌ Bad - Unrelated things jammed into one block
var (
    ErrNotFound    = errors.New("not found")
    defaultTimeout = 5 * time.Second
    activeConns    int
)
```

Inside a function, declare variables where they're used, not all at the top:

```go
// ❌ Bad - C-style declarations far from use
func process(items []Item) error {
    var (
        total int
        err   error
        out   []Result
    )
    // ... 20 lines before any of these are touched
}

// ✅ Good - Minimal scope; each declared at first use
func process(items []Item) error {
    out := make([]Result, 0, len(items))
    for _, it := range items {
        r, err := transform(it)
        if err != nil {
            return fmt.Errorf("transform %s: %w", it.ID, err)
        }
        out = append(out, r)
    }
    ...
}
```

## Checklist

- [ ] Struct literals use field names (except ≤3-field test tables)
- [ ] Zero-value fields are omitted unless semantically meaningful
- [ ] `var s []T` rather than `s := []T{}`
- [ ] Emptiness is checked with `len(s) == 0`, never `s == nil`
- [ ] Functions return `nil` slices, not empty ones (except for JSON contracts)
- [ ] Every map is `make`d or literal-initialized before a write
- [ ] `make` is given a capacity hint when the size is known
- [ ] `make([]T, 0, n)` is used with `append`; `make([]T, n)` with indexing
- [ ] Types with a useful zero value have no constructor
- [ ] Types with invariants have a constructor that validates
- [ ] Declarations are grouped by concern and scoped tightly

## Related

- [functional-options.md](functional-options.md) — constructors with optional args
- [receivers-and-pointers.md](receivers-and-pointers.md) — pointer vs value
- [hot-path.md](../performance/hot-path.md) — preallocation as an optimization
