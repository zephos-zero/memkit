# NOTES — deferred work ledger

Work intentionally pushed to a later milestone. Every `// TODO(M<n>)` in the code has a line
here; nothing is implemented ahead of its milestone.

## Deferred to a later milestone

- **TODO(M1) — default pack selection.** `resolvePack` resolves an explicitly-supplied pack
  (arg/env/config) but returns an empty default when none is given. Choosing a default pack
  (name/discovery) is pack-loading behavior and lands with the pack model in M1.
  _(memkit/locate.go)_ — resolution is a binary concern (CR-010 / R-LEDGER-001), so this lives
  in the CLI, not in core.
- **TODO(M2) — config-file discovery.** The CLI reads a config file only when `--config` is
  passed. Auto-discovery of `memkit.yaml` in the XDG config dir and the store dir lands with
  the store lifecycle in M2. _(memkit/config.go)_

## Known gaps in the record

- **`docs/verification/M0-verification.md` was never written — waived, not deferred.** Gate step 7
  requires a full-product manual verification guide per milestone. M0's was skipped: the milestone
  was reviewed (CR-009…CR-013), merged, and cut as `v0.1.0`, and the board was not updated until
  M1 kickoff. The owner's call at that point was to fix the board and **not** back-fill the guide —
  a guide reconstructed after the fact, from the code rather than from the act of verifying, proves
  little, and what it would prove (M0's product surface) is a strict subset of what M1's guide must
  prove anyway. **The M0 guide will not be written**; `docs/verification/M1-verification.md`
  is the first in the series and covers the full product through M1, M0's surface included.
  The `_TEMPLATE.md` numbering starts at M1 — the absence is intentional, not a lost file.

## Release-hardening close-out status

M0's release rails were rebuilt (CR-014…CR-019); see
[`docs/RELEASE-ENGINEERING.md`](docs/RELEASE-ENGINEERING.md). What remains needs credentials this
environment does not have.

- **go-boost `v0.2.0` — cut, not pushed (BLOCKER).** Its history is rewritten so each deposit
  carries a changie fragment (the changelog previously reported only `buildinfo`, because
  `render` and `xdg` landed with none), `v0.2.0` is an **annotated** tag on the release commit,
  and `v0.1.0` is verified unmoved at `fba18d7` — it is public and proxy-cached, so it must never
  move. Pushing is a plain **fast-forward**:
  `git push origin main && git push origin v0.2.0`.
  **Until it is pushed:** memkit's modules require `go-boost v0.2.0`, which the module graph
  cannot resolve, so local dev and CI carry a **versioned `replace` in `go.work`** — gitignored
  and never committed, so R-NOREPLACE holds. Once pushed: delete that replace from `go.work` and
  the `go work edit -replace` line in `.github/workflows/ci.yml`, then run `go mod tidy` per
  module (tidy deliberately ignores `go.work`, so it needs the published tag).

- **memkit has no git remote.** `scripts/release.sh` cuts and tags locally; pushing, the GitHub
  release, and the clean-clone verification need `origin` configured. **No memkit release may be
  reported as done until `go install …/memkit/memkit@vX.Y.Z` succeeds in a scratch dir with no
  `go.work` and reports the tagged version** (R-LEDGER-006).

- **Hugo site.** The scaffold builds a minimal landing page; themed rendering of the design docs
  into site pages is Productionizing **P2**. `hugo` must be installed to run `make docs-serve`.
