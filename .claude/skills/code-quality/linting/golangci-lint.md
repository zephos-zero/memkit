---
name: golangci-lint
description: "The linter runner: configuration, which linters earn their keep, exclusions, and adopting on a legacy codebase via --new-from-rev. Use when setting up or tuning lint in a Go project. The standard entry point for CI and pre-commit."
phase: [verify]
category: code-quality/linting
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# golangci-lint

## Overview

`golangci-lint` is the runner, not a linter. It executes dozens of independent analyzers in parallel over a shared type-checked AST, which makes running twenty linters about as fast as running one. It is the standard entry point for Go linting, and it belongs in CI and in your pre-commit hook.

## Install

```bash
# Pin the version — linters add checks between releases, and an unpinned
# install means CI can start failing on a commit that changed nothing.
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.1.6

# Or as a project-local tool (Go 1.24+)
go get -tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.1.6
go tool golangci-lint run
```

## Run

```bash
golangci-lint run                    # the whole module
golangci-lint run ./internal/...     # one subtree
golangci-lint run --fix              # apply autofixes
golangci-lint fmt                    # format only (v2)

golangci-lint run --new-from-rev=HEAD~1   # only newly-introduced issues
golangci-lint linters                     # what's enabled right now
```

The `--new-from-rev` flag is the one that makes adoption possible on a large existing codebase — see *Adopting on a Legacy Codebase* below.

## Configuration

Use the baseline in [assets/.golangci.yml](../assets/.golangci.yml). It's tuned to enforce everything in this skill set: `errcheck` for unhandled errors, `govet`'s `copylocks` for copied mutexes, `errorlint` for `%w` misuse, `contextcheck` for dropped propagation, `recvcheck` for mixed receivers.

Two things to change when you drop it in:

```yaml
formatters:
  settings:
    goimports:
      local-prefixes:
        - github.com/your-org/your-repo   # ← your module path
```

and the version you pin in CI.

### v1 vs v2

golangci-lint v2 restructured the config file. If you're on a v1 config, the differences that bite:

| v1 | v2 |
|----|----|
| *(no version key)* | `version: "2"` at the top |
| `linters-settings:` | `linters.settings:` |
| `linters.disable-all: true` | `linters.default: none` |
| `issues.exclude-rules:` | `linters.exclusions.rules:` |
| `gosimple`, `stylecheck` | merged into `staticcheck` |
| `govet.check-shadowing: true` | `govet.enable: [shadow]` |
| formatters were linters | separate `formatters:` block |

```bash
golangci-lint migrate   # v2 will convert a v1 config for you
```

## The Linters That Matter

Enabling everything produces noise nobody reads. This is the set that earns its keep.

### Correctness — these find real bugs

| Linter | Catches |
|--------|---------|
| `errcheck` | Unchecked error returns |
| `govet` | Copied mutexes, lost cancels, bad printf verbs, shadowing |
| `staticcheck` | A large body of genuine bug patterns (SA****) |
| `ineffassign` | Values assigned and never read |
| `bodyclose` | Leaked HTTP response bodies |
| `sqlclosecheck` | Leaked `sql.Rows` / `sql.Stmt` |
| `nilerr` | `return nil` on a path where `err != nil` |
| `errorlint` | `%v` where `%w` belongs; `==` where `errors.Is` belongs |
| `contextcheck` | A function that drops the caller's context |
| `noctx` | HTTP requests built without a context |
| `predeclared` | Shadowing `len`, `error`, `new`, … |
| `recvcheck` | Mixed pointer/value receivers on one type |
| `makezero` | `make([]T, n)` followed by `append` |

`errcheck` and `govet` alone justify the tool. `govet`'s `copylocks` catches a copied mutex, which is a silent correctness disaster no test will reliably reproduce.

### Style

`revive` (the maintained successor to the deprecated `golint`) and `gocritic` cover naming, initialisms, doc comments, error strings, and early returns. `staticcheck` absorbed `gosimple` and `stylecheck` in v2.

### What to Skip

| Linter | Why |
|--------|-----|
| `lll` | Line length is `gofmt`'s business; a soft 99-char limit is a guideline, not a gate |
| `gochecknoglobals` | Fires on every sentinel error and every `var _ I = (*T)(nil)` |
| `funlen`, `gocyclo` | Arbitrary thresholds; use review, not a linter |
| `wsl` | Whitespace opinions with no correctness value |
| `exhaustruct` | Demands every struct field be set — the opposite of Go's zero-value idiom |
| `depguard` | Useful, but only once you actually have an import policy |
| `fieldalignment` | Real, but noisy; enable per-package when you have millions of a struct |

## Exclusions

Tests earn some latitude, and generated code isn't yours.

```yaml
linters:
  exclusions:
    rules:
      - path: _test\.go
        linters:
          - gosec      # test data is deliberately weak
          - errcheck   # fixture setup
          - noctx

      - path: \.pb\.go$
        linters:
          - all        # generated
```

Suppress a single line with `//nolint`, and **always give a reason** — an unexplained `//nolint` is a linter finding with the evidence deleted.

```go
// ❌ Bad - No reason. Nobody can ever safely remove this.
//nolint:gosec
h := md5.New()

// ✅ Good - Specific linter, stated reason
//nolint:gosec // G401: MD5 is used here for a cache key, not for security.
h := md5.New()
```

Enforce that:

```yaml
linters:
  enable:
    - nolintlint
  settings:
    nolintlint:
      require-explanation: true
      require-specific: true   # //nolint:gosec, never a bare //nolint
```

## Adopting on a Legacy Codebase

Turning on twenty linters against 200k lines produces 4,000 findings and everyone turns it back off. Don't do that.

**Ratchet instead.** Fail only on *newly introduced* problems:

```bash
golangci-lint run --new-from-rev=origin/main
```

```yaml
# CI
- run: golangci-lint run --new-from-rev=origin/main
```

The existing backlog stays, no new debt lands, and you can burn down the old findings one package at a time. Once a linter reaches zero, promote it to a full-repo gate.

## CI

```yaml
# .github/workflows/lint.yml
name: lint

on: [push, pull_request]

jobs:
  golangci:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.24'
      - uses: golangci/golangci-lint-action@v6
        with:
          version: v2.1.6     # pin it
          args: --timeout=5m
```

`golangci-lint-action` caches the analysis between runs, which matters — a cold run on a large module is slow.

## Editor Integration

```json
// .vscode/settings.json
{
  "go.lintTool": "golangci-lint",
  "go.lintFlags": ["--fast-only"],
  "go.lintOnSave": "package",
  "editor.formatOnSave": true,
  "editor.codeActionsOnSave": {
    "source.organizeImports": "explicit"
  }
}
```

`--fast-only` runs just the analyzers that don't need full type information, which keeps save-time feedback under a second. CI runs the full set.

## Troubleshooting

**"typecheck" errors everywhere.** Your code doesn't compile. `golangci-lint` type-checks first; fix the build.

**Timeouts on a big module.** Raise `run.timeout`, and make sure the CI cache is working. A cold cache on a large repo can exceed the default 1m.

**A linter fires on generated code.** Ensure the file carries the standard header — `golangci-lint` recognizes it automatically:

```go
// Code generated by protoc-gen-go. DO NOT EDIT.
```

**Different results locally vs CI.** Version drift. Pin the version in both places.

## Checklist

- [ ] `.golangci.yml` is committed at the repo root
- [ ] The version is pinned, and identical locally and in CI
- [ ] `errcheck`, `govet`, `staticcheck` are enabled at minimum
- [ ] `errorlint`, `contextcheck`, `recvcheck`, `predeclared` are enabled
- [ ] `goimports` `local-prefixes` is set to the module path
- [ ] Every `//nolint` names a linter and states a reason
- [ ] `nolintlint` enforces that
- [ ] Legacy repos gate on `--new-from-rev` rather than the full backlog
- [ ] CI fails the build on any finding

## Related

- [gofmt.md](gofmt.md) — formatting, which linting does not cover
- [go-vet.md](go-vet.md) — what `govet` actually checks
- [staticcheck.md](../static-analysis/staticcheck.md) — the deep analyzer
- [assets/.golangci.yml](../assets/.golangci.yml) — the baseline config
