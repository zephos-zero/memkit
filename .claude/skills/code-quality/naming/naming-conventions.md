---
name: naming-conventions
description: "The project-wide naming reference: MixedCaps only, visibility via first-letter case, initialisms, struct tags, constants and enums, file and import naming. Start here for any naming question; the variable/function/package files go deeper on each."
phase: [implement]
category: code-quality/naming
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Naming Conventions

## Overview

Go has exactly one case style — MixedCaps — and one visibility mechanism — the first letter. Everything else follows from those two facts. This document is the project-wide reference; see [variable-naming.md](variable-naming.md), [function-naming.md](function-naming.md), and [package-naming.md](package-naming.md) for depth.

## Case Styles

Go uses `MixedCaps` or `mixedCaps`. It never uses `snake_case` or `SCREAMING_SNAKE_CASE`, not even for constants.

| Identifier | Style | Example |
|------------|-------|---------|
| Exported anything | `MixedCaps` | `ServeHTTP`, `MaxRetries` |
| Unexported anything | `mixedCaps` | `serveHTTP`, `maxRetries` |
| Constants | Same as any other name | `MaxRetries`, not `MAX_RETRIES` |
| Package | `lowercase`, one word | `http`, `strconv` |
| File | `lower_snake_case.go` | `user_store.go` |
| Test file | `*_test.go` | `user_store_test.go` |
| Test function | `Test` + MixedCaps + `_` | `TestStore_Get_Missing` |

Constants deserve emphasis because the habit is so strong from other languages:

```go
// ❌ Bad - This is C, not Go
const MAX_RETRIES = 3
const default_timeout = 5 * time.Second

// ✅ Good - Constants are named like everything else
const MaxRetries = 3        // exported
const defaultTimeout = 5 * time.Second  // unexported
```

## Visibility Is Naming

Go has no `public`/`private` keywords. The case of the first letter *is* the access modifier.

```go
package store

type Client struct {  // exported: store.Client
    Addr    string    // exported field
    timeout time.Duration  // unexported field
}

func New() *Client        { ... }  // exported: store.New
func (c *Client) Get()    { ... }  // exported: c.Get
func (c *Client) dial()   { ... }  // unexported: internal only
```

Export deliberately. Every exported identifier is a promise to your callers, and unexporting one later is a breaking change. Start unexported; export when a caller genuinely needs it.

## Initialisms

Acronyms are treated as single words and keep a uniform case. This is the rule Go programmers most often get wrong.

```go
// ❌ Bad
var userId string
var apiUrl string
var jsonHttpApi string
func ServeHttp(...)
type OauthToken struct{}

// ✅ Good
var userID string
var apiURL string
var jsonHTTPAPI string
func ServeHTTP(...)
type OAuthToken struct{}
```

The rule: if the identifier is exported, the initialism is all-caps (`UserID`, `URLPath`). If the initialism lands at the *start* of an unexported name, it is all-lowercase (`userID`, but `urlPath` and `apiClient`).

| ❌ Wrong | ✅ Right | ❌ Wrong | ✅ Right |
|---------|---------|---------|---------|
| `Id` | `ID` | `Api` | `API` |
| `Url` | `URL` | `Http` | `HTTP` |
| `Uri` | `URI` | `Https` | `HTTPS` |
| `Json` | `JSON` | `Sql` | `SQL` |
| `Xml` | `XML` | `Db` | `DB` |
| `Ip` | `IP` | `Tcp` | `TCP` |
| `Ttl` | `TTL` | `Uuid` | `UUID` |
| `Rpc` | `RPC` | `Grpc` | `GRPC` |
| `Acl` | `ACL` | `Cpu` | `CPU` |

`golangci-lint`'s `revive` and `stylecheck` linters enforce this automatically.

## Struct and Interface Names

```go
// ✅ Good - Types are nouns
type Server struct{}
type OrderItem struct{}
type RetryPolicy struct{}

// ✅ Good - Single-method interfaces are verb + "er"
type Reader interface{ Read(p []byte) (int, error) }
type Closer interface{ Close() error }
type OrderValidator interface{ Validate(Order) error }

// ✅ Good - Multi-method interfaces name a role instead
type ResponseWriter interface {
    Header() Header
    Write([]byte) (int, error)
    WriteHeader(statusCode int)
}
```

Do not prefix interfaces with `I` or suffix implementations with `Impl` — both are imports from other languages.

```go
// ❌ Bad
type IUserService interface{}
type UserServiceImpl struct{}

// ✅ Good - The interface takes the clean name; the impl is specific
type UserService interface{}
type postgresUserService struct{}
```

## Struct Tags

Every struct that gets marshaled needs explicit field tags. Without them the wire format silently tracks your Go field names, so an innocuous rename becomes a breaking API change.

```go
// ❌ Bad - Wire format is accidentally coupled to Go field names
type User struct {
    ID        string
    FirstName string   // serializes as "FirstName"
    CreatedAt time.Time
}

// ✅ Good - The wire contract is explicit and stable
type User struct {
    ID        string    `json:"id"`
    FirstName string    `json:"first_name"`
    CreatedAt time.Time `json:"created_at"`
    Internal  string    `json:"-"`
    Nickname  string    `json:"nickname,omitempty"`
}
```

## Constants and Enums

Go has no enum type. The idiom is a defined type plus `iota`, which buys you type safety and a `String()` method.

```go
// ❌ Bad - Untyped strings; any string is accepted
const (
    StatusActive    = "active"
    StatusInactive  = "inactive"
)

func SetStatus(s string) // accepts "banana"

// ✅ Good - A defined type the compiler can check
type Status int

const (
    StatusUnknown Status = iota  // zero value is a usable "unset"
    StatusActive
    StatusInactive
    StatusSuspended
)

func (s Status) String() string {
    switch s {
    case StatusActive:
        return "active"
    case StatusInactive:
        return "inactive"
    case StatusSuspended:
        return "suspended"
    default:
        return "unknown"
    }
}

func SetStatus(s Status) // only accepts a Status
```

Start `iota` at zero when the zero value is a sensible default (`StatusUnknown`). Start at one when a zero value would be meaningless and you want to catch uninitialized use:

```go
type Weekday int

const (
    Sunday Weekday = iota + 1  // zero is not a valid Weekday
    Monday
    Tuesday
)
```

Use `go tool stringer` to generate `String()` rather than hand-maintaining the switch.

## File Naming

```
user.go              // the User type and its methods
user_store.go        // storage for User
user_store_test.go   // tests for user_store.go
export_test.go       // exposes internals to the external test package
doc.go               // package-level documentation only
```

Suffixes are meaningful to the toolchain:

| Suffix | Meaning |
|--------|---------|
| `_test.go` | Compiled only under `go test` |
| `_linux.go`, `_windows.go` | Build-constrained by OS |
| `_amd64.go`, `_arm64.go` | Build-constrained by architecture |

Avoid these suffixes unless you mean them — a file named `parser_test.go` will never ship in your binary, and a file named `cache_linux.go` will silently vanish on macOS.

## Import Naming

Group imports into exactly two blocks: standard library first, everything else second, separated by one blank line. `goimports` and `gci` do this for you.

```go
// ✅ Good
import (
    "context"
    "fmt"
    "net/http"

    "github.com/google/uuid"
    "go.uber.org/zap"

    "github.com/acme/billing/internal/store"
)
```

Alias an import only when the package name doesn't match the last path element, or when two imports collide.

```go
// ✅ Good - Package name differs from the path
import (
    pb "github.com/acme/api/gen/billing/v1"     // package is billingv1
    "gopkg.in/yaml.v2"                          // package is yaml; no alias needed
)

// ✅ Good - Genuine collision
import (
    v1 "github.com/acme/api/v1"
    v2 "github.com/acme/api/v2"
)

// ❌ Bad - Gratuitous alias; the package is already called "http"
import nethttp "net/http"
```

Never dot-import (`import . "fmt"`) outside of narrow test scenarios — it makes identifiers appear from nowhere.

## Environment Variables and Flags

These live outside Go's naming rules and follow their own platform conventions.

```go
// Env vars: SCREAMING_SNAKE_CASE
os.Getenv("DATABASE_URL")
os.Getenv("HTTP_LISTEN_ADDR")

// Flags: lowercase with dashes
flag.String("listen-addr", ":8080", "address to listen on")
flag.Duration("read-timeout", 5*time.Second, "HTTP read timeout")
```

Bind them to properly-named Go identifiers at the boundary:

```go
type Config struct {
    DatabaseURL    string        `env:"DATABASE_URL"`
    ListenAddr     string        `env:"HTTP_LISTEN_ADDR"`
    ReadTimeout    time.Duration `env:"HTTP_READ_TIMEOUT"`
}
```

## Project Configuration

Enforce these conventions mechanically rather than in review:

```yaml
# .golangci.yml
linters:
  enable:
    - revive        # initialisms, naming, exported-doc
    - stylecheck    # ST1003 naming, ST1016 receiver consistency
    - predeclared   # shadowing builtins
    - govet         # includes the shadow analyzer

linters-settings:
  stylecheck:
    checks: ["all"]
    initialisms:
      - ID
      - URL
      - API
      - HTTP
      - JSON
      - SQL
      - UUID
  revive:
    rules:
      - name: var-naming
      - name: receiver-naming
      - name: exported
```

See [golangci-lint.md](../linting/golangci-lint.md) for the complete configuration.

## Quick Reference

| Rule | Example |
|------|---------|
| MixedCaps everywhere | `MaxRetries`, not `MAX_RETRIES` |
| Case controls visibility | `Client` exported, `client` not |
| Initialisms uniform | `userID`, `ServeHTTP`, `apiURL` |
| No `I` prefix / `Impl` suffix | `UserService`, `postgresUserService` |
| Interfaces `-er` | `Reader`, `Validator` |
| Enums are typed + `iota` | `type Status int` |
| Struct tags always | `json:"first_name"` |
| Files `lower_snake_case.go` | `user_store.go` |
| Two import groups | stdlib, blank line, rest |
| No package stutter | `order.Validate`, not `order.ValidateOrder` |
