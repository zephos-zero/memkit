---
name: variable-naming
description: "Variable naming: length proportional to scope (one letter for a one-line lifetime, descriptive at package level), naming by type, declaration style. Use when names feel too long, too cryptic, or inconsistent within a scope."
phase: [implement]
category: code-quality/naming
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Variable Naming

## Overview

Good variable names are crucial for code readability. In Go, name length should be proportional to scope: a variable used on the next line can be one letter, a package-level variable needs to stand on its own.

## Core Principles

### 1. Scope Determines Length

This is the dominant rule in Go, and it inverts the advice from most other languages.

```go
// ✅ Good - Tiny scope, tiny name
for i, v := range values {
    sum += v * weights[i]
}

// ✅ Good - Short-lived, obvious from context
if err := db.Ping(ctx); err != nil {
    return err
}

// ✅ Good - Larger scope, more descriptive name
func (s *Server) handleCheckout(w http.ResponseWriter, r *http.Request) {
    pendingOrder, err := s.orders.Pending(r.Context(), userID)
    ...
}

// ✅ Good - Package level, fully self-describing
var defaultRetryBackoff = 250 * time.Millisecond
```

```go
// ❌ Bad - Long name for a one-line scope adds noise
for currentIndex, currentValue := range values {
    sum += currentValue * weights[currentIndex]
}

// ❌ Bad - Cryptic name with a package-wide scope
var drb = 250 * time.Millisecond
```

### 2. Reveal Intent

```go
// ❌ Bad - What is this?
d := time.Since(u.l)
if d > 86400*time.Second {
}

// ✅ Good - Intent is clear
const sessionMaxAge = 24 * time.Hour

timeSinceLastLogin := time.Since(user.LastLoginAt)
if timeSinceLastLogin > sessionMaxAge {
}
```

### 3. Don't Repeat the Type

Go's type system already tells the reader the type. The name should add information, not echo it.

```go
// ❌ Bad - Type stutter
var userStruct User
var nameString string
var countInt int
var usersSlice []User
var configMap map[string]Config

// ✅ Good - The type is right there
var user User
var name string
var count int
var users []User
var configs map[string]Config
```

### 4. Don't Repeat the Package

The caller always sees the package qualifier, so including it in the name stutters.

```go
// ❌ Bad - Caller writes: cache.NewCacheClient(), cache.CacheEntry{}
package cache

func NewCacheClient() *CacheClient
type CacheEntry struct{}

// ✅ Good - Caller writes: cache.New(), cache.Entry{}
package cache

func New() *Client
type Entry struct{}
```

## Naming by Type

### Booleans

Use predicates (`is`, `has`, `should`, `can`). Go convention omits the `is` prefix when the name already reads as a predicate.

```go
// ❌ Bad - Reads like a noun, unclear it's a bool
var active bool
var login bool
var permission bool

// ✅ Good - Reads as a predicate
var isActive bool
var hasLoggedIn bool
var canEdit bool
var shouldRetry bool

// ✅ Also good - Already predicate-shaped without a prefix
var found bool
var done bool
var ok bool

// ✅ Good - Methods drop the prefix where it reads naturally
func (u *User) IsVerified() bool
func (o *Order) Paid() bool
```

### Numbers with Units

Encode the unit in the name unless the type already carries it.

```go
// ❌ Bad - What unit?
var duration int
var size int
var delay int

// ✅ Good - Unit in the name
var durationSeconds int
var fileSizeBytes int64
var delayMillis int

// ✅ Best - Let the type carry the unit
var timeout time.Duration = 5 * time.Second
```

### Slices and Maps

Slices take plural nouns. Maps read as `valueByKey`.

```go
// ❌ Bad - Structure is a mystery
var data map[string]User
var lookup map[string][]Order
var list []User

// ✅ Good - Reads at the call site
var users []User
var userByID map[string]User
var ordersByCustomerID map[string][]Order
var priceByProductID map[string]int64
```

### Errors

Sentinel errors take the `Err` prefix (or `err` when unexported). Error *types* take the `Error` suffix.

```go
// ✅ Good - Sentinel values
var (
    ErrNotFound  = errors.New("not found")
    ErrPermission = errors.New("permission denied")
)

// ✅ Good - Unexported sentinel keeps the err prefix (no underscore)
var errCacheMiss = errors.New("cache miss")

// ✅ Good - Error type
type ValidationError struct {
    Field string
}

func (e *ValidationError) Error() string {
    return fmt.Sprintf("invalid field %q", e.Field)
}
```

### Unexported Package-Level Variables

Prefix unexported top-level `var` and `const` with `_` so that shadowing at the local scope is visible on sight. The one exception is error sentinels, which keep the `err` prefix.

```go
// ✅ Good - The underscore marks package scope
var (
    _defaultPort    = 8080
    _defaultTimeout = 5 * time.Second
)

const _maxRetries = 3

// ✅ Exception - Errors keep the conventional err prefix
var errNotFound = errors.New("not found")

// Now this is unambiguous inside a function:
func serve(port int) {
    // `port` is clearly the parameter, not the package var
}
```

## Context-Aware Naming

### Receivers

Receivers get a one- or two-letter abbreviation of the type, used consistently across every method.

```go
// ❌ Bad - Verbose, and inconsistent between methods
func (server *Server) Start() error
func (s *Server) Stop() error
func (this *Server) Addr() string
func (self *Server) Port() int

// ✅ Good - Short and consistent
func (s *Server) Start() error
func (s *Server) Stop() error
func (s *Server) Addr() string
func (s *Server) Port() int
```

### Loop and Range Variables

```go
// ✅ Good - i, v, k are idiomatic in short loops
for i := range rows {
    process(rows[i])
}

for key, value := range configs {
    apply(key, value)
}

// ✅ Good - Name them when the body grows or nests
for _, order := range orders {
    for _, item := range order.Items {
        total += item.Price * int64(item.Quantity)
    }
}
```

### Named Return Values

Use them for documentation on multi-return signatures, or when a `defer` must mutate the result. Avoid them as a shortcut for naked returns in long functions.

```go
// ✅ Good - Names disambiguate two same-typed results
func Split(path string) (dir, file string)

// ✅ Good - defer needs to touch the result
func (s *Store) Update(ctx context.Context) (err error) {
    tx, err := s.db.Begin()
    if err != nil {
        return err
    }
    defer func() {
        if err != nil {
            tx.Rollback()
            return
        }
        err = tx.Commit()
    }()
    ...
}

// ❌ Bad - Naked return in a long function; the reader must scroll to know what's returned
func compute() (result int, err error) {
    // ... 40 lines ...
    return
}
```

## Avoiding Common Mistakes

### Never Shadow Predeclared Identifiers

Go lets you name a variable `len`, `error`, or `new`. Doing so is legal and always a mistake.

```go
// ❌ Bad - Shadows the builtin; len(s) now fails to compile below
func process(s []int) {
    len := 10
    _ = len
}

// ❌ Bad - Shadows the error type
type error struct{}

// ✅ Good
func process(s []int) {
    limit := 10
    _ = limit
}
```

The predeclared identifiers to avoid: `append`, `bool`, `byte`, `cap`, `close`, `complex`, `copy`, `delete`, `error`, `false`, `int`, `len`, `make`, `map`, `new`, `nil`, `panic`, `print`, `recover`, `string`, `true`, and the numeric types.

### Watch `:=` for Accidental Shadowing

```go
// ❌ Bad - The inner err is a new variable; the outer one stays nil
var err error
if cfg.Verbose {
    client, err := newClient() // shadows err AND client
    _ = client
}
return err // always nil

// ✅ Good - Assign to the existing err
var err error
if cfg.Verbose {
    var client *Client
    client, err = newClient()
    _ = client
}
return err
```

`go vet -vettool=shadow` and `golangci-lint`'s `govet` shadow check catch this class of bug.

### Avoid Generic Names

```go
// ❌ Bad
data := fetch()
info := lookup()
result := compute()
tmp := transform()

// ✅ Good - Specific
profile := fetchProfile()
summary := lookupOrderSummary()
discounted := computeDiscountedPrice()
normalized := normalizeAddress()
```

### Initialisms Keep Their Case

Go treats acronyms as single units — `URL`, not `Url`; `ID`, not `Id`.

```go
// ❌ Bad
var userId string
var apiUrl string
var httpsServer *http.Server
func ServeHttp(w http.ResponseWriter, r *http.Request)

// ✅ Good
var userID string
var apiURL string
var httpsServer *http.Server // lowercase at the start stays fully lowercase
func ServeHTTP(w http.ResponseWriter, r *http.Request)
```

See [naming-conventions.md](naming-conventions.md) for the full initialism table.

## Declaration Style

Use `:=` when you have a real value. Use `var` when you want the zero value.

```go
// ✅ Good - := with an explicit value
user := User{Name: "ada"}
count := len(items)

// ✅ Good - var for a usable zero value
var buf bytes.Buffer       // ready to Write
var mu sync.Mutex          // ready to Lock
var users []User           // ready to append
var wg sync.WaitGroup      // ready to Add

// ❌ Bad - Redundant explicit zero value
var buf bytes.Buffer = bytes.Buffer{}
users := []User{}          // prefer var users []User; see nil-slice semantics
count := int(0)
```

A `nil` slice behaves like an empty slice for `len`, `cap`, `range`, and `append`. Prefer `var users []User` over `users := []User{}`, and test emptiness with `len(users) == 0` rather than comparing against `nil`.

## Quick Reference

| Kind | Convention | Example |
|------|------------|---------|
| Short scope | 1–2 letters | `i`, `v`, `err`, `ok` |
| Receiver | Type initial, consistent | `func (s *Server)` |
| Boolean | Predicate | `isActive`, `hasNext`, `ok` |
| Slice | Plural noun | `users`, `orders` |
| Map | `valueByKey` | `userByID` |
| Sentinel error | `Err`/`err` prefix | `ErrNotFound` |
| Error type | `Error` suffix | `ValidationError` |
| Unexported global | `_` prefix | `_defaultPort` |
| Initialism | All one case | `userID`, `apiURL` |
| Zero value | `var` | `var buf bytes.Buffer` |
| Real value | `:=` | `user := User{}` |
