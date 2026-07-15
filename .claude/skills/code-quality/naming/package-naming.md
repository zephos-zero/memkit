---
name: package-naming
description: "Naming packages: the name prefixes every exported identifier, so no util/common/base, no stutter (http.HTTPClient), singular, and don't shadow the stdlib. Use when creating a package or fixing awkward call sites. This is where Go's domain layout diverges from layered folder names."
phase: [design]
category: code-quality/naming
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Package Naming

## Overview

The package name is the most consequential name you will choose, because it prefixes every identifier the package exports. `http.Client`, `time.Duration`, and `bytes.Buffer` all read well because the package and the type were designed as one phrase. Get the package name wrong and every call site pays for it.

## Core Rules

A package name is **all lowercase, one word, no underscores, no plurals, no camelCase**.

```go
// ❌ Bad
package userService
package user_service
package users
package HTTPUtils

// ✅ Good
package user
package store
package http
package strconv
```

The directory name and the package name should match. When they must differ (a `v2` directory, a versioned proto path), callers will need an alias — which is friction you should only accept for a reason.

## The Package Name Is Part of Every Identifier

Design the name and its exported identifiers together, then read them aloud at the call site.

```go
// ❌ Bad - Stutters at every call
package chubby

func NewChubbyFile() *ChubbyFile
type ChubbyFile struct{}

// chubby.NewChubbyFile() returns a *chubby.ChubbyFile

// ✅ Good - The package supplies the context
package chubby

func New() *File
type File struct{}

// chubby.New() returns a *chubby.File
```

This is why `list.New()` returns a `*list.List` and `http.NewRequest()` returns an `*http.Request` — never `list.NewList()`.

## Never Use Junk-Drawer Names

`util`, `common`, `helpers`, `shared`, `misc`, `base`, and `lib` are not package names. They describe nothing, so they attract unrelated code, and their dependency graph grows until everything imports them.

```go
// ❌ Bad - What is in here? Anything. Forever.
package util

func FormatDuration(d time.Duration) string
func ParseIPRange(s string) ([]net.IP, error)
func RetryWithBackoff(f func() error) error
func SanitizeHTML(s string) string
```

Split by what the code actually *does*. Each package then has a real name, a real purpose, and a small dependency footprint:

```go
// ✅ Good - Named for their domain
package durationfmt  // FormatDuration → durationfmt.Format
package iprange      // ParseIPRange   → iprange.Parse
package retry        // RetryWithBackoff → retry.WithBackoff
package sanitize     // SanitizeHTML   → sanitize.HTML
```

The tell that you need this split: you cannot describe the package's purpose in one sentence without the word "and."

### The One Carve-Out: Genuinely Generic Helpers

Some helpers really have no domain — `ptr.To`, `conv.StringToInt64`, `nullable.FromEmpty`. You cannot "split them by domain" because there isn't one. Does the ban above leave them homeless?

No, because **a junk drawer is defined by having no single purpose — not by being generic.**

The one-sentence test above already discriminates correctly:

- `ptr` — "takes the address of a value." ✅ No *and*. One purpose. Nameable, testable, deletable.
- `util` — "formats durations **and** parses IP ranges **and** retries **and** sanitizes HTML." ❌

So a *narrow* generic package is legitimate; `util` never is. The name is the guard: `util` invites anything, while `ptr` rejects on sight anything that isn't about pointers.

Before creating one, though, exhaust the cheaper options — most such helpers should be inlined, and most helper *families* collapse into a single generic function. See [utility-functions.md](../patterns/utility-functions.md) for the full ladder.

## Don't Name a Package for Its Type Shape

Packages named after language constructs (`models`, `types`, `interfaces`, `structs`, `constants`, `enums`) organize by *what the code is* rather than *what it's about*. That grouping is never the one you need when you're changing behavior.

```go
// ❌ Bad - Layered by construct
package models     // User, Order, Product, Invoice
package interfaces // UserStore, OrderStore
package constants  // every constant in the system

// ✅ Good - Grouped by domain; each package owns its type, its store, and its rules
package user       // user.User, user.Store, user.ErrNotFound
package order      // order.Order, order.Store, order.StatusPending
package billing    // billing.Invoice, billing.Charge
```

## Singular, Not Plural

```go
// ❌ Bad
package users
package errors_    // and never rename around a stdlib collision this way

// ✅ Good
package user
```

The standard library is consistent here: `strings`, `bytes`, and `errors` are plural because they operate on *many* values of a primitive, not because they contain many types. A package holding a `User` type is `user`.

## Avoid Shadowing Standard Library Packages

Naming your package `http`, `url`, `strings`, or `errors` forces an alias on everyone who needs both yours and the standard one.

```go
// ❌ Bad - Now every file that needs net/http must alias one of them
package http  // your package

// ✅ Good - Qualify it
package httpx
package internalhttp
package transport
```

## Package Layout

### `internal/` Is a Compiler-Enforced Boundary

Anything under an `internal/` directory can only be imported by code rooted at `internal/`'s parent. This is the only real access control Go offers above the identifier level — use it aggressively.

```
myproject/
  cmd/
    server/main.go        # entrypoint; wiring only
  internal/               # nothing outside myproject/ can import these
    user/
      user.go
      store.go
      store_test.go
    billing/
      invoice.go
  pkg/                    # only if you intend an external API contract
    retry/
      retry.go
  go.mod
```

Default new packages to `internal/`. Promote to `pkg/` (or the module root) only when you have decided to support outside callers, because that's when the compatibility promise begins.

### `cmd/` Holds Entrypoints, Not Logic

```go
// ✅ Good - main wires dependencies and exits; the logic lives in a package
// cmd/server/main.go
package main

func main() {
    if err := run(); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}

func run() error {
    cfg, err := config.Load()
    if err != nil {
        return err
    }
    srv, err := server.New(cfg)
    if err != nil {
        return err
    }
    return srv.ListenAndServe()
}
```

Keeping `main` to a `run() error` call is what lets `os.Exit` live in exactly one place. See [error-handling.md](../errors/error-handling.md).

## Test Package Naming

Test doubles for package `creditcard` live in a package named `creditcardtest`. This keeps the fakes out of your production dependency graph.

```go
// creditcardtest/creditcardtest.go
package creditcardtest

// Stub implements creditcard.Service and always succeeds.
type Stub struct{}

// AlwaysDeclines implements creditcard.Service and rejects every charge.
type AlwaysDeclines struct{}
```

You can also write tests in `package foo_test` (an *external* test package) to verify that the exported API is usable from the outside:

```go
// user/store_test.go
package user_test  // not `package user`

import "github.com/acme/app/internal/user"

func TestStore_Get(t *testing.T) {
    s := user.NewStore(...)  // forced to use only the exported API
}
```

See [test-doubles.md](../testing/test-doubles.md).

## Package Documentation

Every package gets a doc comment, starting with "Package <name>". Put it in `doc.go` when it runs long.

```go
// Package retry provides configurable retry policies with exponential backoff.
//
// The zero Policy retries three times with a 100ms base delay:
//
//	var p retry.Policy
//	err := p.Do(ctx, func() error { return client.Send(msg) })
//
// Policies are safe for concurrent use by multiple goroutines.
package retry
```

See [godoc.md](../documentation/godoc.md).

## Package Size

There is no line limit, but there are reliable smells:

| Smell | Likely problem |
|-------|----------------|
| Name contains "and" when described | Two packages wearing a trenchcoat |
| Exports 40+ identifiers | Missing internal boundary |
| Every change touches it | It's a junk drawer |
| Imports half the repo | Layering is inverted |
| Only one caller, ever | Should be unexported in that caller |
| Can't be tested without 6 mocks | Too many dependencies |

Go favors fewer, larger, cohesive packages over many tiny ones. `net/http` is thousands of lines and is correctly one package, because it's one idea.

## Quick Reference

| Rule | ❌ Bad | ✅ Good |
|------|--------|---------|
| Lowercase, one word | `userService` | `user` |
| No underscores | `user_store` | `userstore` |
| Singular | `users` | `user` |
| No junk drawers | `util`, `common` | `retry`, `sanitize` |
| Not by construct | `models`, `types` | `user`, `order` |
| No stutter | `user.NewUserStore()` | `user.NewStore()` |
| Don't shadow stdlib | `package http` | `package httpx` |
| Hide by default | `pkg/user` | `internal/user` |
| Test doubles | `mocks` | `usertest` |
| Doc comment | *(none)* | `// Package user ...` |
