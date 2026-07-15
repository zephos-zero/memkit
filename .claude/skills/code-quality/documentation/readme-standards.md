---
name: readme-standards
description: "READMEs for Go projects: library vs application structure, the first screen that decides adoption, compilable examples, config as a table, and ADRs. Use when writing or fixing a project README. godoc answers `what does this do`; the README answers `should I use this`."
phase: [design, maintain]
category: code-quality/documentation
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# README Standards

## Overview

A Go library has two front doors: `pkg.go.dev` (generated from your doc comments) and the README. They serve different readers. The README answers *"should I use this, and how do I start?"*; godoc answers *"what does this function do?"*.

Don't duplicate godoc in the README — it will drift, and the generated version is always right. Link to it.

## The First Screen Decides

Someone landing on your repo gives you about fifteen seconds. In that space they need: what it is, whether it's maintained, and what it looks like to use.

````markdown
# retry

[![Go Reference](https://pkg.go.dev/badge/github.com/acme/retry.svg)](https://pkg.go.dev/github.com/acme/retry)
[![CI](https://github.com/acme/retry/actions/workflows/ci.yml/badge.svg)](https://github.com/acme/retry/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/acme/retry)](https://goreportcard.com/report/github.com/acme/retry)

Retry policies with exponential backoff, jitter, and context cancellation.

```go
p := retry.Policy{MaxAttempts: 5, Base: 100 * time.Millisecond}

err := p.Do(ctx, func() error {
    return client.Send(ctx, msg)
})
```

## Install

```bash
go get github.com/acme/retry
```
````

One sentence, one runnable example, one install command. That's the first screen, and for a small library it may be 80% of the README.

The **Go Reference badge is not optional** — it's the primary way people navigate to your actual API docs.

## Structure

### For a Library

```markdown
# name
[badges]
One-sentence description.
[minimal example]

## Install
## Usage          ← the 2-3 things people actually do
## Documentation  ← link to pkg.go.dev; do not restate it
## Compatibility  ← Go version, semver policy
## Contributing
## License
```

### For a Service

```markdown
# name
One-sentence description.

## Quick Start    ← how do I run this locally, right now?
## Configuration  ← env vars, flags
## Architecture   ← a diagram if it earns one
## Development    ← build, test, lint
## Deployment
## Runbook        ← or a link; on-call needs this
## License
```

The library README sells; the service README operates. Don't confuse them — nobody is choosing whether to "adopt" your internal service, so drop the sales pitch and tell them how to run it.

## Every Example Must Compile

A README example that doesn't compile is worse than no example — it's a trap, and it's the first impression.

```go
// ❌ Bad - Where does ctx come from? What's the import path? Does Do
// return an error? A copy-paste of this does not build.
p := retry.Policy{}
p.Do(func() { send() })
```

```go
// ✅ Good - Complete, correct, and compiles
import (
    "context"
    "time"

    "github.com/acme/retry"
)

p := retry.Policy{
    MaxAttempts: 5,
    Base:        100 * time.Millisecond,
}

if err := p.Do(ctx, func() error {
    return client.Send(ctx, msg)
}); err != nil {
    return fmt.Errorf("send: %w", err)
}
```

**The best fix is to not write examples in Markdown at all.** Write them as `Example` functions — the compiler checks them, `go test` runs them, and they render on `pkg.go.dev` automatically. Then the README example is one you've copied from code that is verified on every commit.

See [godoc.md](godoc.md).

## Configuration: Document It as a Table

For a service, this is the section people actually read, and an undocumented env var is a production incident waiting to happen.

```markdown
## Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `HTTP_LISTEN_ADDR` | `:8080` | Address to listen on |
| `DATABASE_URL` | — | **Required.** Postgres DSN |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `READ_TIMEOUT` | `5s` | HTTP read timeout |
| `SHUTDOWN_GRACE` | `30s` | Time allowed for in-flight requests to finish |
```

Mark required values explicitly. Give every default. If a value has non-obvious consequences (a shutdown grace shorter than your longest request will drop traffic), say so.

## State Compatibility

Go users need two facts, and they're both easy to forget.

```markdown
## Compatibility

Requires Go 1.22 or later.

This module follows [semantic versioning](https://semver.org). The exported
API is stable within a major version; `internal/` packages are not covered
by that promise and may change at any time.
```

The `internal/` caveat matters — it's the difference between "I can rely on this" and "I got burned by a patch release."

## Development

Make the first commit possible in one command. A contributor blocked on setup is a contributor you lost.

````markdown
## Development

```bash
make setup    # install tools + git hooks
make test     # go test -race ./...
make lint     # golangci-lint run
make fmt      # gofumpt + goimports
```
````

Back it with a real `Makefile`:

```makefile
.PHONY: setup
setup:
	go install mvdan.cc/gofumpt@latest
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.1.6
	lefthook install

.PHONY: test
test:
	go test -race -coverprofile=coverage.out ./...

.PHONY: lint
lint:
	golangci-lint run

.PHONY: fmt
fmt:
	gofumpt -w .
```

## Beyond the README

| File | Purpose |
|------|---------|
| `CONTRIBUTING.md` | How to propose a change; what CI expects |
| `CHANGELOG.md` | Notable changes per release (Keep a Changelog) |
| `SECURITY.md` | How to report a vulnerability, privately |
| `LICENSE` | Required. Without it, nobody can legally use your code |
| `CODEOWNERS` | Auto-assigns reviewers |
| `doc.go` | The package comment, when it's long |
| `ARCHITECTURE.md` | For a service: how the pieces fit |
| `docs/adr/` | Architecture Decision Records — why, not what |

A `LICENSE` file is not optional for anything public. Code without a license is legally unusable by default, no matter how permissive your intent.

## ADRs: Record the Why

Code shows *what* you decided. An ADR records *why*, and — crucially — **what you rejected**. That's the part nobody can reconstruct later.

```markdown
# ADR-0004: Use Postgres advisory locks for job leasing

## Status
Accepted (2026-03-11)

## Context
Multiple workers poll the same job table. Two workers claiming the same
job would double-charge a customer, so leasing must be exactly-once.

## Decision
Use `pg_try_advisory_xact_lock` keyed on the job ID.

## Alternatives Considered
- **Redis + Redlock** — adds a dependency, and Redlock's correctness under
  partition is contested. We would be adding a system to solve a problem
  the database we already run can solve.
- **`SELECT ... FOR UPDATE SKIP LOCKED`** — works, but holds a row lock for
  the whole job duration, which blocks vacuum on a hot table.

## Consequences
+ No new infrastructure.
+ The lease is released automatically if a worker dies (transaction ends).
− Ties us to Postgres; a move to MySQL would need a rewrite here.
− Advisory lock keys are global, so the job ID must be unique across tables.
```

The **Alternatives Considered** section is the one with lasting value. Six months on, someone will propose Redis, and this is the document that answers them.

## Anti-Patterns

| Anti-pattern | Why it fails |
|--------------|--------------|
| Restating godoc in the README | Drifts immediately; godoc is generated and correct |
| Examples that don't compile | The first thing a new user hits |
| No install command | The single most-searched line |
| A wall of badges | Four is plenty; nobody reads twelve |
| No license | Legally unusable |
| Undocumented env vars | A production incident in waiting |
| A stale "Roadmap" section | Signals abandonment more than an empty README does |
| Screenshots of code | Unsearchable, uncopyable, inaccessible |

## Checklist

- [ ] One sentence at the top says what it is
- [ ] A runnable example is on the first screen
- [ ] The `pkg.go.dev` badge links to the API docs
- [ ] `go get` install line is present
- [ ] Every example compiles (ideally copied from an `Example` function)
- [ ] The README links to godoc rather than restating it
- [ ] Minimum Go version is stated
- [ ] Semver / stability policy is stated
- [ ] Every config value is in a table with its default, required ones marked
- [ ] `make setup` gets a new contributor to a passing build
- [ ] `LICENSE` exists
- [ ] Significant decisions are captured as ADRs, with alternatives

## Related

- [godoc.md](godoc.md) — the API documentation the README links to
- [code-comments.md](code-comments.md) — documentation inside the code
- [technical-debt.md](../practices/technical-debt.md) — ADRs for recording tradeoffs
