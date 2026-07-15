---
name: pre-commit-hooks
description: "Pre-commit hooks (lefthook, pre-commit, or a plain git hook): keep them fast, check only staged files, and never make them the only gate, since they can be skipped. Use when setting up local checks. CI stays the source of truth."
phase: [verify]
category: code-quality/linting
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Pre-Commit Hooks

## Overview

A pre-commit hook catches the trivial failures — unformatted code, an unchecked error, a typo'd struct tag — in two seconds instead of after a five-minute CI round trip. The discipline that makes hooks tolerable rather than infuriating: **keep them fast, and never let them be the only gate.** CI remains the source of truth, because hooks can be skipped.

## Recommended: Lefthook

`lefthook` is a single Go binary, parallel by default, and has no runtime dependency (unlike Husky, which needs Node).

```bash
go install github.com/evilmartians/lefthook@latest
# or: brew install lefthook

lefthook install   # writes .git/hooks/*
```

```yaml
# lefthook.yml
pre-commit:
  parallel: true
  commands:
    fmt:
      glob: "*.go"
      run: gofumpt -l -w {staged_files}
      stage_fixed: true          # re-stage what the formatter rewrote

    imports:
      glob: "*.go"
      run: goimports -local github.com/acme/billing -w {staged_files}
      stage_fixed: true

    vet:
      glob: "*.go"
      run: go vet ./...

    lint:
      glob: "*.go"
      run: golangci-lint run --fast-only --new-from-rev=HEAD

    tidy:
      glob: "go.mod"
      run: go mod tidy && git diff --exit-code go.mod go.sum

pre-push:
  commands:
    test:
      run: go test -race ./...
```

Two details doing the real work:

- **`stage_fixed: true`** re-stages files the formatter rewrote. Without it, the hook fixes your code, the commit captures the *unfixed* version, and you commit broken formatting anyway.
- **`--fast-only`** runs only the analyzers that don't need full type info, keeping the hook under a second. The full suite runs in CI.

## Alternative: pre-commit

If your team already uses the Python `pre-commit` framework across repos:

```yaml
# .pre-commit-config.yaml
repos:
  - repo: https://github.com/dnephin/pre-commit-golang
    rev: v0.5.1
    hooks:
      - id: go-fmt
      - id: go-vet-mod
      - id: go-mod-tidy

  - repo: https://github.com/golangci/golangci-lint
    rev: v2.1.6
    hooks:
      - id: golangci-lint
```

```bash
pre-commit install
```

It works, but it adds a Python dependency to a Go repo, which is a real cost for a team that otherwise has none.

## Alternative: A Plain Git Hook

No tooling at all. Perfectly reasonable for a small repo.

```bash
#!/bin/sh
# .githooks/pre-commit  —  chmod +x this

set -e

staged=$(git diff --cached --name-only --diff-filter=ACM | grep '\.go$' || true)
[ -z "$staged" ] && exit 0

echo "==> gofumpt"
unformatted=$(gofumpt -l $staged)
if [ -n "$unformatted" ]; then
    echo "Not formatted:"
    echo "$unformatted"
    echo "Run: gofumpt -w ."
    exit 1
fi

echo "==> go vet"
go vet ./...

echo "==> golangci-lint"
golangci-lint run --fast-only --new-from-rev=HEAD
```

Git hooks aren't versioned by default, so point Git at a tracked directory:

```bash
git config core.hooksPath .githooks
```

Add that line to your setup script or `make setup`, or new clones silently get no hooks.

## What Belongs in Which Hook

Budget: **pre-commit under 2 seconds, pre-push under 30.** Past that, people start reaching for `--no-verify`, and then you have no hook at all.

| Hook | Run | Why |
|------|-----|-----|
| **pre-commit** | `gofumpt`, `goimports` | Instant, and auto-fixes |
| | `go vet` (changed pkgs) | Fast, near-zero false positives |
| | `golangci-lint --fast-only` | Sub-second |
| | `go mod tidy` check | Catches a dirty `go.mod` |
| **pre-push** | `go test -race ./...` | Too slow for every commit |
| | `golangci-lint run` (full) | Full type-checking pass |
| **CI only** | Full test suite + coverage | Minutes |
| | Integration / e2e tests | Needs services |
| | Build for all platforms | Slow |

**Never run the full test suite on pre-commit.** It's the single fastest way to get your whole team using `--no-verify` reflexively.

## Only Check Staged Files

A hook that lints the entire repo will fail on code you didn't touch, which is both slow and infuriating.

```yaml
# ✅ Lefthook passes only the staged files
run: gofumpt -l -w {staged_files}

# ✅ And only newly-introduced lint findings
run: golangci-lint run --new-from-rev=HEAD
```

`--new-from-rev=HEAD` is what makes hooks viable on a codebase with an existing lint backlog. See [golangci-lint.md](golangci-lint.md).

## Commit Messages

If you use Conventional Commits, enforce the format rather than reminding people in review:

```yaml
# lefthook.yml
commit-msg:
  commands:
    lint:
      run: |
        head -1 {1} | grep -qE '^(feat|fix|docs|refactor|test|chore|perf|build|ci)(\(.+\))?!?: .{1,72}$' || {
          echo "Commit message must follow Conventional Commits:"
          echo "  feat(store): add TTL eviction"
          exit 1
        }
```

## Escape Hatches

`--no-verify` skips every hook. That's fine — it exists for a reason, and a hook you can't bypass is a hook that will eventually block an emergency fix.

```bash
git commit --no-verify -m "wip"
LEFTHOOK=0 git commit -m "wip"
```

This is *precisely* why CI must re-run everything the hook ran. **Hooks are a convenience, not a gate.** The moment you rely on the hook as your only enforcement, someone commits with `--no-verify` and it lands.

## CI Runs the Same Checks

```yaml
# .github/workflows/ci.yml
name: ci

on: [push, pull_request]

jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0        # --new-from-rev needs history
      - uses: actions/setup-go@v5
        with:
          go-version: '1.24'
          cache: true

      - name: Format
        run: |
          go install mvdan.cc/gofumpt@latest
          test -z "$(gofumpt -l .)" || { gofumpt -l .; exit 1; }

      - name: Tidy
        run: go mod tidy && git diff --exit-code go.mod go.sum

      - name: Vet
        run: go vet ./...

      - uses: golangci/golangci-lint-action@v6
        with:
          version: v2.1.6

      - name: Test
        run: go test -race -coverprofile=coverage.out ./...
```

`go mod tidy && git diff --exit-code` is a small, high-value check: it fails the build if someone added a dependency without tidying, which otherwise causes confusing failures for the next person.

## Onboarding

Make hook setup part of the standard bootstrap, or half the team won't have them.

```makefile
.PHONY: setup
setup:
	go install mvdan.cc/gofumpt@latest
	go install github.com/evilmartians/lefthook@latest
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.1.6
	lefthook install
	@echo "Ready."

.PHONY: lint
lint:
	golangci-lint run

.PHONY: fmt
fmt:
	gofumpt -w .
	goimports -local github.com/acme/billing -w .

.PHONY: test
test:
	go test -race -coverprofile=coverage.out ./...
```

## Troubleshooting

**The hook rewrites files but commits the old version.** You're missing `stage_fixed: true` (lefthook) or a `git add` after the formatter runs.

**The hook is too slow and people bypass it.** Move things to pre-push. Check you're using `--fast-only` and `{staged_files}`, not linting the whole repo.

**"It works for me" but not for a teammate.** Their hooks aren't installed. Add `lefthook install` to `make setup` and make it part of onboarding.

**Hooks don't run at all.** `git config core.hooksPath` may be unset, or `.git/hooks/pre-commit` isn't executable.

## Checklist

- [ ] Hooks are installed by a single documented command (`make setup`)
- [ ] The hook config is committed to the repo
- [ ] Pre-commit runs in under 2 seconds
- [ ] Formatters re-stage the files they fix
- [ ] Only staged files are checked
- [ ] Lint uses `--fast-only` and `--new-from-rev`
- [ ] The full test suite runs on pre-push or CI, never pre-commit
- [ ] CI re-runs every check the hook runs
- [ ] `go mod tidy` cleanliness is verified
- [ ] Nobody depends on hooks as the only gate

## Related

- [golangci-lint.md](golangci-lint.md) — the linter the hook runs
- [gofmt.md](gofmt.md) — the formatter the hook runs
- [go-vet.md](go-vet.md) — fast, high-signal checks
