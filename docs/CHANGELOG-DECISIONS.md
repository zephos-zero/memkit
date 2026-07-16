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
