# memkit — Rules Ledger

Reviewer lessons, turned into **numbered standing rules**. When a review concludes "don't do
that again" or "always do this," it lands here as an `R-LEDGER-NNN` entry. Every subsequent
milestone reads this file at kickoff, and every Design Gate checks against the full set
alongside the [Design Charter](DESIGN-CHARTER.md).

## How an entry is born
1. A human review (milestone gate step 6) surfaces a durable lesson.
2. It is written here as a numbered rule: what to do / not do, and why.
3. It is cross-referenced from the CR that motivated it (see [CHANGELOG-DECISIONS.md](CHANGELOG-DECISIONS.md)).

## Entry format
```
### R-LEDGER-NNN — <short imperative title>
- **Rule:** <the standing instruction>
- **Why:** <the lesson / failure it prevents>
- **Origin:** <milestone + CR that raised it>
```

## Entries

### R-LEDGER-001 — Resolution is a binary concern
- **Rule:** the core library accepts already-resolved locations (e.g. a `storeDir`). Never put flag/env/config precedence or XDG/native-dir defaults in core — those belong to the binary.
- **Why:** the library must not be "smart" about where its inputs come from; keeping resolution out of core keeps it portable and table-testable.
- **Origin:** M0 review / CR-010.

### R-LEDGER-002 — Boost utilities are cross-platform
- **Rule:** go-boost utilities that touch the OS (paths, directories) must be correct on every target we compile for, including Windows. Build-tag OS-specific behavior; never assume Unix.
- **Why:** we cross-compile to Windows; a Unix-only assumption ships broken paths.
- **Origin:** M0 review / CR-012.

### R-LEDGER-003 — A module's tag prefix is its directory
- **Rule:** a module's path is **repo path + directory**, and its tag is **`<dir>/vX.Y.Z`**. Never name a module after a product (`memkit-cli`) unless a repo of that name exists. Assert it in CI; never by eye.
- **Why:** M0 shipped four tags Go could never fetch, and the mistake has **no local symptom** — it builds, tests, and lints green, and it passed two rounds of human review. Only a clean-clone fetch or a CI gate can see it. A rule a reviewer cannot detect by reading must be enforced by a machine.
- **Origin:** release hardening / CR-014 (supersedes CR-009).

### R-LEDGER-004 — Never commit a `replace`; go.work is the dev mechanism
- **Rule:** no `replace` in any releasable go.mod, ever. Local multi-module development uses a gitignored `go.work`. The release script writes the real `require` pins.
- **Why:** `go install pkg@version` refuses a module whose go.mod carries directives that would make it resolve differently than as the main module — one committed `replace` makes every binary un-installable, and `go install` is a Go CLI's primary distribution channel. The playbook's "replace for dev, pin a real tag for release" was a hand-dance that would have shipped exactly this.
- **Origin:** release hardening / CR-015.

### R-LEDGER-005 — A milestone is not closed until it is merged and cut
- **Rule:** closing a milestone means: merge the worktree into `main`, **cut** the release (changelog batched, requires pinned, annotated tags all on the release commit), and prove it with `make release-verify`. All of that is **local**. "Green lint + tests, then tag" is not a close. **Publishing is not a close criterion** — it is a separate act (R-LEDGER-008).
- **Why:** M0 was marked ✅ Closed with all fourteen commits stranded on an unmerged worktree, `main` at the initial commit, and four lightweight tags pointing at a docs commit rather than the release. The board said Closed; nothing valid existed.
- **Origin:** release hardening / CR-018, amended by CR-020.

### R-LEDGER-006 — Never describe a release as more than it is
- **Rule:** a **cut** is local, reversible, and proven by `make release-verify`. A **published** release is remote, permanent, and proven only by `go install <path>@<tag>` succeeding in a scratch dir with **no `go.work`**, reporting the tagged version. State which one you mean, and prove each with its own check. Never let a cut be reported as published.
- **Why:** the M0 failure was **overclaiming**, not under-pushing. Its `NOTES.md` honestly said "module tags are local markers" — that part was fine. The lie was ✅ **Closed** over a cut that was unmerged and structurally broken. A local tag is indistinguishable from a published one in `git tag -l`, so the word you choose is the only thing carrying the truth.
- **Origin:** release hardening / CR-018, rewritten by CR-020.

### R-LEDGER-008 — Never make an external precondition a close criterion
- **Rule:** a milestone's exit gate may only require things the milestone controls. Publishing needs a remote to exist and every dependency to be published — neither is the milestone's to grant. Gate on the **cut**; track publication separately and visibly.
- **Why:** the first draft of this doctrine required a clean-clone `go install` to close a milestone. memkit has no remote, so M0 could never close — and since a milestone may not start until the previous one is Closed, *all* future work was blocked by a rule written to prevent sloppiness. A gate that cannot be satisfied is not a gate; it is a deadlock. The corollary is that a deferred publication must stay **visible** (milestone.md's Releases table), or this becomes the same "release engineering is P7" deferral that caused the original failure.
- **Origin:** release hardening / CR-020.

### R-LEDGER-007 — Never split a module to shed dependencies
- **Rule:** a package earns its own module only for an independent **version cadence**. Dependency weight is never the justification.
- **Why:** measured against the published go-boost v0.1.0, a clean consumer importing only `errs` gets **one** require line and zero of `config`'s dependencies — Go 1.17 module graph pruning already solved this. Splitting also fragments pkg.go.dev into N disconnected pages, making the "can't find anything" problem worse. Modules are a release boundary, not a taxonomy.
- **Origin:** release hardening / CR-017.

### R-LEDGER-009 — A schema `enum` is for engine vocabulary only, never pack values
- **Rule:** in any machine-facing JSON Schema, use `enum` **only** for values memkit itself invents and closes (output formats, finding levels, `layer_flow`, a closure step's `dir`). A value that a **pack, store, or user** authors — node type ids, relations, statuses, layers, and their successors — must stay `type: string` (typed on the Go side via a `goJSONSchema` custom type and checked by a linter), **never** an `enum`. Every Design Gate greps the binaries for pack-value literals and expects zero.
- **Why:** the code generator emits an `enum` as Go `const` literals compiled into the binary. An `enum` over pack values therefore embeds a pack's *values* into the binary — the exact R-DECOUPLE violation the whole design exists to prevent, this time manufactured *by* R-SCHEMA. The rule has no local symptom (it builds, tests, and lints green); only this standing check catches it. Values are data; only *dispatch* is typed (R-NOSTRINGKEY), through one Parse door.
- **Origin:** M1 review / CR-022.

### R-LEDGER-010 — A CI-driven cut may also publish, but only behind an explicit trigger and a pre-push proof
- **Rule:** a `workflow_dispatch` release job may combine the local "cut" steps (changelog, pin, commit, tag) with the push — collapsing cut and publish into one act — **only if**: (a) it never fires automatically (`workflow_dispatch` only — no push/schedule trigger); (b) a human supplies the exact version by hand, every time (no "latest"/auto-detect); (c) every preflight assertion and the structural cut-proof (`verify-release.sh` for memkit; the equivalent inline check for go-boost) run and must pass, inside the same job, before the push step; and (d) the job targets a GitHub Environment that can carry required reviewers for an explicit approval pause. The local two-command path (cut, then separately publish) must remain available, unmodified, for whoever wants the original local/remote separation.
- **Why:** a GitHub Actions runner is ephemeral — a commit and tags it creates have nowhere durable to sit "cut but unpushed" the way they can on a human's laptop, so the old local-cut/remote-publish time gap cannot be replicated inside a single CI run without inventing a staging branch nobody asked for. Pretending the gap still exists there would be dishonest. This rule states plainly what protects the release under the new shape — explicit trigger, human-typed version, pre-push proof, environment gate — so a reviewer checks the right things instead of expecting a time-separated safety net that no longer exists for this path.
- **Origin:** release-automation change, raised by the owner (three-part release-automation request) / CR-027.
