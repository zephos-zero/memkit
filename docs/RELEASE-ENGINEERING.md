# Release Engineering

How Go code ships here. This governs **memkit** and **go-boost**, and any repo we start next.

It exists because M0 was marked **Closed** with a release that did not exist: fourteen commits
stranded on an unmerged worktree, four lightweight tags pointing at a documentation commit, a
core module tagged with an empty changelog, and module paths the Go toolchain could never fetch.
Every rule below is the scar of one of those.

---

## 1. Two patterns

Pick one per repo. They are not interchangeable, and mixing them produces the worst of both.

| | **Library** | **SDK** |
|---|---|---|
| Shape | packages to import | N binaries + the library behind them |
| Here | **go-boost** | **memkit** |
| Modules | one, at the repo root | one per component, no root module |
| Versioning | flat `vX.Y.Z` | **lockstep** — every module, same version, same commit |
| Tags | `vX.Y.Z` | `vX.Y.Z` (release marker) **+** `<dir>/vX.Y.Z` per module |
| Changelog | one root `CHANGELOG.md` | one root `CHANGELOG.md`, entries scoped by component |
| Release | source archive | all binaries + source archive, one GitHub release |
| Precedent | [golang/tools](https://github.com/golang/tools) | [opentelemetry-go](https://github.com/open-telemetry/opentelemetry-go) ([`versions.yaml`](https://github.com/open-telemetry/opentelemetry-go/blob/main/versions.yaml)) |

**A third pattern exists and we are not using it**: independently-versioned submodules with a
per-module changelog plus an aggregate root changelog that links into each module's section.
[aws-sdk-go-v2](https://github.com/aws/aws-sdk-go-v2/blob/main/CHANGELOG.md) is the only verified
production example, and it needs [bespoke tooling][awstools] to hold together. It is the right
answer at 274 modules. It is the wrong answer at four. If go-boost ever splits (§3), this is the
pattern to adopt, and AWS's root format is the template:

```markdown
* `github.com/org/repo/errs`: [v1.2.0](errs/CHANGELOG.md#v120-2026-07-15)
  * **Feature**: what changed
```

[awstools]: https://github.com/awslabs/aws-go-multi-module-repository-tools

---

## 2. The laws

Each is enforced in CI, because each one already got past a human review.

### R-TAGPATH — a module's tag prefix is its **directory**

For a repo at `github.com/org/repo`, a module in `cli/` **must** be `github.com/org/repo/cli`,
and its tag **must** be `cli/vX.Y.Z`. The prefix is the directory path, never a nickname.
([Go modules reference][refmod])

M0 declared `github.com/zephos-zero/memkit-cli` inside `cli/` and tagged `memkit-cli/v0.1.0`.
Go resolves that path by looking for a **separate repository** named `memkit-cli`. Nothing was
fetchable. It looked perfect in `git tag -l`, built fine locally, and passed two rounds of human
review — because a wrong module path has **no local symptom at all**. Only a clean-clone fetch
reveals it. That is why this is a CI gate and not a guideline.

### R-NOREPLACE — never commit a `replace`

`go install pkg@version` refuses a module whose go.mod carries directives that would make it
resolve differently as a dependency than as the main module. A committed `replace` makes every
binary in the repo un-installable — and `go install` is the primary distribution channel for a
Go CLI.

Local multi-module development uses **`go.work`**, which is gitignored. The release script
writes the real `require` pins.

> gopls does the same thing from the other side: it keeps `replace ../` on master and **strips
> it at release**, pinning a pseudo-version of the exact commit
> (`golang.org/x/tools v0.47.1-0.20260707181000-a299dadba899` in `gopls/v0.23.0`'s published
> `.mod`). Lockstep spares us that step entirely — see §4.

### R-LOCKSTEP — memkit's modules share one version, cut from one commit

Not a preference. It buys two concrete things:

1. **It dissolves the release chicken-and-egg.** A binary module must `require` core at a
   version that does not exist until the commit is tagged. Tag `core/v0.2.0` and `memkit/v0.2.0`
   on the *same commit* and `require .../core v0.2.0` is self-consistent the instant both land.
   No pseudo-versions, no two-phase release, no prerelease branch.
2. **It keeps goreleaser free.** Matching goreleaser to prefixed tags requires
   `monorepo.tag_prefix` — a **paid GoReleaser Pro** feature. One flat tag drives one OSS
   goreleaser run producing one release. The prefixed tags are for the Go toolchain only;
   goreleaser never parses them.

The cost is honest: a component with no changes is re-tagged at the new version anyway. For four
modules that ship together, a version that means "this is the set that was built and tested
together" is worth more than four independently drifting numbers.

### R-CADENCE — a package earns its own module only for an independent **version cadence**

Never because it has dependencies. See §3 — this is the one most likely to be got wrong.

### R-CURATE — a deposit rule needs an admission rule

"Every non-domain utility lives in go-boost" says **where** a utility goes. It does not say
**whether it should exist**. A deposit rule without an admission rule is precisely how a utility
library becomes ninety packages nobody can navigate. The bar lives in
[go-boost's CONTRIBUTING.md](https://github.com/zephos-zero/go-boost/blob/main/CONTRIBUTING.md).

[refmod]: https://go.dev/ref/mod

---

## 3. Why go-boost is one module

The instinct to split a utility library into one module per package comes from real pain:
*"I imported one small thing and my `go.mod` filled up with dependencies."* That pain was real.
**Go fixed it in 1.17** with [module graph pruning][pruning].

Measured, not assumed — a clean consumer importing only `go-boost/errs`, against the published
`v0.1.0` whose go.mod requires ozzo-validation, godotenv, envconfig and testify:

```
go.mod → require github.com/zephos-zero/go-boost v0.1.0     ← one line. that's all.
go.sum → 10 lines
         ozzo → 0    godotenv → 0    envconfig → 0          ← fully pruned
```

`config`'s dependencies vanish entirely because `config` was not imported. **Splitting would buy
nothing here.**

And splitting actively costs: pkg.go.dev renders one module as a single indexed page and N
modules as N disconnected ones. "You can't find anything" is a **documentation** problem — solved
by a package index and concept-named packages — and modules are the wrong tool for it. Modules
are a *release/versioning boundary*, not a taxonomy. golang/tools holds dozens of packages in
one root module for exactly this reason; `gopls` is split out because it is an **application
with an enormous dependency tree**, not for tidiness.

So: **a package earns its own module when it needs an independent version cadence** — `errs`
promising v1.0 stability while the rest churns at v0. That is the only trigger.

> **Corollary.** The residue in that experiment — `testify`, `go-spew`, `go-difflib`, `yaml.v3`,
> 8 of the 10 `go.sum` lines — is there because `errs`'s *own tests* import testify. A package's
> test dependencies land in every consumer's `go.sum`, and no module split fixes that. Keep
> zero-dependency packages' tests zero-dependency.

[pruning]: https://go.dev/ref/mod#graph-pruning

---

## 4. Releasing — two acts, two proofs

**Cutting a release and publishing it are different acts.** Conflating them is a trap we already
fell into: an earlier draft of this document made publication a precondition for closing a
milestone, which — since memkit has no remote — meant M0 could never close and M1 could never
start. That was wrong.

| | **Cut** (local) | **Publish** (remote) |
|---|---|---|
| What | changelog batched, requires pinned, release commit, **annotated** tags all on one commit | push main + tags → CI → GitHub release |
| Needs | nothing but the repo | a remote; **every dependency already published** |
| Proof | `make release-verify` — structural, offline | clean-clone `go install …@vX.Y.Z` |
| Milestone | **closes on this** | independent — whenever you're ready |
| Reversible | **yes** — free to fix and re-cut | **never** — the proxy caches it forever |

**A milestone closes on the cut.** Cut `v0.1.0`, work the next milestone, cut `v0.2.0`, publish
both when you choose.

### Why cut ≠ publish (don't re-derive the wrong rule)

It is tempting to insist a release "isn't real until you can `go install` it". Resist it — the
evidence says otherwise:

- **Every M0 defect was locally detectable.** Unfetchable module paths, tags pointing at the
  docs commit instead of the release, lightweight tags, a core module tagged over an empty
  changelog, nothing merged to `main`. **Not one needed a remote to catch.**
- **Being unpushed was never the lie.** M0's `NOTES.md` honestly said "module tags are local
  markers". The lie was marking ✅ **Closed** over a cut that was structurally broken and
  unmerged. The failure mode is **overclaiming**, not under-pushing — which is what R-LEDGER-006
  now says.
- **Cutting early and publishing late is *safer*.** A local tag is free to fix; a published one
  is immortal.

The real cost of decoupling is the opposite of what it looks like: publishing N accumulated cuts
makes N versions immortal at once, so `make release-verify` carries **more** weight in this mode,
not less. It runs at every cut, never deferred to publish time.

### 4a. Cut (local — no network)

**go-boost** (library):

```bash
changie batch vX.Y.Z && changie merge
git commit -m "🚀 release: vX.Y.Z"     # the changelog, and nothing else
git tag -a vX.Y.Z -m vX.Y.Z            # annotated, always
```

**memkit** (SDK):

```bash
make release VERSION=vX.Y.Z [DRY=--dry-run]
```

which does, in order:

1. **preflight** — clean tree; tags free; **no `replace`** anywhere; **every module path matches
   its directory**. A release is never cut from a tree that is already broken.
2. `changie batch` → the root `CHANGELOG.md`; `changie merge`.
3. **pin** each binary module's `require` of core to the version being cut.
4. commit `🚀 release: vX.Y.Z`.
5. **annotated** tags — flat `vX.Y.Z` **and** `<dir>/vX.Y.Z` for every module — all on that one
   commit.

Then prove it:

```bash
make release-verify VERSION=vX.Y.Z
```

Offline, and it asserts exactly the things M0 got wrong: the flat tag is at HEAD; every module
tag exists **and points at that same commit**; every tag is **annotated**; no module is tagged at
a second version (R-LOCKSTEP); the changelog has a **non-empty** section for the version; module
paths match their directories and no go.mod carries a `replace`.

### 4b. Publish (remote — irreversible)

```bash
make publish VERSION=vX.Y.Z [DRY=--dry-run]
```

**Preconditions, all enforced:** the cut passes `release-verify`; an `origin` remote exists; the
tag is an **ancestor of `main`**; and **every dependency is already published** — memkit must not
be published before go-boost `vX.Y.Z`, because its go.mod requires it and would otherwise ship
unbuildable.

The push of the flat tag triggers goreleaser → one GitHub release (three binaries × six
platforms, a checksummed source archive, checksums), and CI then verifies:

```bash
cd "$(mktemp -d)"
go install github.com/zephos-zero/memkit/memkit@vX.Y.Z && memkit version
```

No `go.work`, no module-cache shortcut. **This is what licenses the word *published*** — and
nothing else does.

**Published versions are immutable.** Once fetched, `proxy.golang.org` and `sum.golang.org`
cache a version permanently; re-pointing a published tag hands every existing consumer an
unfixable checksum mismatch. To fix a bad release, publish the next one and `retract` the bad
one. `go-boost v0.1.0` (`fba18d7`) is public and proxy-cached: it must never move.

---

## 5. Changelog and commits

One entry per unit of work, and the fragment body **is** the commit summary.

- **Commits:** `<gitmoji> <scope>: <summary>`, body = `Why:` then `What:`.
- **memkit's changelog:** `* ✨ \`memkit\` feat: add version command` — the gitmoji is derived
  from the kind by the changie template, so the two can never disagree.
- **go-boost's changelog:** `* ✨ feat: add multi-format output writer` — one module, so no
  component scope.

| ✨ feat | 🐛 fix | 📖 docs | ♻️ refactor | ⚡ perf | 💥 breaking | 🐫 deps | ⚙️ chore | 🚀 release |
|---|---|---|---|---|---|---|---|---|

**Semver:** `feat` → minor, everything else → patch. **Major is never automatic** — it means a
module-path change (`/v2`), done by hand.

### Why changie, and the trap under it

changie is **fragment-based**: it never parses commit messages. Scope comes from a fragment
field, not from git history. That is the entire reason the gitmoji convention is safe.

Commit-parsing tools are not safe with it. conventional-commits anchors on
`^(\w*)(?:\((.*)\))?!?: (.*)$` — **an emoji is not `\w`**, so `✨ feat(x): y` simply does not
match. release-please then **swallows the failure silently**: its `src/commit.ts` catches the
parse error and only `logger.debug`s it, so the commit is dropped from the changelog and the
version bump is wrong, with no warning. You would find out in production.

> **If changie is ever swapped for release-please, git-cliff, or semantic-release, the commit
> format must change in the same PR.** The alternative is [devmoji][devmoji]'s model: write
> plain `feat(x): y` and let a `prepare-commit-msg` hook inject the emoji, so tools parse the
> canonical form and humans see the emoji.

[devmoji]: https://github.com/folke/devmoji

---

## 6. What CI enforces

Because none of the above survives on vigilance — all of it already got past a careful reviewer.

| Gate | Catches |
|---|---|
| **module path == repo + dir** | R-TAGPATH. The CR-009 bug. Unfetchable tags with no local symptom. |
| **no committed `replace`** | R-NOREPLACE. Un-installable binaries. |
| **`go mod tidy` is clean** | direct imports shipping marked `// indirect`. |
| **changie fragment present** | changelogs that under-report (go-boost `v0.2.0` claimed only `buildinfo`). |
| **lockstep** | module tags at a release commit disagreeing on version. |
| **clean-clone resolve** | the release being a claim rather than a fact. |
| **depguard (R-CORE)** | core importing a CLI/MCP/web/LLM framework. |

---

## 7. The milestone close sequence

A milestone is **not Closed** until it is merged and **cut**. The old exit gate — "green lint +
tests, then tag the affected module(s)" — is what allowed M0 to be closed with nothing merged and
nothing valid.

```
6.  ⛔ HUMAN REVIEW GATE          →  6a. CRs + Rules-Ledger entries
7.  Verification guide written, then executed
8.  Green gates — make lint, make test, make gates
9.  Merge the worktree into main (--no-ff), delete the worktree branch
10. Cut  — make release VERSION=vX.Y.Z          (local; §4a)
11. Prove — make release-verify VERSION=vX.Y.Z  (local; offline)
                                  →  ✅ Closed

    Publish — make publish VERSION=vX.Y.Z       (§4b)
              a SEPARATE act, whenever you are ready. Not part of Closed.
```

Steps 9–11 are not optional and not deferrable to "P7". A milestone that is not merged and not
cut is **In progress**, whatever the board says.

**Publishing is deliberately not a close criterion.** It depends on a remote existing and on
every dependency being published — conditions outside the milestone's control, which would
otherwise make a milestone permanently uncloseable and block all downstream work. Track it
per-version in `milestone.md`'s **Releases** table, so an unpublished cut stays *visible* rather
than quietly forgotten. That visibility is the guard against this split decaying into the same
"we'll do release engineering in P7" deferral that produced the M0 failure.

**Say which one you mean.** A cut is a cut. Only a clean-clone `go install` licenses the word
*published*. Never report one as the other (R-LEDGER-006).
