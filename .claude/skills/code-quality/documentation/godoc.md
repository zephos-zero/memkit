---
name: godoc
description: "Go doc comments: document every exported identifier, package comments, document the non-obvious not the obvious, runnable examples, how it renders on pkg.go.dev. Use when documenting a package's API. No annotation language; doc comments are just comments."
phase: [implement]
category: code-quality/documentation
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Godoc

## Overview

Go documentation is just comments — no `@param`, no `@returns`, no annotation language to learn. A doc comment is the comment immediately preceding a declaration, with no blank line between. The tooling extracts it, and `pkg.go.dev` renders it.

Because there's no schema, the discipline is entirely in the prose.

## The Rules

**Start with the name being documented, and write a complete sentence.**

```go
// ❌ Bad - Doesn't start with the name; not a sentence
// this parses a duration
func ParseDuration(s string) (time.Duration, error)

// ❌ Bad - Restates the signature and adds nothing
// ParseDuration takes a string and returns a Duration and an error.
func ParseDuration(s string) (time.Duration, error)

// ✅ Good - Names it, says what it does, states what can go wrong
// ParseDuration parses a duration string such as "1h30m" or "300ms".
// It returns an error if s is empty or has no unit suffix.
func ParseDuration(s string) (time.Duration, error)
```

Starting with the name matters mechanically: `go doc` and search results show the first sentence, and "this parses a duration" is useless out of context.

## Document Every Exported Identifier

```go
// ✅ Good
// Store persists users to a Postgres database.
//
// A Store is safe for concurrent use by multiple goroutines.
type Store struct { ... }

// ErrNotFound is returned when the requested user does not exist.
// Callers should match it with errors.Is.
var ErrNotFound = errors.New("not found")

// MaxRetries is the number of times a failed query is retried.
const MaxRetries = 3
```

`revive`'s `exported` rule will flag anything exported without a comment.

Unexported identifiers don't need doc comments, but non-obvious ones benefit from a regular comment anyway.

## Package Comments

Every package gets one, on exactly one file. Put it in `doc.go` when it's long enough to be in the way.

```go
// Package retry provides configurable retry policies with exponential backoff.
//
// The zero Policy retries three times with a 100ms base delay:
//
//	var p retry.Policy
//	err := p.Do(ctx, func() error {
//		return client.Send(ctx, msg)
//	})
//
// Policies are safe for concurrent use by multiple goroutines.
package retry
```

Start with "Package <name>". This is the text that appears at the top of the `pkg.go.dev` page and in search results, so it's the highest-leverage documentation in the package.

## Document the Non-Obvious, Not the Obvious

The best doc comment tells the reader something the signature cannot.

```go
// ❌ Bad - The signature already said all of this
// SetTimeout sets the timeout.
func (c *Client) SetTimeout(d time.Duration)

// ✅ Good - Units, defaults, bounds, and what zero means
// SetTimeout sets the per-request timeout. A zero or negative d disables
// the timeout entirely. The default is 30s.
//
// SetTimeout must not be called concurrently with Do.
func (c *Client) SetTimeout(d time.Duration)
```

Focus on what will trip people up:

| Document | Because |
|----------|---------|
| **Concurrency safety** | The signature can't express it |
| **Cleanup requirements** | "The caller must Close the returned Reader" |
| **Zero-value behavior** | "The zero Policy is a valid policy" |
| **Errors returned** | "Returns ErrNotFound if the key is absent" |
| **Units and ranges** | "d is in milliseconds; values below 1 are clamped" |
| **Nil handling** | "A nil *Config is equivalent to the default" |
| **Ownership** | "Read retains p; do not modify it after the call" |
| **Panics** | "Panics if count is negative" |

```go
// ✅ Good - Every one of these facts is invisible in the signature
// NewReader returns a Reader that decompresses r.
//
// The caller is responsible for calling Close on the returned Reader
// when finished; failing to do so leaks a goroutine.
//
// NewReader retains r. The caller must not read from r directly while
// the returned Reader is in use.
func NewReader(r io.Reader) (*Reader, error)
```

## Formatting

Godoc understands a small, specific set of conventions.

### Paragraphs

A blank comment line starts a new paragraph.

```go
// Client sends requests to the billing API.
//
// A Client is safe for concurrent use. The zero Client is not valid;
// use New to construct one.
type Client struct{}
```

### Code Blocks — Indent with a Tab

```go
// Do executes fn, retrying on failure.
//
// Typical use:
//
//	p := retry.Policy{MaxAttempts: 5}
//	if err := p.Do(ctx, send); err != nil {
//		return fmt.Errorf("send: %w", err)
//	}
//
// Do returns the last error if every attempt fails.
func (p Policy) Do(ctx context.Context, fn func() error) error
```

The indent must be a **tab** (or consistent spaces). Godoc renders indented blocks as preformatted code.

### Headings, Lists, and Links (Go 1.19+)

```go
// Package billing implements invoice generation.
//
// # Overview
//
// Invoices are generated from a set of line items:
//
//   - Each item has a quantity and a unit price.
//   - Tax is applied per jurisdiction.
//   - Totals are computed in the smallest currency unit.
//
// # Errors
//
// All errors returned by this package wrap [ErrInvalid].
//
// See [Invoice.Total] for rounding behavior, and the
// [spec] for the full data model.
//
// [spec]: https://acme.example/docs/billing-spec
package billing
```

- `# Heading` — a section heading (needs the space)
- `  - item` — a bullet list (two-space indent, then `- `)
- `[Name]` — an automatic link to a symbol in this package
- `[pkg.Name]` — a link to a symbol in another package
- `[text]: url` — a link definition, placed at the bottom

Symbol links are worth using liberally. `[ErrInvalid]` becomes a hyperlink on `pkg.go.dev`, and it costs one bracket.

### Deprecation

The `Deprecated:` marker is understood by tooling — `staticcheck`'s SA1019 fires on any use of it, and editors strike it through.

```go
// Get returns the value for key.
//
// Deprecated: Use GetContext instead. Get will be removed in v3.
func (c *Client) Get(key string) ([]byte, error)
```

The paragraph must *begin* with `Deprecated: ` exactly.

## Runnable Examples

An `Example` function is compiled, run as a test, and rendered next to the thing it documents. It is the only documentation that cannot silently go stale.

```go
// example_test.go
package retry_test

func ExamplePolicy_Do() {
	p := retry.Policy{MaxAttempts: 3}

	err := p.Do(context.Background(), func() error {
		return nil
	})
	fmt.Println(err)
	// Output: <nil>
}
```

The `// Output:` comment is the assertion. Naming determines placement:

```go
func Example()                    // package level
func ExampleParseDuration()       // on the ParseDuration function
func ExampleClient_Get()          // on the Client.Get method
func ExampleClient_Get_timeout()  // a named variant (lowercase suffix)
```

Prefer an example over a code block in a comment: the compiler checks it. See [test-quality.md](../testing/test-quality.md).

## Preview It

```bash
go doc ./store                   # terminal
go doc ./store Store.Get         # one symbol

go install golang.org/x/pkgsite/cmd/pkgsite@latest
pkgsite -open .                  # exactly what pkg.go.dev will show
```

Run `pkgsite` before publishing a library. Formatting mistakes — a code block that didn't indent, a heading that didn't render — are obvious in the browser and invisible in the source.

## Anti-Patterns

```go
// ❌ Restates the signature
// GetUser gets a user.
func GetUser(id string) (*User, error)

// ❌ Documents the implementation, which will change
// Get looks up the key in the internal map and returns it.
func (c *Cache) Get(k string) (string, bool)

// ❌ TODO/FIXME as documentation
// TODO: this is broken for negative values
func Abs(n int) int

// ❌ Commented-out code. Delete it; git remembers.
// func oldGet(k string) string {
//     ...
// }

// ❌ Redundant, and now it can drift out of sync
// Name is the name.
Name string
```

If a doc comment would only restate the name, write nothing — an absent comment is better than a comment that wastes a reader's attention. (Though `revive`'s `exported` rule will ask for one, which is a fair prompt to consider whether the *name* should be better instead.)

## Checklist

- [ ] Every exported identifier has a doc comment
- [ ] Every comment starts with the name being documented
- [ ] Every comment is a complete sentence
- [ ] Every package has a package comment starting "Package <name>"
- [ ] Concurrency safety is stated for every shared type
- [ ] Cleanup requirements (`Close`, `Stop`) are stated
- [ ] Zero-value behavior is documented where it's usable
- [ ] Sentinel errors are documented as part of the API
- [ ] Units, defaults, and bounds are stated
- [ ] Code blocks are tab-indented
- [ ] Symbol links use `[Name]`
- [ ] Deprecations use the `Deprecated:` marker
- [ ] Exported APIs have runnable `Example` functions
- [ ] Rendering was checked with `pkgsite`

## Related

- [code-comments.md](code-comments.md) — comments that aren't doc comments
- [readme-standards.md](readme-standards.md) — the docs above the code
- [test-quality.md](../testing/test-quality.md) — examples as tests
