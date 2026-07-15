# Go Clean Code Reference

Condensed reference. Full guidance in [../practices/](../practices/) and [../patterns/](../patterns/).

## The Go Proverbs

- Clear is better than clever.
- Errors are values.
- Don't just check errors, handle them gracefully.
- A little copying is better than a little dependency.
- The bigger the interface, the weaker the abstraction.
- Make the zero value useful.
- `interface{}` says nothing.
- Don't communicate by sharing memory; share memory by communicating.
- Channels orchestrate; mutexes serialize.
- Documentation is for users.

## Naming

```go
// Scope determines length
for i, v := range values {}          // tiny scope, tiny name
var defaultRetryBackoff = 250 * time.Millisecond   // package scope, full name

// MixedCaps. Never SCREAMING_SNAKE, not even for constants.
const MaxRetries = 3        // not MAX_RETRIES

// Initialisms are one unit
userID, apiURL, ServeHTTP   // not userId, apiUrl, ServeHttp

// No stutter
order.Validate()            // not order.ValidateOrder()
u.Name()                    // not u.GetUserName()

// Nouns return, verbs act
func (o *Order) Total() Money    // noun
func (s *Server) Start() error   // verb

// Don't repeat the type
var user User               // not userStruct
var users []User            // not usersSlice

// Errors
var ErrNotFound = errors.New("not found")   // sentinel: Err prefix
type ValidationError struct{}               // type: Error suffix

// Unexported globals get _ (except errors)
var _defaultPort = 8080
var errNotFound = errors.New("not found")

// Printf-style ends in f — this is what lets go vet check it
func (l *Logger) Infof(format string, args ...any)
```

**Packages**: lowercase, one word, singular, no underscores. Never `util`, `common`, `helpers`, `models`, `types`.

## Declarations

```go
u := User{Name: "ada"}      // := for real values
var buf bytes.Buffer        // var for usable zero values
var users []User            // nil slice — usable, no allocation
m := make(map[string]int)   // maps MUST be made (nil map panics on write)

len(users) == 0             // check emptiness with len, never == nil
return nil                  // return nil slices, not empty ones
```

## Structs

```go
// Always use field names
u := User{Name: "ada", Email: "a@b.c"}   // not User{"ada", "a@b.c"}

// Omit zero values
u := User{Name: "ada"}                   // not User{Name: "ada", Admin: false}

// Preallocate when you know the size
out := make([]Result, 0, len(users))     // cap n, len 0 → use with append
out := make([]Result, len(users))        // len n → use with out[i] =
```

**Make the zero value useful.** A type that works at zero needs no constructor and composes for free.

## Interfaces

| Rule | |
|------|--|
| **Accept interfaces, return structs** | |
| **Declare them in the consumer** | Keeps them minimal; producer has no dependency |
| **Keep them small** | One method is ideal |
| **Don't create one with a single impl** | That's indirection, not abstraction |
| Verify: `var _ I = (*T)(nil)` | Compile-time, zero cost |
| Pass by value, never `*Interface` | |
| Name `-er` or by role | No `I` prefix, no `Impl` suffix |

```go
// The most common Go design error:
// ❌ One interface, one impl, defined by the producer
type UserRepository interface{ Get(...) }
type postgresUserRepository struct{}

// ✅ Concrete type from the producer; the consumer declares what it needs
type UserRepository struct{}      // producer

package notify                    // consumer
type userGetter interface{ Get(ctx context.Context, id string) (*user.User, error) }
```

## Typed Boundaries

Weak types are permitted **at** the boundary and only **momentarily**.

```
raw bytes / map[string]any  →  defined DTO  →  adapter  →  domain type
```

```go
// ❌ Never index a map with a hardcoded key. Unchecked, untested, silent failure.
var m map[string]any
json.Unmarshal(b, &m)
name, _ := m["user"].(map[string]any)["name"].(string)
age := int(m["age"].(float64))   // JSON numbers are float64

// ✅ Define the shape
type userDTO struct {
    Name string `json:"name"`
    Age  int    `json:"age"`
}
```

- **No type for this shape?** Write one. That's not a reason to use a map.
- DTO mirrors the **wire**; domain type models **invariants**; an adapter validates between them (and its errors can name the field).
- Never pass `map[string]any` as a parameter — the weak type has escaped its boundary.
- Struct tags are **mandatory** (without them a Go rename breaks the wire contract).
- `DisallowUnknownFields()` wherever forward-compatibility isn't required.
- Exceptions, narrowly: `json.RawMessage` passthrough; discriminated unions (decode the tag, then a real type); genuinely schemaless data — wrapped in a type with **comma-ok accessors returning errors**, never naked assertions.
- Same rule for env vars, CLI flags, SQL rows, `structpb.Struct`. Parse once, at the edge, into a type.

## Receivers

```
Mutates? ─────────────────► pointer
Contains a mutex? ────────► pointer
Large struct? ────────────► pointer
Small immutable value? ───► value
Otherwise ────────────────► pointer (the safe default)
```

**Be consistent within a type.** Never mix.

`*T` satisfies interfaces that `T` does, plus more. `T` does not satisfy interfaces needing pointer-receiver methods.

## Embedding

- **Never embed a mutex** — it makes `Lock`/`Unlock` public API.
- Embedding leaks the *entire* exported API of the embedded type, forever.
- An embedded pointer breaks the zero value.
- **There is no polymorphism.** An embedded method cannot see your override.
- Embedded fields go at the top, then a blank line.
- **Prefer composition** with a named field.

Legitimate uses: interface embedding (`ReadWriter`), partial test doubles, decorators.

## Functional Options

3+ args, or any optional ones.

```go
type Option interface{ apply(*Client) }   // interface, not a bare func

type optionFunc func(*Client)

func (f optionFunc) apply(c *Client) { f(c) }

// WithTimeout sets the request timeout. Defaults to 5s.
func WithTimeout(d time.Duration) Option {
    return optionFunc(func(c *Client) { c.timeout = d })
}

func New(addr string, opts ...Option) (*Client, error) {
    c := &Client{addr: addr, timeout: 5 * time.Second}   // defaults, one place
    for _, opt := range opts {
        opt.apply(c)
    }
    return c, nil
}
```

Named `With…`. Document the default. The unexported `apply` keeps the extension point yours.

## Control Flow

```go
// Guard clauses — the happy path never indents
func process(o *Order) error {
    if o == nil {
        return errNil
    }
    if !o.Valid() {
        return errInvalid
    }
    return submit(o)
}

// No else after a return
if err != nil {
    return err
}
return process(v)
```

## Functions

- One thing — measured in **concerns**, not lines. Go functions are legitimately longer; error handling is verbose by design.
- One level of abstraction per function.
- **Separate pure logic from I/O.** This is the highest-value structural habit in Go: the business rules become testable with no mocks.
- ≤3 parameters. More → parameter object or options.
- Fail fast: cheap validation first.

## Don't Over-Extract

```go
// ❌ The wrapper is longer than its call site, and a printf wrapper not ending
//    in `f` is invisible to go vet's format-string analyzer.
func DatabaseErr(s string) { fmt.Printf("database err: %s", s) }
func isEmpty(s string) bool { return s == "" }

// ✅ Say it at the call site
fmt.Printf("database err: %s", err)
if s == "" { ... }
```

**Many callers does not redeem a thin wrapper** — nothing was duplicated but characters.

### The Helper Ladder

For helpers that *do* earn their keep (`ptr()`, `nullIfEmpty()`, `coalesce()`), in order:

1. **Inline it.** Most are one expression.
2. **Check the stdlib.** `slices`, `maps`, `cmp.Or`, `min`/`max` absorbed most of the old `util` package.
3. **Collapse the family with generics.** `ptrString`/`ptrInt`/`ptrBool` → `func Ptr[T any](v T) *T`. This alone deletes most helper packages.
4. **A narrow, one-purpose package.** `ptr`, `conv`, `nullable` — pure, domain-free, fully tested, easy to *delete*. Never `util`.
5. **An external shared library.** `k8s.io/utils/ptr`, `aws.String`.

**The junk-drawer carve-out:** a junk drawer is defined by having **no single purpose**, not by being generic. `ptr` ("takes the address of a value") is one purpose — legitimate. `util` ("formats durations *and* parses IPs *and* retries *and* sanitizes HTML") is not.

## DRY, Carefully

**Rule of Three.** Two similar things are a coincidence. Abstract on the third, when you can see what actually varies.

> Duplication is far cheaper than the wrong abstraction. — Sandi Metz

Two functions that look alike but change for different reasons are **not** duplication.

## What Doesn't Transfer to Go

| Common advice | In Go |
|---------------|-------|
| "Functions ≤ 20 lines" | Too aggressive. Count concerns. |
| "Program to an interface" | Only where a consumer needs one |
| "Getters/setters everywhere" | No `Get` prefix. Export the field. |
| "Avoid all duplication" | Wrong abstraction is worse |
| "DI containers" | Wire it in `main` |
| "models/, services/, types/" | Organize by domain, not construct |
| "Exceptions" | Go has none. Return errors. |
| "Inheritance" | Go has none. Embedding is not it. |
| "100% coverage" | Coverage ≠ quality |
| "Builder pattern" | Functional options |

## Review Priorities

**A human should never review what a machine can catch.** Automate formatting, unchecked errors, shadowing, copied mutexes, printf bugs. Then review:

1. **Errors** — handled once? `%w` leaking a dependency into the API?
2. **Concurrency** — stop condition? who waits? buffered channel with a magic number?
3. **API design** — interface with one impl? `ctx` first and propagated? typed-nil?
4. **Correctness** — edge cases, nil, concurrent access, dependency down
5. **Tests** — would they fail if the code were wrong?
6. **Readability** — names, guard clauses, comments explaining *why*

Label your comments: `blocking:`, `question:`, `nit:`, `praise:`.

PR size vs. review quality: <100 lines = reviewed; >1000 = rubber-stamped.

## Refactoring

**When**: you're about to change this code and the shape fights you; third duplication; high churn × high complexity.

**Not when**: no tests; mid-feature; the code is stable and untouched (that's not debt — it's a paid-off asset).

```bash
# Where does refactoring actually pay?
git log --since="6 months ago" --name-only --pretty=format: \
  | grep '\.go$' | sort | uniq -c | sort -rn | head -20
```

| | Low churn | High churn |
|--|-----------|------------|
| Simple | Leave it | Leave it |
| Complex | **Leave it** | **Refactor** |

**Rules**: tests green before and after, **unmodified**. Refactor in a separate commit. Never big-bang.

## Technical Debt

Debt = a **deliberate** trade that charges **interest**. If it isn't deliberate, it's a mistake. If it charges no interest, **it isn't debt** — ugly stable code costs nothing.

Most expensive Go debt: **a missing `context.Context`**. Adding it later is a breaking change to every signature in the call tree. Thread it from day one.

Every `TODO` needs an owner, a ticket, and a trigger.

## Comments

- **Why**, never what.
- A comment explaining confusing code is a bug report against the code.
- Document workarounds *and their exit condition*.
- Document concurrency invariants — the type system can't.
- Delete commented-out code. Git remembers.
- Never put a changelog in a comment.
- Toolchain directives (`//go:generate`) have **no space** after `//`.
