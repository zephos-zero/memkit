# memkit — Design Charter

These are **hard rules**. A milestone does not pass its Design Gate until each is *pass*,
*N/A*, or a **justified, recorded** exception. The reviewer extends this list over time via
the [Rules Ledger](RULES-LEDGER.md); every later milestone's Design Gate checks against the
full set.

This charter is the verbatim source of truth (playbook §1). The always-loaded summary lives
in [`CLAUDE.md`](../CLAUDE.md); where they differ, this file wins.

| ID | Rule | What it forbids |
|---|---|---|
| **R-BOOST** | Every non-domain utility lives in **go-boost** and is imported. | A local `utils/`, `helpers/`, or copy-pasted helper. If two packages need it, it's a boost function. |
| **R-METHOD** | Behavior that operates on a type is a **method on that type**, not a free function taking it. | `func processNote(n Note)` when it could be `(n Note) Process()`. Floating functions that should be methods. |
| **R-NODUP** | No helper/DTO type that duplicates an existing type's shape. **One model, projected — never re-declared.** | `noteYAML`, `NoteView`, `noteDTO` mirrors. Use projection/field-selection on the canonical type. |
| **R-NOSTRINGKEY** | No behavior keyed on **string matching**. Relations, types, statuses, ops, tool names, view kinds are **typed enums / registered values**, dispatched through a table or interface. | `if rel == "chosen"`, `switch op { case "new": }` on raw strings, hand-typed literals scattered across the code. |
| **R-PATTERN** | Every extension point uses a **named design pattern** chosen deliberately (Strategy for repositories, Factory for driver selection, Registry for ops/tools, Visitor for lint rules, Command for changeset ops). | A growing `switch` a registry would replace; conditionals a polymorphic interface would. |
| **R-NOEDGE** | Handle the **general case** with the model, not special-case `if` ladders for edge cases. If an edge case exists, the model or schema is wrong — fix it there. | Guard-clause soup, `if x == nil || x == "" || special` accretion. |
| **R-SCHEMA** | Machine-facing shapes are **schema-first**: JSON Schema is the source of truth, Go types are **generated**, YAML is **validated before unmarshal**. | Handwritten structs drifting from the wire format; parse-then-hope. |
| **R-CORE** | Core imports **no** LLM, source SDK, web, MCP, or CLI framework (DR-016). One mutation path: only `service` writes canonical (DR-003/DR-016). | A Cobra import under `memkit/`; an LLM call in the linter. |
| **R-FACES** | CLI `-o json`, MCP tool output, and web API payloads are **one shape, N faces** — asserted by a parity test, not by convention (DR-017). | Three hand-maintained serializers that drift. |
| **R-DECOUPLE** | The CLI/MCP/web binaries are **unaware** of pack contents and store contents, and have **no skill surface at all** — skills are agent-harness guides, not a binary concern. They resolve *locations* and dispatch pack/store queries; they never embed a value from a pack or a note. | A hard-coded type name, relation, or status literal in `cli/`; **any `skill` subcommand, dispatcher, or skill-runner in a binary.** |
| **R-TAGPATH** | A module's path is its **repo path + directory**, and its tag is **`<dir>/vX.Y.Z`**. A module path may not name a directory that does not exist. | `module …/memkit-cli` living in `cli/`, tagged `memkit-cli/v0.1.0` — unfetchable, and with **no local symptom**: it builds, tests, and lints green. |
| **R-NOREPLACE** | No **committed** `replace` in any releasable module. `go.work` (gitignored) is the only local-dev wiring. | A `replace … => ../core` in `memkit/go.mod`: `go install pkg@version` refuses it outright, making every binary un-installable. |
| **R-LOCKSTEP** | memkit's modules share **one version**, tagged on **one commit**. | Four modules drifting apart; a binary requiring a core version that no tag provides; needing paid GoReleaser Pro to match prefixed tags. |
| **R-CADENCE** | A package earns its **own module** only for an independent **version cadence** — never because it has dependencies. | Splitting a library "so consumers don't inherit deps": module graph pruning already prevents that, and splitting fragments pkg.go.dev into N disconnected pages. |
| **R-CURATE** | A utility enters go-boost only if it is non-domain, **named for a concept**, genuinely reusable, and tested. R-BOOST says *where* a utility goes; **R-CURATE says whether it may exist.** | `utils`, `helpers`, `common`, `misc` — rejected on sight. A deposit rule with no admission rule is how a utility library becomes an unnavigable grab-bag. |

Release-engineering rules (R-TAGPATH, R-NOREPLACE, R-LOCKSTEP, R-CADENCE) are elaborated, with
their evidence, in [`docs/RELEASE-ENGINEERING.md`](RELEASE-ENGINEERING.md). Each is a **CI gate**,
because each already got past a two-round human review.

**Standing directive:** when the reviewer says "don't do that again," it becomes a numbered
`R-` rule in [`docs/RULES-LEDGER.md`](RULES-LEDGER.md), and every later milestone's Design
Gate must check against it.
