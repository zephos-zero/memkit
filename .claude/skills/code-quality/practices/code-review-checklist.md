---
name: code-review-checklist
description: "What humans should review once the machines have run: the Go-specific and universal checks, how to review, and author-side habits. Use when reviewing or preparing a PR. A human should never review anything CI can catch."
phase: [verify]
category: code-quality/practices
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Code Review Checklist

## Overview

**A human should never review anything a machine can catch.** Formatting, unchecked errors, shadowed variables, copied mutexes, bad printf verbs — all of it belongs in CI. If your reviews are spending attention on those, fix the tooling, not the reviewer.

What's left is what humans are uniquely good at: *is this the right design, does it actually work, and will the next person understand it?*

## Automate These First

If any of these show up in a review comment, the pipeline has a gap:

```bash
gofumpt -l .           # formatting
go vet ./...           # copylocks, printf, lostcancel
golangci-lint run      # errcheck, errorlint, contextcheck, recvcheck, ...
go test -race ./...    # data races
```

See [golangci-lint.md](../linting/golangci-lint.md).

## The Go-Specific Review

These are the things linters *don't* catch and that go wrong most often in Go.

### Errors

- [ ] Is each error handled exactly once — not logged **and** returned?
- [ ] Does each wrap add information (operation + inputs), or is it noise?
- [ ] Is `%w` used only where a caller needs to match? Is a dependency's error being leaked into the API?
- [ ] Are errors checked with `errors.Is`/`errors.As`, never `==` or string matching?
- [ ] Are `Close()` errors on **writers** captured? (A dropped flush loses data.)
- [ ] Does `os.Exit`/`log.Fatal` appear anywhere outside `main`?

### Concurrency

- [ ] Does every new goroutine have a **stop condition** and a way to **wait** for it?
- [ ] Is any channel buffered with an arbitrary number (not 0 or 1)?
- [ ] Does the **sender** close the channel — and only the sender?
- [ ] Is `ctx.Done()` selected on in every long-running loop?
- [ ] Is `wg.Add` called **before** `go`, and `wg.Done` deferred?
- [ ] Is a result channel used with a `select`-timeout buffered (size 1)?
- [ ] Is any mutex embedded, or copied by a value receiver?
- [ ] Is state shared without a lock, or a slice/map stored without a copy?

### API Design

- [ ] Does the function **accept interfaces and return structs**?
- [ ] Is a new interface declared by the **consumer**, and is it as small as it can be?
- [ ] Does any new interface have exactly one implementation and no fake? (Delete it.)
- [ ] Are receivers consistent (all pointer or all value) on each type?
- [ ] Does `ctx context.Context` come first, and is it propagated rather than replaced?
- [ ] Is `Context` stored in a struct? (It shouldn't be.)
- [ ] Would a caller be surprised by anything embedding promotes?
- [ ] Is a `map[string]any` passed as a parameter, or returned? (The weak type has escaped its boundary.)
- [ ] Is a new helper a **thin wrapper** — a body shorter than its own call site? (Many callers doesn't redeem it.)
- [ ] Is a new helper package named `util`/`common`/`helpers`? (A narrow one-purpose package is fine; a junk drawer isn't.)

### Correctness Traps

- [ ] Is a concrete pointer type returned as an `error`/interface? (**Typed-nil trap** — this is the one that ships.)
- [ ] Is any `map[string]any` indexed with a **hardcoded key**? (Unchecked, untested, silent-failure path.)
- [ ] Does decoded data land in a **defined type**, or is it processed as a map?
- [ ] Do all DTO fields have explicit struct tags? (Without them, a Go rename breaks the wire contract.)
- [ ] Is any map written to without being `make`d?
- [ ] Is `defer` used inside a loop? (Leak *and* slow.)
- [ ] Is `make([]T, n)` followed by `append`? (Doubles the length.)
- [ ] Does a subslice retain a large backing array?
- [ ] Are struct literals from other packages keyed?

## The Universal Review

### Correctness

- [ ] Does it do what the PR description says?
- [ ] Are the edge cases handled — empty input, nil, zero, boundary values?
- [ ] What happens under concurrent access?
- [ ] What happens when the dependency is down or slow?

### Tests

- [ ] Are there tests, and would they **fail** if the code were wrong?
- [ ] Do they assert on behavior, or on internal state?
- [ ] Are error paths tested, not just the happy path?
- [ ] Do failure messages say what was called, what came back, and what was expected?
- [ ] Is concurrent code actually exercised concurrently?

### Readability

- [ ] Could you explain this function to someone else after one read?
- [ ] Do the names say what things are? Any stutter (`order.OrderService`)?
- [ ] Are there comments explaining *what* instead of *why*?
- [ ] Is the happy path at the left margin?

### Security

- [ ] Any user input reaching SQL, `exec`, a file path, or a template unsanitized?
- [ ] Any secrets in code, logs, or error messages?
- [ ] Are errors returned to clients leaking internals?

## How to Review

### Comment on the Code, Not the Coder

```
❌ "You didn't handle the error here."
✅ "This error is dropped — if Unmarshal fails, cfg stays zero and we
    proceed with an empty config. Wrap and return?"
```

Explain the *consequence*. "Handle the error" is an instruction; "we proceed with an empty config" is a reason, and it's what makes the fix stick.

### Say What Kind of Comment It Is

Reviewers block PRs with opinions they didn't mean to block on. Label them:

```
blocking:  This panics on nil input — handle() is called with nil from
           the retry path.

question:  Is the 100-item buffer here derived from something, or a
           placeholder? Backpressure behavior isn't obvious to me.

nit:       Could be `errors.Is` — non-blocking.

praise:    Nice — extracting quote() means the discount rules are
           testable without a database now.
```

`nit:` is the most valuable prefix in code review. It lets you share a preference without holding up a merge, and it stops small comments from reading as demands.

And do leave the `praise:` ones. Review is one of the few places engineers get feedback, and a review that is exclusively criticism trains people to dread it.

### Ask, Don't Assert

You are frequently missing context. "Why this and not X?" beats "This should be X" — and when the author has a good reason, you've learned something instead of having been wrong loudly.

### Review Promptly, in Small Chunks

| PR size | Reviewability |
|---------|---------------|
| < 100 lines | Genuinely reviewed |
| 100–400 | Reviewed, with effort |
| 400–1000 | Skimmed |
| > 1000 | Rubber-stamped |

A 2,000-line PR does not get a better review than a 200-line one; it gets a *worse* one, plus a false sense of oversight. Push back on size — that's a legitimate review comment.

**Refactoring must be a separate commit from behavior changes.** A diff that mixes a rename across 40 files with a one-line logic change hides the logic change completely.

## As the Author

- [ ] Review your own diff first. You'll catch half of it.
- [ ] Write a description that says **why**, not just what.
- [ ] Keep it under ~400 lines. Split it if it's bigger.
- [ ] Separate refactors from behavior changes.
- [ ] Make sure CI is green *before* asking for a review.
- [ ] Respond to every comment — even `Done.` closes the loop.
- [ ] Don't take it personally. The code is not you.

## When You Disagree

Disagree once, with a reason. If the author pushes back with a reason of their own and it's a *judgment call* rather than a correctness issue, defer — and if it turns out to matter, you now have evidence for the next conversation.

Escalate only for: correctness bugs, security issues, data loss, or an API you'll be stuck with. Not for style. Style belongs in the linter, and if it isn't in the linter, it isn't a rule.

## Metrics That Matter

| Metric | Healthy |
|--------|---------|
| Time to first review | < 4 hours |
| PR size | < 400 lines |
| Review rounds | 1–2 |
| Comments per 100 lines | 2–5 (0 means nobody read it) |

Zero comments on a large PR is not a sign of great code. It's a sign of a rubber stamp.

## Related

- [clean-code-principles.md](clean-code-principles.md) — the standards being reviewed against
- [code-smells.md](../refactoring/code-smells.md) — what to look for
- [golangci-lint.md](../linting/golangci-lint.md) — automating everything above
- [error-handling.md](../errors/error-handling.md) — the most-reviewed area in Go
- [typed-boundaries.md](../patterns/typed-boundaries.md) — the `map[string]any` checks above
- [utility-functions.md](../patterns/utility-functions.md) — the thin-wrapper and helper checks above
