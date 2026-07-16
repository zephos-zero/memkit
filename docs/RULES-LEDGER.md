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

_No entries yet. The first review (M0 gate) appends here._
