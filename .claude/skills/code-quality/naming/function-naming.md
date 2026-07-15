---
name: function-naming
description: "Function and method naming read together with the package qualifier (http.Get, not http.GetHTTP): verbs act, nouns return, avoid Get on plain accessors. Use when naming exported functions or spotting stutter and redundant prefixes."
phase: [design, implement]
category: code-quality/naming
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Function Naming

## Overview

A Go function name is always read together with its package qualifier. `http.Get`, `json.Marshal`, and `time.Since` are the model: the package supplies the domain, and the function supplies the action. Name functions for what the caller sees, not for what the implementation does.

## Core Principles

### 1. MixedCaps, Never Underscores

```go
// ❌ Bad
func process_order(o Order) error
func PROCESS_ORDER(o Order) error

// ✅ Good
func processOrder(o Order) error   // unexported
func ProcessOrder(o Order) error   // exported
```

The one place underscores are acceptable is test function names, where they group related cases: `TestServer_Start_AlreadyRunning`.

### 2. Don't Repeat the Package Name

The caller already typed the package. Repeating it stutters at every call site.

```go
// ❌ Bad - Caller writes: order.ValidateOrder(o), order.NewOrderService()
package order

func ValidateOrder(o Order) error
func NewOrderService() *OrderService

// ✅ Good - Caller writes: order.Validate(o), order.NewService()
package order

func Validate(o Order) error
func NewService() *Service
```

### 3. Don't Repeat the Receiver

The receiver's type is already visible in the method's name at the call site.

```go
// ❌ Bad - Caller writes: user.GetUserName(), user.SetUserEmail(...)
func (u *User) GetUserName() string
func (u *User) SetUserEmail(e string)

// ✅ Good - Caller writes: user.Name(), user.SetEmail(...)
func (u *User) Name() string
func (u *User) SetEmail(e string)
```

### 4. Nouns Return, Verbs Act

A function that computes and returns a value is named for **what it returns**. A function that performs work is named for **what it does**.

```go
// ✅ Good - Noun-like: names the result
func (u *User) Name() string
func (o *Order) Total() Money
func Config() *Settings

// ✅ Good - Verb-like: names the action
func (s *Server) Start() error
func (c *Cache) Evict(key string)
func Migrate(ctx context.Context, db *sql.DB) error
```

### 5. Avoid the `Get` Prefix

Go getters drop `Get`. Reserve `Get` for operations that genuinely fetch from somewhere — an HTTP request, a cache with a miss path, a remote store.

```go
// ❌ Bad - Go getters don't say Get
func (u *User) GetName() string
func (c *Config) GetTimeout() time.Duration

// ✅ Good - The noun is the name
func (u *User) Name() string
func (c *Config) Timeout() time.Duration

// ✅ Good - Get is right here: it really does go fetch something
func (c *Client) Get(ctx context.Context, url string) (*Response, error)
func (s *Store) Get(ctx context.Context, key string) ([]byte, error)
```

Setters, by contrast, do keep their `Set` prefix: `SetName`, `SetTimeout`.

## Common Verb Patterns

| Prefix | Meaning | Example |
|--------|---------|---------|
| `New` | Construct a value | `New`, `NewClient` |
| `Must` | Construct or panic | `regexp.MustCompile` |
| `Parse` | Text → structured value | `ParseDuration` |
| `Format` | Structured value → text | `FormatInt` |
| `Marshal` | Value → bytes | `json.Marshal` |
| `Unmarshal` | Bytes → value | `json.Unmarshal` |
| `Is` / `Has` / `Can` | Predicate, returns bool | `errors.Is`, `HasPrefix` |
| `Set` | Mutate a field | `SetDeadline` |
| `With` | Return a copy plus a change | `context.WithTimeout` |
| `To` | Convert | `ToUpper` |
| `Find` / `Lookup` | Search, may not find | `LookupHost` |
| `Add` / `Remove` | Mutate a collection | `Add`, `Remove` |
| `Close` / `Stop` / `Shutdown` | Release resources | `Close` |

### Constructors

`New` alone is correct when the package produces one obvious type. Add the type name only when a package builds several.

```go
// ✅ Good - Package builds one thing: cache.New()
package cache

func New(size int) *Cache

// ✅ Good - Package builds several: storage.NewReader(), storage.NewWriter()
package storage

func NewReader(r io.Reader) *Reader
func NewWriter(w io.Writer) *Writer
```

### The `Must` Convention

`Must*` functions panic instead of returning an error. They are only appropriate for package-level initialization, where a failure is a programmer error that should abort startup.

```go
// ✅ Good - Compiled once at init; a bad pattern is a bug, not a runtime condition
var emailRE = regexp.MustCompile(`^[^@]+@[^@]+$`)

func MustCompile(pattern string) *Regexp {
    re, err := Compile(pattern)
    if err != nil {
        panic(err)
    }
    return re
}

// ❌ Bad - Never route request-scoped input through a Must function
func handle(r *http.Request) {
    re := regexp.MustCompile(r.FormValue("pattern")) // user input can panic the server
}
```

### Type-Specific Variants

When a family of functions differs only by the type involved, append the type name.

```go
// ✅ Good - The standard library's own pattern
func ParseInt(s string, base, bitSize int) (int64, error)
func ParseFloat(s string, bitSize int) (float64, error)
func ParseBool(s string) (bool, error)
```

### Printf-Style Functions End in `f`

If a function takes a format string and variadic args, its name must end in `f`. This is what lets `go vet` check your format strings.

```go
// ✅ Good
func (l *Logger) Infof(format string, args ...any)
func Wrapf(err error, format string, args ...any) error

// ❌ Bad - vet cannot tell this is a printf wrapper, so bad verbs go unchecked
func (l *Logger) Info(format string, args ...any)
```

Declare format strings as constants outside the call so `vet` can analyze them:

```go
// ✅ Good - vet checks this
const msg = "failed to connect to %s after %d attempts"
log.Printf(msg, addr, attempts)

// ❌ Bad - A non-constant format string is invisible to vet
log.Printf(fmt.Sprintf("failed to connect to %s", addr))
```

## Function Naming in Context

### Interface Method Names

Single-method interfaces are named for the method plus `-er`.

```go
// ✅ Good - The standard library's convention
type Reader interface {
    Read(p []byte) (n int, err error)
}

type Stringer interface {
    String() string
}

type Validator interface {
    Validate() error
}
```

Do not invent awkward `-er` names for multi-method interfaces; name those for the role they play instead (`http.ResponseWriter`, `sort.Interface`).

### Test Function Names

Test names use `Test<Unit>_<Scenario>`. Underscores are allowed here specifically because they group cases.

```go
// ✅ Good
func TestServer_Start(t *testing.T)
func TestServer_Start_AlreadyRunning(t *testing.T)
func TestParseDuration_InvalidUnit(t *testing.T)

// ✅ Good - Runnable examples double as documentation
func ExampleParseDuration()
func ExampleClient_Get()
```

See [table-driven-tests.md](../testing/table-driven-tests.md) for how subtests carry the scenario instead.

### Options and Functional Config

```go
// ✅ Good - Option constructors read as prose at the call site
// server.New(addr, server.WithTimeout(5*time.Second), server.WithTLS(cert))
func WithTimeout(d time.Duration) Option
func WithTLS(c *tls.Config) Option
```

See [functional-options.md](../patterns/functional-options.md).

## Anti-Patterns to Avoid

### Naked Boolean Parameters

A bare `true` at a call site tells the reader nothing. Use a named type, or at minimum a comment.

```go
// ❌ Bad - What does true mean here?
printInfo("page", true, true)

// ✅ Acceptable - C-style comments name the arguments
printInfo("page", true /* isOwner */, true /* isPublic */)

// ✅ Best - A type makes the call site self-explanatory
type Visibility int

const (
    Private Visibility = iota
    Public
)

func printInfo(name string, owner Ownership, v Visibility)

printInfo("page", Owner, Public)
```

### Vague Names

```go
// ❌ Bad - Says nothing
func process(o Order) error
func handle(x any) error
func doWork() error
func manage(u User) error

// ✅ Good - Says what happens
func submitOrder(o Order) error
func decodePayload(b []byte) (*Event, error)
func reconcileInventory(ctx context.Context) error
func suspendUser(u User, reason string) error
```

### Inconsistent Vocabulary

Pick one verb per concept and hold it across the package.

```go
// ❌ Bad - Four words for one idea
func fetchUser(id string) (*User, error)
func getOrder(id string) (*Order, error)
func retrieveProduct(id string) (*Product, error)
func loadCustomer(id string) (*Customer, error)

// ✅ Good - One word, or distinct words with genuinely distinct meanings
func fetchUser(id string) (*User, error)   // network round-trip
func cachedUser(id string) (*User, bool)   // local, may miss
```

## Summary Table

| Rule | ❌ Bad | ✅ Good |
|------|--------|---------|
| No package stutter | `order.ValidateOrder()` | `order.Validate()` |
| No receiver stutter | `u.GetUserName()` | `u.Name()` |
| No `Get` on getters | `cfg.GetTimeout()` | `cfg.Timeout()` |
| Nouns return | `o.CalculateTotal()` | `o.Total()` |
| Verbs act | `s.Server()` | `s.Start()` |
| MixedCaps | `process_order()` | `processOrder()` |
| Printf ends in `f` | `Info(format, args...)` | `Infof(format, args...)` |
| Initialisms | `parseUrl()` | `parseURL()` |
| No naked bools | `print("p", true)` | `print("p", Public)` |
