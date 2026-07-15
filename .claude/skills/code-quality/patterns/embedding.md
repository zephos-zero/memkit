---
name: embedding
description: "Struct/interface embedding: it is delegation, not inheritance (no polymorphism), and it silently widens your public API and changes zero-value and copy semantics. Use sparingly and deliberately; prefer composition. Read before embedding anything with a mutex or an exported surface."
phase: [design]
category: code-quality/patterns
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Embedding

## Overview

Embedding promotes the embedded type's methods and fields into the outer type's API. It looks like inheritance and is not: there is no polymorphism, no virtual dispatch, and no `super`. It's a syntactic convenience for delegation — and because it silently expands your public surface, it should be the exception rather than the reflex.

## Embed Only for a Tangible Benefit

The bar: embedding must save meaningful delegation boilerplate *and* the promoted methods must genuinely belong on the outer type.

```go
// ❌ Bad - Embedding to reuse two methods, and now Server exposes
// every method sync.Mutex has, forever.
type Server struct {
    sync.Mutex
    conns map[string]*Conn
}

srv.Lock()  // callers can do this. Your locking is now public API.

// ✅ Good - A named field. The mutex is an implementation detail.
type Server struct {
    mu    sync.Mutex
    conns map[string]*Conn
}
```

**Never embed a mutex.** It is the single most common misuse, and it hands callers control of your synchronization. See [synchronization.md](../concurrency/synchronization.md).

## Embedding Leaks Internals

Everything the embedded type exports becomes part of *your* API — including methods you didn't think about and methods added in a future version of a dependency.

```go
// ❌ Bad - You wanted Read(). You also got Write(), Close(), Seek(),
// Truncate(), Sync(), Chmod(), and everything else *os.File has.
type Config struct {
    *os.File
}

cfg.Truncate(0)  // ...why is this here?

// ✅ Good - Expose only what you mean to
type Config struct {
    f *os.File
}

func (c *Config) Read(p []byte) (int, error) { return c.f.Read(p) }
```

This gets worse across module boundaries: if you embed a third-party type and they add a method in a minor release, your API silently grows a method you've never seen.

## Embedding Changes Zero-Value Semantics

An embedded *pointer* makes the outer type's zero value dangerous.

```go
// ❌ Bad - The zero value of Client now panics on any promoted method call
type Client struct {
    *http.Client   // nil in the zero value
}

var c Client
c.Do(req)  // panic: nil pointer dereference

// ✅ Good - A value field keeps the zero value usable, or a named field
// makes the requirement explicit
type Client struct {
    http http.Client
}
```

If you must embed a pointer, the type now *requires* a constructor, and you've lost the zero-value property.

## Embedding Changes Copy Semantics

Embedding a type that must not be copied makes the outer type uncopyable — often without anyone noticing until `go vet` complains, or worse, until a lock silently fails.

```go
// ❌ Bad - Job is now uncopyable, and nothing in its name says so
type Job struct {
    sync.WaitGroup
    Name string
}

j := Job{Name: "build"}
j2 := j  // copies the WaitGroup. go vet: "assignment copies lock value"
```

## Placement and Grouping

Embedded fields go at the **top** of the struct, separated from regular fields by a blank line.

```go
// ❌ Bad - Buried; the reader has to hunt for the promoted API
type Handler struct {
    logger *slog.Logger
    http.Handler
    timeout time.Duration
}

// ✅ Good - The embedded type is the first thing you see
type Handler struct {
    http.Handler

    logger  *slog.Logger
    timeout time.Duration
}
```

## Legitimate Uses

### Interface Embedding — Composing Contracts

This is embedding at its best. The standard library is built on it.

```go
// ✅ Good - Compose small interfaces into larger ones
type Reader interface {
    Read(p []byte) (n int, err error)
}

type Writer interface {
    Write(p []byte) (n int, err error)
}

type ReadWriter interface {
    Reader
    Writer
}

type ReadWriteCloser interface {
    Reader
    Writer
    Closer
}
```

### Embedding an Interface to Partially Implement It

Embed the interface in your struct, implement the methods you care about, and let the rest panic if called. This is invaluable for test doubles and decorators over wide interfaces.

```go
// ✅ Good - Implement 1 of the interface's 12 methods; the rest are
// inherited as nil and will panic loudly if the test ever touches them.
type fakeStore struct {
    store.Store  // embedded interface, left nil

    getFn func(context.Context, string) (*User, error)
}

func (f *fakeStore) Get(ctx context.Context, id string) (*User, error) {
    return f.getFn(ctx, id)
}

// Now fakeStore satisfies store.Store, and you only wrote what you need.
```

A panic here is a *feature*: it tells you the code under test called something you didn't expect.

### Decorating a Type

```go
// ✅ Good - Wrap an http.ResponseWriter to capture the status code.
// Embedding gives you Header() and Write() for free; you override WriteHeader.
type statusRecorder struct {
    http.ResponseWriter

    status int
}

func (r *statusRecorder) WriteHeader(code int) {
    r.status = code
    r.ResponseWriter.WriteHeader(code)  // explicit call to the embedded method
}
```

Note `r.ResponseWriter.WriteHeader(code)` — this is how you reach the "overridden" method. There is no `super`; you name the embedded field.

## There Is No Polymorphism

The most important thing to understand: an embedded type's method **cannot** call the outer type's override. Method dispatch is static.

```go
type Base struct{}

func (b *Base) Name() string  { return "base" }
func (b *Base) Greet() string { return "hello, " + b.Name() }

type Derived struct {
    *Base
}

func (d *Derived) Name() string { return "derived" }

d := &Derived{Base: &Base{}}
fmt.Println(d.Name())   // "derived"  ← the outer method
fmt.Println(d.Greet())  // "hello, base"  ← NOT "hello, derived"
```

`Greet` is `Base`'s method. Inside it, `b` is a `*Base` and knows nothing about `Derived`. If you came from a language with virtual methods, this is the trap.

The fix is an interface — the actual Go way to get polymorphism:

```go
// ✅ Good
type Namer interface {
    Name() string
}

func Greet(n Namer) string {
    return "hello, " + n.Name()
}

fmt.Println(Greet(d))  // "hello, derived"
```

## Ambiguity

Embedding two types with the same method makes the call ambiguous. Go won't guess — it's a compile error at the *call site*, not at the declaration.

```go
type A struct{}
func (A) Do() {}

type B struct{}
func (B) Do() {}

type C struct {
    A
    B
}

var c C
c.Do()    // ❌ compile error: ambiguous selector c.Do
c.A.Do()  // ✅ explicit
```

A method defined directly on the outer type always wins over any promoted one — that's how the decorator pattern above works.

## Prefer Composition

The default should be a named field and explicit delegation. It's a few more lines, and it keeps your API exactly the size you intended.

```go
// ✅ Good - Explicit. The API is precisely what you wrote.
type Server struct {
    router *mux.Router
    log    *slog.Logger
}

func (s *Server) Handle(path string, h http.Handler) {
    s.router.Handle(path, h)
}
```

Ask before embedding: *Do I want every one of this type's exported methods on mine, now and in every future version of it?* If not, use a field.

## Checklist

- [ ] No embedded `sync.Mutex`, `sync.RWMutex`, or `sync.WaitGroup`
- [ ] Embedding is justified by real delegation savings, not convenience
- [ ] The embedded type's full exported API is one you actually want
- [ ] No embedded pointer that breaks the zero value
- [ ] No embedded no-copy type that silently makes the outer type uncopyable
- [ ] Embedded fields are at the top, followed by a blank line
- [ ] No reliance on "overriding" — embedded methods can't see your overrides
- [ ] Interface embedding is preferred over struct embedding
- [ ] Composition with a named field is the default

## Related

- [interfaces.md](interfaces.md) — the real polymorphism mechanism
- [receivers-and-pointers.md](receivers-and-pointers.md) — method sets
- [synchronization.md](../concurrency/synchronization.md) — why not to embed a mutex
- [test-doubles.md](../testing/test-doubles.md) — embedding an interface in a fake
