---
name: functional-options
description: "The functional-options pattern for constructors with many optional or rarely-set parameters, kept backward-compatible. Use when a constructor's argument list is growing or gaining optional knobs. For multi-step assembly see architecture builder.md; for a few required args a plain constructor wins."
phase: [design]
category: code-quality/patterns
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Functional Options

## Overview

Go has no optional parameters, no default arguments, and no overloading. When a constructor grows past a few arguments — or gains one that most callers don't care about — functional options give you an API that stays readable, stays backward-compatible, and lets callers set only what they mean to.

## The Problem

```go
// ❌ Bad - What are these? Which are required?
// You cannot add a parameter without breaking every caller.
db, err := Connect(addr, 5*time.Second, 30*time.Second, 10, true, false, nil)
```

Every naive fix has its own failure mode:

```go
// ❌ Bad - A config struct: better, but the zero value is ambiguous.
// Does Timeout: 0 mean "no timeout" or "use the default"?
// And every caller must construct a struct even to accept all defaults.
db, err := Connect(Config{Addr: addr})

// ❌ Bad - Variant constructors: combinatorial explosion.
Connect(addr)
ConnectWithTimeout(addr, timeout)
ConnectWithTimeoutAndTLS(addr, timeout, tls)
```

## The Pattern

```go
package db

import (
    "time"
)

// Client is a database client.
type Client struct {
    addr    string
    timeout time.Duration
    retries int
    logger  *slog.Logger
}

// Option configures a Client. Options are applied in order.
type Option interface {
    apply(*Client)
}

// optionFunc adapts a function to the Option interface.
type optionFunc func(*Client)

func (f optionFunc) apply(c *Client) { f(c) }

// WithTimeout sets the request timeout. Defaults to 5s.
func WithTimeout(d time.Duration) Option {
    return optionFunc(func(c *Client) {
        c.timeout = d
    })
}

// WithRetries sets the retry count. Defaults to 3.
func WithRetries(n int) Option {
    return optionFunc(func(c *Client) {
        c.retries = n
    })
}

// WithLogger sets the logger. Defaults to slog.Default().
func WithLogger(l *slog.Logger) Option {
    return optionFunc(func(c *Client) {
        c.logger = l
    })
}

// New returns a Client connected to addr.
func New(addr string, opts ...Option) (*Client, error) {
    if addr == "" {
        return nil, errors.New("addr is required")
    }

    c := &Client{
        addr:    addr,
        timeout: 5 * time.Second,   // defaults live here, in one place
        retries: 3,
        logger:  slog.Default(),
    }

    for _, opt := range opts {
        opt.apply(c)
    }

    if c.timeout <= 0 {
        return nil, fmt.Errorf("timeout must be positive, got %v", c.timeout)
    }
    return c, nil
}
```

The call sites read as prose, and taking all defaults costs nothing:

```go
c, err := db.New(addr)
c, err := db.New(addr, db.WithTimeout(10*time.Second))
c, err := db.New(addr,
    db.WithTimeout(10*time.Second),
    db.WithRetries(5),
    db.WithLogger(logger),
)
```

Adding `WithTLS` later breaks no one.

## Why an Interface, Not a Bare Function

The simpler version — `type Option func(*Client)` — works, and you'll see it everywhere. But the interface form is what you want for a package you intend to maintain:

```go
// The simple version. Fine for internal code.
type Option func(*Client)

// The interface version. Better for a real API.
type Option interface{ apply(*Client) }
```

The interface buys you three things:

**1. Options can be types with state, so they're debuggable.**

```go
// ✅ Good - This option prints as something meaningful in tests and logs
type timeoutOption time.Duration

func (t timeoutOption) apply(c *Client) { c.timeout = time.Duration(t) }
func (t timeoutOption) String() string  { return fmt.Sprintf("timeout=%v", time.Duration(t)) }

func WithTimeout(d time.Duration) Option { return timeoutOption(d) }
```

With a bare `func`, every option prints as an opaque pointer and cannot be compared in a test.

**2. The `apply` method is unexported, so nobody outside your package can invent an `Option`.** With `type Option func(*Client)`, any caller can write their own function and reach into your unexported fields — well, not quite, but they *can* pass a function that your code will happily invoke, and you've lost control of the extension point.

**3. You can add methods to the interface later** without breaking implementers, because they're all yours.

## Options That Can Fail

Return an error from `apply` when an option can be invalid.

```go
// ✅ Good - Validation happens where the value is known
type Option interface {
    apply(*Client) error
}

type optionFunc func(*Client) error

func (f optionFunc) apply(c *Client) error { return f(c) }

func WithTimeout(d time.Duration) Option {
    return optionFunc(func(c *Client) error {
        if d <= 0 {
            return fmt.Errorf("timeout must be positive, got %v", d)
        }
        c.timeout = d
        return nil
    })
}

func New(addr string, opts ...Option) (*Client, error) {
    c := &Client{addr: addr, timeout: 5 * time.Second}

    for _, opt := range opts {
        if err := opt.apply(c); err != nil {
            return nil, fmt.Errorf("apply option: %w", err)
        }
    }
    return c, nil
}
```

## Separate the Options Struct When It Gets Big

For a large surface, apply options to an unexported `options` struct rather than to the object itself. This keeps construction and configuration distinct, and stops options from touching live state.

```go
// ✅ Good - Options build a config; the config builds the object
type options struct {
    timeout time.Duration
    retries int
    logger  *slog.Logger
    tls     *tls.Config
}

func defaultOptions() options {
    return options{
        timeout: 5 * time.Second,
        retries: 3,
        logger:  slog.Default(),
    }
}

type Option interface{ apply(*options) }

type optionFunc func(*options)

func (f optionFunc) apply(o *options) { f(o) }

func WithTimeout(d time.Duration) Option {
    return optionFunc(func(o *options) { o.timeout = d })
}

func New(addr string, opts ...Option) (*Client, error) {
    o := defaultOptions()
    for _, opt := range opts {
        opt.apply(&o)
    }

    return &Client{
        addr:    addr,
        timeout: o.timeout,
        retries: o.retries,
        logger:  o.logger,
        conn:    dial(addr, o.tls),   // derived state, built once
    }, nil
}
```

## When *Not* to Use Options

This pattern is not free — it's a fair amount of boilerplate — and it is overkill for small constructors.

| Situation | Use |
|-----------|-----|
| 0–2 required args, nothing optional | Plain parameters: `New(addr)` |
| 3+ args, all required | A struct parameter, or just parameters |
| Any optional args, or a public API you must evolve | **Functional options** |
| A large config loaded from a file/env | A plain exported `Config` struct |

```go
// ✅ Good - Two required args. Options would be noise.
func NewReader(r io.Reader, size int) *Reader

// ✅ Good - Config comes from YAML; it's data, not options
type Config struct {
    Addr    string        `yaml:"addr"`
    Timeout time.Duration `yaml:"timeout"`
}

func NewFromConfig(c Config) (*Client, error)
```

A useful rule of thumb: reach for options at **three or more** arguments, or as soon as one of them is optional.

## Naming

Option constructors start with `With`. Read the call site aloud — it should be a sentence.

```go
// ✅ Good
db.New(addr, db.WithTimeout(d), db.WithTLS(cfg), db.WithRetries(3))

// ❌ Bad - Doesn't read, and doesn't group in godoc
db.New(addr, db.Timeout(d), db.SetTLS(cfg), db.OptionRetries(3))
```

For an option that enables something, `With` still works: `WithCompression()`, `WithDebug()`. Its absence means "off," so you rarely need `WithoutX`.

## Checklist

- [ ] Used only where there are 3+ args or any optional ones
- [ ] `Option` is an interface with an unexported `apply` method
- [ ] Option constructors are named `With…`
- [ ] Every option has a doc comment stating its default
- [ ] Defaults are set in one place, before options are applied
- [ ] Options that can be invalid return an error from `apply`
- [ ] The constructor validates the final state after applying all options
- [ ] Config loaded from files uses a plain exported struct, not options

## Related

- [struct-initialization.md](struct-initialization.md) — zero values and constructors
- [interfaces.md](interfaces.md) — why the interface form wins
- [function-naming.md](../naming/function-naming.md) — the `With` prefix
