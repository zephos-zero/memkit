---
name: sonarqube
description: "SonarQube for Go: history, a dashboard non-engineers will read, and a merge-blocking quality gate, but a thinner Go rule set than staticcheck and golangci-lint. Use when an org wants trend reporting and gates, not deeper detection."
phase: [verify]
category: code-quality/static-analysis
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# SonarQube

## Overview

SonarQube adds three things the Go-native tools don't: **history** (quality trends over time), **a dashboard** non-engineers will actually look at, and **a quality gate** that can block a merge. What it does *not* do is out-analyze `staticcheck` and `golangci-lint` — its Go rule set is thinner than theirs.

So use it as a **reporting and governance layer on top of** the Go tools, not as a replacement for them. If you don't need history or an org-wide dashboard, you probably don't need SonarQube at all.

## Configure

```properties
# sonar-project.properties
sonar.projectKey=acme_billing
sonar.projectName=Billing Service
sonar.sources=.
sonar.exclusions=**/*_test.go,**/vendor/**,**/*.pb.go,**/mocks/**

sonar.tests=.
sonar.test.inclusions=**/*_test.go

# Feed Sonar the output of the real Go tools
sonar.go.coverage.reportPaths=coverage.out
sonar.go.govet.reportPaths=govet-report.out
sonar.go.golangci-lint.reportPaths=golangci-lint-report.xml

sonar.sourceEncoding=UTF-8
```

The `reportPaths` lines are the important part. You run the Go tools; Sonar ingests and tracks their findings. Without them you get Sonar's weaker built-in rules and a coverage number of zero.

## Generate the Reports

```bash
# Coverage
go test -race -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...

# golangci-lint, in a format Sonar reads
golangci-lint run --output.checkstyle.path=golangci-lint-report.xml

# go vet
go vet ./... 2> govet-report.out || true
```

Note the `|| true` on `go vet` — you want the report even when it finds something, since the *gate* decides whether that fails the build, not the shell.

## CI

```yaml
# .github/workflows/sonar.yml
name: sonar

on:
  push:
    branches: [main]
  pull_request:

jobs:
  sonar:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0     # Sonar needs history for new-code detection

      - uses: actions/setup-go@v5
        with:
          go-version: '1.24'

      - name: Test with coverage
        run: go test -race -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...

      - name: Lint
        run: golangci-lint run --output.checkstyle.path=golangci-lint-report.xml || true

      - uses: SonarSource/sonarqube-scan-action@v4
        env:
          SONAR_TOKEN: ${{ secrets.SONAR_TOKEN }}
          SONAR_HOST_URL: ${{ secrets.SONAR_HOST_URL }}

      - uses: SonarSource/sonarqube-quality-gate-action@v1
        timeout-minutes: 5
        env:
          SONAR_TOKEN: ${{ secrets.SONAR_TOKEN }}
```

`fetch-depth: 0` is required. Without full history, Sonar can't tell new code from old, and the new-code gate — the only one worth having — won't work.

## The Quality Gate — Gate New Code Only

This is the single most important configuration decision, and the default gets it right: **apply the gate to new code, not to the whole project.**

```yaml
# Quality Gate: "Clean as You Code"
Conditions on New Code:
  Coverage:                  >= 80%
  Duplicated Lines:          <= 3%
  Maintainability Rating:    A
  Reliability Rating:        A
  Security Rating:           A
  Security Hotspots Reviewed: 100%
```

A gate on *overall* project metrics is unachievable on any real codebase — you inherit 200k lines at 40% coverage, the gate fails forever, and the team turns it off. A gate on *new* code says "don't make it worse," which is achievable from day one and steadily improves the codebase as it churns.

This is the same ratchet as `golangci-lint --new-from-rev`. See [golangci-lint.md](../linting/golangci-lint.md).

## What Sonar's Own Go Rules Cover

Some genuine value, mostly overlapping the Go tools:

| Category | Example |
|----------|---------|
| Bugs | Unchecked errors, nil dereferences |
| Vulnerabilities | Hardcoded credentials, weak crypto, SQL injection |
| Security Hotspots | Uses of `os/exec`, `crypto/md5`, permissive file modes |
| Code Smells | Cognitive complexity, duplication, dead code |
| Cognitive Complexity | A better metric than cyclomatic — weights nesting |

**Cognitive complexity** is the one metric here that's genuinely worth having and that the Go tools don't give you. It counts nesting depth, so it penalizes the deeply-indented code that cyclomatic complexity scores the same as a flat switch.

```go
// Cyclomatic: 4.  Cognitive: 7 (nesting compounds).
func process(o *Order) error {
    if o != nil {                     // +1
        if o.Valid() {                // +2 (nested)
            for _, i := range o.Items { // +3 (nested)
                if i.Qty > 0 {        // +4 (nested)
                    ...
                }
            }
        }
    }
}

// Cyclomatic: 4.  Cognitive: 4 (flat).
func process(o *Order) error {
    if o == nil {           // +1
        return errNilOrder
    }
    if !o.Valid() {         // +1
        return errInvalid
    }
    for _, i := range o.Items {  // +1
        if i.Qty <= 0 {     // +1
            continue
        }
        ...
    }
}
```

Same cyclomatic score, dramatically different readability. Cognitive complexity captures that; this is the guard-clause style from [error-handling.md](../errors/error-handling.md), measured.

## Suppressing a Finding

```go
// ✅ Specific rule, stated reason
// NOSONAR: S4784 - This regex runs on a fixed internal constant, never user input.
var re = regexp.MustCompile(`^(a+)+$`)
```

Prefer marking a **Security Hotspot as "Safe"** in the Sonar UI over a `NOSONAR` comment — it's reviewable, auditable, and doesn't clutter the source. A bare `NOSONAR` with no reason should fail review.

## Is It Worth It?

**Yes, if** you need cross-team dashboards, quality trends over quarters, a merge gate non-engineers can reason about, or you have a compliance requirement that names it.

**No, if** you're a small team that just wants good code. `golangci-lint` + `staticcheck` + `go test -race -cover` catches strictly more Go-specific problems, runs in seconds, needs no server, and costs nothing. Adding SonarQube on top of them buys reporting, not detection.

Be honest about which situation you're in. A SonarQube instance nobody looks at is worse than no SonarQube, because it creates the appearance of oversight.

## Checklist

- [ ] `golangci-lint` and `go vet` reports are fed into Sonar (not replaced by it)
- [ ] Coverage is imported from `coverage.out`
- [ ] `fetch-depth: 0` is set so new-code detection works
- [ ] The quality gate applies to **new code**, not the whole project
- [ ] Generated code and vendor are excluded
- [ ] Security hotspots are reviewed, not blanket-suppressed
- [ ] Every `NOSONAR` names a rule and states a reason
- [ ] The dashboard is actually used by someone

## Related

- [golangci-lint.md](../linting/golangci-lint.md) — the tool doing the real detection
- [staticcheck.md](staticcheck.md) — deeper Go analysis than Sonar's rules
- [code-coverage.md](code-coverage.md) — the coverage Sonar imports
