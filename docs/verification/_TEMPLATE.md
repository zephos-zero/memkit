# Manual Verification Guide — Milestone <N>: <milestone title>

> Written **after** the M<N> human review gate was approved (review date: <YYYY-MM-DD>).
> Verifies **the full product as it stands at M<N>**, end to end, from a clean state.
> Reviewed/corrected state reflected here: CRs <list> and Rules-Ledger entries <list> applied.

## Scope at this milestone
One paragraph: what a user can do with the product now that M<N> is closed. What is
deliberately *not* here yet (points forward to the next milestone).

## Preconditions
- Tooling: <Go version, docker if needed, etc.>
- Build: `<exact build command>` → expected: `<binaries produced>`
- Clean slate: start from an empty store / fresh temp dir so the walk-through is reproducible.

## Verification steps
Each step: **do this → expect exactly this.** Cover everything built through M<N>, cumulatively.

### 1. <Capability from an earlier milestone still works>
```
$ <command>
<expected output>
```
Expected: <what confirms success>.

### 2. <This milestone's new capability — the headline>
```
$ <command>
<expected output>
```
Expected: <what confirms success>.

### 3. <Cross-cutting / integration check spanning milestones>
```
$ <command>
<expected output>
```

### 4. Decoupling & charter spot-checks (as applicable at M<N>)
- [ ] No pack/store/skill literal leaked into a binary: `<grep command>` → expected: no hits
- [ ] `golangci-lint run ./...` (depguard proves R-CORE) → expected: `0 issues`
- [ ] <other charter invariants relevant at this milestone>

### 5. Break-it-on-purpose (negative tests)
Confirm the guardrails fail loudly, not silently.
```
$ <sabotage command>
<expected error + non-zero exit>
```

## Result
- [ ] Every step above produced its expected output
- [ ] Negative tests failed loudly as expected
- [ ] Exit gate green: `rebar lint` + tests + `golangci-lint`

**Verified by:** <name> — **date:** <YYYY-MM-DD>
