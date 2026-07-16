# CLAUDE.md — memkit

This repo is being built **from an empty directory** into a production-grade, multi-module
knowledge-graph product, following the playbook at
[`docs/production/rebar-6-production-playbook.md`](docs/production/rebar-6-production-playbook.md).
That playbook is the north star. This file is the operating manual; **`milestone.md` is the
live status board.** When in doubt, the playbook wins over this summary.

> The product name is still an M0 decision (shortlist: Ligature / Cognate / Rivet — see the
> playbook's Naming section). The playbook uses `rebar` as a placeholder; do not treat it as
> final. The directory `memkit` is the build workspace, not the product name.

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
   write the manual verification guide** (see below), execute it, and close (`changie new`,
   green lint + tests, module tag).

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

## The decoupling contract (the spine — every milestone upholds it)

Three things live in the repo so the product is runnable, but **no binary is aware of their
contents**:

- **Pack** — configuration-as-data, resolved only from `--pack` › `REBAR_PACK` › config ›
  `./packs/<name>`. Validated via JSON Schema; its *values* never appear as Go literals. The
  `packs/engineering/` pack is reference *input*, copied by `init`, never linked into a binary.
- **Store** — a *location*, never a component. Resolved as `--store` › `REBAR_STORE` › config ›
  XDG default. We ship no committed production store — only a generator and a test fixture.
- **Skills** — agent-harness guides that teach an LLM how to drive the binaries. **No binary
  lists, loads, or execs them.** No `skill` command, dispatcher, or runner exists.

The archetypal consumer is a **context-frugal multi-repo agent-architect** that never reads
source — it queries a typed, token-efficient surface. Rebar holds no agent logic in its core;
the agent holds no repo in its context. They meet only at the MCP boundary.

## Module topology (multi-module from day one)

A Go multi-module workspace so each face releases independently:

- `rebar/` — **core library** (model, pack, repository, service, linter, units, views). No
  CLI/MCP/web/LLM imports (enforced by a `depguard` lint rule = R-CORE as CI, not vibes).
- `cli/`, `mcp/`, `web/` — the three binaries, each its own module, `replace`-ing `../rebar`
  for local dev and pinning a real `rebar` tag for releases.
- **go-boost** is an *external* module; every reusable utility we write is contributed there
  and imported back.
- `packs/engineering/` (reference pack), `skills/` (harness guides), `testdata/minivault/`
  (test fixture), `docs/` (Hugo site + design docs).
- Tags are module-path-prefixed (`rebar/v1.2.0`, `rebar-mcp/v0.4.1`); **changie** manages
  per-module changelogs; **goreleaser** builds each binary module.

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
- Commit or push only when asked. Exit gate per milestone: green `rebar lint` + green tests +
  green `golangci-lint`, then tag the affected module(s).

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
  (`Added: minor`, all others `patch`); breaking changes (💥) are the human's manual call.
- Module-path-prefixed tags (`memkit/vX`, `memkit-cli/vX`; go-boost `vX`).
