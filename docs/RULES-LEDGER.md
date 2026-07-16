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

### R-LEDGER-005 — A milestone is not closed until it is merged and released
- **Rule:** closing a milestone means: merge the worktree into `main`, cut the release (changelog batched, annotated tags on the release commit), push, and **verify from a clean clone**. "Green lint + tests, then tag" is not a close.
- **Why:** M0 was marked ✅ Closed with all fourteen commits stranded on an unmerged worktree, `main` at the initial commit, and four lightweight tags pointing at a docs commit rather than the release. The board said Closed; nothing was released.
- **Origin:** release hardening / CR-018.

### R-LEDGER-006 — Never claim a release without resolving it from a clean clone
- **Rule:** a tag or release may not be reported as done until `go install <path>@<tag>` (or `go get`) succeeds in a scratch directory with **no `go.work`** and the binary reports the tagged version.
- **Why:** a local tag is indistinguishable from a published one in `git tag -l`, and a module that resolves through a workspace hides an unfetchable dependency. M0's NOTES.md called its tags "local markers" and closed anyway. Verification is what separates a release from a claim.
- **Origin:** release hardening / CR-018.

### R-LEDGER-007 — Never split a module to shed dependencies
- **Rule:** a package earns its own module only for an independent **version cadence**. Dependency weight is never the justification.
- **Why:** measured against the published go-boost v0.1.0, a clean consumer importing only `errs` gets **one** require line and zero of `config`'s dependencies — Go 1.17 module graph pruning already solved this. Splitting also fragments pkg.go.dev into N disconnected pages, making the "can't find anything" problem worse. Modules are a release boundary, not a taxonomy.
- **Origin:** release hardening / CR-017.
