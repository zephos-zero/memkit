---
name: code-comments
description: "Comments that explain why, never what: documenting workarounds and their exit, non-obvious concurrency, TODO/FIXME, deleting commented-out code. Use when a comment restates the code or the code needs a why. Every comment is a liability that can drift."
phase: [implement]
category: code-quality/documentation
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Code Comments

## Overview

Code says *what*. A comment's job is to say *why* — and only when the why isn't already obvious. Every comment is a small liability: it can drift out of sync with the code, and nothing will fail when it does. Write the ones that earn their keep, and delete the rest.

This file is about comments *inside* function bodies. For doc comments on exported declarations, see [godoc.md](godoc.md).

## The Test

Before writing a comment, ask: **can I make this unnecessary by changing the code?** Usually you can, and the result is better.

```go
// ❌ Bad - The comment exists because the code is unclear
// Check if the user can access the resource based on their role and
// subscription, and whether the resource is public or they own it
if (u.Role == "admin" || u.Sub == "premium") && (r.Public || r.OwnerID == u.ID) {
}

// ✅ Good - The code says it; no comment needed
hasAccess := u.IsAdmin() || u.HasPremium()
canView := r.IsPublic() || r.IsOwnedBy(u)

if hasAccess && canView {
}
```

A comment explaining confusing code is a bug report against the code.

## Comment *Why*, Not *What*

```go
// ❌ Bad - Narrates the code, which the code already did
// Increment the counter
count++

// Loop over the users
for _, u := range users {

// Return nil if there's no error
if err == nil {
    return nil
}
```

```go
// ✅ Good - Explains a decision the code cannot express
// The upstream API rate-limits at 10 req/s per key. We stay at 8 to leave
// headroom for retries, which also count against the limit.
const maxRPS = 8

// ✅ Good - Explains a non-obvious constraint
// Sort before hashing: the API signs the canonical (sorted) form, and an
// unsorted map iteration would produce a different signature each call.
slices.Sort(keys)

// ✅ Good - Explains why the obvious approach is wrong
// We deliberately do NOT use errors.Is here. The driver returns a new
// error value per connection, so identity comparison always fails; the
// error code is the only stable signal.
var pqErr *pq.Error
if errors.As(err, &pqErr) && pqErr.Code == "23505" {
    return ErrConflict
}
```

The test for a good *why* comment: **would a competent engineer, six months from now, be tempted to "fix" this code without it?** If yes, the comment is preventing a regression.

## Document Workarounds and Their Exit

Every hack should carry its own justification and its expiry condition.

```go
// ✅ Good - What, why, and when it can go
// Workaround for golang/go#12345: on macOS, os.Rename across filesystems
// returns EXDEV instead of copying. Remove once we drop macOS support or
// the issue is fixed (targeted for Go 1.26).
if runtime.GOOS == "darwin" {
    return copyAndRemove(src, dst)
}
```

```go
// ✅ Good - A magic value with a source
// The vendor's spec fixes the header at 14 bytes: 4-byte magic,
// 2-byte version, 8-byte timestamp. See ACME-SPEC-2.1 §4.3.
const headerSize = 14
```

Without that comment, `14` is an unexplained constant that nobody will ever dare change or verify.

## Comment Non-Obvious Concurrency

Locking rules and goroutine ownership cannot be expressed in the type system, so they must be expressed in prose.

```go
// ✅ Good - The invariant is stated where it can be violated
type Server struct {
    addr string  // immutable after construction

    mu       sync.Mutex
    conns    map[string]*Conn  // guarded by mu
    shutdown bool              // guarded by mu
}

// ✅ Good - The lock ordering is a real, invisible constraint
// Lock ordering: always acquire s.mu before c.mu. Reversing this
// deadlocks against Conn.Close, which takes them in that order.
func (s *Server) closeConn(c *Conn) {
    s.mu.Lock()
    defer s.mu.Unlock()
    c.mu.Lock()
    defer c.mu.Unlock()
    ...
}
```

## `TODO` and `FIXME`

A `TODO` with no owner and no ticket is a wish. Give it both, or delete it.

```go
// ❌ Bad - Anonymous, unactionable, immortal
// TODO: fix this
// TODO: handle errors properly
// FIXME: this is a hack

// ✅ Good - Owner, ticket, and a concrete action
// TODO(ada): Replace with the batch endpoint once BILLING-4412 ships.
// This N+1 costs ~200ms on large invoices.
for _, item := range items {
    price, err := c.fetchPrice(ctx, item.SKU)
    ...
}
```

Grep for them periodically. A `TODO` older than a year is either done or never happening — either way, delete it.

## Delete Commented-Out Code

```go
// ❌ Bad - Always. Git remembers; the reader does not need to.
// oldTotal := 0
// for _, i := range items {
//     oldTotal += i.Price
// }
total := sumPrices(items)
```

Commented-out code is pure cost: it's dead weight in every future read, every grep, and every merge conflict, and nobody will ever dare delete it because nobody knows if it matters. It matters not at all. Delete it.

## Comment Style

Use `//`, always — even for multi-line. `/* */` is reserved for the rare case where you need a comment inside an expression.

```go
// ✅ Good
// This is a multi-line comment.
// Each line gets its own slashes.

// ❌ Bad - Not idiomatic Go
/*
 * This is a C-style block comment.
 */
```

The one good use of `/* */` is naming a naked parameter at a call site:

```go
// ✅ Good - Makes the booleans readable
printInfo("page", true /* isOwner */, false /* isPublic */)
```

Though a named type is better still — see [function-naming.md](../naming/function-naming.md).

Leave a space after the slashes, and don't build ASCII art:

```go
// ✅ Good
// Retry with backoff.

// ❌ Bad - gofmt won't fix these, and they'll rot
//Retry with backoff.
/////////////////////////////////
// SECTION: HELPERS            //
/////////////////////////////////
```

If a file needs section banners, it wants to be two files.

## Directives Are Not Comments

Some `//`-prefixed lines are instructions to the toolchain. They have **no space** after the slashes, and that's load-bearing — add a space and the directive silently stops working.

```go
//go:generate stringer -type=Status
//go:embed templates/*.html
//go:build linux && amd64
//nolint:gosec // G401: MD5 here is a cache key, not a security primitive.
//lint:ignore SA1019 The v2 API lands in Q3; tracked in ISSUE-4412.
```

```go
// ❌ Broken - The space makes this an ordinary comment. It does nothing.
// go:generate stringer -type=Status
```

Separate a directive from a doc comment with a blank line:

```go
// Status is the current state of an order.
//
//go:generate stringer -type=Status
type Status int
```

## Anti-Patterns

| Anti-pattern | Example | Fix |
|--------------|---------|-----|
| Narrating the code | `// increment i` | Delete |
| Explaining bad code | `// this checks if...` | Fix the code |
| Commented-out code | `// oldFunc()` | Delete |
| Anonymous TODO | `// TODO: fix` | Owner + ticket, or delete |
| Redundant field doc | `// Name is the name.` | Delete |
| Stale comment | Describes the old behavior | Delete or update |
| Section banners | `///// HELPERS /////` | Split the file |
| Changelog in comments | `// 2024-01-05: added retry (ada)` | Git does this |

That last one deserves emphasis: **never record history in comments.** Who changed what, when, and why is exactly what version control is for, and a comment version of it is always incomplete and always out of date.

```go
// ❌ Bad
// Modified 2024-03-01 by bob: added the timeout
// Modified 2024-05-14 by ada: bumped it to 30s
// Modified 2024-09-02 by cai: reverted to 10s
const timeout = 10 * time.Second
```

## Checklist

- [ ] Every comment explains *why*, not *what*
- [ ] No comment exists to explain code that could be clearer instead
- [ ] Workarounds state their reason and their exit condition
- [ ] Magic constants cite their source
- [ ] Lock ordering and goroutine ownership are documented
- [ ] Fields guarded by a mutex say so
- [ ] Every `TODO` has an owner and a ticket
- [ ] No commented-out code anywhere
- [ ] No changelog or attribution comments
- [ ] `//` style, with a space, and no ASCII art
- [ ] Toolchain directives have **no** space after `//`

## Related

- [godoc.md](godoc.md) — doc comments on exported declarations
- [clean-code-principles.md](../practices/clean-code-principles.md) — self-documenting code
- [code-smells.md](../refactoring/code-smells.md) — "comment explaining bad code" as a smell
