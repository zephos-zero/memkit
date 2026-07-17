package memkit

import "sort"

// Rule is one pack lint check. It is the small interface the linter consumes:
// adding a check is one type plus one row in [defaultRules] — no branch grows in
// a mega-function (R-PATTERN, Strategy + Registry). A single subject type (the
// pack) rules out Visitor; a slice of tiny strategies is the Go answer.
type Rule interface {
	// Code is the finding code this rule emits, so the rule set is self-describing.
	Code() FindingCode
	// Check runs the rule against the pack and returns any findings.
	Check(p *Pack) []Finding
}

// defaultRules is the registry of lint rules, as a function (not a package var —
// gochecknoglobals is on). Order here does not matter; Lint sorts findings.
func defaultRules() []Rule {
	return []Rule{
		danglingTypeRule{},
		unknownRelationRule{},
		unknownLayerRule{},
		unknownStatusRule{},
		layerFlowRule{},
		missingPartialRule{},
		unconnectableTypeRule{},
		inverseConflictRule{},
		relationCollisionRule{},
		asymmetricSelfInverseRule{},
		duplicateIDRule{},
		directoryCollisionRule{},
	}
}

// Lint runs every rule over the pack and returns the findings, sorted so output
// is stable: errors before warnings, then by code, subject, and message. It
// returns structured findings, not printed strings (CR-008), so every face
// renders them the same way.
func (p *Pack) Lint() []Finding {
	var findings []Finding
	for _, rule := range defaultRules() {
		findings = append(findings, rule.Check(p)...)
	}
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		switch {
		case a.Level != b.Level:
			return a.Level < b.Level
		case a.Code != b.Code:
			return a.Code < b.Code
		case a.Subject != b.Subject:
			return a.Subject < b.Subject
		default:
			return a.Message < b.Message
		}
	})
	return findings
}
