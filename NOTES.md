# NOTES — deferred work ledger

Work intentionally pushed to a later milestone. Every `// TODO(M<n>)` in the code has a line
here; nothing is implemented ahead of its milestone.

## Deferred to a later milestone

- **TODO(M1) — default pack selection.** `repository.PackPath` resolves an explicitly-supplied
  pack (arg/env/config) but returns an empty default when none is given. Choosing a default
  pack (name/discovery) is pack-loading behavior and lands with the pack model in M1.
  _(memkit/repository/paths.go)_
- **TODO(M2) — config-file discovery.** The CLI reads a config file only when `--config` is
  passed. Auto-discovery of `memkit.yaml` in the XDG config dir and the store dir lands with
  the store lifecycle in M2. _(cli/config.go)_

## M0 close-out (before tagging)

- **Publish go-boost v0.2.0.** The `render`, `xdg`, and `buildinfo` deposits live on the
  go-boost branch `feat/m0-boost-deposits`. Merge it, tag `v0.2.0`, and bump the memkit
  modules' requires from the `v0.1.0` co-dev floor to `v0.2.0`. Until then, local dev and CI
  resolve go-boost through `go.work` / a sibling checkout.
- **goreleaser / CI in this environment.** `goreleaser check` validates the config but needs
  the repo's `origin` remote configured to run; real release builds also need the published
  go-boost tag. CI (`.github/workflows/ci.yml`) is provided but not executed locally (no
  runner). Full release engineering is Productionizing **P7**.
- **Hugo site.** The scaffold builds a minimal landing page; themed rendering of the design
  docs into site pages is Productionizing **P2**. `hugo` must be installed to run
  `make docs-serve`.
