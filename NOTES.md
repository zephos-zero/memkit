# NOTES — deferred work ledger

Work intentionally pushed to a later milestone. Every `// TODO(M<n>)` in the code has a line
here; nothing is implemented ahead of its milestone.

## Resolved in M1

- **TODO(M1) — default pack selection.** Resolved: `discoverDefaultPack` (memkit/locate.go)
  scans `./packs` when no tier supplies a pack — one entry is used, several is an `errs.Invalid`
  listing them, none is `errs.NotFound`. Structural, never a hardcoded pack name (R-DECOUPLE).

## Deferred to a later milestone

- **TODO(M2) — config-file discovery.** The CLI reads a config file only when `--config` is
  passed. Auto-discovery of `memkit.yaml` in the XDG config dir and the store dir lands with
  the store lifecycle in M2. _(memkit/config.go)_
- **M2 — note lifecycle & store.** Note frontmatter schema; `NoteRepository`;
  `new/get/list/update/rm`; the note linter (frontmatter/status/provenance rules); the
  store↔pack pin (`@<hash>`) and `memkit init` writing it; `provenance_exempt` *behavior* (M1
  only lints it as a type field); `default_status` *consumption* (M1 parses and lint-checks it,
  nothing reads it yet).
- **M3 — typed graph.** `link/unlink/resolve`; applying derived inverses to notes;
  `required_when` *enforcement* over notes (M1 only parses it and lints its statuses);
  note-level layer-direction checks; a deprecated-relation-in-use lint rule (no relation is
  deprecated in M1 — `relates_to` was un-deprecated); `fix`.
- **M7 — units of work.** `unit:` closure/boundary *evaluation and traversal*. The fields are in
  the pack schema and the linter checks their relations exist, but nothing walks them yet —
  data in the model is not building ahead of the milestone that gives it behavior.
- **M9 — presentation & views.** `presentation:` (colors/shapes) and `views/` are deliberately
  **absent** from the M1 schema and the engineering pack: `additionalProperties:false` forces
  all-or-nothing, and nothing consumes presentation until the Obsidian/web faces (M9). `unit:`
  and `provenance_exempt:` are kept because M1 lints them / M2 reads them.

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

- **go-boost `v0.2.0` and `v0.3.0` — both cut, not pushed (BLOCKER).** `v0.2.0`'s history is
  rewritten so each deposit carries a changie fragment (the changelog previously reported only
  `buildinfo`, because `render` and `xdg` landed with none); `v0.3.0` (`d5981b5`) adds the
  `schema` package memkit M1 depends on. Both are **annotated** tags on their release commits,
  and `v0.1.0` is verified unmoved — it is public and proxy-cached, so it must never move. Pushing
  is a plain **fast-forward**: `git push origin main && git push origin v0.2.0 v0.3.0`.
  **Until pushed:** memkit's modules require `go-boost v0.3.0`, which the module graph cannot
  resolve, so local dev and CI carry a **versioned `replace` in `go.work`** (`… v0.3.0 => ../go-boost`)
  — gitignored and never committed, so R-NOREPLACE holds. Once pushed: bump that replace out of
  `go.work` and the `go work edit -replace` line in `.github/workflows/ci.yml`, then run
  `go mod tidy` per module (tidy deliberately ignores `go.work`, so it needs the published tag).

  As of M1 the CLI imports `core`, whose tag (now `core/v0.2.0`) is likewise unpushed (no memkit
  remote), so `go.work` carries a second gitignored dev replace,
  `github.com/zephos-zero/memkit/core v0.2.0 => ./core`, mirroring the go-boost one (it tracks the
  cut version — it was `v0.1.0` before M1's cut). Same rule: it lives only in `go.work`, never in a
  committed go.mod (R-NOREPLACE), and `scripts/release.sh` writes the real core `require` pins at
  cut time.

- **memkit has no git remote.** `scripts/release.sh` cuts and tags locally (M0 `v0.1.0`, M1
  `v0.2.0` — both cut, unpublished); pushing, the GitHub release, and the clean-clone verification
  need `origin` configured. **No memkit release may be reported as done until
  `go install …/memkit/memkit@vX.Y.Z` succeeds in a scratch dir with no `go.work` and reports the
  tagged version** (R-LEDGER-006) — which additionally requires the go-boost chain above to be
  pushed first.

- **Hugo site.** The scaffold builds a minimal landing page; themed rendering of the design docs
  into site pages is Productionizing **P2**. `hugo` must be installed to run `make docs-serve`.
