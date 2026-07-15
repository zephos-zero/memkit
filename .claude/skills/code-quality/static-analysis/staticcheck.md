---
name: staticcheck
description: "staticcheck, the deepest Go analyzer: dead code, impossible conditions, misused stdlib, and the SA/S1/ST check families. Low false-positive rate; worth running on every project. Use when you want analysis beyond what go vet covers."
phase: [verify]
category: code-quality/static-analysis
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# staticcheck

## Overview

`staticcheck` is the most capable static analyzer in the Go ecosystem. Where `go vet` is deliberately conservative — it only reports things that are almost certainly bugs — `staticcheck` goes further: dead code, impossible conditions, misused standard library APIs, and a large catalogue of correctness patterns `vet` won't touch. It has a low false-positive rate and is worth running on every project.

## Install and Run

```bash
go install honnef.co/go/tools/cmd/staticcheck@latest

staticcheck ./...
staticcheck -checks=all ./...
staticcheck -explain SA1019       # what does this check mean?
```

In `golangci-lint` (where it absorbed `gosimple` and `stylecheck` as of v2):

```yaml
linters:
  enable:
    - staticcheck
  settings:
    staticcheck:
      checks:
        - all
        - -ST1000    # package comment on every file — noisy
        - -ST1003    # naming — revive's var-naming covers it
```

## The Check Families

| Prefix | Family | Value |
|--------|--------|-------|
| **SA** | Correctness / bugs | **The important one.** Real defects. |
| **S1** | Simplifications | Formerly `gosimple`. Safe, mechanical. |
| **ST** | Style | Formerly `stylecheck`. Naming, docs. |
| **QF** | Quickfixes | Refactorings the editor can apply |
| **U1** | Unused code | Formerly `unused` |

If you enable nothing else, enable **SA**. Those are bugs.

## The SA Checks Worth Knowing

### SA1019 — Deprecated API

```go
// ❌ SA1019: ioutil.ReadFile is deprecated
data, err := ioutil.ReadFile(path)

// ✅
data, err := os.ReadFile(path)
```

This one keeps a codebase from quietly rotting. `ioutil` is fully deprecated; `os` and `io` absorbed everything.

### SA4006 — A Value Is Never Read

```go
// ❌ SA4006: this value of err is never used
u, err := load(id)
u, err = refresh(u)   // the first err is discarded unchecked
if err != nil { ... }
```

A common shape of "I forgot to check the first error."

### SA4010 — Result of `append` Never Used

```go
// ❌ SA4010: this result of append is never used
append(users, u)      // does nothing at all

// ✅
users = append(users, u)
```

### SA9003 — Empty Branch

```go
// ❌ SA9003: empty branch
if err != nil {
}
```

### SA5001 — Deferring Before the Error Check

```go
// ❌ SA5001: should check returned error before deferring resp.Body.Close()
resp, err := http.Get(url)
defer resp.Body.Close()   // resp is nil on error → panic
if err != nil {
    return err
}
```

### SA2002 / SA2003 — Misused Locks and Test Fatals

```go
// ❌ SA2002: the goroutine calls T.Fatal, which must be called from the
// test goroutine — it calls runtime.Goexit and the test may still pass
go func() {
    t.Fatal("boom")
}()

// ❌ SA2001: empty critical section — the Unlock is immediate
mu.Lock()
mu.Unlock()
```

### SA6005 — Inefficient String Comparison

```go
// ❌ SA6005: should use strings.EqualFold instead
if strings.ToLower(a) == strings.ToLower(b) {   // two allocations

// ✅
if strings.EqualFold(a, b) {
```

### SA1029 — A String Key in `context.WithValue`

```go
// ❌ SA1029: should not use built-in type string as key for value
ctx = context.WithValue(ctx, "userID", id)   // collides with any other package

// ✅
type userIDKey struct{}
ctx = context.WithValue(ctx, userIDKey{}, id)
```

See [context.md](../concurrency/context.md).

### SA1012 — A nil Context

```go
// ❌ SA1012: do not pass a nil Context
doWork(nil)

// ✅
doWork(context.TODO())
```

### SA4009 / SA4017 — Discarded Work

```go
// ❌ SA4017: result of strings.TrimSpace is never used.
// Strings are immutable — this line does nothing.
strings.TrimSpace(s)

// ✅
s = strings.TrimSpace(s)
```

## The S1 Simplifications

Mechanical, safe, and they make code read better. A representative sample:

```go
// ❌ S1000: should use a simple channel receive
select {
case x := <-ch:
    _ = x
}
// ✅
x := <-ch

// ❌ S1002: should omit comparison to bool constant
if ok == true {
// ✅
if ok {

// ❌ S1005: should write `for range x` instead of `for _ = range x`
for _ = range items {
// ✅
for range items {

// ❌ S1008: should use `return cond` directly
if x > 5 {
    return true
}
return false
// ✅
return x > 5

// ❌ S1021: should merge the declaration with the assignment
var buf bytes.Buffer
buf = bytes.Buffer{}
// ✅
var buf bytes.Buffer

// ❌ S1028: should use fmt.Errorf
errors.New(fmt.Sprintf("bad %s", s))
// ✅
fmt.Errorf("bad %s", s)

// ❌ S1030: should use buf.String()
string(buf.Bytes())
// ✅
buf.String()
```

## The ST Style Checks

More opinionated, and where most of the noise lives. Enable selectively.

| Check | Rule | Verdict |
|-------|------|---------|
| ST1003 | Naming (initialisms: `userID`, not `userId`) | ✅ Good — but `revive`'s `var-naming` overlaps; pick one |
| ST1005 | Error strings: lowercase, unpunctuated | ✅ Enable |
| ST1008 | `error` is the last return value | ✅ Enable |
| ST1012 | Error vars named `ErrFoo` | ✅ Enable |
| ST1016 | Consistent receiver names | ✅ Enable |
| ST1000 | Package comment on every file | ❌ Noisy — disable |
| ST1020/21/22 | Doc comment on every exported thing | ⚠️ Good for a library, oppressive for an app |

```yaml
# A sensible ST configuration
staticcheck:
  checks:
    - all
    - -ST1000    # package comment on every file
    - -ST1003    # naming — revive covers it
```

## Suppressing a Check

Use a line-level directive with a reason. An unexplained suppression is a finding with the evidence deleted.

```go
// ❌ Bad - No reason
//lint:ignore SA1019 whatever
old.Deprecated()

// ✅ Good - Specific, justified, and removable when the reason expires
//lint:ignore SA1019 The v2 API lands in Q3; tracked in ISSUE-4412.
old.Deprecated()
```

File-level, for generated or vendored code:

```go
//lint:file-ignore SA1019 Generated by protoc; not ours to fix.
```

Through `golangci-lint`, use `//nolint:staticcheck // reason` instead — and turn on `nolintlint` to require the reason.

## Where It Sits

| Tool | Depth | False positives | Speed |
|------|-------|-----------------|-------|
| `go vet` | Conservative — near-certain bugs | Almost none | Fast |
| `staticcheck` | Deep — bugs + dead code + misuse | Low | Moderate |
| `gocritic` | Broad — style, perf, diagnostics | Some | Moderate |
| `golangci-lint` | Runs all of the above | Configurable | Parallel |

They overlap a little and complement each other a lot. Run all of them through `golangci-lint` and you pay the type-checking cost once.

## CI

```yaml
- name: staticcheck
  uses: dominikh/staticcheck-action@v1
  with:
    version: "latest"
    install-go: false
```

Or just let `golangci-lint` run it, which is what the baseline config in [assets/.golangci.yml](../assets/.golangci.yml) does.

## Checklist

- [ ] `staticcheck` runs in CI (directly or through `golangci-lint`)
- [ ] All **SA** checks are enabled
- [ ] **S1** simplifications are enabled
- [ ] **ST** checks are enabled selectively (not ST1000)
- [ ] Every `//lint:ignore` names a check and states a reason
- [ ] SA1019 findings are triaged, not blanket-suppressed
- [ ] The version is pinned in CI

## Related

- [go-vet.md](../linting/go-vet.md) — the conservative baseline
- [golangci-lint.md](../linting/golangci-lint.md) — running them together
- [race-detector.md](race-detector.md) — the dynamic analysis static tools can't do
