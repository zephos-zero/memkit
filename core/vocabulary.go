package memkit

import "github.com/zephos-zero/go-boost/errs"

// The pack's authored vocabulary, as distinct string-kinded types. Values live
// in pack YAML, never as Go literals in a binary (R-DECOUPLE); these types are
// the door through which a value becomes something the type system tracks
// (R-NOSTRINGKEY). They are NOT enums — a pack invents its own vocabulary — so
// the schema never lists them and the generator never bakes a value into code.
type (
	// NodeType is the id of a node type declared by the pack.
	NodeType string
	// Relation is the id of a relation named by an edge rule.
	Relation string
	// Status is the id of a status declared by the pack.
	Status string
	// Layer is the id of an epistemic layer; its index in the pack's ordered
	// layers list is its depth.
	Layer string
)

// ParseNodeType converts a raw string into a NodeType, checking it against the
// pack's declared types. It is the one door a caller-supplied type name passes
// through (modelled on go-boost render.ParseFormat); everywhere else dispatches
// on the typed value. An unknown name is errs.NotFound so the process layer
// exits 1 with a not_found message (CR-005).
func (p *Pack) ParseNodeType(s string) (NodeType, error) {
	if _, ok := p.typeByID[NodeType(s)]; ok {
		return NodeType(s), nil
	}
	return "", errs.Newf(errs.NotFound, "unknown type %q", s)
}

// ParseRelation converts a raw string into a Relation, checking it against the
// relations the pack's edge rules name (in either direction).
func (p *Pack) ParseRelation(s string) (Relation, error) {
	if _, ok := p.relations[Relation(s)]; ok {
		return Relation(s), nil
	}
	return "", errs.Newf(errs.NotFound, "unknown relation %q", s)
}

// ParseStatus converts a raw string into a Status, checking it against the
// pack's declared statuses.
func (p *Pack) ParseStatus(s string) (Status, error) {
	if _, ok := p.statusByID[Status(s)]; ok {
		return Status(s), nil
	}
	return "", errs.Newf(errs.NotFound, "unknown status %q", s)
}
