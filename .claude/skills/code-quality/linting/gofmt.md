---
name: gofmt
description: "Formatting with gofmt/gofumpt/goimports: settled, unconfigurable, format-on-save and never debate it. Use when setting up formatting or asked about style. There is nothing to tune, which is the point."
phase: [verify]
category: code-quality/linting
applies_to: go
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: false
context: inject
version: 1.0.0
---

# Formatting

## Overview

Go formatting is settled. `gofmt` ships with the toolchain, has no configuration, and every Go project on earth uses it. There is nothing to bikeshed — no tabs-vs-spaces debate, no brace-style argument, no `.prettierrc` equivalent to negotiate. This is one of the language's genuinely great decisions, and the correct response is to enable format-on-save and never think about it again.

## The Tools

| Tool | What it does |
|------|--------------|
| `gofmt` | The standard. Ships with Go. Zero config. |
| `goimports` | `gofmt` + adds/removes/groups imports |
| `gofumpt` | A strict superset of `gofmt` — same guarantees, more opinions |
| `gci` | Fine-grained control over import group ordering |
| `golines` | Wraps long lines (`gofmt` never does) |

**Use `gofumpt` + `goimports`.** That's the whole recommendation.

## `gofmt`

```bash
gofmt -l .          # list files that need formatting
gofmt -w .          # rewrite them in place
gofmt -d .          # show the diff
gofmt -l -w ./pkg   # a subtree
```

`gofmt` is not configurable, and that is the feature. Do not look for flags to change its behavior — there aren't any, on purpose.

## `goimports`

`gofmt` plus import management: it adds imports you used, removes ones you didn't, and sorts them into groups.

```bash
go install golang.org/x/tools/cmd/goimports@latest

goimports -l -w .
goimports -local github.com/acme/billing -w .   # a third group for your module
```

The `-local` flag is worth setting. Without it you get two groups:

```go
import (
    "context"
    "fmt"

    "github.com/acme/billing/internal/store"
    "github.com/google/uuid"
    "go.uber.org/zap"
)
```

With `-local github.com/acme/billing`, your own packages separate out:

```go
import (
    "context"
    "fmt"

    "github.com/google/uuid"
    "go.uber.org/zap"

    "github.com/acme/billing/internal/store"
)
```

The Uber style guide asks for two groups (stdlib, then everything else); a third group for first-party code is a common and reasonable extension. Pick one and configure it once — the tool will enforce it forever.

## `gofumpt`

`gofumpt` is `gofmt` with additional rules. Its output is always valid `gofmt` output, so adopting it is safe and reversible.

```bash
go install mvdan.cc/gofumpt@latest
gofumpt -l -w .
```

A sample of what it fixes that `gofmt` leaves alone:

```go
// gofmt allows; gofumpt collapses
var x = []int{
    1, 2, 3,
}
// → var x = []int{1, 2, 3}

// gofmt allows; gofumpt removes the empty lines at block edges
func f() {

    do()

}
// → func f() {
//        do()
//    }

// gofmt allows; gofumpt simplifies
if err != nil {
    return err
} else {
    return nil
}
// → gofumpt won't rewrite this one, but revive's indent-error-flow will flag it

// gofmt allows both; gofumpt standardizes on the short form
x := make([]int, 0, 0)
// → x := make([]int, 0)
```

The value is that it removes another category of thing to notice in review.

## Line Length

`gofmt` does not wrap lines, and Go has no hard limit. The convention — and Uber's guidance — is a **soft limit around 99 characters**: don't count, but don't make people scroll horizontally either.

Long lines are usually a symptom, and the fix is structural rather than cosmetic:

```go
// ❌ Long, and the length is telling you something
func NewServer(addr string, timeout time.Duration, retries int, logger *slog.Logger, tls *tls.Config, tracer trace.Tracer) (*Server, error) {

// ✅ Functional options — shorter and more extensible
func NewServer(addr string, opts ...Option) (*Server, error) {
```

```go
// ❌ Deep chaining on one line
result := client.Database("prod").Collection("users").FindOne(ctx, bson.M{"_id": id}).Decode(&user)

// ✅ Break it up; each step is now inspectable
coll := client.Database("prod").Collection("users")
if err := coll.FindOne(ctx, bson.M{"_id": id}).Decode(&user); err != nil {
    return nil, fmt.Errorf("find user %q: %w", id, err)
}
```

Don't enable the `lll` linter. It converts a judgment call into a build failure and gets in the way more than it helps.

## Editor Integration

This is the entire point. Configure it once and formatting stops being a thing that exists.

```json
// .vscode/settings.json
{
  "editor.formatOnSave": true,
  "[go]": {
    "editor.defaultFormatter": "golang.go",
    "editor.codeActionsOnSave": {
      "source.organizeImports": "explicit"
    }
  },
  "gopls": {
    "formatting.gofumpt": true,
    "formatting.local": "github.com/acme/billing"
  }
}
```

**GoLand:** Settings → Tools → Actions on Save → *Reformat code* + *Optimize imports*. Set the formatter to `gofumpt` under Go → Formatting.

**Neovim (gopls via LSP):**

```lua
require('lspconfig').gopls.setup({
  settings = {
    gopls = {
      gofumpt = true,
      ["local"] = "github.com/acme/billing",
    },
  },
})

vim.api.nvim_create_autocmd("BufWritePre", {
  pattern = "*.go",
  callback = function()
    vim.lsp.buf.format()
    -- organize imports
    vim.lsp.buf.code_action({ context = { only = { "source.organizeImports" } }, apply = true })
  end,
})
```

## CI

Formatting should never be a review comment. Make it a build failure instead.

```yaml
# .github/workflows/ci.yml
- name: Check formatting
  run: |
    if [ -n "$(gofumpt -l .)" ]; then
      echo "These files are not formatted:"
      gofumpt -l .
      echo "Run: gofumpt -w ."
      exit 1
    fi
```

Or fold it into `golangci-lint`, which runs formatters as part of the same pass:

```yaml
# .golangci.yml
formatters:
  enable:
    - gofumpt
    - goimports
  settings:
    goimports:
      local-prefixes:
        - github.com/acme/billing
```

```bash
golangci-lint fmt          # apply
golangci-lint fmt --diff   # check only — use this in CI
```

That's the tidiest setup: one tool, one config, formatting and linting together.

## `//gofmt:ignore` Does Not Exist

There is no escape hatch, and you don't need one. The one case people reach for it — a hand-aligned table of data — `gofmt` already handles, because it aligns adjacent lines with the same structure:

```go
// gofmt aligns this for you
var codes = map[string]int{
    "ok":       200,
    "created":  201,
    "notfound": 404,
}
```

If you want to preserve deliberate line breaks in a composite literal, add a trailing comma — `gofmt` will then keep it multi-line:

```go
// Stays on one line
x := []int{1, 2, 3}

// Stays multi-line, because of the trailing comma after 3
x := []int{
    1,
    2,
    3,
}
```

That trailing comma is the only formatting lever you have, and it's enough.

## Checklist

- [ ] Format-on-save is enabled in every contributor's editor
- [ ] `gofumpt` is the formatter (not plain `gofmt`)
- [ ] `goimports` `local` prefix is set to the module path
- [ ] CI fails on unformatted code (`gofumpt -l` or `golangci-lint fmt --diff`)
- [ ] Formatting never appears in a code review comment
- [ ] `lll` is not enabled
- [ ] Long lines are fixed structurally, not by wrapping

## Related

- [golangci-lint.md](golangci-lint.md) — running formatters alongside linters
- [pre-commit-hooks.md](pre-commit-hooks.md) — formatting before the commit lands
- [naming-conventions.md](../naming/naming-conventions.md) — import grouping rules
