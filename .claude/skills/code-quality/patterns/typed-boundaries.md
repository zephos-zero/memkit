---
name: typed-boundaries
description: "Weakly-typed external data (map[string]any, JSON, env vars, RawBytes) must land in a defined type at the boundary and never be processed as a map. Use whenever data crosses into your program from outside. Hardcoded map keys are unchecked, silent-failure paths."
phase: [design, implement]
category: code-quality/patterns
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Typed Boundaries

## Overview

Data arrives from the outside world weakly typed — a `[]byte` of JSON, a `map[string]any`, a row of `sql.RawBytes`, an environment variable, a protobuf `Struct`. That is unavoidable. What is avoidable, and is the rule here:

**Weak types are permitted *at* the boundary and only *momentarily*. Data must land in a defined type immediately, then be adapted into the domain type. Processing data while it is still a `map[string]any` is the banned act.**

Every hardcoded string key you index is a field the compiler cannot check, the linter cannot see, and the test suite will not cover.

## The Pipeline

```
raw bytes / map[string]any  →  a defined DTO  →  adapter  →  domain type
   (boundary — momentary)      (compiler sees it)  (validates)   (what your code uses)
```

Three stages. No shortcuts, and in particular no code that operates on stage one.

## Never Index a Map with a Hardcoded Key

This is the anti-pattern the whole file exists to prevent.

```go
// ❌ Bad - Every line here is an untyped, unchecked, silent-failure path.
var m map[string]any
if err := json.Unmarshal(b, &m); err != nil {
    return err
}

user, ok := m["user"].(map[string]any)
if !ok {
    return errors.New("bad user")
}
name, _ := user["name"].(string)        // typo "nmae" → "" and no error, ever
age, _ := user["age"].(float64)         // JSON numbers are float64. Surprise.
id := int(user["id"].(float64))         // panics the moment id is absent or a string
tags := user["tags"].([]any)            // now every element needs its own assertion
```

Count the failure modes: a renamed upstream field silently yields the zero value; a type change panics in production; `age` is secretly a `float64` because that is what `encoding/json` does with every number; and none of it is visible to `go vet`, `staticcheck`, or a reviewer skimming the diff.

```go
// ✅ Good - Define the shape. The compiler and go vet now work for you.
type userDTO struct {
    ID   int64    `json:"id"`
    Name string   `json:"name"`
    Age  int      `json:"age"`
    Tags []string `json:"tags"`
}

type payloadDTO struct {
    User userDTO `json:"user"`
}

var p payloadDTO
if err := json.Unmarshal(b, &p); err != nil {
    return fmt.Errorf("decode payload: %w", err)
}
```

`json.Unmarshal` into a struct gives you type conversion, a real error on malformed input, and `go vet`'s `structtag` analyzer checking your tags. Into a map, it gives you none of those things.

## "There Is No Type for This Shape"

That is a reason to **write the type**, not a reason to reach for the map. Defining a struct costs six lines and buys you every check in the toolchain.

```go
// ❌ Bad - "It's just a config blob, I'll read the keys I need."
cfg := map[string]any{}
yaml.Unmarshal(b, &cfg)
addr, _ := cfg["listen_addr"].(string)
timeout, _ := cfg["timeout_seconds"].(int)   // silently 0 if the YAML said "30s"

// ✅ Good - The type IS the schema, and it is checked
type configDTO struct {
    ListenAddr     string `yaml:"listen_addr"`
    TimeoutSeconds int    `yaml:"timeout_seconds"`
}
```

## Adapt the DTO Into a Domain Type

The DTO mirrors the *wire format*. Your domain type models *your* invariants. Keeping them separate is what stops an upstream rename from rippling through your business logic.

```go
// The wire shape. Fields are optional, loose, and not yours to control.
type userDTO struct {
    ID    int64  `json:"id"`
    Name  string `json:"name"`
    Email string `json:"email"`
    Age   int    `json:"age"`
}

// The domain shape. Fields are validated, and this is what your code uses.
type User struct {
    ID    UserID
    Name  string
    Email Email
    Age   int
}

// toUser adapts the wire DTO into a validated domain User.
// Validation lives here, where the error can name the field.
func (d userDTO) toUser() (User, error) {
    if d.ID <= 0 {
        return User{}, fmt.Errorf("id must be positive, got %d", d.ID)
    }
    if d.Name == "" {
        return User{}, errors.New("name is required")
    }
    email, err := ParseEmail(d.Email)
    if err != nil {
        return User{}, fmt.Errorf("email: %w", err)
    }
    if d.Age < 0 || d.Age > 150 {
        return User{}, fmt.Errorf("age out of range: %d", d.Age)
    }

    return User{
        ID:    UserID(d.ID),
        Name:  d.Name,
        Email: email,
        Age:   d.Age,
    }, nil
}
```

Now the boundary is one function wide:

```go
func Decode(b []byte) (User, error) {
    var d userDTO
    if err := json.Unmarshal(b, &d); err != nil {
        return User{}, fmt.Errorf("decode user: %w", err)
    }
    return d.toUser()
}
```

Past this line, nothing in your codebase has ever seen a `map[string]any`, and every field it touches is one the compiler checked.

Validation belongs in the adapter — not scattered at the call sites — because that is the one place that still knows which *wire field* a bad value came from, and can say so in the error.

## The Legitimate Exceptions

Stated narrowly, so the rule survives contact with reality.

### 1. Passthrough You Never Inspect

If you are proxying, storing, or forwarding bytes without looking inside them, do not decode them at all.

```go
// ✅ Good - We never read it, so we never decode it
type Event struct {
    ID      string          `json:"id"`
    Type    string          `json:"type"`
    Payload json.RawMessage `json:"payload"`   // opaque; forwarded as-is
}
```

`json.RawMessage` is the right tool for "I will decode this later, or never." It is *not* an excuse to decode into a map later.

### 2. Deferred Decoding of a Discriminated Union

Decode the tag first, then the body into the type the tag names.

```go
// ✅ Good - Two-stage decode, and stage two is strongly typed
type envelope struct {
    Type    string          `json:"type"`
    Payload json.RawMessage `json:"payload"`
}

func decodeEvent(b []byte) (Event, error) {
    var env envelope
    if err := json.Unmarshal(b, &env); err != nil {
        return nil, fmt.Errorf("decode envelope: %w", err)
    }

    switch env.Type {
    case "order.created":
        var d orderCreatedDTO                       // ← a real type
        if err := json.Unmarshal(env.Payload, &d); err != nil {
            return nil, fmt.Errorf("decode order.created: %w", err)
        }
        return d.toEvent()
    case "user.deleted":
        var d userDeletedDTO
        ...
    default:
        return nil, fmt.Errorf("unknown event type %q", env.Type)
    }
}
```

### 3. Genuinely Schemaless Data

Some payloads really are open-ended — user-defined metadata, a labels map, an arbitrary JSON column. Two rules still apply.

**Constrain the value type if you can.** Most "schemaless" maps are not:

```go
// ❌ Weaker than it needs to be
Metadata map[string]any `json:"metadata"`

// ✅ If the values are all strings, say so. Now there are no assertions at all.
Metadata map[string]string `json:"metadata"`
```

**If it must be `any`, wrap it in a type with typed accessors.** No naked assertions at a call site, ever.

```go
// ✅ Good - The map is contained, and every read is checked and reports a real error
type Metadata map[string]any

func (m Metadata) String(key string) (string, error) {
    v, ok := m[key]
    if !ok {
        return "", fmt.Errorf("metadata: key %q not found", key)
    }
    s, ok := v.(string)
    if !ok {
        return "", fmt.Errorf("metadata: key %q is %T, want string", key, v)
    }
    return s, nil
}

func (m Metadata) Int(key string) (int, error) {
    v, ok := m[key]
    if !ok {
        return 0, fmt.Errorf("metadata: key %q not found", key)
    }
    // encoding/json decodes every number as float64.
    f, ok := v.(float64)
    if !ok {
        return 0, fmt.Errorf("metadata: key %q is %T, want number", key, v)
    }
    return int(f), nil
}
```

The difference from the banned pattern is not cosmetic: assertions are **comma-ok** (never a panic), failures produce an error that **names the key and the actual type**, and the accessors are **testable in one place** rather than replicated at forty call sites.

## Other Weak Boundaries

The rule is not about JSON. It is about every ingress where the type system is not yet helping you.

| Boundary | Weak form | Land it in |
|----------|-----------|------------|
| JSON / YAML / TOML | `[]byte`, `map[string]any` | A DTO struct with tags |
| Environment | `os.Getenv` → `string` | A `Config` struct, parsed once at startup |
| CLI flags | `string`, `int` | A `Config` struct |
| SQL rows | `sql.RawBytes`, `any` | A row struct, then `Scan` into typed fields |
| HTTP query / form | `url.Values` (`map[string][]string`) | A request DTO, parsed and validated |
| protobuf `Struct` | `structpb.Struct` | A generated message, or a DTO |
| Cache / queue payloads | `[]byte` | A DTO, then adapt |

Parse **once**, at the edge, into a type. Never re-parse a string deep in the call stack, and never pass a `map[string]any` down as a parameter — the moment it crosses a function boundary, the rule has already been broken.

```go
// ❌ Bad - The weak type has escaped the boundary and is now infrastructure
func processOrder(ctx context.Context, data map[string]any) error

// ✅ Good
func processOrder(ctx context.Context, o Order) error
```

## Struct Tags Are Mandatory

Without a tag, the wire format silently tracks your Go field names, so an innocuous rename becomes a breaking API change.

```go
// ❌ Bad - Renaming FirstName silently changes the wire contract
type userDTO struct {
    FirstName string
}

// ✅ Good - The contract is explicit and stable
type userDTO struct {
    FirstName string `json:"first_name"`
    Internal  string `json:"-"`
    Nickname  string `json:"nickname,omitempty"`
}
```

`go vet`'s `structtag` analyzer catches malformed tags — and note that a stray space (`json: "name"`) makes the tag silently inert. See [go-vet.md](../linting/go-vet.md).

## Decode Strictly

By default, `encoding/json` silently ignores unknown fields. That means an upstream rename looks exactly like success.

```go
// ✅ Good - Fail loudly when the wire format has drifted
dec := json.NewDecoder(r)
dec.DisallowUnknownFields()

var d userDTO
if err := dec.Decode(&d); err != nil {
    return fmt.Errorf("decode user: %w", err)
}
```

Use this on anything you control both ends of (internal APIs, config files). For a public API you must stay forward-compatible with, leave it off deliberately — and say so in a comment.

Distinguish "absent" from "zero" with a pointer or a `sql.Null*`-style type when the difference matters:

```go
type patchDTO struct {
    Name  *string `json:"name"`   // nil = not supplied; "" = explicitly cleared
    Email *string `json:"email"`
}
```

## Checklist

- [ ] No `map[string]any` is indexed with a hardcoded string key
- [ ] Every decode target is a **defined type**, not a map
- [ ] A missing type is *written*, not worked around with a map
- [ ] DTOs mirror the wire format; domain types model invariants; an adapter connects them
- [ ] Validation lives in the adapter, where errors can name the wire field
- [ ] No `map[string]any` is passed as a function parameter
- [ ] Genuinely schemaless data is wrapped in a type with typed, comma-ok accessors
- [ ] Value types are constrained where possible (`map[string]string`, not `map[string]any`)
- [ ] `json.RawMessage` is used for passthrough and deferred decoding
- [ ] Every DTO field has an explicit struct tag
- [ ] `DisallowUnknownFields` is on wherever forward-compatibility isn't required
- [ ] Optional-vs-zero is modeled with a pointer where the difference matters

## Related

- [interfaces.md](interfaces.md) — `any` in signatures, and why generics beat it
- [struct-initialization.md](struct-initialization.md) — constructing the types you land in
- [error-types.md](../errors/error-types.md) — the typed-nil trap, which bites hardest on `any`
- [naming-conventions.md](../naming/naming-conventions.md) — struct tags
- [go-vet.md](../linting/go-vet.md) — the `structtag` and `unmarshal` analyzers
