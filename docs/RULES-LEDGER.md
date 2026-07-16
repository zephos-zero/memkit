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
