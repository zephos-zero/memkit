# memkit — Change Decisions (CR ledger)

Accepted **change requests (CRs)**: decisions that alter the design, recorded so later work
can reference a stable number. A CR is raised when a human review accepts a change; the
matching "don't do this again / always do this" lesson (if any) also becomes an
[`R-LEDGER`](RULES-LEDGER.md) rule. This file grows at every review (gate step 6a).

## Format
```
### CR-NNN — <title>
- **Decision:** <what was decided>
- **Rationale:** <why>
- **Ripples:** <what else must change> (see the playbook's change-impact table)
- **Origin:** <milestone / review>
```

## Inherited decisions (carried over from the prior build)

These CRs predate this from-scratch rebuild; the playbook references them by number, so they
are recorded here to keep those references resolvable. They are re-stated in memkit terms.

### CR-002 — Pack is resolved as data, by location precedence
- **Decision:** The active pack is resolved only from `--pack` › `MEMKIT_PACK` › config file › `./packs/<name>`. Pack *values* never appear as Go literals.
- **Rationale:** Configuration-as-data; the binaries ship zero knowledge of type names, relations, or statuses (R-DECOUPLE).
- **Ripples:** location resolution (M0), pack loader (M1), init (M1).
- **Origin:** prior build; re-affirmed M0.

### CR-005 — The process layer exits 1 on any error
- **Decision:** Any non-nil error surfacing to a binary's `main` prints `error: <message>` to stderr and exits with status 1.
- **Rationale:** Predictable, scriptable CLI behavior; a single mapping instead of scattered exit codes.
- **Ripples:** every binary's `main` (M0 onward).
- **Origin:** prior build; implemented M0 via `go-boost/errs`.

### CR-006 — Validate before unmarshal; never mirror the model
- **Decision:** Machine-facing YAML/JSON is validated against its JSON Schema *before* unmarshal into the generated Go type; no parallel `noteYAML`/DTO mirror is introduced (this is the R-NODUP lesson).
- **Rationale:** The schema is the source of truth; hand-mirrored structs drift.
- **Ripples:** models (M1), store round-trip (M2), changeset (M4), tool shapes (M8).
- **Origin:** prior build; enforced from M1 (R-SCHEMA).

### CR-008 — Pack linting returns typed findings
- **Decision:** Pack validation exposes `Lint() []Finding` — structured findings, not printed strings — so every face can render them consistently.
- **Rationale:** Findings are data; rendering is a face concern (R-FACES).
- **Ripples:** linter (M1–M3), CLI/MCP/web rendering.
- **Origin:** prior build; implemented from M1.

## M0 decisions

### CR-009 — Product name is memkit
- **Decision:** modules `github.com/zephos-zero/memkit/core[-cli|-mcp|-web]`, binaries `memkit`/`memkit-mcp`/`memkit-web`, env `MEMKIT_*`, domain `memkit.dev`.
- **Rationale:** owner's choice over the shortlist; clear in the knowledge-graph niche, org-scoped Go path unambiguous (see NAMING.md).
- **Origin:** M0 review.

### CR-010 — Location/config resolution is a binary concern
- **Decision:** the core library takes already-resolved paths (a store directory); precedence (flag › env › config) and XDG/native defaults live in the binary, never in the library.
- **Rationale:** the library must not be "smart" about where its inputs come from; this keeps core portable and testable.
- **Ripples:** M2 `NoteRepository` takes a resolved `storeDir`; mcp/web resolve their own locations.
- **Origin:** M0 review. → R-LEDGER-001.

### CR-011 — Version renders as "<name> v<version>"; machine formats keep raw semver
- **Decision:** `buildinfo.RenderText` uses `fmt.Sprintf` with a leading `v`; JSON/YAML carry the bare semver.
- **Rationale:** the `v` is a human display convention; machines want the raw value.
- **Origin:** M0 review.

### CR-012 — go-boost utilities are cross-platform; store default is the data dir
- **Decision:** `xdg` maps to native dirs on Windows (`%LocalAppData%`/`%AppData%`) via build tags; the store defaults to `<data dir>/memkit/store` (`~/.local/share` on Unix).
- **Rationale:** we cross-compile to Windows, so OS-touching utilities must be correct there.
- **Origin:** M0 review. → R-LEDGER-002.

### CR-013 — Commit & release convention: gitmoji + deliberate semver
- **Decision:** `<gitmoji> <scope>: <summary>` commit/changie titles; a feature is a minor bump, everything else a patch, and major is never auto-bumped (a module-path change is manual).
- **Rationale:** atomic, consistent history and safe versioning.
- **Origin:** M0 review (see CLAUDE.md → Commit & changelog discipline).

## Release-hardening decisions

Raised when M0's release was found not to exist: fourteen commits unmerged, four lightweight
tags on a docs commit, a core module tagged with an empty changelog, and module paths Go could
never fetch. Full reasoning and evidence: [`RELEASE-ENGINEERING.md`](RELEASE-ENGINEERING.md).

### CR-014 — Module paths are repo path + directory (supersedes CR-009)
- **Decision:** modules are `github.com/zephos-zero/memkit/{core,memkit,memkit-mcp,memkit-web}`, living in directories of those names, tagged `<dir>/vX.Y.Z`. The **CLI** is `memkit/`; the core library moved to `core/`. Binaries `memkit`/`memkit-mcp`/`memkit-web` and env `MEMKIT_*` are unchanged from CR-009.
- **Rationale:** CR-009's `github.com/zephos-zero/memkit[-cli|-mcp|-web]` is not resolvable: for a repo at `…/memkit`, a module in `cli/` must be `…/memkit/cli`. Go looked for a separate repo named `memkit-cli`, so all four M0 tags were unfetchable. Directories are named for their binaries so `go install …/memkit/memkit@latest` yields `memkit`.
- **Ripples:** every go.mod; all tags; `.goreleaser.yaml`; Makefile; CI; `.golangci-core.yml`; the playbook's §3 topology.
- **Origin:** release hardening. → R-TAGPATH, R-LEDGER-003.

### CR-015 — Lockstep versioning; no root go.mod; no committed replace
- **Decision:** all memkit modules carry the same version, tagged on one commit. The flat `vX.Y.Z` tag is the release marker and drives one goreleaser run; there is no root go.mod. No releasable go.mod may contain a `replace` — `go.work` (gitignored) is the only dev wiring, and `scripts/release.sh` writes the require pins.
- **Rationale:** lockstep dissolves the multi-module chicken-and-egg (a binary must require a core version that does not exist until tagging; same-commit tags make it self-consistent) and keeps goreleaser on OSS — `monorepo.tag_prefix` is a paid Pro feature. A committed `replace` makes `go install pkg@version` fail outright.
- **Ripples:** `scripts/release.sh`; `.goreleaser.yaml`; CI gates; playbook §3 ("each face releases independently" no longer holds).
- **Origin:** release hardening. → R-NOREPLACE, R-LOCKSTEP, R-LEDGER-004.

### CR-016 — One root changelog, scoped by component
- **Decision:** one `CHANGELOG.md` at the repo root, via changie `components` (not `projects`). Entries read `✨ `memkit` feat: <summary>`; the gitmoji is derived from the kind by the template. go-boost, being one module, drops the component scope: `✨ feat: <summary>`.
- **Rationale:** under lockstep, per-module changelogs would be four files reporting the same version — noise, and four places to drift. This is opentelemetry-go's model (one root changelog across 16 lockstep modules). The aggregate-root-with-links format (aws-sdk-go-v2) is reserved for if a repo ever adopts independent per-module versions.
- **Ripples:** `.changie.yaml` in both repos; all fragments; `memkit/CHANGELOG.md` and the three sibling changelogs are gone.
- **Origin:** release hardening. Extends CR-013, which stands.

### CR-017 — go-boost stays one module; a package earns one only for cadence
- **Decision:** go-boost remains a single module. A package earns its own go.mod only when it needs an independent **version cadence**, never because it has dependencies. Discoverability is addressed with a README package index and an admission bar (R-CURATE), not with module boundaries.
- **Rationale:** measured — a clean consumer importing only `errs` from the published v0.1.0 gets one require line and zero of `config`'s dependencies; Go 1.17 pruning already solved dependency leakage. Splitting would fragment pkg.go.dev into N disconnected pages, worsening the discoverability problem it was meant to fix.
- **Ripples:** go-boost `README.md`, `CONTRIBUTING.md`; R-BOOST now has R-CURATE as its admission counterpart.
- **Origin:** release hardening. → R-CADENCE, R-CURATE, R-LEDGER-007.

### CR-018 — A milestone closes by merging and releasing
- **Decision:** the exit gate becomes: review → verification guide → **merge the worktree into `main`** → **release** (batch changelog, pin requires, annotated tags on the release commit, push) → **verify from a clean clone** → Closed. Release engineering is no longer deferred to P7.
- **Rationale:** "green lint + tests, then tag the affected module(s)" allowed M0 to be Closed with nothing merged and nothing fetchable. A tag that only exists locally looks identical to a published one.
- **Ripples:** `CLAUDE.md`; `milestone.md` gate checklist for every milestone; playbook §Close and P7.
- **Origin:** release hardening. → R-LEDGER-005, R-LEDGER-006.

### CR-019 — Version is resolved, never hardcoded
- **Decision:** `var version string` is empty by default; `buildinfo.Resolve` prefers the `-ldflags` injection, falls back to the module version the toolchain stamps in, then to the `0.0.0-devel` sentinel.
- **Rationale:** a hardcoded fallback semver makes every `go install`-built binary claim a version it is not — M0's release commit hand-edited `0.0.1` → `0.1.0` in three files despite ldflags already injecting it. The sentinel is valid semver so `RenderText`'s "v" prefix and machine parsers both stay well-formed.
- **Ripples:** go-boost `buildinfo`; all three binaries; `memkit/config_test.go`.
- **Origin:** release hardening.

### CR-020 — Cutting a release and publishing it are separate acts (amends CR-018)
- **Decision:** a milestone **Closes** on the **cut** — merged to `main`, changelog batched, requires pinned, annotated tags all on the release commit — proven by `make release-verify`, which is **local and offline**. **Publishing** (push → CI → GitHub release, proven by a clean-clone `go install`) is a separate act, done whenever, and is **not** a close criterion. `milestone.md` gains a Releases table tracking `Cut` and `Published` independently.
- **Rationale:** CR-018 required a clean-clone `go install` to close a milestone. memkit has no remote, so M0 could never close — and since no milestone may start until the previous is Closed, the rule deadlocked the entire build. It was also simply wrong: **every M0 defect was locally detectable** (unfetchable module paths, tags on the docs commit, lightweight tags, an empty changelog, nothing merged) — not one needed a remote. Being unpushed was never the lie; M0's NOTES.md disclosed its tags were local markers. The lie was claiming ✅ Closed over a broken, unmerged cut. The failure is **overclaiming**, not under-pushing. Cutting early and publishing late is also safer: a local tag is free to fix, a published one is immortal.
- **Ripples:** `docs/RELEASE-ENGINEERING.md` §4 (split into 4a Cut / 4b Publish) and §7; R-LEDGER-005 amended; R-LEDGER-006 rewritten to "never describe a release as more than it is"; new R-LEDGER-008 (never make an external precondition a close criterion); `scripts/verify-release.sh` and `scripts/publish.sh`; `make release-verify` / `make publish`; `CLAUDE.md`; `milestone.md` Releases table.
- **Known cost, accepted:** publishing N accumulated cuts makes N versions immortal at once, so `release-verify` runs at every cut rather than at publish time, and unpublished cuts stay visible in the Releases table so the split cannot decay into the "release engineering is P7" deferral that caused the original failure.
- **Origin:** release hardening, raised by the owner: *"why do I need to push to finish working and releasing locally?"*
