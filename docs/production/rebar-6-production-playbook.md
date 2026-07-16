# Rebar — Production-Grade Build Playbook (from scratch)

> The successor to `rebar-5-milestone-playbook.md`. That playbook proved the model
> and shape; the productionizing analysis (`docs/improvments/`, `project_history.md`)
> showed *the scaffolding landed but the depth did not*. This document rebuilds Rebar
> **from an empty directory** as a production-grade, multi-module product — with the
> known-good decisions kept, the one structural defect (36% edge desync) fixed at the
> root, and the depth (decoupling, release engineering, templates, token-efficient
> contracts, real skills, docs, security) baked in from milestone 0 rather than bolted
> on.
>
> **Deliverable shape:** ten milestones (M0–M9), each a complete runnable increment you
> can build, run, manually test, review, and tag — plus one **Productionizing** stage
> (documentation, website, security, hardening, testing, integrations, release).
>
> Worked one milestone at a time with a coding agent. Every architecture decision
> referenced as DR-001…DR-017 lives in `docs/rebar-2-*.md`; the prior change ledger is
> `docs/CHANGELOG-DECISIONS.md`. The redo introduces two new standing artifacts:
> **`docs/DESIGN-CHARTER.md`** (hard rules, below) and **`docs/RULES-LEDGER.md`**
> (lessons learned, appended after every milestone review).

---

## 0. Working protocol (read first; paste into each session)

**Per-milestone loop:**

1. **Kickoff.** Tell the agent: *"Implement Milestone N from `rebar-6-production-playbook.md`. First read `docs/DESIGN-CHARTER.md` and `docs/RULES-LEDGER.md`. Before writing code, restate: the goal, deliverables, the module(s) and file/type structure you will create, which utilities you expect to push to go-boost, and any deviation you propose."* The restatement is the first review gate — cheap to correct before code exists.
2. **Implementation.** Only this milestone's tasks. Anything for a later milestone gets a `// TODO(M<n>)` plus a line in `NOTES.md`, never a speculative implementation. Every utility that isn't domain logic goes to **go-boost**, not into a `utils/` package here (Charter rule R-BOOST).
3. **Self-report.** End with the **Milestone Report** (template below).
4. **Your review.** Run the manual test script. Walk the review checklist *and the Design-Review Gate*. Ask questions. Request changes.
5. **Rule recording.** Every accepted change is appended to `docs/CHANGELOG-DECISIONS.md` as a numbered **CR**. Every *design lesson* ("don't do X again", "always do Y") is appended to **`docs/RULES-LEDGER.md`** as a numbered rule the agent must read at the start of every subsequent milestone. This is how your review comments become enforced constraints instead of getting steamrolled.
6. **Close.** `changie new` records the change; green lint + tests + `golangci-lint`; then **merge the worktree into `main`**, **cut the release** (`scripts/release.sh vX.Y.Z`), and **prove it resolves from a clean clone**. Only then is the milestone Closed (CR-018). *"Tag the affected module(s)" was the original wording, and it is exactly what let M0 close with nothing merged and four unfetchable tags.*

**Milestone Report template:**

```
## Milestone N Report
GOAL ACHIEVED:   <one line>
IMPLEMENTED:     <bulleted functionality>
MODULE TREE:     <which go module(s) changed; file tree of adds/changes>
PUBLIC SURFACE:  <every exported type, function, command, flag, tool added>
BOOST DEPOSITS:  <utilities pushed to go-boost this milestone, with signatures>
DECOUPLING:      <proof the CLI stayed unaware of pack values and store contents — and that no binary has any skill surface>
HOW TO TEST:     <exact commands + expected output>
DESIGN GATE:     <self-assessment against DESIGN-CHARTER.md — each rule: pass / N/A / justified exception>
CHANGIE:         <changie fragments written, per module>
DEVIATIONS:      <anything done differently than the playbook, with reason>
DEFERRED:        <TODOs pushed to later milestones>
RULES APPLIED:   <which RULES-LEDGER entries + CRs shaped this work>
```

---

## 1. The Design Charter (`docs/DESIGN-CHARTER.md` — write this in M0, enforce forever)

These are hard rules. A milestone does not pass its Design Gate until each is *pass*,
*N/A*, or a **justified, recorded** exception. The reviewer adds to this list over time
via the Rules Ledger.

| ID | Rule | What it forbids |
|---|---|---|
| **R-BOOST** | Every non-domain utility lives in **go-boost** and is imported. | A local `utils/`, `helpers/`, or copy-pasted helper. If two packages need it, it's a boost function. |
| **R-METHOD** | Behavior that operates on a type is a **method on that type**, not a free function taking it. | `func processNote(n Note)` when it could be `(n Note) Process()`. Floating functions that should be methods. |
| **R-NODUP** | No helper/DTO type that duplicates an existing type's shape. **One model, projected — never re-declared.** | `noteYAML`, `NoteView`, `noteDTO` mirrors. Use projection/field-selection on the canonical type (this is also the token-optimization contract, §token). |
| **R-NOSTRINGKEY** | No behavior keyed on **string matching**. Relations, types, statuses, ops, tool names, view kinds are **typed enums / registered values**, dispatched through a table or interface. | `if rel == "chosen"`, `switch op { case "new": }` on raw strings, map lookups by hand-typed literals scattered across the code. |
| **R-PATTERN** | Every extension point uses a **named design pattern** chosen deliberately (Strategy for repositories, Factory for driver selection, Registry for ops/tools, Visitor for lint rules, Command for changeset ops). No ad-hoc branching where a pattern scales. | A growing `switch` that a registry would replace; conditionals that a polymorphic interface would. |
| **R-NOEDGE** | Handle the **general case** with the model, not special-case `if` ladders for edge cases. If an edge case exists, the model or schema is wrong — fix it there. | Guard-clause soup, `if x == nil || x == "" || special` accretion. |
| **R-SCHEMA** | Machine-facing shapes are **schema-first**: JSON Schema is the source of truth, Go types are **generated**, YAML is **validated before unmarshal**. | Handwritten structs drifting from the wire format; parse-then-hope. |
| **R-CORE** | Core imports **no** LLM, source SDK, web, MCP, or CLI framework (DR-016). One mutation path: only `service` writes canonical (DR-003/DR-016). | A Cobra import under `rebar/`; an LLM call in the linter. |
| **R-FACES** | CLI `-o json`, MCP tool output, and web API payloads are **one shape, N faces** — asserted by a parity test, not by convention (DR-017). | Three hand-maintained serializers that drift. |
| **R-DECOUPLE** | The CLI/MCP/web binaries are **unaware** of pack contents and store contents, and have **no skill surface at all** — skills are agent-harness guides, not a binary concern (§2c). They resolve *locations* and dispatch pack/store queries; they never embed a value from a pack or a note. | A hard-coded type name, relation, or status literal in `cli/`; **any `skill` subcommand, dispatcher, or skill-runner in a binary.** |

**Standing directive:** when the reviewer says "don't do that again," it becomes a
numbered `R-` rule in `docs/RULES-LEDGER.md`, and every later milestone's Design Gate
must check against it.

---

## 2. The Decoupling Contract (the spine of the redo)

Three things live **in the repo** so the product is runnable and demonstrable, but **no
binary is aware of their contents**. This is the user's central architectural
requirement and every milestone must uphold it.

### 2a. Pack — configuration-as-data, never CLI-baked
- A pack is an **external input**, resolved only from `--pack` › `REBAR_PACK` › `rebar.yaml` › `./packs/<name>` (CR-002). The binaries ship **zero** knowledge of type names, relations, statuses, or presentation.
- The pack is **validated through JSON Schema** on load (R-SCHEMA); its *values* never appear as literals in Go. Anything the CLI needs (e.g. "list of legal relations for this type pair") is a **query against the loaded pack**, not a constant.
- The engineering pack ships in `packs/engineering/` as a **reference input**, exactly like a user's own pack would — it is init material, not built-in behavior. `rebar init` copies it; it is never linked into the binary.
- The pack is a **versioned, pinnable artifact**: `pack.yaml` carries `name` + `schema_version`; the store records which pack ref/hash it was authored against (§2b). This is what makes migrations safe.

### 2b. Store — a location, not a component
- The store is **never in a binary**. The CLI resolves a *path* only, in precedence order: `--store` (arg) › `REBAR_STORE` (env) › `store:` in `rebar.yaml` › **XDG default** (`$XDG_STATE_HOME/rebar/store`, fallback `~/.local/share/rebar/store`).
- **When `--store` is passed as an argument** (i.e. not from env/config), the CLI prints to stderr: `tip: set REBAR_STORE=<path> to avoid passing --store on every command`. Passing it still works; the nudge fires once per invocation on the arg path only.
- The store↔pack **binding is explicit**: a store manifest pins the pack ref/hash. A store always knows which schema it was authored against.
- We ship **no committed production store**. We ship a **demo-store generator** (a standalone script that drives the CLI/`apply`) and a small **test store** fixture (`testdata/minivault/`) for tests — both are *inputs*, decoupled from the binary. The Meridian corpus generator already models this pattern.

### 2c. Skills — agent-harness guides, not a binary concern
- Skills are **guides for the user's agent harness** (Claude Code, Cursor, a custom agent, …) that teach whichever LLM the user runs **how to drive `rebar` / `rebar-mcp` for a main flow**. They are *documentation-as-guide*, authored for consumption by a harness — **not** programs the binaries run.
- **No binary is aware of skills. There is no `skill` command, no dispatcher, no `skill.yaml` runner, no `REBAR_BIN` exec model.** Skills are completely decoupled: the CLI and MCP server never list, load, or exec them. This is the strict reading of DR-016 — the binaries expose the API; teaching an LLM to *use* that API is the harness's job.
- Each skill is a **worked guide to one flow** — "sweep and summarize a conversation into typed notes," "scaffold an ADR record," "heal orphan links" — expressed as the exact CLI/MCP command sequence with real example inputs and `-o json` outputs, in whatever format the target harness consumes (e.g. a skill/prompt file). The skill *is* the how-to for that flow.
- Skills live in `skills/*/` as repo artifacts so they ship and version with the product, but they are **inputs to the user's harness**, never linked into or invoked by a binary. Any LLM call belongs to the harness/skill side, **never** to core, the CLI, or the MCP server.
- Skills are **authored in the milestone whose flow they document** — the first (conversation-sweep) lands in M4 once `apply` exists; the fuller cookbook grows through Productionizing P5.

### 2d. The consuming agent — a design-partner use case (why the decoupling is shaped this way)

Everything above is written for one archetypal consumer: **a multi-repo agent-architect** — a context-frugal agent team (Pi, Claude Code, a custom harness) whose job is cross-repo design and whose hard constraint is that it *never reads source*; it **queries a typed, token-efficient surface and delegates file inspection to disposable subagents.** That is the mirror image of R-DECOUPLE / R-CORE: the agent holds no repo in its context, Rebar holds no agent logic in its core. The two designs meet at the MCP boundary — which is why this consumer composes cleanly instead of merely coexisting.

Treat it as a **standing design partner**, not a hypothetical. Its needs sharpen three contracts elsewhere in this playbook, and its token budget is a second real-world benchmark alongside the Meridian retrieval battery:

- **Decision memory (M1, M7, M8).** The architect's core query is *"what led to this decision, and does it still hold?"* — a `get_unit(<adr>)` dossier plus a **typed `supersedes`/`superseded_by` edge** for temporal reasoning (the missing edge filled in T1.4). Supersession must be a *structural* invariant the linter enforces, not a `superseded` status a human remembers to set.
- **Token budget (M5, M8 → P4).** "Produce a cross-repo design document with **zero source reads**, under a fixed context budget, from a cache-stable prefix" is a concrete acceptance test for the M5 projection and M8 parity contracts. Promote it to a permanent gate in P4.
- **Code↔decision federation (T8.5, P5).** The architect also asks *"what breaks downstream if I change this contract, and which ADR governs it?"* The second half is already a Rebar query (`service` **`implements`** `decision` edges exist today); the first half wants **code structure in the graph** — which is what repo-sweep (P5) and the duplex MCP-client (T8.5) provide. This elevates code-federation from a late nicety toward a headline for the agent-memory use case — *without* violating the no-speculative-implementation rule: it informs milestone **ordering**, it does not authorize building ahead of the milestone.

---

## 3. Module & Release Topology (multi-module from day one)

> **⚠️ SUPERSEDED — see [`docs/RELEASE-ENGINEERING.md`](../RELEASE-ENGINEERING.md), CR-014/CR-015/CR-016.**
> This section is kept for its intent; three of its specifics were **wrong** and shipped as bugs:
> 1. **The module paths are unfetchable.** `github.com/zephos-zero/rebar-cli` living in `cli/`
>    cannot be resolved: for a repo at `…/memkit`, a module in `cli/` must be `…/memkit/cli`,
>    tagged `cli/vX.Y.Z`. The tag prefix is the **directory** (R-TAGPATH). Actual layout:
>    `core/`, `memkit/` (CLI), `memkit-mcp/`, `memkit-web/`, **no root go.mod**.
> 2. **"Each face releases independently" no longer holds.** memkit releases in **lockstep**
>    (R-LOCKSTEP): one version, one commit, one GitHub release. That dissolves the multi-module
>    chicken-and-egg and avoids `monorepo.tag_prefix`, a **paid** GoReleaser Pro feature.
> 3. **`replace` for local dev is forbidden** (R-NOREPLACE): a committed `replace` makes
>    `go install pkg@version` fail. `go.work` (gitignored) is the only dev wiring.
>
> Changelogs are **one root `CHANGELOG.md`** scoped by component, not one per module.

Rebar is a **Go multi-module workspace**.

```
rebar/                         # repo root
├── go.work                    # ties the modules together for local dev
├── rebar/                     # MODULE: github.com/zephos-zero/rebar        (CORE LIBRARY)
│   └── (model, pack, repository, service, linter, units, views) — no CLI/MCP/web/LLM
├── cli/                       # MODULE: github.com/zephos-zero/rebar-cli    (the `rebar` binary)
│   └── go.mod  (replace github.com/zephos-zero/rebar => ../rebar)
├── mcp/                       # MODULE: github.com/zephos-zero/rebar-mcp    (the `rebar-mcp` binary)
│   └── go.mod  (replace ... => ../rebar)
├── web/                       # MODULE: github.com/zephos-zero/rebar-web    (the `rebar-web` binary)
│   └── go.mod  (replace ... => ../rebar)
├── packs/engineering/         # reference pack (input, not compiled in)
├── skills/                    # agent-harness skill-guides (no binary reads them)
├── testdata/minivault/        # test store fixture
└── docs/                      # Hugo site source + design/reference docs
```

- **go-boost** (`github.com/zephos-zero/go-boost`) is an **external** module (already exists, owns `errs`). Every reusable utility this project produces is contributed there and imported back (R-BOOST). The core module depends on go-boost; go-boost depends on nothing of ours.
- ~~**replace directives** point each binary module at `../rebar` for local dev~~ → **superseded (R-NOREPLACE).** A committed `replace` makes `go install pkg@version` fail outright. `go.work` (gitignored) is the only dev wiring; `scripts/release.sh` writes the require pins.
- ~~**Versioning:** module-path-prefixed tags … Bumping `rebar-mcp` never forces a `rebar-cli` release.~~ → **superseded (R-TAGPATH, R-LOCKSTEP).** Tags are **directory**-prefixed (`core/vX.Y.Z`, `memkit/vX.Y.Z`, …) plus a flat `vX.Y.Z` release marker, and every module shares one version cut from one commit.
- ~~**changie** manages changelogs **per module**~~ → **superseded (CR-016).** One root `CHANGELOG.md`, entries scoped by component — under lockstep, per-module changelogs would be four files reporting the same version.
- **goreleaser** builds and publishes the release: the **flat tag drives one run** producing one GitHub release with every binary plus a checksummed source archive. (Monorepo mode is Pro-only; lockstep is what keeps this on OSS goreleaser.)
- **Hugo** renders `docs/` into the static website; the Markdown *is* the doc source (no separate CMS). Reference docs are written **alongside** each milestone, not after.

M0 stands all of this up as empty-but-wired scaffolding so no milestone ever has to
retrofit module boundaries or release plumbing.

---

## Milestone 0 — Foundations: workspace, decoupling, boost, release rails

**MVP statement:** the repo is a **multi-module workspace that builds three empty
binaries**, resolves config/store/pack **locations** with correct precedence (and the
store-arg nudge), depends on go-boost, and has changie + goreleaser + CI + the Design
Charter in place. *No pack semantics, no notes yet — the product is "the skeleton is
production-shaped and the decoupling rules are enforced from commit 1."*

**Deliverables:** `go.work` + four modules; `rebar version` / `rebar-mcp version` / `rebar-web version`; config resolution (Viper: flags › `REBAR_*` env › file › XDG defaults); global `-o json|yaml|text` writer; `docs/DESIGN-CHARTER.md`; `docs/RULES-LEDGER.md` (empty, framed); **`docs/NAMING.md`** (the name decision + research, §Naming below); changie + goreleaser + golangci-lint + CI.

> **Naming is an M0 blocker.** The module paths, three binary names, and `.dev` domain are all fixed in M0 and become a real migration to change later (see the M0 review checklist). Everything in §3 uses `rebar` / `github.com/zephos-zero/rebar` as a **placeholder** until the name decision (task T0.8) is made; once chosen, the winning name is threaded through §3 and every `rebar*` identifier. The research and shortlist are captured below and written to `docs/NAMING.md`.

### Tasks
- **T0.1 — Workspace & modules.** `go.work` at root; four `go.mod`s (`rebar`, `rebar-cli`, `rebar-mcp`, `rebar-web`) with replace directives to `../rebar`. Core module compiles with **no** Cobra/LLM/MCP/web import (enforce with a `depguard` golangci-lint rule — R-CORE as CI, not vibes).
- **T0.2 — go-boost wiring.** Depend on `github.com/zephos-zero/go-boost`; use `boost/errs` for typed errors + CLI exit mapping (CR-005: process layer exits 1 on any error). Establish the convention that new utilities are PRs to go-boost, imported here.
- **T0.3 — Config & location resolution.** `cli/config.go`: precedence flags › env › file › XDG. `rebar/repository/paths.go` (in core) resolves store & pack **paths** only. Implement the **store-arg nudge** (§2b): stderr tip fires only when `--store` came from the argument. Persistent flags `--config --store --pack -o`. Exit 0 success / 1 error.
- **T0.4 — Output writer.** One writer honoring `-o json|yaml|text`, used by all faces. Declared in core-adjacent shared location such that CLI/MCP/web share it (R-FACES foundation) — but note the writer is a *rendering* concern, so it may live in a small shared module or in `rebar` if it stays SDK-free.
- **T0.5 — Design Charter + Rules Ledger.** Write `docs/DESIGN-CHARTER.md` (§1 verbatim) and an empty, framed `docs/RULES-LEDGER.md`. These are now read at every kickoff.
- **T0.6 — Release rails.** `changie` init with **per-module projects**; `.goreleaser.yaml` (monorepo, three binaries); `golangci-lint` config incl. `depguard` (R-CORE), `gochecknoglobals`, and a linter forbidding local `utils`/`helpers` packages (R-BOOST intent). CI runs `go build ./...` per module, `go test`, `golangci-lint`, and `changie` fragment presence check.
- **T0.7 — Hugo scaffold.** `docs/` Hugo site skeleton that renders the design docs; a `make docs-serve`. (Content grows per milestone.)
- **T0.8 — Name decision.** Write `docs/NAMING.md` capturing the research, the naming-pattern analysis, and the shortlist (§Naming below). Make the call *before* wiring module paths in T0.1 (or accept a rename cost), then thread the chosen name through §3 module paths, the three binary names, and the domain. Run availability checks (pkg.go.dev / npm / crates / domain) on the top two before committing.

### Manual test — expect this
```
$ go build ./... && ./bin/rebar version && ./bin/rebar-mcp version && ./bin/rebar-web version
rebar-cli 0.0.1
rebar-mcp 0.0.1
rebar-web 0.0.1
$ ./bin/rebar --store /tmp/s version 2>&1 | grep tip
tip: set REBAR_STORE=/tmp/s to avoid passing --store on every command
$ REBAR_STORE=/tmp/s ./bin/rebar version 2>&1 | grep -c tip       # env path: no nudge
0
$ golangci-lint run ./...        # depguard proves core imports no CLI/MCP/web/LLM
0 issues
$ changie new --dry-run          # per-module fragment scaffolding works
```
Break it on purpose: add `import "github.com/spf13/cobra"` to a `rebar/` core file → `golangci-lint` (depguard) must fail. This is R-CORE enforced by tooling.

### Design-Review Gate
R-BOOST (no local utils yet — confirmed), R-CORE (depguard green), R-DECOUPLE (no pack/store literals — there are none yet), R-SCHEMA (deferred to M1). Confirm module boundaries and tag scheme before anything depends on them.

### Review checklist
Module names & import paths (renaming later is a real migration — bless now); go-boost package split; XDG default path; the exact nudge wording & when it fires; changie project layout; whether the shared output writer lives in core or a tiny shared module.

### Naming — research, patterns, and shortlist (→ `docs/NAMING.md`)

"Rebar" carries the right *idea* (hidden reinforcement that makes something load-bearing) but the metaphor needs explaining every time and is ungoogleable against construction-supply results. The name must carry one of the project's two strongest ideas: **the reinforcing structure that makes plain notes load-bearing**, or **the typed relations as the connective tissue joining knowledge for humans and agents.**

**What's winning in the adjacent space (2026 GitHub AI landscape, researched Jul 2026).** Names sampled from the agent-memory / knowledge-graph cluster and the broader trending list:
- *Memory / KG:* Cognee, Graphiti, Graphlit, Zep, Letta (ex-MemGPT), Mem0, Mori, Khoj, supermemory, MemPalace, Hippo, codegraph, agentmemory
- *Agent frameworks:* OpenClaw, Langflow, Dify, Flowise, CrewAI, AutoGen, Ollama
- *Exact niche (Obsidian + MCP + markdown graph):* obsidian-wiki, claude-obsidian

**Three patterns dominate the winners:**
1. **Latin / cognition-root coinage** — soft, brandable, hints at the domain without being literal (*Cognee* ← cognoscere, *Letta*, *Graphlit*). The prestige pattern in the memory/KG space.
2. **Short, punchy one-or-two-syllable word** — *Zep, Mori, Dify, Khoj, Hippo, Graft*. Googleable, sayable, `brew install`-friendly.
3. **Concept-mashup** — *Graphiti* (graph + graffiti), *codegraph, supermemory*. More descriptive, slightly less elegant.

**Key observation:** literal-descriptive names (`obsidian-wiki`, `agentmemory`) get *found* but not *remembered* — they read as categories, not products. Leaders pick a single vivid root and own it, and almost none name the *storage* ("graph"/"memory") literally — they name the *idea*. Our idea to own is **typed relations binding plain notes into a load-bearing, shared structure**, so the shortlist leans on *bind / join / weave* (truer to Rebar, less crowded than "graph/memory").

**Shortlist** (full rationale + collision notes in `docs/NAMING.md`):

| Name | Pattern | Why it fits | Collision / caveat |
|---|---|---|---|
| **Ligature** *(lead)* | Latin-root coinage (#1) | From *ligare*, "to bind" — root of *ligament/ally/rely*; literally **the binding** = the typed relations. Real word, so not hollow; poetic 2nd meaning (typography: glyphs joined into one). Most "2026 memory-tool" sounding while still meaning something. | Do **not** shorten to "Ligo" (collides with LIGO, the gravitational-wave observatory — kills search). Keep full or use **Ligare**. |
| **Cognate** | Cognition-root real word (#1) | Means "related by common origin" — rides the `cogn-` family (next to Cognee) but its meaning *is* relatedness, the typed-triple core. Linguistics pedigree is a plus. | Low commercial collision; check `cognate.dev`. |
| **Rivet** | Short punchy word (#2) — best evolution of "rebar" | The fastener that permanently joins structural members so a bridge bears load *together*. Keeps rebar's construction DNA but crisper, one syllable, and specifically about the **join** (= relations). A rivet's job is obvious — fixes the "needs explaining" problem. CLI-friendly (`rivet link …`). | Moderate (a few small tools); verify npm/pkg + domain. |
| **Weft** | Short evocative word (#2) | In weaving, the thread drawn through the *warp* to turn loose strands into fabric — notes are the warp, relations the weft. Uncommon → very googleable; pairs well with the Obsidian/human side. | Low; strong domain odds. |
| **Graft** | Short word (#2) + mashup echo of "graph" | Grafting joins living material so it grows as one, and it's one letter off "graph" — typed links graft notes into a connected whole that grows. Captures *join* + *grow* (ingest/sweep story). | Low-to-moderate; check. |

**Recommendation.** On-trend + distinctive + googleable: **Ligature → Cognate → Rivet.** Ligature is the strongest "2026 KB-tool" name that is still a real, meaningful word; Rivet is the safest if you want to keep Rebar's spirit and hand a skeptic a name whose meaning is instant. Whatever wins becomes the module path, the three binaries (`<name>`, `<name>-mcp`, `<name>-web`), and the `.dev` domain — run collision checks on the top two first.

*Sources (captured in `docs/NAMING.md`):* OSSInsight trending AI; ByteByteGo "Top AI GitHub Repositories 2026"; GitHub Trending May 2026; topoteretes/cognee; "Agent Memory Frameworks Tested (Mem0/Zep/Letta/Cognee)"; mem0.ai graph-memory comparison; AgriciDaniel/claude-obsidian; ar9av/obsidian-wiki.

---

## Milestone 1 — The pack: single-declaration edges, schema-first, template engine

**MVP statement:** the model is real, machine-readable, and **structurally incapable of
edge desync**. The pack loads, validates itself against JSON Schema, and is queryable —
with edges declared **once** at pack level and inverses **derived**. *The product is "the
model is real, and the 36% dead-edge class is impossible by construction."*

**Deliverables:** pack loader in core; **single-direction edge model**; `pack lint`, `pack show`; the engineering pack rebuilt on the new model; a **template engine** baseline; pack versioning/pinning fields.

### Tasks
- **T1.1 — Schema-first models.** JSON Schemas for pack files + note frontmatter under `rebar/model/*.schema.yaml`; generated Go types (`go-jsonschema`); **validate-before-unmarshal** (R-SCHEMA, CR-006). No handwritten wire structs.
- **T1.2 — Single-declaration edges (the headline fix).** Replace per-type outgoing+incoming lists with **pack-level directed edge rules** (`pack_structure.md`):
  ```yaml
  edges:
    - rel: maintains
      inverse: maintained_by
      from: [team, person]
      to:   [codebase, component, service]
      required_when: {...}   # optional constraints live on the rule
  ```
  Legality is symmetric **by construction** — the validator generates both directions from one source. Node types no longer carry an `edges:` map. Desync becomes structurally impossible; `pack_audit.py`'s 140-triple failure class is gone.
- **T1.3 — Pack behavior (typed, no string keys).** Root `rebar` package owns `NewPack(dir)`, `Whitelist()` (in-memory, DR-013), `ValidateTriple(src, rel, dst)`, `Inverse(rel)`, `Lint() []Finding` (CR-008). Relations/types/statuses are **typed values**, not strings (R-NOSTRINGKEY): `ValidateTriple` takes typed `NodeType`/`Relation`, dispatched via the whitelist table — no `if rel == "chosen"` anywhere.
- **T1.4 — The engineering pack, rebuilt.** `packs/engineering/*.yaml` on the single-edge model. Fill the four missing edges from `pack_structure.md`: `person member_of team`, `coe affects service|product|component`, `decision supersedes/superseded_by decision` (the agent-memory temporal contract, §2d — supersession becomes a queryable edge, not a `superseded` status a human must remember to set), requirement→product scope. Resolve `relates_to` deprecation (ship successors or un-deprecate). Make `layer` a **first-class ordered constraint** the linter can check (provenance points "down"). Default `directory:` and `template:` so a new type needs zero boilerplate.
- **T1.5 — Template engine baseline.** `rebar/model/template` (or `rebar/template`): variable interpolation from frontmatter (`{{ .name }}`), partials, conditional sections, and a formal **slot** convention (`> [!todo: <hint>]`) the linter understands. A **pack default template** so types need no file. This is an *engine*, not a copier — used by `new` (M2) and generators (Productionizing).
- **T1.6 — Lint findings as a Visitor.** `Lint()` runs rules over the pack as a **rule set** (Visitor/Strategy, R-PATTERN): unknown relations, dangling target types, dead relations, missing template partials, closure steps referencing absent relations, **layer-direction violations**. Each rule is a registered type, not a branch in a mega-function.

### Manual test — expect this
```
$ ./bin/rebar init --pack engineering ./demo && cd demo
initialized: rebar.yaml, store/ (pinned to engineering@<hash>), packs/engineering, docs/
$ rebar pack lint
PACK OK: 30 types, N relations, 0 findings, 0 desynced   # desync structurally 0
$ rebar pack show decision -o json | jq '.edges.supersedes'
{"target":["decision"],"inverse":"superseded_by"}
$ rebar pack show decision -o json | jq '.edges.chosen.required_when'
{"status":["accepted","active"],"min":1}
$ rebar pack show nosuchtype; echo $?
error: not_found: unknown type "nosuchtype"
1
```
Break it on purpose: point an edge rule's `to:` at a nonexistent type → `pack lint` reports the dangling target and exits 1. Confirm you **cannot** create a one-directional triple — there is only one declaration to make.

### Design-Review Gate
R-SCHEMA (validate-before-unmarshal proven), R-NOSTRINGKEY (grep the pack package for relation string literals — should be zero in dispatch), R-PATTERN (lint is a rule registry), R-NODUP (generated types only, no hand mirror), R-DECOUPLE (pack values live in YAML, not Go).

### Boost deposits
Likely: schema-validation wrapper, YAML load-and-validate helper, ordered-set/`Whitelist` primitive → go-boost if generic.

### Review checklist
The edge-rule YAML shape (**most load-bearing schema in the system — bless field spellings**); inverse-derivation and symmetric handling; the `layer` ordering semantics; the template/slot syntax (generators depend on it); `pack show` JSON shape (it's a skill contract — DR-017).

---

## Milestone 2 — Canonical store + note lifecycle + linter v1

**MVP statement:** a validated typed note store on plain files, with the store as a pure
**location**. Create/read/list/update/delete; the linter enforces pack invariants.
*The product is "a validated canonical store you point at, never one baked into the tool."*

**Deliverables:** `new/get/list/update/rm`, `lint [--strict|--warn]`, `NoteRepository` over the resolved store path, the **demo-store generator**, store↔pack pinning.

### Tasks
- **T2.1 — NoteRepository (Strategy).** `rebar/repository`: `NoteRepository` interface (Read, Write, List(filter), Delete, Exists). `repository/canonical`: `store/<type>/<id>.md` (DR-015); frontmatter round-trip **preserving unknown keys**; `content_sha256` on write; atomic temp+rename. The interface is the seam every later store/graph plugs into (R-PATTERN).
- **T2.2 — Service layer (single mutation path).** `rebar/service`: `Service` holds `NoteRepository` + `*Pack`. `New(type,id,opts)` generates generic frontmatter (id, type, status, empty relation keys, provenance stamp) + body from the **template engine** (M1). `Get`, `List(filter)`, `Update`, `Remove`. Only `service` writes canonical (DR-003, R-CORE).
- **T2.3 — Linter v1 (rule registry).** `rebar/linter`: rules as registered visitors — frontmatter matches strict generated schema; unknown type; status exists; provenance required unless `provenance_exempt` (invariants-as-data, DR-013); `required_when` **evaluated, warned only** until edges land (M3). `--strict` (findings→exit 1) / `--warn`.
- **T2.4 — Store↔pack pin.** Write the store manifest pinning the pack ref/hash (§2b); `lint` warns if the loaded pack differs from the pinned one.
- **T2.5 — Demo-store generator.** A standalone script (decoupled, **not** a CLI command) that emits a small realistic store via `apply` (once M4 lands, it uses changesets; until then a documented seed). This replaces "ship a store" — the store is generated, never committed as product.
- **T2.6 — CLI + parity seed.** Commands for all of the above; `-o json` for `get`/`list`. Begin the **parity fixture** that M8 will assert (record the canonical JSON shapes now).

### Manual test — expect this
```
$ rebar new technology tech-grpc --set name="gRPC"
created store/technology/tech-grpc.md
$ rebar get tech-grpc -o json | jq '.type,.status'
"technology" "draft"
$ rebar new decision adr-001 && rebar update adr-001 --status accepted && rebar lint
WARN adr-001: edge "chosen" required_when status=accepted (0 present)   # edges arrive in M3
$ rebar rm tech-grpc && rebar get tech-grpc; echo $?
error: not_found
1
```
Inspect `store/decision/adr-001.md`: frontmatter contains only generic schema-declared fields + relation keys — **nothing invented** (R-NODUP, R-SCHEMA). Confirm no pack type/status string is hard-coded in `cli/` (R-DECOUPLE).

### Design-Review Gate
R-METHOD (note behavior as methods on the model, not free functions), R-NODUP (no `noteYAML` mirror — the CR-006 lesson), R-CORE (single mutation path), R-DECOUPLE (store is a path; CLI has no store contents), R-BOOST (atomic-write, sha, temp-rename → go-boost if generic).

### Review checklist
Store layout (`<type>/<id>.md`) & frontmatter serialization style (you'll read these for years); which findings are error vs warn; `update` flag ergonomics; store-pin manifest shape.

---

## Milestone 3 — Typed graph in frontmatter: link/unlink/resolve + linter v2

**MVP statement:** the typed graph exists on plain files. `link`/`unlink` validate against
the whitelist and **derive the inverse from the single edge rule** (not two hand-kept
lists); `resolve` finds notes by alias; the full linter enforces invariants and the
desync count is a hard **0** by construction. *The product is "an enforced typed graph
that cannot desync."*

**Deliverables:** `link/unlink/resolve`, inverse derivation, linter v2 (illegal triples, required edges, orphans, layer-direction, `relates_to` smell), `fix`, `rm` with inverse cleanup.

### Tasks
- **T3.1 — Link service (Command, atomic).** `service.Link(src, rel, dst)`: both exist → `ValidateTriple` → append dst under `rel` (dedupe) → derive inverse via `Pack.Inverse` (from the **one** edge rule) → write both sides (symmetric writes same key) → single atomic op (both or neither). `Unlink` reverses. `Remove(id)` walks referrers and cleans derived inverses, reporting what it touched.
- **T3.2 — Resolve.** `service.Resolve(text)`: exact id → exact alias → case-insensitive → prefix; ranked matches with match-kind. Alias index scans the store (in-memory per invocation; graph accelerates in M5).
- **T3.3 — Linter v2.** New rules (each a registered visitor): illegal triple in frontmatter; `required_when` now **errors** under `--strict`; inverse consistency (auto-fixable); orphan (non-exempt, no provenance relation); layer-direction violation; `relates_to` deprecation smell. `rebar fix` applies auto-fixes (missing inverses, dedupe) with a diff-style report. **Desync health gate:** the linter reports a desync count that must be 0 — and with single-declaration edges, it is 0 unless someone regresses the model.
- **T3.4 — minivault upgrade.** Fixtures include the deliberate illegal edge + orphan + dup pair; linter tests assert **exact** findings.

### Manual test — expect this
```
$ rebar new guideline gl-api-style && rebar link adr-001 chosen gl-api-style
linked adr-001 -[chosen]-> gl-api-style   (+inverse chosen_by on gl-api-style)
$ rebar get gl-api-style -o json | jq '.relations.chosen_by'
["adr-001"]
$ rebar link adr-001 calls gl-api-style; echo $?
error: relation "calls" not allowed for decision -> guideline
1
$ rebar link adr-002 supersedes adr-001   # the new ADR-lineage edge from M1
linked adr-002 -[supersedes]-> adr-001   (+inverse superseded_by)
$ rebar lint --strict; echo $?
OK (0 findings, 0 desynced) ... 0
$ rebar rm gl-api-style
removed gl-api-style; cleaned inverse refs on: adr-001
```

### Design-Review Gate
R-NOSTRINGKEY (inverse derived from typed edge rule, not a `chosen→chosen_by` string map in code), R-NOEDGE (symmetric relations handled by the model, not a special branch), R-PATTERN (link/unlink/rm as Command ops that M4 reuses), R-CORE (atomicity in service).

### Review checklist
Inverse naming convention (decide once — migrating later is real); symmetric storage; whether `link` upsert-creates missing targets (recommend no); `fix` aggressiveness.

---

## Milestone 4 — Rebar as an API: changesets, apply, and the first skill-guide

**MVP statement:** external programs drive Rebar atomically, and the **first worked
skill-guide exists as a decoupled artifact for the user's agent harness**. A changeset
describes a batch; `apply` validates all-or-nothing; `--dry-run` previews. **No binary is
aware of skills** — they are guides the harness feeds its LLM. *The product is "Rebar as
an API, plus a worked how-to guide that teaches an agent to use that API."*

**Deliverables:** changeset v1 (schema-first, versioned), `apply [--dry-run]`, the **conversation-sweep** reference skill-guide fully worked (a harness artifact, **not** a CLI command), a committed `demo-seed` changeset applied via `apply`, the start of `docs/cli-reference.md`.

### Tasks
- **T4.1 — Changeset format (schema-first, Command vocabulary).** `rebar/model/changeset` + `docs/changeset-v1.md` + JSON Schema:
  ```yaml
  version: 1
  ops:
    - new:    { type: technology, id: tech-grpc, set: { name: gRPC } }
    - update: { id: adr-001, set: { status: accepted }, section: { heading: Context, body: "..." } }
    - link:   { src: adr-001, rel: chosen, dst: tech-grpc }
    - unlink: { src: a, rel: r, dst: b }
    - rm:     { id: x }
  ```
  Each op is a **typed Command** in a registry (R-NOSTRINGKEY, R-PATTERN) — dispatch is table-driven, not a `switch` on `"new"`.
- **T4.2 — Apply service (two-phase, all-or-nothing).** Validate all ops against pack + store (unknown types, illegal triples, missing refs **including intra-changeset refs**), then apply all or none (staging + rename; document the rollback model). `--dry-run` = phase 1 + op-by-op verdict. Exit 1 with a JSON error report naming every failing op. Emit an **apply-report artifact** to stdout JSON (observability from day one).
- **T4.3 — Skill-guide format (no binary involvement).** Define the `skills/*/` layout for an agent-harness guide: a human/LLM-readable guide (the worked flow) plus whatever descriptor the target harness expects. Confirm — and enforce with a grep gate in CI — that **no binary references `skills/` at all**: there is no `skill` command, no dispatcher, no runner (§2c, DR-016). Skills are inputs to the user's harness only.
- **T4.4 — The conversation-sweep reference skill-guide.** `skills/ingest-conversation/`: the **fully worked, copy-pasteable** guide the user explicitly wants — teaching an agent, given a transcript, the exact sequence: `resolve` (dedup) → `search`/anchors → build changeset → `apply --dry-run` (show the op-by-op verdict JSON) → `apply`, with real inputs and real JSON at each step. It documents the human-confirmation point (the agent shows the dry-run and waits for approval). Any LLM reasoning is the **harness's**, driven by this guide — **not** run by a binary. This guide is what the user drops into their agent harness to teach it the sweep flow.
- **T4.5 — demo-seed changeset + demo-store generator.** A committed `demo-seed` **changeset** (e.g. `examples/demo-seed.changeset.yaml`) builds a mini ADR record (coe → investigation → decision → guideline); the user runs it with `rebar apply`. The M2 demo-store generator is a standalone script that emits through `apply`. Neither is a `skill` invocation — both are plain inputs to `apply`.
- **T4.6 — CLI reference (living).** Start `docs/cli-reference.md`: every command, flag, and `-o json` shape (a pinned skill contract, DR-017). Grow it each subsequent milestone.

### Manual test — expect this
```
$ rebar apply examples/demo-seed.changeset.yaml
applying changeset (6 ops)... OK
$ rebar apply bad.yaml --dry-run -o json | jq '.ops[3].error'
"relation \"calls\" not allowed for decision -> guideline"
$ rebar apply bad.yaml; echo $?     # nothing written
1
$ rebar list --type technology | wc -l   # unchanged from before the sabotage
$ rebar --help | grep -c skill      # the CLI has NO skill surface
0
```
The conversation-sweep guide is exercised by *following it in an agent harness*, not by a
CLI command — that is the decoupling made concrete.

### Design-Review Gate
R-PATTERN (op registry, not a switch), R-NOSTRINGKEY (op kinds are typed), R-NODUP (apply reuses M3 Command ops — no parallel mutation path), R-DECOUPLE (**grep every binary for `skills/` — zero hits; no `skill` command exists**), R-CORE (no LLM anywhere in the binaries; LLM reasoning is the harness's, guided by the skill-guide).

### Review checklist
**The changeset schema — the most load-bearing contract in the system.** Op vocabulary, intra-changeset ref semantics, all-or-nothing vs `--continue-on-error`, apply-report shape. The skill-guide format (what a harness consumes). Confirm the sweep guide reads as a real, agent-followable how-to — and that no binary can list or run it.

---

## Milestone 5 — Graph repository + factory + token-efficient contracts

**MVP statement:** the canonical store indexes into a real graph DB chosen by config;
typed traversal works; and **token-efficient response contracts are baked in from the
first byte** (not retrofitted). *The product is "the graph is queryable, cheaply."*

**Deliverables:** `GraphRepository` interface + Neo4j impl + factory, `index [--rebuild]`, `neighbors`, `query`, write-through, docker-compose — with projection/header/sha contracts from `token_optimization.md`.

### Tasks
- **T5.1 — Interface + Factory.** `GraphRepository` (Rebuild, UpsertNote, DeleteNote, UpsertEdge, Neighbors, Query); `repository/factory.go` `NewGraphRepository(cfg)` switching on `graph.driver` (`neo4j` now; `falkordb` slot reserved) — **Factory pattern**, core sees only the interface (R-PATTERN, R-CORE).
- **T5.2 — Neo4j impl.** Node per note (label from type, props from generic scalars); one relationship type per relation; `id` constraints. `Rebuild` = drop+load; `index` diffs by `content_sha256`.
- **T5.3 — Token-efficient contracts (bake in now — retrofitting is a breaking change).** Per `token_optimization.md`:
  - **Projection is a first-class param** on read paths: `view: header|summary|full` — `header` = id/type/status/**name**/relations, no body. Implemented as **field projection on the canonical type** (R-NODUP — not a parallel `NoteHeader` struct).
  - `Neighbors` returns **name + one-line summary + content_sha256 per neighbor** (kills the N+1: the agent stops calling `get_note` just to identify a node).
  - **Depth guard** on `Neighbors` (cap ≤2, per-node cap with `truncated: true`).
  - `content_sha256` surfaced in headers for `if_none_match` dedup at the protocol boundary (M8 uses it).
- **T5.4 — Write-through (Strategy, canonical is truth).** `service.Link/New/Update/Remove/Apply` upsert into the graph **after** successful canonical writes; on graph failure, warn-and-continue (canonical never blocks; `index` heals). Behind `graph.write_through`.
- **T5.5 — CLI + infra.** `neighbors <id> --rel <r> [--depth n]`; `query <cypher>` (labeled escape hatch, config-gateable); `index --rebuild`; `docker-compose.yaml` (Neo4j + volumes); integration tests behind a build tag (skip if no DB).

### Manual test — expect this
```
$ docker compose up -d neo4j && rebar index --rebuild
indexed: 16 notes, 22 edges
$ rebar neighbors adr-001 --rel chosen -o json | jq '.[0]'
{"id":"gl-api-style","type":"guideline","status":"active","name":"API style guide","sha":"…"}
   # name+sha present → no follow-up get_note needed (N+1 killed)
$ rebar neighbors adr-001 --depth 3; echo $?   # depth guard
error: depth 3 exceeds max 2
1
$ rebar get adr-001 --view header -o json | jq 'has("body")'
false
$ rebar query 'MATCH (n:decision) RETURN n.id'
adr-000
adr-001
```
Kill Neo4j → `rebar new` still succeeds (canonical never blocks) with a warning; `rebar index` after restart heals.

### Design-Review Gate
R-PATTERN (Factory + Strategy), R-NODUP (projection on the model, not header DTOs), R-NOSTRINGKEY (relation→Cypher rel-type via typed mapping), R-FACES (projection shapes are the contract M8 will mirror), R-CORE (graph behind interface).

### Review checklist
Property mapping (shapes every future filter); relation-name casing in Neo4j; write-through failure policy; **the projection param names & header field set** (these become the MCP contract — bless consciously); depth cap default.

---

## Milestone 6 — Search, candidates, heal, audit (+ retrieval-regression seed)

**MVP statement:** hybrid search works; the deterministic candidate finder proposes typed
links; `heal` re-runs it vaultwide; embedding is invisible inside the repo; and a
**retrieval-regression harness** guards traversal quality. *The product is "the graph
connects itself, with your approval — and can't silently regress."*

**Deliverables:** `search`, `candidates <id>`, `heal`, `audit`; vector + FTS inside Neo4j (RRF); dup detection; the **Meridian retrieval-regression fixture** wired into CI.

### Tasks
- **T6.1 — Search inside the repo.** Extend `GraphRepository` with `HybridSearch(text, filters, k)`. FTS over title+body; vector over body embeddings; **embedding provider internal to the repo** (`graph.embedding: {provider: local|none}`; `none` degrades to FTS-only and says so). Reciprocal-rank fusion.
- **T6.2 — Candidate finder (no LLM).** `rebar/linkfinder`: four signals (alias/entity scan via Resolve, semantic top-K, keyword/BM25, graph proximity) → union + rerank → `[]Candidate{Target, Score, Signals, LegalRels}` where `LegalRels` comes from the whitelist (src×dst). **No LLM anywhere** (DR-016); selection is the caller's job. Signal weights are **config, not constants** (R-NOEDGE — no magic numbers baked in).
- **T6.3 — CLI.** `search <text> [--type --status --tags]`; `candidates <id> [-o json]` (skill contract); `heal [--since]` proposes links (no auto-apply; `--apply-safe` applies only exact-alias); `audit` = full lint + orphan/dup report artifact.
- **T6.4 — Dup detection.** In linter/audit: same `source_id` = error; semantic similarity above a **config** threshold = warning with the pair listing.
- **T6.5 — Retrieval-regression harness.** Wire the **Meridian corpus** (`docs/mcp-test-corpus/`) + graded prompts (`docs/MCP_TEST.md`) into an automated check: given a fixed store + pack, assert expected traversal answers for a battery of multi-hop questions. Pack/tool changes that regress answers **fail CI**. This is the artifact that catches "the edge I needed wasn't legal" before release.

### Manual test — expect this
```
$ rebar search "checkout latency" --type coe
coe-outage-1  0.87  (vector+fts)
$ rebar candidates inv-perf-spike -o json | jq '.[0]'
{"target":"adr-001","score":0.91,"signals":["alias","proximity"],"legal_rels":["investigates"]}
$ rebar heal --apply-safe
applied 2: inv-perf-spike -[investigates]-> adr-001, ...
$ rebar audit -o json | jq '.duplicates'
[]
$ make retrieval-test        # Meridian battery
retrieval: 24/24 graded prompts pass
```
With `graph.embedding.provider: none`, `search` still works and prints `(fts-only)`.

### Design-Review Gate
R-NOEDGE (weights/thresholds are config), R-NOSTRINGKEY (signals are typed, `LegalRels` from the whitelist not string parsing), R-CORE (no LLM in linkfinder), R-PATTERN (signals as a composable set, rerank as a strategy).

### Review checklist
Signal weights & rerank formula (config); the `Candidate` JSON (skill contract); `heal --apply-safe` bar; dup threshold default; **the retrieval-battery expected answers — these encode "what good retrieval means" — review them like acceptance tests.**

---

## Milestone 7 — Units of work: singleton default + dossiers

**MVP statement:** `get_unit` semantics are live: every note is a unit-of-one; types with
`unit:` blocks expand to full records; dossiers compile for reading. *The product is
"give me the full record" works.*

**Deliverables:** `unit list|show|compile`, closure with bridges, topological dossier ordering, `in_unit` materialization.

### Tasks
- **T7.1 — Closure engine.** `rebar/units`: `Compute(anchor) (members, bridges)` — singleton default when the type has no `unit:` block (DR-014); expanded closure follows the block's steps (rel, dir, depth) with `boundary` relations as bridges and `max_size` guarding runaway closures (exceeding it errors, naming the greedy step — R-NOEDGE: the guard is the model, not a special case).
- **T7.2 — Ordering (pure, table-tested).** Topological order over closure edges by relation semantics (trigger relations first: `motivated_by`/`caused_by` → `investigates` → anchor → `implemented_by`), `updated` as tiebreaker. Which relations count as "trigger" is **config per unit rule** (R-NOSTRINGKEY — not a hard-coded relation list in Go).
- **T7.3 — Dossier compile.** `unit compile <anchor>` writes `store/unit-view/unit-<anchor>.md` with `generated: true` + ordered `![[member]]` embeds; linter skips `generated: true` except staleness; recompiled by `index`.
- **T7.4 — Materialization + CLI.** `index` writes `in_unit` on member nodes; `unit list <type> [--since]`, `unit show <anchor>` (members + bridges, `-o json`, honoring the M5 projection).

### Manual test — expect this
```
$ rebar unit show tech-grpc        # no unit block on technology
unit(tech-grpc): singleton
members: tech-grpc
bridges: chosen_by->adr-001, evaluated_by->inv-perf-spike
$ rebar unit show adr-001
members (5, ordered): coe-outage-1, inv-perf-spike, adr-001, gl-api-style, comp-checkout
bridges: supersedes->adr-000
$ rebar unit compile adr-001 && head -3 store/unit-view/unit-adr-001.md
... ![[coe-outage-1]] ...
```
Sabotage: set `depth: 9` on a closure step → `unit show adr-001` fails with the max_size guard naming the step.

### Design-Review Gate
R-NOSTRINGKEY (trigger relations as config), R-NOEDGE (max_size guard, not edge-case ladders), R-METHOD (closure/ordering as methods on unit types), R-NODUP (unit payload projects the note model).

### Review checklist
The ordering heuristic (config list per unit rule); dossier location/naming; whether `unit show` on a singleton says "singleton" loudly (yes — it teaches the model).

---

## Milestone 8 — `rebar-mcp`: the agent connects (parity + duplex)

**MVP statement:** a **separate module/binary** exposes the read surface (+ gated writes)
so a real agent can search, traverse, and pull full unit records — with tool payloads
that are **provably identical** to the CLI's `-o json` (R-FACES) and **token-efficient by
construction** (M5 contracts). *The product is "an AI can use the KB — cheaply and
consistently."*

**Deliverables:** `rebar-mcp` binary (its own module, independently releasable); tools `hybrid_search, get_note, get_neighbors, resolve, get_unit, list, pack_show`; gated `apply`; the **three-faces parity test**; MCP-client (duplex) foundation.

### Tasks
- **T8.1 — Binary + wiring (its own module).** `mcp/` module builds `rebar-mcp`; constructs the **same** service/repository stack from the same config; core unchanged and unaware (DR-016, R-CORE). Stdio + HTTP/SSE. Releases independently (`rebar-mcp/vX`).
- **T8.2 — Tools (thin mappings, one behavior).** Each tool is a thin adapter over a service call, mirroring CLI semantics and JSON **exactly**. `list` is **header-only by default** (token_optimization #2); `get_note`/`get_unit`/`list` accept the `view` projection; `get_note` accepts `if_none_match: <sha>` → returns `{id, sha, unchanged:true}` on match (protocol-boundary dedup, #4); `get_neighbors` carries name+summary+sha (#3).
- **T8.3 — Three-faces parity test (R-FACES made real).** A test that runs the same operation through CLI `-o json` and the MCP tool and asserts **byte/shape-identical** payloads for `pack_show`, `get`/`list`, `candidates`, `get_unit`, changeset apply-report. This is the test the design always claimed but never had (§8 delta).
- **T8.4 — Write gating.** `mcp.allow_writes: false` default; when true, only `apply` (changesets, dry-run supported) — never raw file ops. Per-tool enable list in config (RBAC hook, Productionizing).
- **T8.5 — MCP-client (duplex) foundation.** A thin **MCP-client capability** (connect, list tools, call tool) for reaching other servers (codebase-memory, filesystem, git) — belonging to the **harness/generator side** (a standalone orchestration tool the user's agent or a generator script uses), **not** in core and **not** invoked by any `rebar` binary. This is the seam real generators (Productionizing) build on.
- **T8.6 — Smoke harness.** A stdio script (initialize, list tools, call each) in CI; README shows connecting to Claude Code / Claude Desktop.

### Manual test — expect this
```
$ rebar-mcp --stdio < smoke/requests.jsonl | jq '.result.tools | length'
7
$ make parity-test
parity: CLI -o json ≡ MCP tool output for 5 contracts — OK
$ grep allow_writes rebar.yaml
mcp: { allow_writes: false }
# agent attempting apply => tool error "writes disabled"
# ask a connected agent "what led to adr-001?" => it calls get_unit(adr-001), answers from members
```

### Design-Review Gate
R-FACES (parity test green — the headline), R-NODUP (tools reuse service, no parallel serializers), R-CORE (mcp module only; core has no MCP import — depguard proves it), R-DECOUPLE (tools expose pack via `pack_show`, never bake type names).

### Review checklist
Tool descriptions (agents behave as well as these read — review like UX copy); `get_unit` payload caps (member cap? body truncation?); gating defaults; the duplex client's trust/auth boundary. **The agent-architect budget (§2d):** can a consumer produce a cross-repo/decision answer with **zero source reads** under a fixed context budget from `get_unit`/`get_neighbors`/`hybrid_search` alone? If it must fall back to reading files, the projection/dossier contracts are too thin — fix them here, not in the harness.

---

## Milestone 9 — The human faces: Obsidian projection, `rebar-web`, migrations

**MVP statement:** the human-facing convergence — a decorated Obsidian vault projected
from canonical (with body-edit round-trip), a `rebar-web` instance editor that renders
and safely edits the typed graph, and a migration engine that evolves the model with
blast-radius preview. *The product is "open it in Obsidian and it's pleasant; review and
fix it visually; remodel without fear."*

> This is the largest milestone (it converges the old M8+M9+M10). Work it as three
> reviewable sub-increments **9a → 9b → 9c**; each is independently testable and tagged.

### 9a — View engine + Obsidian projection (`rebar-web` not required)
- **Pack view rules** (`packs/engineering/views/obsidian.yaml`): type→dir mapping, filename pattern, injected sections (`## Related` from relations; dossier for unit anchors), MoC list.
- **Projector** `rebar/views`: `Project(view)` renders every note → `vault/` per rules using the **template engine** (M1) — a real engine, not a copier; writes `## Related` wikilinks grouped by relation; emits a **manifest** (`vault/.rebar-manifest.json`: viewPath ↔ noteID + content hash).
- **Sync v1:** diff view files vs manifest; changed **body** → `service.Update(section)`; changed status → status update; edits inside projected regions (`## Related`, dossiers) rejected with a precise warning; renames/moves warned, not applied; conflicts reported (git on canonical is the 3-way fallback). Round-trip test: project → edit body → sync → `get` shows it → re-project is a no-op.

### 9b — `rebar-web` instance editor (its own module)
- **Server** `web/` module builds `rebar-web`; same service stack; REST API (instance endpoints); `go:embed` the built SPA; core never imports web (R-CORE, depguard). Independently releasable.
- **SPA (Cytoscape):** nodes styled by `status→color`/`type→shape` **from `pack show`** (never hard-coded — R-DECOUPLE); relation-labeled edges; filter bar; click → side panel with rendered markdown + edit; **link-drag picker populated only with legal relations for that type pair** (the whitelist as UX — and with single-declaration edges, this list is finally correct, `pack_structure.md`).
- **Unit lens:** hull around members, dashed bridges, dossier panel. **Concurrency guard:** ETag/sha on payloads; stale write → 409 with reload prompt (reuses the M5 `content_sha256`).

### 9c — Migrations + visual schema editor
- **Migration engine** `rebar/migrate`: op types implementing `Preview(store, pack) BlastRadius` and `Apply(...)` (**Command pattern**, R-PATTERN; op vocabulary typed, R-NOSTRINGKEY): `add_*`, `rename_type`, `rename_relation`, `merge_relation`, `remove_from_edges`, `retarget`, `flag_for_review`. Runner tracks `schema_version` in `pack.yaml`; each apply = frontmatter rewrites via `NoteRepository` + pack edits + `view project` refresh + `index`; `--preview` prints per-op counts without writing; one apply = one clean git diff.
- **Web schema mode:** second Cytoscape scope — types as nodes (size = instance count), whitelist edges (thickness = usage, zero-use flagged dead), red overlay from `audit`; property panels for edge specs/fields/statuses/presentation/unit rules; template body in a text panel (the template engine is web-editable).
- **Additive vs structural routing (DR-009):** additive edits write pack YAML + `pack lint`; structural edits **generate a migration**, show blast radius, require explicit apply — the canvas never bypasses the engine.

### Manual test — expect this
```
# 9a
$ rebar view project
projected 16 notes -> vault/ (manifest: 16 entries)
$ sed -i 's/latency budget/latency budget (p99)/' vault/decisions/001*.md && rebar view sync
synced 1 body edit -> adr-001
$ echo "[[hand-added]]" >> vault/decisions/001*.md && rebar view sync
WARN adr-001: edit inside projected section '## Related' ignored — use `rebar link`
# 9b
$ rebar-web --addr :8080     # drag decision→guideline: picker offers only [chosen, rejected, considered]
                              # drag decision→function: picker empty ("no legal relations")
                              # edit body, save; rebar get shows it; edit after CLI touched it → 409
# 9c
$ rebar migrate --preview --to 2
merge_relation maintained_by->owned_by: 4 notes, 5 edges affected
$ rebar migrate --to 2 && rebar lint --strict && echo OK
OK
# schema mode: rename coe→incident-review → "structural: migration 0003, blast radius 2. Apply?" → renames everywhere
```

### Design-Review Gate
R-DECOUPLE (web reads all visual encodings from `pack show` — grep the SPA for type/status literals; there must be none), R-PATTERN (migration ops as Commands, projector rules as data), R-CORE (web + migrate obey import rules), R-FACES (web API payloads share the note/graph shapes), R-NODUP (SPA consumes the canonical JSON, no bespoke DTOs server-side).

### Review checklist
Decoration rules (numbering, title-in-filename — decide by looking at a real vault); projected-region markers; sync conflict policy; which mutations the UI exposes (recommend link/unlink/status/body, no `rm`); auth for non-localhost (basic token now or defer to Productionizing); **migration op vocabulary completeness** (walk doc 2 §B3 — every row maps to an op); blast-radius fidelity; migration file readability.

---

## Productionizing — the "+1" (à-la-carte, each item independently shippable)

Not one MVP: a **menu of production concerns**, drawn from the user's list (docs, website,
security, hardening, testing, more integrations) plus the `production_delivery_backlog.md`
gaps. Pick items when the pain is real — but everything here must exist before a 1.0.

### P1 — Documentation (Markdown-first, ships with code)
- **Reference set** (written alongside milestones, finalized here): `cli-reference.md` (every command/flag/`-o json` shape — a pinned contract), `configuration.md` (precedence, XDG, env, store↔pack pin — folds in `neo4j-quickstart.md`), `packs.md` (single-edge model, versioning, pinning, authoring), `templates.md` (syntax, slots), `generators.md`, `mcp-integration.md` (duplex, trust boundaries), `skills-cookbook.md`, `changeset-v1.md`, `web-api.md`, `search-retrieval.md`.
- **As-built deltas** appended to `rebar-1..4-*.md` where implementation diverged.
- **Every doc verified against code** (changeset spec ≡ `changeset` model; web-api ≡ shipped endpoints; parity claims ≡ the parity test).

### P2 — Website (Hugo static site)
- Hugo renders `docs/` into the public site; theme, nav, versioned docs, search. The Markdown is the single source (no CMS). Built in CI, published on release (GitHub Pages / object storage). Landing page states the differentiator (DR-013 "un-wrappable core is the moat").

### P3 — Security & hardening
- **Auth/RBAC:** non-loopback MCP requires a token (exists); extend to `rebar-web`; **per-caller tool scoping** (the RBAC hook, doc 3 / M12). Per-tool enable lists graduate to real policy.
- **`rebar verify`:** store↔graph consistency check (promote from the old M12 menu to a shipped command).
- **Backup:** documented store backup/restore; git on canonical as the audit/3-way fallback.
- **Secrets:** LLM/provider keys live in skill-side config only (never core, never committed); document the boundary.
- **Supply chain:** `govulncheck` in CI, dependency pinning, SBOM on release, signed release artifacts.

### P4 — Testing & quality gates
- **Three-faces parity test** (from M8) is a permanent CI gate.
- **Retrieval-regression harness** (from M6) on the Meridian corpus is a permanent CI gate — pack/tool changes can't silently regress traversal.
- **Agent-consumer token budget** (§2d) as a permanent CI gate: a scripted agent-architect answers a fixed battery of cross-repo/decision questions through the MCP tools **only** (zero source reads), asserting each stays under a context budget and that `get_unit`/`get_neighbors` carry enough (name + summary + `content_sha256`) to avoid N+1 `get_note` follow-ups. Regressions in payload frugality fail CI.
- **Integration matrix:** Neo4j (and the reserved FalkorDB) via docker-compose; skip-if-no-DB build tags.
- **Table-driven tests per package** (DR-017); golden-file tests for `-o json` schemas; the M0 bug clusters (init cleanup, dry-run validation, MCP tool list, store-path resolution) each get a **regression test** so the redo can't reintroduce them.
- **Fuzz/property tests** on frontmatter round-trip and changeset validation.

### P5 — More integrations & real depth
- **Generator framework:** a **Generator contract** (input → validated changeset — a standalone program/script the user runs, whose output is fed to `rebar apply`, R-PATTERN). Real `repo-sweep`: tree-sitter (multi-language) or an external code-intelligence MCP via the duplex client (M8), regex as fallback only; idempotent re-sweep keyed on stable source id + `content_sha256`; `--fill-slots` LLM step with provider config **on the generator/harness side** (never in a `rebar` binary); granularity as pack config. Generators are harness/tooling artifacts — **no `rebar` binary runs them.**
- **Skills cookbook:** the catalog of crucial flows as **agent-harness guides** (sweep-repo, ingest/summarize-conversation, scaffold-ADR, heal-links, dedup, promote draft→active, weekly-digest, orphan-triage) — each a **fully worked** CLI/MCP sequence with real JSON that the user drops into their harness to teach its LLM. Guides only; still nothing a binary lists or runs.
- **Second graph driver (FalkorDB):** proves the Factory (M5) and the DR-015 decoupling claim; integration tests run against both.
- **Second view definition:** even a trivial static-site view, to prove views are pluggable (DR-015).
- **MCP-client orchestration:** formalize the multi-MCP wiring layer as a harness-side/generator tool (the duplex client of M8), kept out of core and out of the binaries.
- **Agent-architect memory (reference integration, §2d).** Point Rebar at a real multi-repo workspace's decisions and code map and let an external, context-frugal agent team (Pi / Claude Code / custom harness) use `rebar-mcp` as its architecture memory — `get_unit` for decision dossiers, `hybrid_search` for retrieval, `get_neighbors` for code↔decision impact. This is the §2d design partner made concrete: it exercises the token contracts (M5), parity (M8), and supersession (M1) against a demanding outside consumer, and it is the use case that pulls repo-sweep + the duplex client (above) forward.
- **Architecture-knowledge pack (second reference pack).** A pack beyond `engineering` — architecture patterns and language/code-quality practices as typed `guideline`/`concept`/`playbook` notes with `refines`/`supersedes`/`applies_to` relations. Proves packs are pluggable (DR-015, the way the second view proves views are), and hands an agent consumer a *typed, relatable* practices corpus instead of a flat document dump.

### P6 — Observability & performance
- **Structured logging** across faces; the **apply-report artifact** (from M4) as the mutation audit trail.
- **Caching distinction (token_optimization.md):** a server-side read cache buys latency, not tokens; the token win is the **`content_sha256` protocol-boundary dedup** (shipped in M8). Add the LRU for responsiveness; keep the sha-dedup for token cost.
- **Incremental indexing + watch mode.**

### P7 — Release engineering (multi-module, lockstep)
> **Mostly done, and no longer deferrable** — release engineering moved into the per-milestone
> close (CR-018). See [`docs/RELEASE-ENGINEERING.md`](../RELEASE-ENGINEERING.md).
- ~~goreleaser publishes each binary module on its own tag; a new `rebar-mcp` ships without touching the others.~~ → **superseded (R-LOCKSTEP):** one flat tag → one goreleaser run → one release carrying every binary.
- ~~changie produces per-module changelogs~~ → **superseded (CR-016):** one root changelog scoped by component.
- **Published, versioned JSON schemas** (`pack show`, `get`/`list`, `candidates`, changeset, apply-report) attached as release artifacts — skills depend on these (DR-017).
- **Version compatibility matrix** (which `rebar-mcp` works with which `rebar` library / pack `schema_version`).

---

## Dependency map & change-impact table

```
M0 → M1 → M2 → M3 → M4 → M5 → M6 → M7 → M8
                     └───────────────→ M9 (needs M5 graph; 9c needs M3)
Productionizing ← everything (each item gated on the milestone that produced its seed)
```

When you request a change, this is where it ripples — check the row, record a CR **and**
(if it's a "don't do this again") a Rules-Ledger entry:

| You change… | Re-touch |
|---|---|
| Edge-rule YAML shape (M1) — the single-declaration model | M2 serialization, M3 inverse derivation, M4 changeset validation, M5 graph rel-types, M9 `## Related` + web picker + migration ops |
| Note frontmatter / generated model (M1/M2) | M4 changeset spec, M5 property mapping, M8 tool shapes, M9 view rules, parity test |
| Store layout or store↔pack pin (M2) | M9 projector, M9c migration path handling |
| Inverse naming (M3) | M5 graph rel-names, M9 `## Related` rendering |
| Changeset schema (M4) — most load-bearing | M8 MCP `apply`, all skills, apply-report consumers |
| Projection / header contract (M5) | M8 tools (breaking if changed later — bake early), M9 web payloads |
| Candidate JSON (M6) | Skills that consume it |
| Tool shapes (M8) | Parity test, published schemas |
| View rules (M9a) | M9c post-migration re-projection |
| Statuses/colors (M1/M9c) | M9b styling only (cheap — it's config, read from `pack show`) |
| A new Design Charter rule (any review) | Every subsequent milestone's Design Gate |

---

*End of playbook. Suggested kickoff for the first session:*
> "Read `docs/rebar-6-production-playbook.md`, `docs/DESIGN-CHARTER.md`, and `docs/RULES-LEDGER.md`. Implement Milestone 0. Before coding, restate the goal, deliverables, the modules and file/type structure, which utilities you'll push to go-boost, and any deviations you propose."
