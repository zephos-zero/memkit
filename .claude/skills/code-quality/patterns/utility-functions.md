---
name: utility-functions
description: "Restraint on helper extraction: don't extract what's shorter than its call site, and when a helper must exist, isolate it in a narrow, well-named package, never a util junk drawer. Use when tempted to pull out a one-liner or start a helpers package."
phase: [implement]
category: code-quality/patterns
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Utility Functions

## Overview

Two failure modes, pulling in opposite directions:

1. **Over-extraction** — wrapping one stdlib call in a function that is longer than the thing it wraps.
2. **The junk drawer** — a `util` package that accretes every homeless function in the codebase.

The way through is a ladder: **inline it if you can; collapse the family with generics if you can't; isolate it in a narrow package if you still can't; move it to a shared library when it's proven.** The goal at every rung is to keep the helper *easy to delete*.

## Don't Extract What's Shorter Than Its Call Site

A wrapper that adds no meaning is not an abstraction — it's a jump, plus a name you now have to learn.

```go
// ❌ Bad - The wrapper is longer than what it wraps, and it hides the format
// string from `go vet`'s printf analyzer, so bad verbs now ship silently.
func DatabaseErr(s string) {
    fmt.Printf("database err: %s", s)
}

DatabaseErr(err.Error())

// ✅ Good - Say it at the call site
fmt.Printf("database err: %s", err)
```

That `go vet` point is not incidental. A printf-style wrapper whose name does not end in `f` is **invisible to the format-string analyzer** — `DatabaseErr("%d")` would never be flagged. You gave up a real compiler-adjacent check in exchange for a shorter call site. See [go-vet.md](../linting/go-vet.md) and [function-naming.md](../naming/function-naming.md).

More of the same species:

```go
// ❌ All of these are strictly worse than the line they replace
func isEmpty(s string) bool          { return s == "" }
func toUpper(s string) string        { return strings.ToUpper(s) }
func contains(s, sub string) bool    { return strings.Contains(s, sub) }
func logErr(err error)               { log.Printf("error: %v", err) }
func newBuf() *bytes.Buffer          { return &bytes.Buffer{} }
```

**Having many callers does not redeem a thin wrapper.** Twenty call sites of `isEmpty(s)` is twenty places that could have said `s == ""` — the duplication you "saved" was never a cost, because there was no knowledge being duplicated. See [clean-code-principles.md](../practices/clean-code-principles.md) on DRY being about knowledge, not characters.

This is distinct from the *predicate* case in [extract-function.md](../refactoring/extract-function.md): there, the problem is a trivially-named boolean. Here, the problem is that you have wrapped a standard-library call and made it worse. The test for both is the same:

> **Does the name add meaning the code didn't already have?**
> `isEligibleForFreeShipping(o)` earns its place. `isEmpty(s)` does not.

## The Helper Ladder

For the helpers that *do* survive that test — `ptr()`, `nullIfEmpty()`, `convertToStr()`, `coalesce()` — work down this list in order.

### Rung 1: Inline It

Most helpers are one expression. Write the expression.

```go
// ❌ A function, a name, an import, a test
func nullIfEmpty(s string) *string {
    if s == "" {
        return nil
    }
    return &s
}

// ✅ At the one or two places that need it
var name *string
if u.Name != "" {
    name = &u.Name
}
```

### Rung 2: Collapse the Family with Generics

This rung deletes most helper packages outright, and it is the one teams most often miss.

```go
// ❌ Before generics, this was a family. It is no longer.
func ptrString(s string) *string    { return &s }
func ptrInt(i int) *int             { return &i }
func ptrInt64(i int64) *int64       { return &i }
func ptrBool(b bool) *bool          { return &b }
func ptrTime(t time.Time) *time.Time { return &t }

// ✅ One function. The whole family, gone.
func Ptr[T any](v T) *T { return &v }

Ptr("hello")
Ptr(42)
Ptr(true)
```

Same for the rest of the usual suspects:

```go
// ✅ Generic, total, and each is genuinely worth having
func Deref[T any](p *T, fallback T) T {
    if p == nil {
        return fallback
    }
    return *p
}

func Coalesce[T comparable](vals ...T) T {
    var zero T
    for _, v := range vals {
        if v != zero {
            return v
        }
    }
    return zero
}

func Keys[K comparable, V any](m map[K]V) []K   // or just use maps.Keys
```

Before writing any of these, **check the standard library** — `slices`, `maps`, `cmp`, and `min`/`max` absorbed a great deal of what used to live in every `util` package.

```go
slices.Contains, slices.Sort, slices.Clone, slices.Delete, slices.Index
maps.Keys, maps.Values, maps.Clone
cmp.Or        // exactly the Coalesce above, for two values
min, max      // builtins since Go 1.21
```

### Rung 3: A Dedicated, Narrow Package

If it survives rungs 1 and 2, give it a package **that does one thing**. Not `util`.

```go
// ✅ Good - One purpose. Nameable. Testable. Deletable.
package ptr    // ptr.To, ptr.Deref
package conv   // conv.StringToInt64
package nullable

// ❌ Bad - No purpose. It will grow forever.
package util
package common
package helpers
package shared
```

This is the **intermediate solution**, and its whole value is that it is easy to walk away from. Keep it that way:

- **One purpose per package.** If you cannot name the package without the word "and," split it.
- **Pure functions only.** No state, no I/O, no logging.
- **Zero domain imports.** A `ptr` package that imports your `order` package is no longer generic and can never be extracted.
- **Fully tested.** It's pure and total — there is no excuse, and the tests are three lines each.
- **Small.** A helper package that reaches thirty functions has become a junk drawer while you weren't looking.

### Rung 4: An External Shared Library

Once the package is stable and a second service needs it, move it out. This is the endpoint, and it is well-trodden — the ecosystem is full of exactly this package:

```go
k8s.io/utils/ptr        // ptr.To, ptr.Deref, ptr.Equal
github.com/aws/aws-sdk-go-v2/aws   // aws.String, aws.Int64, aws.Bool
samber/lo               // the "lodash for Go" end of the spectrum
```

Because you built it at rung 3 as a self-contained, dependency-free package, this move is a file copy and an import rewrite — not a refactor.

## Reconciling with the Junk-Drawer Ban

[package-naming.md](../naming/package-naming.md) bans `util`, `common`, `helpers`, and `shared` outright, and tells you to split by domain. These helpers **have no domain** — that is their defining property. So is the rule contradicting itself?

No, and the distinction matters:

> **A junk drawer is defined by having no single purpose — not by being generic.**

`util` is a junk drawer because it holds `FormatDuration` *and* `ParseIPRange` *and* `RetryWithBackoff` *and* `SanitizeHTML`. Four unrelated things, one meaningless name, and an import graph that eventually touches everything.

`ptr` is generic, but it has exactly **one** purpose: taking addresses of values. It is nameable, describable in a sentence, independently testable, and deletable in an afternoon. It is a real package.

The one-sentence test from `package-naming.md` already discriminates correctly:

> *The tell that you need this split: you cannot describe the package's purpose without the word "and."*

- `ptr` — "takes the address of a value." ✅ No *and*.
- `util` — "formats durations **and** parses IP ranges **and** retries **and** sanitizes HTML." ❌

So: a narrow generic package is the sanctioned carve-out. `util` never is.

## The Failure Mode to Watch

Every `util` package in history began as a legitimate rung-3 package with three functions in it. It becomes a junk drawer through one commit at a time, each individually reasonable.

The guard is the **name**. `util` invites anything; `ptr` rejects everything that isn't about pointers. If someone wants to add `SanitizeHTML` to your `ptr` package, the name itself makes the review comment write itself — which is exactly why the naming rule is not cosmetic.

If a helper package starts drifting, split it before it sets:

```go
// A package that has started to drift
package conv
func StringToInt64(s string) (int64, error)
func TimeToUnix(t time.Time) int64
func SanitizeHTML(s string) string    // ← this does not belong. Split it out now.
```

## Checklist

- [ ] No wrapper whose body is shorter than its call site
- [ ] No thin wrappers over stdlib calls (`isEmpty`, `toUpper`, `logErr`)
- [ ] Many callers has not been used to justify a thin wrapper
- [ ] No printf-style wrapper that doesn't end in `f` (it defeats `go vet`)
- [ ] The stdlib was checked first (`slices`, `maps`, `cmp`, `min`/`max`)
- [ ] Helper families are collapsed with generics (`Ptr[T]`, not `ptrString`/`ptrInt`/…)
- [ ] Surviving helpers live in a package with **one** purpose, never `util`/`common`/`helpers`
- [ ] That package is pure, dependency-free, domain-free, and fully tested
- [ ] It is small enough to delete, and there is a path to a shared library
- [ ] The package name would reject an unrelated function on sight

## Related

- [extract-function.md](../refactoring/extract-function.md) — the extraction anti-patterns
- [package-naming.md](../naming/package-naming.md) — the junk-drawer ban this carves out of
- [interfaces.md](interfaces.md) — generics over `any`
- [clean-code-principles.md](../practices/clean-code-principles.md) — DRY is about knowledge, not characters
- [function-naming.md](../naming/function-naming.md) — why printf wrappers end in `f`
