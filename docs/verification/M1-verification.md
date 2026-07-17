# Manual Verification Guide — Milestone 1: The pack

> Written **after** the M1 human review gate was approved (review date: 2026-07-17, approved with
> no requested changes). Verifies **the full product as it stands at M1**, end to end, from a clean
> state — M0's surface (version, location resolution, the store-arg nudge) included.
> Reviewed/corrected state reflected here: CRs CR-021…CR-024 and Rules-Ledger entry R-LEDGER-009 applied.
>
> This is the first verification guide in the series — M0's was waived, not written (see `NOTES.md`).

## Scope at this milestone
At M1 memkit is a multi-module workspace that builds three binaries and has a **real, schema-first,
typed pack model**. A user can resolve config/store/pack *locations* (M0), and — new in M1 —
`init` a workspace from a reference pack, `pack lint` it, and `pack show <type>` its legal edges.
The headline is the **single-declaration edge model**: each directed edge is declared once with a
required `inverse`, both directions are derived, and a one-directional (desynced) edge is impossible
to express — the old 36% dead-edge class is 0 by construction. Not here yet: notes/store lifecycle
(M2), link/unlink and inverse application to notes (M3), presentation/views (M9).

## Preconditions
- Tooling: **Go 1.25.7**, `jq`, `git`, GNU `make`, `perl` (for the sabotage step); `golangci-lint`
  and `changie` on `PATH` for the charter/close checks. Local dev resolves the go-boost and core
  siblings through the gitignored `go.work` (never a committed `replace` — R-NOREPLACE).
- Build: `make build` → expected: `bin/memkit`, `bin/memkit-mcp`, `bin/memkit-web`.
- Clean slate: run the walk-through against a fresh temp dir (`/tmp/mk-verify` below) so it is reproducible.

```
$ make build && ls bin
memkit
memkit-mcp
memkit-web
```

## Verification steps

### 1. M0 still works — identity and version (all three binaries)
```
$ ./bin/memkit version && ./bin/memkit-mcp version && ./bin/memkit-web version
memkit v0.0.0-devel
memkit-mcp v0.0.0-devel
memkit-web v0.0.0-devel
```
Expected: each binary prints `<name> v<version>`. `0.0.0-devel` is the sentinel a dev build reports
when no release version is injected (CR-019); a `go install`ed release reports its tag. Machine
format keeps the bare semver:
```
$ ./bin/memkit version -o json
{
  "name": "memkit",
  "version": "0.0.0-devel"
}
```

### 2. M0 still works — location resolution and the store-arg nudge
```
$ ./bin/memkit --store /tmp/s version 2>&1 | grep tip
tip: set MEMKIT_STORE=/tmp/s to avoid passing --store on every command

$ MEMKIT_STORE=/tmp/s ./bin/memkit version 2>&1 | grep -c tip
0
```
Expected: the nudge fires **only** when `--store` came from the argument, not from the environment.

### 3. M1 headline — init, then lint the pack
```
$ ./bin/memkit init --pack engineering /tmp/mk-verify
initialized: memkit.yaml, packs/engineering

$ find /tmp/mk-verify -maxdepth 2 | sort
/tmp/mk-verify
/tmp/mk-verify/memkit.yaml
/tmp/mk-verify/packs
/tmp/mk-verify/packs/engineering

$ cd /tmp/mk-verify && memkit pack lint      # memkit = the built ./bin/memkit
PACK OK: 29 types, 49 relations, 918 legal triples, 0 findings, 0 desynced
```
Expected: `init` writes `memkit.yaml` and copies the resolved pack (no store, no pin — those are M2).
`pack lint` reports **0 findings** and **0 desynced**. The `918 legal triples` is the visible proof
of the 36%→0% fix: the ~140 previously-dead triples are now writable (both directions of every rule).
Run `pack lint` with **no** `--pack`: it discovers the single pack in `./packs` structurally — never
a hardcoded pack name.

### 4. M1 headline — `pack show` and the two skill-contract assertions
```
$ memkit pack show decision -o json | jq -c '.edges.supersedes'
{"target":["decision"],"inverse":"superseded_by"}

$ memkit pack show decision -o json | jq -c '.edges.chosen.required_when'
{"status":["accepted","active"],"min":1}
```
Expected: **byte-for-byte** these two objects. `supersedes` (a new M1 edge) is writable from
`decision` with its derived inverse `superseded_by`; `chosen` carries its `required_when` constraint.
Text output is human-readable and stable (edges sorted):
```
$ memkit pack show person | head -3
person (layer: domain, directory: knowledge/people/)
edges:
  authored         -> confluence-page, decision, document, guideline, meeting-note, presentation [inverse: authored_by]
```
An unknown type is `not_found`, exit 1 (via the one Parse door):
```
$ memkit pack show nosuchtype; echo $?
error: not_found: unknown type "nosuchtype"
1
```

### 5. Decoupling & charter spot-checks
- [ ] No pack value leaked into a binary:
  ```
  $ grep -rn '"decision"\|"chosen"\|"draft"' memkit/ memkit-mcp/ memkit-web/   # (from repo root)
  # (no output)
  ```
  Expected: **no hits**. Pack values live only in YAML; the binaries resolve a location and dispatch.
- [ ] R-CORE: `cd core && golangci-lint run -c ../.golangci-core.yml ./...` → `0 issues.`
- [ ] R-SCHEMA / R-NOSTRINGKEY (R-LEDGER-009): the pack schema gives pack-authored vocabulary no
  `enum`, so no pack value is emitted as a Go constant — the grep above is the observable proof.
- [ ] `make gates` (R-TAGPATH + R-NOREPLACE) → every line `ok`.
- [ ] `make generate-check` → regenerating the schema types is a no-op (generated code is current).

### 6. Break-it-on-purpose (negative tests) — from the copied pack in /tmp/mk-verify
Confirm the guardrails fail loudly, not silently. (`P=packs/engineering/pack.yaml`.)

**(a) Dangling edge target** — point an edge's `to:` at a type no one declares:
```
$ perl -0pi -e 's/(- rel: supersedes\n    inverse: superseded_by\n    from: \[decision\]\n    to: )\[decision\]/${1}[ghosttype]/' "$P"
$ memkit pack lint; echo "exit=$?"
PACK FINDINGS: 29 types, 49 relations, 918 legal triples, 1 findings, 0 desynced
  error dangling_type            supersedes: edge "supersedes" has target type "ghosttype", which no type declares
error: failed_precondition: pack lint found errors
exit=1
```

**(b) One-directional edge is inexpressible** — remove `inverse:` from a rule:
```
$ perl -0pi -e 's/(  - rel: supersedes\n)    inverse: superseded_by\n/${1}/' "$P"
$ memkit pack lint; echo "exit=$?"
error: invalid: validate pack.yaml: schema: /edges/20: missing property 'inverse'
exit=1
```
Expected: (a) is caught by the linter (exit 1); (b) is rejected by the **schema** before unmarshal —
you cannot even express a one-directional edge, because `inverse` is required. Restore the pack
(`git`-clean copy or re-`init`) and confirm `pack lint` is clean again (`PACK OK … 0 findings`).

### 7. The cut is valid (R-LEDGER-005) — local, offline
A local tag is indistinguishable from a published one in `git tag -l`, so the cut is proven structurally.
```
$ make release-verify VERSION=v0.2.0
verify-release: PASSED — v0.2.0 is a valid CUT.
```
- [ ] The cut passes `release-verify` (this is what closes the milestone).

### 8. If — and only if — this version was published (R-LEDGER-006)
- [x] **N/A — v0.2.0 is cut but not published**, recorded as such in `milestone.md`'s Releases table.
  Publishing is blocked on the missing memkit remote and the unpushed go-boost chain (see `NOTES.md`);
  it is a separate act and not a close criterion (CR-020, R-LEDGER-008).

## Result
- [x] Every step above produced its expected output
- [x] Negative tests failed loudly as expected (both exit 1)
- [x] Exit gate green: `make lint` + `make test` + `make gates`
- [x] Merged to `main`, **cut** (`v0.2.0`), and the cut proven by `make release-verify`
- [x] The version's true state (cut, not published) recorded in `milestone.md`'s Releases table — never overclaimed

**Verified by:** principal-engineer (agent) — **date:** 2026-07-17
