---
name: interfaces
description: "Interface design in Go: accept interfaces and return structs, declare them in the consumer, keep them small, don't create one until you need it, and the typed-nil trap. The backbone of Go abstraction; use for any interface decision or to spot interface pollution."
phase: [design]
category: code-quality/patterns
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Interfaces

## Overview

Go interfaces are satisfied implicitly, which inverts the usual advice: the *consumer* declares what it needs, and the *producer* knows nothing about it. This one fact drives every rule below.

## Accept Interfaces, Return Structs

Take an interface when you need only a behavior. Return a concrete type so callers get the full API and can adapt it themselves.

```go
// ❌ Bad - Returns an interface, so the caller loses access to everything
// else on the type, and cannot extend it.
func NewStore(cfg Config) StoreInterface

// ✅ Good - Accepts what it needs, returns what it built
func NewStore(cfg Config) *Store

func Save(w io.Writer, s *Store) error  // any writer will do
```

Returning an interface prematurely locks callers out of methods you haven't thought to expose, and forces you to grow the interface every time someone needs one more thing.

## Define Interfaces Where They Are Used

The consumer owns the interface. This keeps it minimal — it contains exactly the methods that one caller needs — and means the producing package has no dependency on it at all.

```go
// ❌ Bad - The producer defines a big interface nobody needs in full,
// and every consumer is coupled to all 8 methods.
package store

type Store interface {
    Get(context.Context, string) (*User, error)
    Put(context.Context, *User) error
    Delete(context.Context, string) error
    List(context.Context) ([]*User, error)
    Count(context.Context) (int, error)
    // ... 3 more
}

type PostgresStore struct{}

// ✅ Good - The consumer declares the one method it actually calls
package notify

// userGetter is the subset of the store this package needs.
type userGetter interface {
    Get(ctx context.Context, id string) (*user.User, error)
}

type Notifier struct {
    users userGetter
}

func New(users userGetter) *Notifier {
    return &Notifier{users: users}
}
```

Now `notify` can be tested with a four-line fake, and `store` doesn't know `notify` exists.

## Keep Interfaces Small

> The bigger the interface, the weaker the abstraction. — Rob Pike

The standard library's most-used interfaces have one method: `io.Reader`, `io.Writer`, `fmt.Stringer`, `error`. A one-method interface is trivially satisfiable, trivially fakeable, and composes.

```go
// ❌ Bad - A "God interface". Every implementer must provide all of it,
// including the parts they have no business implementing.
type Service interface {
    CreateUser(context.Context, *User) error
    DeleteUser(context.Context, string) error
    SendEmail(context.Context, string, string) error
    GenerateReport(context.Context) ([]byte, error)
    Migrate(context.Context) error
}

// ✅ Good - Small, focused, composable
type UserCreator interface {
    CreateUser(ctx context.Context, u *User) error
}

type Mailer interface {
    Send(ctx context.Context, to, body string) error
}

// Compose when you need more than one
type UserService interface {
    UserCreator
    Mailer
}
```

## Don't Create an Interface Until You Need One

An interface with exactly one implementation is indirection that costs a jump and buys nothing. Write the concrete type. Extract an interface when a *second* implementation appears, or when a consumer genuinely needs to fake it.

```go
// ❌ Bad - Speculative. One implementation, one caller, and an extra file.
type UserRepository interface {
    Get(ctx context.Context, id string) (*User, error)
}

type postgresUserRepository struct{ db *sql.DB }

func NewUserRepository(db *sql.DB) UserRepository {
    return &postgresUserRepository{db: db}
}

// ✅ Good - Just the type. Add the interface when something needs it.
type UserRepository struct{ db *sql.DB }

func NewUserRepository(db *sql.DB) *UserRepository {
    return &UserRepository{db: db}
}
```

"But I need it for mocking" is worth interrogating: define the tiny interface *in the test's package* (see above), and the production code stays concrete.

## Verify Compliance at Compile Time

When a type is meant to satisfy an interface, assert it. Otherwise you find out at the call site, or worse, at runtime through an `any`.

```go
// ✅ Good - Zero cost; fails the build the moment a method signature drifts
var _ http.Handler = (*Server)(nil)
var _ io.ReadWriteCloser = (*Conn)(nil)

type Server struct{}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {}
```

The `(*Server)(nil)` form is a typed nil pointer — no allocation, purely a compile-time check. Use the value form for value receivers:

```go
var _ fmt.Stringer = Status(0)  // Status has a value receiver
```

## Pass Interfaces by Value, Not by Pointer

An interface value is already a two-word (type, value) pair. A pointer to one is almost always a mistake.

```go
// ❌ Bad - A pointer to an interface. Now you have to dereference to call
// a method, and nil-ness has two different meanings.
func process(r *io.Reader) error {
    data, err := (*r).Read(buf)  // awkward, and pointless
}

// ✅ Good
func process(r io.Reader) error {
    data, err := r.Read(buf)
}
```

If a method must mutate the underlying value, the *implementation* uses a pointer receiver — the interface itself is still passed by value.

## Pointer vs Value Receivers and Interface Satisfaction

This trips up nearly everyone once.

```go
type Counter struct{ n int }

func (c *Counter) Inc()        { c.n++ }        // pointer receiver
func (c Counter) String() string { return "..." } // value receiver

// The method set of Counter  contains: String
// The method set of *Counter contains: String, Inc

type Incrementer interface{ Inc() }

var _ Incrementer = &Counter{}  // ✅ compiles: *Counter has Inc
var _ Incrementer = Counter{}   // ❌ does NOT compile: Counter lacks Inc
```

**A pointer type satisfies interfaces requiring value receivers, but not vice versa.** When in doubt, use pointer receivers consistently and pass pointers. See [receivers-and-pointers.md](receivers-and-pointers.md).

## The Typed-Nil Trap

An interface holding a nil *pointer* is not a nil *interface*. This bites hardest with `error`, but it applies to every interface.

```go
type Store interface{ Get(string) string }

type memStore struct{}

func (m *memStore) Get(string) string { return "" }

// ❌ Bad
func New(enabled bool) Store {
    var s *memStore       // nil pointer
    if enabled {
        s = &memStore{}
    }
    return s              // returns (*memStore)(nil) — NOT nil!
}

st := New(false)
if st == nil {
    // NEVER TRUE. st has a type (*memStore) and a nil value.
    // An interface is nil only when BOTH are nil.
}
st.Get("k")  // panics
```

```go
// ✅ Good - Return an untyped nil literal
func New(enabled bool) Store {
    if !enabled {
        return nil
    }
    return &memStore{}
}
```

Never declare a concrete pointer and return it as an interface. See [error-types.md](../errors/error-types.md).

## Naming

Single-method interfaces take the method name plus `-er`. Multi-method interfaces are named for the role they fill.

```go
// ✅ Good
type Reader interface{ Read([]byte) (int, error) }
type Validator interface{ Validate() error }
type ResponseWriter interface{ ... }  // a role, not an -er

// ❌ Bad - Imported from other languages
type IUserService interface{}
type UserServiceInterface interface{}
type UserServiceImpl struct{}
```

The interface gets the clean name; the implementation gets the specific one:

```go
// ✅ Good
type UserStore interface{ ... }

type postgresUserStore struct{}
type memoryUserStore struct{}
```

## `any` Is Not an Interface Design

`any` (`interface{}`) means "I have given up on types." Reach for generics or a concrete type first.

```go
// ❌ Bad - No type safety, and every caller must type-assert
func Process(items []any) []any

// ✅ Good - Generics preserve the type
func Process[T any](items []T) []T

// ✅ Good - A constrained type parameter
func Sum[T int | int64 | float64](nums []T) T {
    var total T
    for _, n := range nums {
        total += n
    }
    return total
}
```

`any` remains correct where the type genuinely isn't known — `fmt.Println`, a plugin registry, `json.RawMessage` you never inspect.

Decoding is **not** one of those places, and the distinction is sharp:

```go
// ✅ Good - Unmarshal INTO a defined type. The compiler checks every field.
var cfg Config
json.Unmarshal(b, &cfg)

// ❌ Bad - Unmarshal into a map, then index it with hardcoded keys.
// Every one of these is an unchecked, silent-failure path.
var m map[string]any
json.Unmarshal(b, &m)
name, _ := m["user"].(map[string]any)["name"].(string)
```

Weak types are permitted *at* the boundary and only *momentarily* — they must land in a defined type immediately. See [typed-boundaries.md](typed-boundaries.md).

## Checklist

- [ ] Functions accept interfaces and return concrete types
- [ ] Interfaces are declared in the consuming package, not the producing one
- [ ] Interfaces have as few methods as the consumer actually calls
- [ ] No interface exists with a single implementation and no fake
- [ ] Compile-time assertions (`var _ I = (*T)(nil)`) guard intended conformance
- [ ] Interfaces are passed by value, never by pointer
- [ ] No function returns a concrete pointer type as an interface (typed-nil)
- [ ] Names are `-er` or role-based; no `I` prefix or `Impl` suffix
- [ ] `any` is used only at real boundaries; generics elsewhere

## Related

- [receivers-and-pointers.md](receivers-and-pointers.md) — method sets
- [embedding.md](embedding.md) — composing interfaces and structs
- [test-doubles.md](../testing/test-doubles.md) — faking small interfaces
