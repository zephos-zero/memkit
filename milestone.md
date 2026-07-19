# milestone.md — build progress board

Live status for the build defined in
[`docs/production/rebar-6-production-playbook.md`](docs/production/rebar-6-production-playbook.md).
Work **one milestone at a time, top to bottom.** Do not start a milestone until the previous
one is **Closed**. See [`CLAUDE.md`](CLAUDE.md) for the per-milestone loop and the two gates.

## Status legend

| Status | Meaning |
|---|---|
| ⬜ Not started | No work begun |
| 🔵 In progress | Implementing this milestone's tasks only |
| 🟡 In review | Milestone Report posted — **⛔ human review gate: awaiting reviewer** |
| 🟠 Verifying | Review approved; writing + executing the manual verification guide, then merging + cutting |
| ✅ Closed | Verified, CRs/rules recorded, **merged to `main`**, **cut** (annotated tags on the release commit), and the cut **proven by `make release-verify`**. Publication is *not* required — see the Releases table. |

## Summary

| # | Milestone | Goal (one line) | Status |
|---|---|---|---|
| M0 | Foundations | Multi-module workspace, three empty binaries, config/store/pack **location** resolution, go-boost, changie + goreleaser + CI + Design Charter | ✅ Closed |
| M1 | The pack | Schema-first model; **single-declaration edges** (edge desync impossible by construction); pack lint/show; template engine | ✅ Closed |
| M2 | Canonical store + linter v1 | Validated typed note store as a pure **location**; new/get/list/update/rm; linter enforces pack invariants | ⬜ Not started |
| M3 | Typed graph + linter v2 | link/unlink/resolve with inverse **derived** from the single edge rule; desync count a hard 0 | ⬜ Not started |
| M4 | Rebar as an API | Changesets + `apply` (all-or-nothing, `--dry-run`); first **conversation-sweep** skill-guide (no binary reads it) | ⬜ Not started |
| M5 | Graph repository | GraphRepository + Neo4j + factory; `neighbors`/`query`/`index`; **token-efficient projection contracts baked in** | ⬜ Not started |
| M6 | Search / candidates / heal | Hybrid search; deterministic candidate finder (no LLM); `heal`/`audit`; retrieval-regression harness in CI | ⬜ Not started |
| M7 | Units of work | `get_unit` semantics: singleton default + expanded dossiers, topological ordering | ⬜ Not started |
| M8 | rebar-mcp | Separate binary/module exposes read surface + gated writes; **three-faces parity test**; duplex client foundation | ⬜ Not started |
| M9 | The human faces | Obsidian projection (9a) → `rebar-web` editor (9b) → migrations + visual schema editor (9c) | ⬜ Not started |
| P  | Productionizing | À-la-carte: docs, website, security, testing gates, integrations, observability, release engineering | ⬜ Not started |

---

## Per-milestone gate checklist

Copy this block's checkboxes as each milestone is worked. **Steps 6 → 7 are the two gates and
must happen in order:** the human review gate (6) fully completes before the manual
verification guide (7) is written.

Order-of-operations reminder: **the manual verification guide is written *after* the review is
over, never before** — it must document the reviewed-and-corrected state.

**A milestone is not Closed until it is merged and cut** (steps 9–11, CR-018/CR-020). M0 was once
marked ✅ Closed with all fourteen commits stranded on an unmerged worktree and four structurally
broken tags. "Green tests, then tag" is not a close.

**Publishing is deliberately *not* a close criterion for the local path** (CR-020, R-LEDGER-008):
it needs a remote and published dependencies — neither is the milestone's to grant, and requiring
it would deadlock the build. Cutting locally is reversible; publishing is remote and permanent.
Track the two separately in the Releases table below.

**Since CR-027, a milestone's cut can also be done in CI** — the "Cut release"
`workflow_dispatch` Action batches, tags, re-proves, and pushes in one deliberately-triggered run,
which cuts **and** publishes together (R-LEDGER-010). Either path closes the milestone; the CI
path additionally publishes it in the same act, so choose it deliberately and record which path
was used below. See [`docs/RELEASE-ENGINEERING.md`](docs/RELEASE-ENGINEERING.md) §4/§7.

### M0 — Foundations
**MVP:** the skeleton is production-shaped and the decoupling rules are enforced from commit 1.
- [x] 1. Kickoff restatement posted and approved (goal, deliverables, modules/file tree, go-boost deposits, deviations)
- [x] 2. Implementation complete — **this milestone only** (later-milestone work is `TODO(M<n>)` + a `NOTES.md` line)
- [x] 3. Milestone Report posted
- [x] 4. Playbook "Manual test — expect this" run, real output shown (incl. the depguard "break it on purpose")
- [x] 5. Design-Review Gate self-assessed (R-BOOST, R-CORE, R-DECOUPLE, R-SCHEMA — each pass/N/A/justified)
- [x] **6. ⛔ HUMAN REVIEW GATE — reviewer approved** (Review checklist walked; changes applied & re-approved if requested)
- [x] 6a. Accepted changes recorded as CRs in `docs/CHANGELOG-DECISIONS.md`; lessons added to `docs/RULES-LEDGER.md`
- [ ] ~~**7. Manual verification guide written** — `docs/verification/M0-verification.md`~~ — **waived, never written.** A known gap in the record, accepted by the owner rather than back-filled after the fact; see `NOTES.md`. M1's guide covers the product through M1, M0 included.
- [ ] ~~7a. Verification guide executed by the agent~~ — waived with step 7.
- [x] 8. Green lint + tests + `golangci-lint`
- [x] 9. Merge the worktree into `main` (`--no-ff`); delete the worktree branch
- [x] 10. **Cut** — `make release VERSION=v0.1.0` (changelog batched, requires pinned, **annotated** tags all on the release commit). Local.
- [x] 11. **Cut proven** — `make release-verify VERSION=v0.1.0` (offline) → **Closed**
- [ ] *(later, independent)* Publish — `make publish VERSION=v0.1.0`, then record it in the Releases table

### M1 — The pack
**MVP:** the model is real, and the 36% dead-edge class is impossible by construction.
- [x] 1. Kickoff restatement approved
- [x] 2. Implementation complete — this milestone only
- [x] 3. Milestone Report posted
- [x] 4. Playbook manual test run, real output shown (incl. break-it-on-purpose)
- [x] 5. Design-Review Gate self-assessed
- [x] **6. ⛔ HUMAN REVIEW GATE — reviewer approved** (approved, no requested changes)
- [x] 6a. CRs + Rules-Ledger entries recorded (CR-021…CR-024; R-LEDGER-009)
- [x] **7. Manual verification guide written** — `docs/verification/M1-verification.md`, full product at M1 *(only after step 6)*
- [x] 7a. Verification guide executed — every step passes
- [x] 8. Green gates (lint + tests + `golangci-lint`)
- [x] 9. Merge the worktree into `main` (`--no-ff`); delete the worktree branch
- [x] 10. **Cut** — `make release VERSION=v0.2.0` (changelog batched, core pinned to v0.2.0, **annotated** tags all on the release commit `c43b1f9`). Local.
- [x] 11. **Cut proven** — `make release-verify VERSION=v0.2.0` (offline) → **Closed**
- [ ] *(later, independent)* Publish — `make publish VERSION=v0.2.0`, then record it in the Releases table

### M2 — Canonical store + linter v1
**MVP:** a validated canonical store you point at, never one baked into the tool.
- [ ] 1. Kickoff restatement approved
- [ ] 2. Implementation complete — this milestone only
- [ ] 3. Milestone Report posted
- [ ] 4. Playbook manual test run, real output shown
- [ ] 5. Design-Review Gate self-assessed
- [ ] **6. ⛔ HUMAN REVIEW GATE — reviewer approved**
- [ ] 6a. CRs + Rules-Ledger entries recorded
- [ ] **7. Manual verification guide written** — `docs/verification/M2-verification.md`, full product at M2 *(only after step 6)*
- [ ] 7a. Verification guide executed — every step passes
- [ ] 8. Green gates (lint + tests + `golangci-lint`)
- [ ] 9. Merge the worktree into `main` (`--no-ff`); delete the worktree branch
- [ ] 10. **Cut** — `make release VERSION=vX.Y.Z` (changelog batched, requires pinned, **annotated** tags all on the release commit). Local.
- [ ] 11. **Cut proven** — `make release-verify VERSION=vX.Y.Z` (offline) → **Closed**
- [ ] *(later, independent)* Publish — `make publish VERSION=vX.Y.Z`, then record it in the Releases table

### M3 — Typed graph + linter v2
**MVP:** an enforced typed graph that cannot desync.
- [ ] 1. Kickoff restatement approved
- [ ] 2. Implementation complete — this milestone only
- [ ] 3. Milestone Report posted
- [ ] 4. Playbook manual test run, real output shown
- [ ] 5. Design-Review Gate self-assessed
- [ ] **6. ⛔ HUMAN REVIEW GATE — reviewer approved**
- [ ] 6a. CRs + Rules-Ledger entries recorded
- [ ] **7. Manual verification guide written** — `docs/verification/M3-verification.md`, full product at M3 *(only after step 6)*
- [ ] 7a. Verification guide executed — every step passes
- [ ] 8. Green gates (lint + tests + `golangci-lint`)
- [ ] 9. Merge the worktree into `main` (`--no-ff`); delete the worktree branch
- [ ] 10. **Cut** — `make release VERSION=vX.Y.Z` (changelog batched, requires pinned, **annotated** tags all on the release commit). Local.
- [ ] 11. **Cut proven** — `make release-verify VERSION=vX.Y.Z` (offline) → **Closed**
- [ ] *(later, independent)* Publish — `make publish VERSION=vX.Y.Z`, then record it in the Releases table

### M4 — Rebar as an API
**MVP:** Rebar as an API, plus a worked how-to guide that teaches an agent to use that API.
- [ ] 1. Kickoff restatement approved
- [ ] 2. Implementation complete — this milestone only
- [ ] 3. Milestone Report posted
- [ ] 4. Playbook manual test run, real output shown (incl. `rebar --help | grep -c skill` → 0)
- [ ] 5. Design-Review Gate self-assessed (incl. grep every binary for `skills/` → zero hits)
- [ ] **6. ⛔ HUMAN REVIEW GATE — reviewer approved**
- [ ] 6a. CRs + Rules-Ledger entries recorded
- [ ] **7. Manual verification guide written** — `docs/verification/M4-verification.md`, full product at M4 *(only after step 6)*
- [ ] 7a. Verification guide executed — every step passes
- [ ] 8. Green gates (lint + tests + `golangci-lint`)
- [ ] 9. Merge the worktree into `main` (`--no-ff`); delete the worktree branch
- [ ] 10. **Cut** — `make release VERSION=vX.Y.Z` (changelog batched, requires pinned, **annotated** tags all on the release commit). Local.
- [ ] 11. **Cut proven** — `make release-verify VERSION=vX.Y.Z` (offline) → **Closed**
- [ ] *(later, independent)* Publish — `make publish VERSION=vX.Y.Z`, then record it in the Releases table

### M5 — Graph repository
**MVP:** the graph is queryable, cheaply.
- [ ] 1. Kickoff restatement approved
- [ ] 2. Implementation complete — this milestone only
- [ ] 3. Milestone Report posted
- [ ] 4. Playbook manual test run, real output shown (incl. kill-Neo4j / canonical-never-blocks)
- [ ] 5. Design-Review Gate self-assessed
- [ ] **6. ⛔ HUMAN REVIEW GATE — reviewer approved**
- [ ] 6a. CRs + Rules-Ledger entries recorded
- [ ] **7. Manual verification guide written** — `docs/verification/M5-verification.md`, full product at M5 *(only after step 6)*
- [ ] 7a. Verification guide executed — every step passes
- [ ] 8. Green gates (lint + tests + `golangci-lint`)
- [ ] 9. Merge the worktree into `main` (`--no-ff`); delete the worktree branch
- [ ] 10. **Cut** — `make release VERSION=vX.Y.Z` (changelog batched, requires pinned, **annotated** tags all on the release commit). Local.
- [ ] 11. **Cut proven** — `make release-verify VERSION=vX.Y.Z` (offline) → **Closed**
- [ ] *(later, independent)* Publish — `make publish VERSION=vX.Y.Z`, then record it in the Releases table

### M6 — Search / candidates / heal
**MVP:** the graph connects itself, with your approval — and can't silently regress.
- [ ] 1. Kickoff restatement approved
- [ ] 2. Implementation complete — this milestone only
- [ ] 3. Milestone Report posted
- [ ] 4. Playbook manual test run, real output shown (incl. `make retrieval-test`)
- [ ] 5. Design-Review Gate self-assessed
- [ ] **6. ⛔ HUMAN REVIEW GATE — reviewer approved**
- [ ] 6a. CRs + Rules-Ledger entries recorded
- [ ] **7. Manual verification guide written** — `docs/verification/M6-verification.md`, full product at M6 *(only after step 6)*
- [ ] 7a. Verification guide executed — every step passes
- [ ] 8. Green gates (lint + tests + `golangci-lint`)
- [ ] 9. Merge the worktree into `main` (`--no-ff`); delete the worktree branch
- [ ] 10. **Cut** — `make release VERSION=vX.Y.Z` (changelog batched, requires pinned, **annotated** tags all on the release commit). Local.
- [ ] 11. **Cut proven** — `make release-verify VERSION=vX.Y.Z` (offline) → **Closed**
- [ ] *(later, independent)* Publish — `make publish VERSION=vX.Y.Z`, then record it in the Releases table

### M7 — Units of work
**MVP:** "give me the full record" works.
- [ ] 1. Kickoff restatement approved
- [ ] 2. Implementation complete — this milestone only
- [ ] 3. Milestone Report posted
- [ ] 4. Playbook manual test run, real output shown (incl. max_size sabotage)
- [ ] 5. Design-Review Gate self-assessed
- [ ] **6. ⛔ HUMAN REVIEW GATE — reviewer approved**
- [ ] 6a. CRs + Rules-Ledger entries recorded
- [ ] **7. Manual verification guide written** — `docs/verification/M7-verification.md`, full product at M7 *(only after step 6)*
- [ ] 7a. Verification guide executed — every step passes
- [ ] 8. Green gates (lint + tests + `golangci-lint`)
- [ ] 9. Merge the worktree into `main` (`--no-ff`); delete the worktree branch
- [ ] 10. **Cut** — `make release VERSION=vX.Y.Z` (changelog batched, requires pinned, **annotated** tags all on the release commit). Local.
- [ ] 11. **Cut proven** — `make release-verify VERSION=vX.Y.Z` (offline) → **Closed**
- [ ] *(later, independent)* Publish — `make publish VERSION=vX.Y.Z`, then record it in the Releases table

### M8 — rebar-mcp
**MVP:** an AI can use the KB — cheaply and consistently.
- [ ] 1. Kickoff restatement approved
- [ ] 2. Implementation complete — this milestone only
- [ ] 3. Milestone Report posted
- [ ] 4. Playbook manual test run, real output shown (incl. `make parity-test`)
- [ ] 5. Design-Review Gate self-assessed (R-FACES parity green is the headline; agent-architect zero-source-read budget)
- [ ] **6. ⛔ HUMAN REVIEW GATE — reviewer approved**
- [ ] 6a. CRs + Rules-Ledger entries recorded
- [ ] **7. Manual verification guide written** — `docs/verification/M8-verification.md`, full product at M8 *(only after step 6)*
- [ ] 7a. Verification guide executed — every step passes
- [ ] 8. Green gates (lint + tests + `golangci-lint`)
- [ ] 9. Merge the worktree into `main` (`--no-ff`); delete the worktree branch
- [ ] 10. **Cut** — `make release VERSION=vX.Y.Z` (changelog batched, requires pinned, **annotated** tags all on the release commit). Local.
- [ ] 11. **Cut proven** — `make release-verify VERSION=vX.Y.Z` (offline) → **Closed**
- [ ] *(later, independent)* Publish — `make publish VERSION=vX.Y.Z`, then record it in the Releases table

### M9 — The human faces (9a → 9b → 9c)
**MVP:** open it in Obsidian and it's pleasant; review and fix it visually; remodel without fear.
> Largest milestone. Work as three reviewable sub-increments; **each 9x gets its own human
> review gate and its own verification guide** before the next begins.
- [ ] **9a** — View engine + Obsidian projection: restate → implement → report → manual test → ⛔ review → CRs/rules → `docs/verification/M9a-verification.md` *(after review)* → execute → merge → release → verify
- [ ] **9b** — `rebar-web` instance editor: restate → implement → report → manual test → ⛔ review → CRs/rules → `docs/verification/M9b-verification.md` *(after review)* → execute → merge → release → verify
- [ ] **9c** — Migrations + visual schema editor: restate → implement → report → manual test → ⛔ review → CRs/rules → `docs/verification/M9c-verification.md` *(after review)* → execute → merge → release → verify
- [ ] M9 closed once 9a, 9b, 9c are each verified, merged, released, and proven from a clean clone

### P — Productionizing (à-la-carte; each item independently shippable)
Menu, not one MVP — pick items when the pain is real; all exist before 1.0. Each shipped item
still passes a **human review gate** and gets a verification note appended to
`docs/verification/P-verification.md`.
- [ ] P1 — Documentation (Markdown-first, ships with code)
- [ ] P2 — Website (Hugo static site)
- [ ] P3 — Security & hardening (auth/RBAC, `rebar verify`, backup, secrets, supply chain)
- [ ] P4 — Testing & quality gates (parity + retrieval-regression + agent token-budget as permanent CI gates)
- [ ] P5 — More integrations & real depth (generator framework, skills cookbook, 2nd graph driver, 2nd view, agent-architect memory)
- [ ] P6 — Observability & performance (structured logging, apply-report audit trail, caching, watch mode)
- [ ] P7 — Release engineering (per-module goreleaser + changie; published versioned JSON schemas; compatibility matrix)

---

## Releases

One row per cut version. **Cut** closes a milestone; **Published** is remote and irreversible. A
cut that stays unpublished is fine — but it stays *visible* here, so the split never quietly
becomes "we'll do release engineering later" (R-LEDGER-008).

Since CR-027, a cut happens one of two ways, and this table should say which: **local**
(`make release` — cut only, publish separately and later with `make publish`) or **CI**
(the "Cut release" `workflow_dispatch` Action — cuts and pushes in the same run, so Cut and
Published typically share a date/commit). Rows below M1 predate CR-027 and are all local cuts.

| Version | Milestone | Cut | Published | Notes |
|---|---|---|---|---|
| v0.1.0 | M0 | ✅ 2026-07-16 (`c5ab415`) | ❌ not published | Five annotated tags on the release commit; `make release-verify VERSION=v0.1.0` passes. **Publishing is blocked on go-boost `v0.2.0`** — memkit's modules require it and it is cut but unpushed, so memkit would publish unbuildable (RELEASE-ENGINEERING §4b). memkit also has no `origin` remote yet. |
| v0.2.0 | M1 | ✅ 2026-07-17 (`c43b1f9`) | ❌ not published | Five annotated tags on the release commit; core pinned to `v0.2.0`; `make release-verify VERSION=v0.2.0` passes. Requires **go-boost v0.3.0** (below). Publishing still blocked on the missing memkit `origin` remote **and** the unpushed go-boost chain. |
| go-boost v0.3.0 *(dependency)* | M1 | ✅ 2026-07-17 (`d5981b5`, go-boost repo) | ❌ not published | Not a memkit module — tracked here because it is a **prerequisite** for a clean memkit v0.2.0 publish (core imports `go-boost/schema`, added after v0.2.0). Annotated tag on its release commit; `v0.1.0` unmoved. go-boost `v0.2.0` also remains cut-not-published; both must be pushed (fast-forward) before memkit v0.2.0 can publish. |

## Review log (append one row per completed review)

| Milestone | Reviewed (date) | Verdict | CRs raised | Rules-Ledger entries | Verification guide |
|---|---|---|---|---|---|
| M0 | 2026-07-16 | Approved with changes | CR-009…CR-013 (review); CR-014…CR-020 (release hardening) | R-LEDGER-001…008 | — *waived, never written (see `NOTES.md`)* |
| M1 | 2026-07-17 | Approved, no changes | CR-021…CR-024 | R-LEDGER-009 | `docs/verification/M1-verification.md` |
