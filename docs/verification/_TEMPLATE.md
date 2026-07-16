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
- [ ] `make gates` (R-TAGPATH + R-NOREPLACE) → expected: all `ok`
- [ ] <other charter invariants relevant at this milestone>

### 5. Break-it-on-purpose (negative tests)
Confirm the guardrails fail loudly, not silently.
```
$ <sabotage command>
<expected error + non-zero exit>
```

### 6. The release is real, not just tagged (R-LEDGER-006)
**Run this from a scratch directory with no `go.work`.** A local tag is
indistinguishable from a published one in `git tag -l`; a workspace hides an
unfetchable dependency. This step is what separates a release from a claim — M0
reported four tags that could never be fetched.
```
$ cd "$(mktemp -d)"
$ go install github.com/zephos-zero/memkit/memkit@<version>
$ memkit version
memkit v<version>
```
- [ ] The published version resolves and the binary reports the tagged version
- [ ] All module tags at the release commit share one version (R-LOCKSTEP)

## Result
- [ ] Every step above produced its expected output
- [ ] Negative tests failed loudly as expected
- [ ] Exit gate green: `make lint` + `make test` + `make gates`
- [ ] Merged to `main`, released, and the release proven from a clean clone

**Verified by:** <name> — **date:** <YYYY-MM-DD>
