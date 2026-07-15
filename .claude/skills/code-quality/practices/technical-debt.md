---
name: technical-debt
description: "Treating debt literally as a deliberate trade that charges interest: the deliberate/reckless times known/unknown quadrants, Go-specific debt, making it visible, recording the decision. Use when deciding whether to take on or pay down debt."
phase: [maintain]
category: code-quality/practices
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Technical Debt

## Overview

The metaphor is precise and worth taking literally: debt is a **deliberate trade of future cost for present speed**, and it charges **interest**. That gives you the two questions that matter:

1. Was it deliberate? (If not, it's not debt — it's a mistake, or just bad code.)
2. Is it charging interest? (If not, **it is not debt at all**, and paying it down is wasted effort.)

Most things teams call "tech debt" fail the second test. Ugly, stable, well-tested code that nobody touches costs nothing. It is not debt; it's a paid-off asset that happens to be unattractive.

## The Quadrants

Ward Cunningham's distinction, which is the whole framework:

| | **Deliberate** | **Inadvertent** |
|--|---------------|-----------------|
| **Prudent** | "Ship now, fix after launch." *Real debt.* Track it. | "Now we know how it should have been." *Learning.* Refactor. |
| **Reckless** | "No time for tests." *Not debt — negligence.* | "What's a mutex?" *Not debt — a skills gap.* |

Only the top-left is debt in the useful sense: a conscious, reasoned trade. Everything else needs a different response — training, review, or just fixing it.

## Interest Is the Only Thing That Matters

```bash
# Which files change most often? That's where interest accrues.
git log --since="6 months ago" --name-only --pretty=format: \
  | grep '\.go$' | sort | uniq -c | sort -rn | head -20
```

| | Low churn | High churn |
|--|-----------|------------|
| **Simple** | Ignore | Ignore |
| **Complex** | **Ignore — costs nothing** | **← Pay this down** |

The bottom-left is where teams waste their refactoring budget: complex code that *looks* terrible but hasn't been opened in two years. It is charging zero interest. Leave it.

The bottom-right is where the money is. That intersection — complex *and* frequently changed — is the only place a refactor reliably pays for itself.

## Go-Specific Debt

These accumulate quietly and get expensive:

| Debt | Interest it charges |
|------|--------------------|
| **Missing `context.Context`** | Every call is uncancellable. Adding it later is a breaking change to every signature in the tree. |
| **Fire-and-forget goroutines** | Cannot shut down cleanly; leaks compound; tests are flaky. |
| **Ignored errors** | Silent failures that surface as corrupt state, far from the cause. |
| **`util` / `common` packages** | Grows without bound; every package imports it; import cycles eventually. |
| **Interface pollution** | Every change touches an interface, a fake, and an impl. |
| **Log-and-return** | Log noise; the same failure reported three times. |
| **Arbitrary channel buffers** | Hidden latency; unbounded memory under load. |
| **No `-race` in CI** | Concurrency bugs reach production, where they look like impossible corruption. |
| **Mutable globals** | Tests can't run in parallel, and they race with each other. |
| **`any` instead of generics** | Type safety abandoned; every caller asserts. |
| **Deprecated stdlib (`ioutil`)** | Rots; blocks Go upgrades. |

**Missing context is the most expensive of these**, and it's worth calling out separately. Adding `ctx context.Context` to a function signature is a breaking change, and it propagates all the way up the call tree. Retrofitting it into a mature codebase is a multi-week project. Adding it on day one is free. Thread context from the start, even if nothing uses it yet.

## Make It Visible

Debt that isn't written down doesn't get paid. It also doesn't get *argued for* — you can't ask for time to fix something nobody has quantified.

### In Code

```go
// ✅ Good - Owner, ticket, cost, and the exit condition
// TODO(ada): N+1 query — one fetch per line item. Costs ~200ms on large
// invoices (p99 is 1.2s, mostly this). Replace with the batch endpoint
// when BILLING-4412 ships.
for _, item := range items {
    price, err := c.fetchPrice(ctx, item.SKU)
    ...
}

// ❌ Bad - Immortal. Nobody will ever act on this.
// TODO: optimize
// FIXME: hack
```

The parts that make a `TODO` actionable: **who** owns it, **what** it costs, **what** unblocks it. Without those it's a note-to-self that will outlive the author's tenure.

### In a Register

Keep a lightweight table in the repo. Not a Jira epic nobody reads — a file next to the code.

```markdown
# Technical Debt

| # | Debt | Interest | Cost to fix | Trigger |
|---|------|----------|-------------|---------|
| 1 | No `ctx` in `store` package | Can't cancel queries; a slow query holds a connection until it completes | 3d | Before we add the timeout SLO |
| 2 | `util` package (14 unrelated funcs) | Every package imports it; nearing an import cycle | 2d | Next time we add to it |
| 3 | Goroutine leak in `poller` | ~40 goroutines/day; restarts weekly | 1d | **Now** — it's paging us |
| 4 | `ioutil` throughout | Blocks the Go 1.25 upgrade | 2h | Before the next Go bump |
| 5 | Old billing calculator | None — untouched in 2 years, fully tested | 5d | **Never.** Not debt. |
```

Row 5 is the important one. Writing "never" next to something is how you stop it from consuming attention in every planning meeting.

## Record the Decision, Not Just the Debt

When you deliberately take on debt, write down *why* — including what you rejected. Six months later, someone will propose the thing you already considered.

```markdown
# ADR-0007: Ship v1 billing without a batch price endpoint

## Status
Accepted (2026-04-02)

## Context
The invoice endpoint fetches prices one SKU at a time (N+1). At our current
invoice sizes (p50 = 3 items) this costs ~15ms. At 100+ items it's ~1.2s.
Fewer than 0.5% of invoices exceed 20 items today.

## Decision
Ship the N+1. Add the batch endpoint when large invoices exceed 5% of volume,
or when p99 latency breaches the 500ms SLO — whichever comes first.

## Alternatives Considered
- **Build the batch endpoint now** — 3 days, and it delays launch. The pricing
  service team would need to prioritize it, which they can't this quarter.
- **Cache prices locally** — prices change hourly; staleness would produce
  incorrect invoices, which is a correctness problem, not a performance one.

## Consequences
+ Ships two weeks earlier.
− p99 latency will degrade as enterprise customers (large invoices) onboard.
− Tracked as DEBT-1. Trigger conditions above are monitored on the billing
  dashboard, with an alert at 4% large-invoice volume.
```

That **Alternatives Considered** section is the durable value. It's what turns "why on earth did they do it this way" into "ah, that was reasonable, and here's what changed."

## Pay It Down

### Continuously — the Default

The Boy Scout Rule handles most debt with no scheduling at all: clean the code you're already touching. This automatically targets high-churn files, which is precisely where the interest is. See [boy-scout-rule.md](boy-scout-rule.md).

### With the Feature — the Best Time

> Make the change easy, then make the easy change. — Kent Beck

Refactor as the first step of the feature that needs it. This is the highest-return moment: you have full context, the work is justified by a deliverable, and nobody has to approve a standalone "cleanup" ticket.

### Scheduled — Only for the Big Items

A debt item large enough to need its own PR gets a ticket like any other work. Not a "cleanup sprint":

- Cleanup sprints are the first thing cut when the deadline moves.
- They touch code nobody has context on, so they're risky and badly reviewed.
- They tend to fix what *looks* worst rather than what *costs* most.

Instead, allocate a standing percentage — ~20% of each cycle — to whatever is currently top of the register. It survives replanning in a way a sprint doesn't.

## Prevent It

Cheaper than paying it. Most of the Go-specific debt above is preventable by tooling, on day one:

```yaml
# .golangci.yml — each of these prevents a category of debt
linters:
  enable:
    - errcheck        # ignored errors
    - contextcheck    # dropped context propagation
    - noctx           # HTTP without a context
    - errorlint       # %v/%w misuse
    - staticcheck     # SA1019 catches deprecated APIs (ioutil)
    - recvcheck       # mixed receivers
```

```yaml
# CI
- run: go test -race ./...     # concurrency bugs, before they ship
```

And two structural decisions that cost nothing at the start and a fortune later:

- **Thread `context.Context` from day one**, even if nothing uses it.
- **Never create a `util` package.** The moment one exists, it grows forever.

## Talking to Non-Engineers

Don't say "the code is messy." Say what it costs, in their units.

```
❌ "The billing package has high coupling and no interfaces."

✅ "Any change to invoicing takes about 3 days instead of 1, because we
    have to update four places by hand and there's no test coverage to
    catch mistakes. Two of the last three billing incidents came from
    this. Three days of work now makes future changes ~1 day and
    removes that failure mode."
```

Interest, principal, and return. That's a business case; "it's messy" is an aesthetic complaint.

## Checklist

- [ ] Debt is deliberate and recorded — not just "code we don't like"
- [ ] Every item has an *interest* estimate; items with none are marked "never"
- [ ] Prioritized by churn × complexity, not by ugliness
- [ ] Every `TODO` has an owner, a ticket, and a trigger
- [ ] Deliberate debt is captured in an ADR, with alternatives
- [ ] Most debt is paid continuously (Boy Scout Rule), not in sprints
- [ ] Large items are refactored as the first step of the feature that needs them
- [ ] Linters prevent whole categories rather than catching instances
- [ ] `context.Context` is threaded from day one
- [ ] No `util` package exists
- [ ] Debt is communicated in cost, not aesthetics

## Related

- [boy-scout-rule.md](boy-scout-rule.md) — continuous, targeted paydown
- [when-to-refactor.md](../refactoring/when-to-refactor.md) — the churn × complexity matrix
- [code-smells.md](../refactoring/code-smells.md) — what the debt looks like
- [readme-standards.md](../documentation/readme-standards.md) — the ADR format
