# CLAUDE.md — memkit

This repo is being built **from an empty directory** into a production-grade, multi-module
knowledge-graph product, following the playbook at
[`docs/production/rebar-6-production-playbook.md`](docs/production/rebar-6-production-playbook.md).
That playbook is the north star. This file is the operating manual; **`milestone.md` is the
live status board.** When in doubt, the playbook wins over this summary.

> The product is **memkit** (CR-009). The playbook still uses `rebar` throughout as its
> placeholder — read every `rebar*` identifier there as its `memkit*` equivalent, and prefer
> this file and [`docs/RELEASE-ENGINEERING.md`](docs/RELEASE-ENGINEERING.md) where they differ.

## How to work here

**All design and implementation work goes through the `principal-engineer` agent**
(`.claude/agents/principal-engineer.md`) — an experienced software engineer who is both an
architect and a coder. It leans on two skills:

- **`architecture`** — *above the package boundary*: boundaries, dependency direction,
  distributed patterns, ADRs, trade-offs, design patterns.
- **`code-quality`** — *at and below the package boundary, Go-specific*: errors, concurrency,
  interfaces, typed boundaries, naming, testing, linting, refactoring.

Where they overlap, **`code-quality` wins** — it is Go-specific; `architecture` is
stack-agnostic advice illustrated in Go. Invoke a skill at the moment of the decision it
governs, not after the code is written.

Work **one milestone at a time**, in the order in `milestone.md`. Never build ahead: work for
a later milestone becomes a `// TODO(M<n>)` plus a line in `NOTES.md`, never a speculative
implementation.

## The per-milestone loop

1. **Kickoff / restate.** Read `docs/DESIGN-CHARTER.md`, `docs/RULES-LEDGER.md`,
   `docs/CHANGELOG-DECISIONS.md`, the milestone's playbook section, and `milestone.md`. Then
   restate: the goal, deliverables, the module(s) and file/type structure, which utilities go
   to **go-boost**, and any proposed deviation. This restatement is the first review gate.
2. **Implement** only this milestone's tasks. Every non-domain utility goes to go-boost
   (R-BOOST), never a local `utils/`.
3. **Self-report** with the Milestone Report and run the playbook's "Manual test — expect
   this," showing real output.
4. **⛔ Human review gate** — stop and hand off (see below).
5. **After approval:** apply requested changes, record CRs + Rules-Ledger entries, **then
   write the manual verification guide** (see below) and execute it.
6. **Close = merge + cut + prove.** Merge the worktree into `main` (`--no-ff`), delete the
   worktree branch, then cut the release **one of two ways** (CR-027):
   - **CI (default)** — Actions → "Cut release" → Run workflow, type the exact version. One
     `workflow_dispatch` job batches the changelog, pins requires, tags everything (annotated,
     one commit), **re-proves the cut**, then pushes — cutting and publishing together, in one
     deliberately-triggered run. See [`docs/RELEASE-ENGINEERING.md`](docs/RELEASE-ENGINEERING.md)
     §4c for what keeps this safe (explicit trigger, human-typed version, pre-push proof, an
     optional environment approval gate) and for why the old local/remote time gap does not
     survive inside a single, ephemeral CI run.
   - **Local (fallback)** — **cut** (`make release VERSION=vX.Y.Z` — batches the changelog, pins
     requires, annotated tags all on one commit), then **prove the cut**
     (`make release-verify VERSION=vX.Y.Z`). All of this is **local**. **Publishing is a separate
     act** (`make publish VERSION=vX.Y.Z`) — done whenever you're ready, and *never* a close
     criterion here: it needs a remote and published dependencies, neither of which the milestone
     controls. Cut early, publish late; a local tag is free to fix, a published one is permanent.

   Either way, the milestone is Closed once a cut exists and is proven. Choosing the CI path also
   publishes it in the same act — make that choice deliberately and record which path was used in
   `milestone.md`'s Releases table. See
   [`docs/RELEASE-ENGINEERING.md`](docs/RELEASE-ENGINEERING.md) §4/§7.

## The two gates — mandatory, in this order

Every milestone ends with two gates. Neither may be skipped or reordered.

### 1. Human review gate (after the Milestone Report)
Implementation stops here. The agent posts its Milestone Report and the playbook's manual-test
output, then **waits for a human reviewer to explicitly approve.** No tagging, no closing, no
starting the next milestone until approval lands. If the reviewer requests changes, make them,
re-report, and stop again. **Approval of one milestone never implies approval of the next.**

The reviewer walks: the playbook's **Review checklist**, the **Design-Review Gate**, and the
manual test. Accepted changes become numbered **CR**s in `docs/CHANGELOG-DECISIONS.md`; every
"don't do this again / always do this" lesson becomes a numbered rule in
`docs/RULES-LEDGER.md` that every later Design Gate must check.

### 2. Manual verification guide (only *after* the review is over)
Once — and only once — the review is approved, write
`docs/verification/M<N>-verification.md` from the template in that directory. It is a
from-scratch, copy-pasteable guide a human runs to verify **the full product as it stands at
this milestone**: not just the new feature, but everything built through it, end to end. It
must reflect the *reviewed and corrected* state — which is exactly why it is written after the
review, never before. Writing it before the review is a process violation. Execute it yourself
and confirm every step passes before closing the milestone.

## The Design Charter — hard rules (enforced at every Design Gate)

A milestone does not pass until each is *pass*, *N/A*, or a **justified, recorded** exception.
(The full charter is written to `docs/DESIGN-CHARTER.md` in M0; this table is the always-loaded
copy.)

| ID | Rule |
|---|---|
| **R-BOOST** | Every non-domain utility lives in **go-boost** and is imported. No local `utils/`/`helpers/`. |
| **R-METHOD** | Behavior on a type is a **method on that type**, not a free function taking it. |
| **R-NODUP** | One model, projected — **never** a `noteYAML`/`NoteView`/`noteDTO` mirror. |
| **R-NOSTRINGKEY** | No behavior keyed on **string matching**. Relations/types/statuses/ops are typed enums / registered values, dispatched via table or interface. |
| **R-PATTERN** | Every extension point uses a **named pattern** chosen deliberately (Strategy, Factory, Registry, Visitor, Command). No ad-hoc growing `switch`. |
| **R-NOEDGE** | Handle the **general case** with the model, not special-case `if` ladders. |
| **R-SCHEMA** | Machine-facing shapes are **schema-first**: JSON Schema is truth, Go types generated, YAML validated before unmarshal. |
| **R-CORE** | Core imports **no** LLM/SDK/web/MCP/CLI framework. Only `service` writes canonical. |
| **R-FACES** | CLI `-o json`, MCP output, and web payloads are **one shape, N faces**, asserted by a parity test. |
| **R-DECOUPLE** | Binaries are **unaware** of pack contents and store contents and have **no skill surface at all**. |
| **R-TAGPATH** | A module's path is its **repo path + directory**; its tag is **`<dir>/vX.Y.Z`**. No module may name a directory that doesn't exist. |
| **R-NOREPLACE** | No **committed** `replace` in a releasable module — it breaks `go install`. `go.work` (gitignored) is the only dev wiring. |
| **R-LOCKSTEP** | memkit's modules share **one version**, tagged on **one commit**. |
| **R-CADENCE** | A package earns its own **module** only for an independent **version cadence** — never for dependencies (pruning already isolates those). |
| **R-CURATE** | A utility enters go-boost only if non-domain, **concept-named**, reusable, tested. R-BOOST says *where*; R-CURATE says *whether*. |

## The decoupling contract (the spine — every milestone upholds it)

Three things live in the repo so the product is runnable, but **no binary is aware of their
contents**:

- **Pack** — configuration-as-data, resolved only from `--pack` › `MEMKIT_PACK` › config ›
  `./packs/<name>`. Validated via JSON Schema; its *values* never appear as Go literals. The
  `packs/engineering/` pack is reference *input*, copied by `init`, never linked into a binary.
- **Store** — a *location*, never a component. Resolved as `--store` › `MEMKIT_STORE` › config ›
  XDG default. We ship no committed production store — only a generator and a test fixture.
- **Skills** — agent-harness guides that teach an LLM how to drive the binaries. **No binary
  lists, loads, or execs them.** No `skill` command, dispatcher, or runner exists.

The archetypal consumer is a **context-frugal multi-repo agent-architect** that never reads
source — it queries a typed, token-efficient surface. Rebar holds no agent logic in its core;
the agent holds no repo in its context. They meet only at the MCP boundary.

## Module topology (multi-module from day one)

A Go multi-module workspace. **No root `go.mod`**; a module's path is its repo path + its
directory, and its tag is `<dir>/vX.Y.Z` (R-TAGPATH — CR-014, superseding CR-009):

| Dir | Module | Tag | What |
|---|---|---|---|
| `core/` | `github.com/zephos-zero/memkit/core` | `core/vX.Y.Z` | **core library** (model, pack, repository, service, linter, units, views). No CLI/MCP/web/LLM imports — `depguard` enforces R-CORE as CI, not vibes. |
| `memkit/` | `github.com/zephos-zero/memkit/memkit` | `memkit/vX.Y.Z` | the `memkit` **CLI** |
| `memkit-mcp/` | `github.com/zephos-zero/memkit/memkit-mcp` | `memkit-mcp/vX.Y.Z` | the `memkit-mcp` binary |
| `memkit-web/` | `github.com/zephos-zero/memkit/memkit-web` | `memkit-web/vX.Y.Z` | the `memkit-web` binary |

- Binary directories are named for their binaries, so `go install …/memkit/memkit@latest`
  produces `memkit`.
- **Releases are lockstep** (R-LOCKSTEP): every module carries the same version, tagged on the
  same commit, plus a flat `vX.Y.Z` release marker that drives one goreleaser run. Cut via the
  "Cut release" GitHub Action (`workflow_dispatch`, cuts **and** publishes — CR-027), or locally
  with `scripts/release.sh vX.Y.Z` (cut only; see `docs/RELEASE-ENGINEERING.md` §4).
- **Never commit a `replace`** (R-NOREPLACE) — it makes `go install pkg@version` fail. `go.work`
  (gitignored) is the only local-dev wiring.
- **go-boost** is an *external, single-module* library; every reusable utility we write is
  contributed there and imported back (R-BOOST), subject to the admission bar (R-CURATE).
- One root **`CHANGELOG.md`**, scoped by component (CR-016); **changie** owns it; **goreleaser**
  builds the release.
- `packs/engineering/` (reference pack), `skills/` (harness guides), `testdata/minivault/`
  (test fixture), `docs/` (Hugo site + design docs).

The full rationale, evidence, and CI gates: [`docs/RELEASE-ENGINEERING.md`](docs/RELEASE-ENGINEERING.md).

## Standing artifacts (created/maintained as the build proceeds)

| File | What it is | When it appears |
|---|---|---|
| `docs/production/rebar-6-production-playbook.md` | The north-star playbook | present now |
| `milestone.md` | Live status board + per-milestone gate checklist | present now |
| `docs/DESIGN-CHARTER.md` | The hard rules, verbatim | M0 |
| `docs/RULES-LEDGER.md` | Reviewer lessons → numbered standing rules | M0 (framed), appended every review |
| `docs/CHANGELOG-DECISIONS.md` | Accepted change requests (CRs) | grows every review |
| `docs/verification/M<N>-verification.md` | Full-product manual test at milestone N | after each milestone's review |
| `NOTES.md` | Deferred `TODO(M<n>)` ledger | as needed |

## Conventions

- Clear over clever; explicitness over magic; duplication over premature abstraction.
- No interface with a single implementation. Handle each error exactly once. Every goroutine
  has a stop condition and a waiter. Run `-race` in CI.
- Commit or push only when asked. **Exit gate per milestone:** green `make lint` + `make test` +
  `make gates` → **merge the worktree into `main`** → cut, either the "Cut release"
  `workflow_dispatch` Action (cuts **and** publishes in one run, CR-027/R-LEDGER-010) or locally
  via `make release VERSION=vX.Y.Z` → `make release-verify` (cut only, local — publish separately
  with `make publish`, never a close criterion, R-LEDGER-008). "Tag the affected module(s)" is
  *not* a close: M0 was marked Closed with every commit unmerged and four structurally broken
  tags (R-LEDGER-005/006).

## Commit & changelog discipline

Work lands as a series of **small, atomic commits** — never one giant milestone commit. The
same granularity governs git commits, changie entries, and go-boost contributions.

- **One unit of work per commit.** A commit is the *smallest full change that stands on its
  own* — one feature, one implementation, or one fix — and it builds green. A milestone is
  *many* such commits, each with its own changie fragment.
- **A changie entry per unit, title-matched.** Every feature/implementation/fix commit gets a
  `changie new` fragment scoped to the module(s) it touched, and the **fragment body matches
  the commit title**. One entry = one unit of work.
- **Descriptions are brief — three parts, never a wall of text:**
  1. **Summary** — one line; this is the commit title (and the changie body).
  2. **Why** — one or two sentences of motivation.
  3. **What** — a short bullet list of the concrete changes.
- **go-boost obeys the same rules.** Each contributed utility is its own atomic commit +
  changie entry in the go-boost repo, title-matched, with the same brief three-part body.
- Pure repo bootstrap (workspace/tooling/changie setup) may land without a product changie
  entry; everything user-facing gets one.

### Title format — `<gitmoji> <scope>: <summary>`

The gitmoji conveys the *type* (so no `feat:`/`docs:` word); the scope is the component
(`core`, `cli`, `render`, …); the changie fragment body matches the summary.

| Gitmoji | Code | Use for |
|---|---|---|
| ✨ | `:sparkles:` | a feature / new implementation |
| 🐛 | `:bug:` | a bug fix |
| ♻️ | `:recycle:` | a refactor (no behavior change) |
| ⚡ | `:zap:` | an optimization |
| ⚙️ | `:gear:` | CI, tooling, project config, **and dev-instruction/process files** (CLAUDE.md, Design Charter, Rules Ledger, status board, NOTES) |
| 📖 | `:book:` | documentation/notes that **describe rather than govern** (NAMING, site content, references) |
| 🐫 | `:camel:` | bumping dependencies |
| 🚀 | `:rocket:` | a release / tag |
| 💥 | `:boom:` | a breaking change |

The ⚙️ vs 📖 test: **if the markdown guides development** (instructions, rules, process,
tracking) it's ⚙️; **if it merely documents** something it's 📖. Anything not covered
here → **ask** before committing (extend this table with the answer).

### Semver & tags

- A **feature → minor**; almost everything else → **patch**.
- **Never auto-bump major.** A major version means a Go module-path change (`…/v2`), which
  is deliberate and done **by hand**. changie kinds carry `auto:` levels reflecting this
  (`feat: minor`, all others `patch`); breaking changes (💥) are the human's manual call.
- Tags are **directory**-prefixed, never product-prefixed: `core/vX`, `memkit/vX`,
  `memkit-mcp/vX`, `memkit-web/vX`, plus the flat `vX` release marker; go-boost `vX`
  (R-TAGPATH). All memkit tags at a release share one version (R-LOCKSTEP).
