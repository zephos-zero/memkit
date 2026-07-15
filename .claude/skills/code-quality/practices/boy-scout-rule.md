---
name: boy-scout-rule
description: "Bounded, opportunistic cleanup: leave code better than you found it, but in a separate commit, within a limited blast radius, and knowing when not to. Use when touching code that could be tidied without scope creep."
phase: [maintain]
category: code-quality/practices
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# The Boy Scout Rule

## Overview

> Always leave the campground cleaner than you found it.

Applied to code: when you touch a file, improve it a little. Not a rewrite — a small, safe improvement to the part you were already reading. The value compounds: a codebase where every change leaves things marginally better slowly improves, without anyone ever scheduling a "cleanup sprint."

The rule has a second half that people forget, and it's the important one: **bounded by the blast radius of your change.**

## What Counts as Cleanup

These are cheap, safe, and reviewable. If you were already reading the code, they cost you almost nothing.

```go
// ✅ Rename an unclear variable you had to decode anyway
- d := time.Since(u.l)
+ timeSinceLastLogin := time.Since(u.LastLoginAt)

// ✅ Add the error context that was missing
- return err
+ return fmt.Errorf("charge order %q: %w", o.ID, err)

// ✅ Replace a magic number with the constant you had to go look up
- if u.Age >= 18 {
+ if u.Age >= minimumAge {

// ✅ Fix an initialism the linter would flag in a new file
- func parseUrl(s string) (*url.URL, error)
+ func parseURL(s string) (*url.URL, error)

// ✅ Delete commented-out code
- // oldTotal := 0
- // for _, i := range items {
- //     oldTotal += i.Price
- // }

// ✅ Delete a stale comment that now lies
- // Returns nil if the user is an admin.
  func (u *User) Validate() error

// ✅ Turn a nested block into guard clauses
- if o != nil {
-     if o.Valid() {
-         return submit(o)
-     }
-     return errInvalid
- }
- return errNil
+ if o == nil {
+     return errNil
+ }
+ if !o.Valid() {
+     return errInvalid
+ }
+ return submit(o)

// ✅ Add a missing test for the function you just fixed
// ✅ Add a doc comment to the exported function you had to read the body of
```

## What Does *Not* Count

The rule is not a license to renovate. Each of these turns a reviewable diff into an unreviewable one:

```go
// ❌ Restructuring the package
// ❌ Renaming a widely-used exported type
// ❌ Changing an API signature
// ❌ Swapping the logging library "while I was in there"
// ❌ Reformatting a file you barely touched
// ❌ Rewriting the tests to your preferred style
// ❌ Extracting an interface nobody asked for
// ❌ Upgrading a dependency
```

The test is simple: **would the reviewer be able to find the actual change in the diff?** If your one-line bug fix is buried in a 300-line cleanup, the answer is no, and both changes get worse review as a result.

## Scope: The Blast Radius

Clean what you were already touching. Not the file. Not the package.

```go
// You came here to fix a bug in charge().

func charge(ctx context.Context, id string, cents int64) error {
    // ✅ IN SCOPE — you're reading this function anyway.
    //    Rename the variables, add the error wrap, fix the nesting.
}

func refund(ctx context.Context, id string, cents int64) error {
    // ❌ OUT OF SCOPE — you didn't touch this. It has the same problems.
    //    Note it, file it, move on. It's been fine for two years.
}
```

If the surrounding code is genuinely bad and worth fixing, that's a separate PR — and now it can get the review it deserves instead of riding along unexamined.

## Always a Separate Commit

This is the mechanical discipline that makes the rule work:

```bash
git commit -m "refactor: extract computeTotal, add error context"
git commit -m "fix: charge the discounted total, not the subtotal"
```

Now the reviewer can skim the first commit in ten seconds (it's mechanical — the tests didn't change) and spend their real attention on the second one, which is one line and is where the risk lives.

Mix them into one commit and the reviewer has to reconstruct which changes are behavioral. Most won't; they'll approve.

If a bug is found later, a clean refactor-only commit is also trivially `git revert`-able without losing the fix.

## Fix the Class, Not Just the Instance

When you fix something a linter *could* have caught, consider turning the linter on instead — a rule fixes it everywhere and prevents the next one.

```go
// You just fixed an ignored error by hand.
// Better: enable errcheck, and never review for this again.
```

```yaml
linters:
  enable:
    - errcheck
```

Adopt it without drowning in the backlog:

```bash
golangci-lint run --new-from-rev=origin/main
```

New code must pass; the existing backlog stays until someone touches that file — at which point the Boy Scout Rule handles it. The two practices are designed for each other. See [golangci-lint.md](../linting/golangci-lint.md).

## When Not to Apply It

| Situation | Why not |
|-----------|---------|
| **Hotfix at 2am** | Fix the fire. Clean up tomorrow — and actually do it. |
| **No test coverage** | You have no safety net. Add a test first, or don't touch it. |
| **A file being deleted next sprint** | Effort on a dead branch. |
| **It would balloon the diff** | Split it out. Don't hide the real change. |
| **You don't understand the code** | Read it first. Cleanup is not a reading strategy. |
| **Generated code** | Fix the generator, or leave it. |
| **The PR is already large** | You're past the reviewable limit. Stop. |

## Track What You Skip

Cleanup you decided *not* to do should leave a trace, or it's just a thing you noticed and forgot.

```go
// ✅ Good - Owner, ticket, concrete action, and the cost
// TODO(ada): This N+1 costs ~200ms on large invoices. Replace with the
// batch endpoint when BILLING-4412 ships.
for _, item := range items {
    price, err := c.fetchPrice(ctx, item.SKU)
    ...
}
```

```go
// ❌ Bad - This will outlive everyone who could have fixed it
// TODO: optimize
```

See [technical-debt.md](technical-debt.md).

## Why It Works

The alternative is the **cleanup sprint**, which does not work:

- It's the first thing cut when the deadline moves.
- It touches code nobody has context on, so it's risky and badly reviewed.
- It produces enormous, unreviewable diffs.
- It fixes code that wasn't costing anything, because "worst" is judged on appearance rather than churn.

Boy-scouting is the opposite in every respect: it's continuous, it's free (you were already there), the diffs are small, and — crucially — it *automatically targets the highest-churn code*, because that's the code you keep opening. The files you touch weekly get cleaned weekly. The file nobody has opened since 2019 stays ugly, and that is exactly the right outcome, because it is costing you nothing.

That last property is the whole argument. Refactoring effort should go where change happens, and the Boy Scout Rule routes it there without anyone having to build a churn dashboard.

## Team Norms

Agree on these explicitly, or the rule causes friction:

- Cleanup goes in **its own commit**, always.
- Cleanup stays within the blast radius of the change.
- If cleanup exceeds ~30% of the diff, it becomes its own PR.
- A reviewer may ask for cleanup to be split out — this is not an insult.
- `nit:` comments are non-blocking.
- Nobody is blocked for *not* boy-scouting. It's a habit, not a gate.

## Checklist

- [ ] The cleanup is inside the code you were already changing
- [ ] It's in a separate commit from the behavior change
- [ ] Tests passed before, and pass after — **unmodified**
- [ ] The diff is still small enough to review
- [ ] The real change is still easy to find in the diff
- [ ] Anything skipped got a `TODO` with an owner and a ticket
- [ ] Where a linter could prevent the class of problem, it was enabled

## Related

- [when-to-refactor.md](../refactoring/when-to-refactor.md) — the larger decision framework
- [technical-debt.md](technical-debt.md) — tracking what you deferred
- [code-review-checklist.md](code-review-checklist.md) — keeping diffs reviewable
