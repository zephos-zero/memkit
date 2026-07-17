package memkit

import (
	"fmt"
	"sort"
)

// This file holds the concrete lint rules. Each is a stateless type implementing
// [Rule]; the set is assembled in defaultRules(). Adding a check is a new type
// here plus one row there.

// danglingTypeRule flags an edge rule whose `from` or `to` names a type the pack
// does not declare.
type danglingTypeRule struct{}

func (danglingTypeRule) Code() FindingCode { return CodeDanglingType }

func (danglingTypeRule) Check(p *Pack) []Finding {
	var findings []Finding
	for i := range p.Edges {
		rule := &p.Edges[i]
		for _, t := range rule.From {
			if _, ok := p.typeByID[t]; !ok {
				findings = append(findings, finding(Error, CodeDanglingType, string(rule.Rel),
					fmt.Sprintf("edge %q has source type %q, which no type declares", rule.Rel, t)))
			}
		}
		for _, t := range rule.To {
			if _, ok := p.typeByID[t]; !ok {
				findings = append(findings, finding(Error, CodeDanglingType, string(rule.Rel),
					fmt.Sprintf("edge %q has target type %q, which no type declares", rule.Rel, t)))
			}
		}
	}
	return findings
}

// unknownRelationRule flags a unit closure/boundary that names a relation no
// edge rule declares.
type unknownRelationRule struct{}

func (unknownRelationRule) Code() FindingCode { return CodeUnknownRelation }

func (unknownRelationRule) Check(p *Pack) []Finding {
	var findings []Finding
	for i := range p.Types {
		t := &p.Types[i]
		if t.Unit == nil {
			continue
		}
		for _, step := range t.Unit.Closure {
			if _, ok := p.relations[step.Rel]; !ok {
				findings = append(findings, finding(Error, CodeUnknownRelation, string(t.ID),
					fmt.Sprintf("unit closure references unknown relation %q", step.Rel)))
			}
		}
		for _, rel := range t.Unit.Boundary {
			if _, ok := p.relations[rel]; !ok {
				findings = append(findings, finding(Error, CodeUnknownRelation, string(t.ID),
					fmt.Sprintf("unit boundary references unknown relation %q", rel)))
			}
		}
	}
	return findings
}

// unknownLayerRule flags a type whose layer is not in the pack's ordered layers
// list.
type unknownLayerRule struct{}

func (unknownLayerRule) Code() FindingCode { return CodeUnknownLayer }

func (unknownLayerRule) Check(p *Pack) []Finding {
	var findings []Finding
	for i := range p.Types {
		t := &p.Types[i]
		if _, ok := p.layerIndex[t.Layer]; !ok {
			findings = append(findings, finding(Error, CodeUnknownLayer, string(t.ID),
				fmt.Sprintf("type declares unknown layer %q", t.Layer)))
		}
	}
	return findings
}

// unknownStatusRule flags a default_status or a required_when status that is not
// a declared status.
type unknownStatusRule struct{}

func (unknownStatusRule) Code() FindingCode { return CodeUnknownStatus }

func (unknownStatusRule) Check(p *Pack) []Finding {
	var findings []Finding
	if _, ok := p.statusByID[p.DefaultStatus]; !ok {
		findings = append(findings, finding(Error, CodeUnknownStatus, "default_status",
			fmt.Sprintf("default_status %q is not a declared status", p.DefaultStatus)))
	}
	for i := range p.Edges {
		rule := &p.Edges[i]
		if rule.RequiredWhen == nil {
			continue
		}
		for _, status := range rule.RequiredWhen.Status {
			if _, ok := p.statusByID[status]; !ok {
				findings = append(findings, finding(Error, CodeUnknownStatus, string(rule.Rel),
					fmt.Sprintf("edge %q required_when names unknown status %q", rule.Rel, status)))
			}
		}
	}
	return findings
}

// layerFlowRule flags an edge rule whose declared layer_flow is violated by some
// (from, to) type pair — checked statically over the pack, before any note
// exists.
type layerFlowRule struct{}

func (layerFlowRule) Code() FindingCode { return CodeLayerFlow }

func (r layerFlowRule) Check(p *Pack) []Finding {
	var findings []Finding
	for i := range p.Edges {
		rule := &p.Edges[i]
		if rule.LayerFlow == nil {
			continue
		}
		flow := *rule.LayerFlow
		for _, from := range rule.From {
			fi, ok := p.layerIndexOfType(from)
			if !ok {
				continue
			}
			for _, to := range rule.To {
				ti, ok := p.layerIndexOfType(to)
				if !ok {
					continue
				}
				if violatesFlow(flow, fi, ti) {
					findings = append(findings, finding(Error, CodeLayerFlow, string(rule.Rel),
						fmt.Sprintf("edge %q declares layer_flow %q but %q→%q crosses layers the wrong way",
							rule.Rel, flow, from, to)))
				}
			}
		}
	}
	return findings
}

// violatesFlow reports whether a from→to move across layer indexes breaks the
// declared flow. "down" means the target may not sit at a shallower layer than
// the source; "up" the reverse; "same" requires equal layers.
func violatesFlow(flow EdgeRuleLayerFlow, from, to int) bool {
	switch flow {
	case EdgeRuleLayerFlowDown:
		return from > to
	case EdgeRuleLayerFlowUp:
		return from < to
	case EdgeRuleLayerFlowSame:
		return from != to
	default: // any (or unset)
		return false
	}
}

// missingPartialRule flags a template that invokes a partial the pack's template
// set does not define, found by walking the parse trees.
type missingPartialRule struct{}

func (missingPartialRule) Code() FindingCode { return CodeMissingPartial }

func (missingPartialRule) Check(p *Pack) []Finding {
	if p.templates == nil {
		return nil
	}
	var findings []Finding
	for _, ref := range p.templates.MissingRefs() {
		findings = append(findings, finding(Error, CodeMissingPartial, ref.In,
			fmt.Sprintf("template %q invokes undefined partial %q", ref.In, ref.Ref)))
	}
	return findings
}

// unconnectableTypeRule warns about a type that appears in no edge rule, so
// nothing can be linked to or from it.
type unconnectableTypeRule struct{}

func (unconnectableTypeRule) Code() FindingCode { return CodeUnconnectable }

func (unconnectableTypeRule) Check(p *Pack) []Finding {
	connected := make(map[NodeType]bool)
	for i := range p.Edges {
		rule := &p.Edges[i]
		for _, t := range rule.From {
			connected[t] = true
		}
		for _, t := range rule.To {
			connected[t] = true
		}
	}
	var findings []Finding
	for i := range p.Types {
		t := &p.Types[i]
		if !connected[t.ID] {
			findings = append(findings, finding(Warn, CodeUnconnectable, string(t.ID),
				"type appears in no edge rule, so it cannot be linked"))
		}
	}
	return findings
}

// inverseConflictRule flags relations that appear as `rel` in more than one edge
// rule with disagreeing `inverse` values.
type inverseConflictRule struct{}

func (inverseConflictRule) Code() FindingCode { return CodeInverseConflict }

func (inverseConflictRule) Check(p *Pack) []Finding {
	inverses := make(map[Relation]map[Relation]bool)
	for i := range p.Edges {
		rule := &p.Edges[i]
		if inverses[rule.Rel] == nil {
			inverses[rule.Rel] = make(map[Relation]bool)
		}
		inverses[rule.Rel][rule.Inverse] = true
	}
	var findings []Finding
	for rel, seen := range inverses {
		if len(seen) > 1 {
			findings = append(findings, finding(Error, CodeInverseConflict, string(rel),
				fmt.Sprintf("relation %q is declared with %d different inverses: %s",
					rel, len(seen), joinRelations(seen))))
		}
	}
	return findings
}

// relationCollisionRule flags a relation name that must have one inverse across
// the whole pack but is assigned more than one (whether it appears as `rel` or as
// `inverse`).
type relationCollisionRule struct{}

func (relationCollisionRule) Code() FindingCode { return CodeRelationCollision }

func (relationCollisionRule) Check(p *Pack) []Finding {
	partners := make(map[Relation]map[Relation]bool)
	note := func(a, b Relation) {
		if partners[a] == nil {
			partners[a] = make(map[Relation]bool)
		}
		partners[a][b] = true
	}
	for i := range p.Edges {
		rule := &p.Edges[i]
		note(rule.Rel, rule.Inverse)
		note(rule.Inverse, rule.Rel)
	}
	var findings []Finding
	for rel, seen := range partners {
		if len(seen) > 1 {
			findings = append(findings, finding(Error, CodeRelationCollision, string(rel),
				fmt.Sprintf("relation %q is paired with %d different relations: %s",
					rel, len(seen), joinRelations(seen))))
		}
	}
	return findings
}

// asymmetricSelfInverseRule flags a rule whose inverse equals its rel (declaring
// symmetry) but whose `from` and `to` sets differ, so the derivation is not
// actually symmetric.
type asymmetricSelfInverseRule struct{}

func (asymmetricSelfInverseRule) Code() FindingCode { return CodeAsymmetricSelf }

func (asymmetricSelfInverseRule) Check(p *Pack) []Finding {
	var findings []Finding
	for i := range p.Edges {
		rule := &p.Edges[i]
		if rule.Rel != rule.Inverse {
			continue
		}
		if !sameTypeSet(rule.From, rule.To) {
			findings = append(findings, finding(Error, CodeAsymmetricSelf, string(rule.Rel),
				fmt.Sprintf("symmetric relation %q (inverse of itself) must have equal from and to sets", rule.Rel)))
		}
	}
	return findings
}

// duplicateIDRule flags a type id, status id, or layer declared more than once.
type duplicateIDRule struct{}

func (duplicateIDRule) Code() FindingCode { return CodeDuplicateID }

func (duplicateIDRule) Check(p *Pack) []Finding {
	var findings []Finding
	typeSeen := make(map[NodeType]bool)
	for i := range p.Types {
		id := p.Types[i].ID
		if typeSeen[id] {
			findings = append(findings, finding(Error, CodeDuplicateID, string(id),
				fmt.Sprintf("type %q is declared more than once", id)))
		}
		typeSeen[id] = true
	}
	statusSeen := make(map[Status]bool)
	for i := range p.Statuses {
		id := p.Statuses[i].ID
		if statusSeen[id] {
			findings = append(findings, finding(Error, CodeDuplicateID, string(id),
				fmt.Sprintf("status %q is declared more than once", id)))
		}
		statusSeen[id] = true
	}
	layerSeen := make(map[Layer]bool)
	for _, layer := range p.Layers {
		if layerSeen[layer] {
			findings = append(findings, finding(Error, CodeDuplicateID, string(layer),
				fmt.Sprintf("layer %q is declared more than once", layer)))
		}
		layerSeen[layer] = true
	}
	return findings
}

// directoryCollisionRule flags two types that resolve to the same directory
// (the directory defaults to the type id when omitted).
type directoryCollisionRule struct{}

func (directoryCollisionRule) Code() FindingCode { return CodeDirectoryCollide }

func (directoryCollisionRule) Check(p *Pack) []Finding {
	owner := make(map[string]NodeType)
	var findings []Finding
	for i := range p.Types {
		t := &p.Types[i]
		dir := string(t.ID)
		if t.Directory != nil {
			dir = *t.Directory
		}
		if existing, ok := owner[dir]; ok {
			findings = append(findings, finding(Error, CodeDirectoryCollide, string(t.ID),
				fmt.Sprintf("directory %q is also used by type %q", dir, existing)))
			continue
		}
		owner[dir] = t.ID
	}
	return findings
}

// layerIndexOfType returns the ordered index of a type's layer, and whether both
// the type and its layer are known.
func (p *Pack) layerIndexOfType(t NodeType) (int, bool) {
	spec, ok := p.typeByID[t]
	if !ok {
		return 0, false
	}
	idx, ok := p.layerIndex[spec.Layer]
	return idx, ok
}

// sameTypeSet reports whether two type slices contain the same set of types.
func sameTypeSet(a, b []NodeType) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[NodeType]bool, len(a))
	for _, t := range a {
		set[t] = true
	}
	for _, t := range b {
		if !set[t] {
			return false
		}
	}
	return true
}

// joinRelations renders a set of relations as a sorted, comma-separated string
// for a finding message.
func joinRelations(set map[Relation]bool) string {
	relations := make([]string, 0, len(set))
	for rel := range set {
		relations = append(relations, string(rel))
	}
	sort.Strings(relations)
	out := ""
	for i, rel := range relations {
		if i > 0 {
			out += ", "
		}
		out += rel
	}
	return out
}
