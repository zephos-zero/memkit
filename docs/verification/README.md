# Manual verification guides

One guide per milestone: `M<N>-verification.md` (M9 splits into `M9a/M9b/M9c`; Productionizing
appends to `P-verification.md`).

## The rule that governs this directory

A milestone's verification guide is written **only after that milestone's human review gate is
approved** — never before. It documents the *reviewed-and-corrected* product, so writing it
pre-review would capture a shape the reviewer may still change. See the two-gates section in
[`../../CLAUDE.md`](../../CLAUDE.md) and the per-milestone checklist in
[`../../milestone.md`](../../milestone.md).

## What a guide is

A **from-scratch, copy-pasteable** procedure a human runs by hand to confirm that the **whole
product as it stands at this milestone works end to end** — not just the milestone's new
feature, but everything built through it, cumulatively. Start from a clean checkout / empty
store; every step lists the exact command and the exact expected output; the reader should
never have to guess.

Distinct from the playbook's per-milestone "Manual test — expect this" (a quick self-check
during implementation): the verification guide is the **cumulative, product-level acceptance
walk-through** of the reviewed build. It also folds in that milestone's playbook manual test.

Use [`_TEMPLATE.md`](_TEMPLATE.md) as the starting shape.
