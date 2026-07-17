package memkit

import (
	"fmt"
	"sort"
	"strings"
)

// RenderText renders a type profile as human-readable text for `-o text`,
// satisfying go-boost render.TextRenderer. Relations are listed in sorted order
// so the output is stable.
func (t TypeProfile) RenderText() (string, error) {
	var b strings.Builder
	dir := ""
	if t.Directory != nil {
		dir = *t.Directory
	}
	fmt.Fprintf(&b, "%s (layer: %s, directory: %s)\n", t.ID, t.Layer, dir)
	if t.ProvenanceExempt != nil && *t.ProvenanceExempt {
		b.WriteString("provenance-exempt\n")
	}
	b.WriteString("edges:")

	rels := make([]Relation, 0, len(t.Edges))
	for rel := range t.Edges {
		rels = append(rels, rel)
	}
	sort.Slice(rels, func(i, j int) bool { return rels[i] < rels[j] })
	if len(rels) == 0 {
		b.WriteString(" (none)")
		return b.String(), nil
	}
	for _, rel := range rels {
		edge := t.Edges[rel]
		targets := make([]string, len(edge.Target))
		for i, target := range edge.Target {
			targets[i] = string(target)
		}
		fmt.Fprintf(&b, "\n  %-16s -> %-40s [inverse: %s]",
			rel, strings.Join(targets, ", "), edge.Inverse)
		if edge.RequiredWhen != nil {
			statuses := make([]string, len(edge.RequiredWhen.Status))
			for i, status := range edge.RequiredWhen.Status {
				statuses[i] = string(status)
			}
			fmt.Fprintf(&b, " (required_when: %s, min %d)",
				strings.Join(statuses, "|"), edge.RequiredWhen.Min)
		}
	}
	return b.String(), nil
}
