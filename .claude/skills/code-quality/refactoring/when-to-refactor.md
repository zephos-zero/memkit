---
name: when-to-refactor
description: "The decision framework: refactor when churn times complexity justifies it and you're about to change the code anyway; the rule of three, a decision matrix, sizing. Use to decide whether to refactor at all. Refactoring is an investment, not a virtue."
phase: [maintain]
category: code-quality/refactoring
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# When to Refactor

## Overview

Refactoring is not a virtue in itself. It's an investment, and like any investment it can be badly timed, oversized, or made in the wrong thing. The question is never "is this code ugly?" — it's **"is this ugliness costing me, and will refactoring cost less?"**

## The Rule of Three

1. **First time**: just write it.
2. **Second time**: wince, and duplicate it anyway.
3. **Third time**: now refactor.

Two similar pieces of code are not yet a pattern. They're a coincidence, and abstracting a coincidence produces the wrong abstraction — one that has to be bent, parameterized, and flagged the moment the third case turns out to be different.

> Duplication is far cheaper than the wrong abstraction. — Sandi Metz

The third occurrence is the first honest evidence of what actually varies.

```go
// Two similar validators. This is NOT yet a reason to abstract —
// they may well diverge, and forcing them together now means every
// future change has to serve both.
func validateUser(u *User) error { ... }
func validateOrder(o *Order) error { ... }
```

## The Real Trigger: You're About to Change It

The highest-value refactoring is the one you do *immediately before* a change, to make that change easy.

> Make the change easy, then make the easy change. — Kent Beck

```
Refactor when:  I need to add a feature here, and the current shape fights me.
Don't refactor: I noticed this file is ugly. (It's been ugly for two years
                and cost nobody anything.)
```

This is the whole framework. Ugly code that nobody touches is not a problem — it's just ugly. Ugly code in the file you open every week is a tax you pay repeatedly.

## Refactor When

| Trigger | Why |
|---------|-----|
| **About to add a feature here** | Reshape first, then the feature is small |
| **Third duplication** | The pattern is now real |
| **You just debugged it** | You have the context loaded; it will never be cheaper |
| **A bug was caused by the structure** | The shape is producing defects |
| **A new hire couldn't follow it** | Onboarding cost, forever |
| **It's a high-churn file** | The cost is paid on every change |
| **The test needs six mocks** | The design has too many dependencies |
| **You can't write a test for it** | Untestable is a structural defect, not a testing problem |

That last one deserves weight. "I can't test this without a database" is not a testing problem — it's the code telling you the pure logic is welded to the I/O. See [extract-function.md](extract-function.md).

## Don't Refactor When

| Situation | Why not |
|-----------|---------|
| **There are no tests** | You have no safety net. Write tests first. |
| **You're mid-feature** | Two risky things at once; neither is reviewable |
| **The deadline is tomorrow** | Refactor after, and actually schedule it |
| **The code is stable and untouched** | It costs nothing. Leave it. |
| **It's being deleted next quarter** | Effort on a dead branch |
| **Just to match your preference** | Not a reason. Consistency ≠ your style. |
| **You don't understand it yet** | Read it first. Refactoring is not a reading strategy. |
| **It's a vendored dependency** | Upstream it, or wrap it |

### The Stable-Code Rule

Code that is ugly, well-tested, and hasn't changed in three years is **not technical debt**. It's a paid-off asset. Debt is only debt if it's charging you interest — and code nobody touches charges nothing.

Check before you refactor:

```bash
# How often does this file actually change?
git log --since="1 year ago" --oneline -- internal/billing/legacy.go | wc -l

# Which files churn the most? (These are where refactoring pays.)
git log --since="6 months ago" --name-only --pretty=format: \
  | grep '\.go$' | sort | uniq -c | sort -rn | head -20
```

High churn × high complexity is the hotspot. That intersection is where refactoring returns real value; a complex file with zero churn is not on the list.

## The Decision Matrix

| | Low churn | High churn |
|--|-----------|------------|
| **Simple** | Leave it | Leave it |
| **Complex** | **Leave it** — it costs nothing | **Refactor** — this is where the money is |

The top-right and bottom-left are the two cells people get wrong. Complex-but-static code gets refactored because it *looks* bad; simple-but-hot code gets ignored because it looks fine. Spend your effort in the bottom-right.

## The Boy Scout Rule, Bounded

Leave the code better than you found it — **within the blast radius of your change.**

```go
// ✅ Good - You're already in this function. These are free.
// - Rename `d` to `timeout`
// - Add a missing error wrap
// - Extract a 15-line block you had to read anyway
// - Delete a stale comment

// ❌ Bad - You came to fix a typo in one handler.
// - Restructuring the whole package
// - Renaming a widely-used exported type
// - "While I was in there, I also..."
```

The second list makes your diff unreviewable, and a reviewer who can't see the actual fix will either rubber-stamp it or bounce it. Both are bad outcomes.

**Keep the refactor in a separate commit** — ideally a separate PR when it's more than trivial. A reviewer can skim a purely mechanical diff in seconds and then focus their real attention on the one-line behavior change.

## Sizing

| Scope | Approach |
|-------|----------|
| A function | Just do it, in the same PR, separate commit |
| A type | Separate commit, same PR |
| A package | Separate PR |
| Cross-package | Separate PR per step; never one big-bang |
| The architecture | An ADR first, then incremental PRs |

**Never do a big-bang rewrite.** It cannot be reviewed, it cannot be bisected, it blocks everyone else's work, and it will be abandoned 60% of the way through. Every large refactoring must be decomposable into steps that each leave the build green.

### Refactoring Incrementally

Change the shape while keeping both versions working, then migrate, then delete.

```go
// Step 1: Add the new API alongside the old one.
func (s *Store) Get(id string) (*User, error) {           // old
    return s.GetContext(context.Background(), id)
}

func (s *Store) GetContext(ctx context.Context, id string) (*User, error) {  // new
    ...
}

// Step 2: Deprecate the old one. staticcheck's SA1019 now flags every caller.
// Deprecated: Use GetContext. Get will be removed in v3.
func (s *Store) Get(id string) (*User, error)

// Step 3: Migrate callers, package by package, over several PRs.

// Step 4: Delete the old API in the next major version.
```

Every step ships. Nothing is ever half-migrated in `main`.

## Prerequisites

**Tests must pass before you start.** Non-negotiable — without them you aren't refactoring, you're rewriting and hoping.

If there are no tests, that's the first task:

```bash
go test ./...                                   # green?
go test -race ./...                             # green under race?
go test -coverprofile=c.out ./internal/billing  # what's actually covered?
go tool cover -html=c.out                       # what's NOT?
```

Write **characterization tests** first — tests that pin the *current* behavior, bugs and all. You're not asserting the behavior is right; you're asserting it doesn't change while you move the code around.

```go
// A characterization test: locks in what the code does today, so a
// refactoring that accidentally changes it fails loudly.
func TestComputeTotal_Characterization(t *testing.T) {
    got := computeTotal(legacyFixture())
    if got != 104_97 {   // whatever it currently returns
        t.Errorf("computeTotal() = %d, want %d", got, 104_97)
    }
}
```

## Verifying You Didn't Break It

```bash
go test ./...              # tests pass, and were NOT modified
go test -race ./...
go vet ./...
golangci-lint run
```

The strongest signal: **the tests didn't change.** If you had to edit a test to make it pass, you changed behavior — which may be fine, but it's not a refactoring, and it should be reviewed as a behavior change.

For a pure-logic refactor, you can prove equivalence directly:

```bash
# Fuzz the old and new implementations against each other
go test -fuzz=FuzzEquivalence -fuzztime=60s
```

```go
func FuzzEquivalence(f *testing.F) {
    f.Fuzz(func(t *testing.T, cents int64, qty int) {
        old := computeTotalOld(cents, qty)
        new := computeTotalNew(cents, qty)
        if old != new {
            t.Errorf("divergence: old=%d new=%d (cents=%d qty=%d)",
                old, new, cents, qty)
        }
    })
}
```

That's the highest-confidence refactoring verification available, and it's cheap.

## Measuring Whether It Worked

Don't claim success from vibes. If the refactoring was worth doing, something should be measurably better:

- The feature you were about to write got smaller.
- The test needs fewer mocks.
- The cyclomatic/cognitive complexity dropped.
- The file stopped appearing in the churn hotspot list.
- A new engineer read it without asking.

If none of those are true, you rearranged the code and called it progress.

## Checklist

- [ ] There is a concrete reason (a change is coming, or it's a churn hotspot)
- [ ] Not the third-time rule violated — two duplicates is not yet a pattern
- [ ] Tests pass, and cover the code being changed
- [ ] Characterization tests exist where behavior is unclear
- [ ] The scope is bounded to the blast radius of the actual change
- [ ] Refactoring is in its own commit, separate from behavior changes
- [ ] No big-bang rewrite; every step leaves the build green
- [ ] Tests pass afterward, **unmodified**
- [ ] Something is measurably better

## Related

- [boy-scout-rule.md](../practices/boy-scout-rule.md) — bounded opportunistic cleanup
- [technical-debt.md](../practices/technical-debt.md) — tracking what you deferred
- [code-smells.md](code-smells.md) — what you're looking for
- [refactoring-techniques.md](refactoring-techniques.md) — how to do it
