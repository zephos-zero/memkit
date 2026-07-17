package memkit

import (
	"errors"
	"io/fs"
	"sort"

	"github.com/zephos-zero/go-boost/errs"

	"github.com/zephos-zero/memkit/core/template"
)

// packFile is the name of the pack document at the root of a pack directory.
const packFile = "pack.yaml"

// templateGlob matches the template files a pack ships under templates/.
const templateGlob = "*.md"

// Pack is a loaded, validated schema pack: the single source of the vocabulary
// (types, relations, statuses, layers) and the edge rules that make a typed
// graph legal. It embeds the generated [PackSpec] — the wire shape IS the domain
// shape (R-NODUP) — and adds derived indexes and hand-written behavior.
//
// The headline invariant: an edge is declared once (an [EdgeRule]) and both
// directions are DERIVED into the allowlist, so a one-directional (desynced)
// edge is impossible to express.
type Pack struct {
	PackSpec

	templates *template.Set

	// Derived once by LoadPack; never mutated afterward.
	typeByID   map[NodeType]*TypeSpec
	statusByID map[Status]*StatusSpec
	layerIndex map[Layer]int
	relations  map[Relation]Relation // relation -> its inverse (both directions registered)
	allow      Allowlist
	required   map[edgeKey]*RequiredWhen
}

// Allowlist maps a source type to the relations legal from it, and each of those
// to the target types legal for that (source, relation) pair. It is the derived,
// in-memory legality table — both edge directions expanded from the single
// declaration — that [Pack.ValidateTriple] dispatches through.
type Allowlist map[NodeType]map[Relation][]NodeType

// edgeKey identifies a (source type, relation) pair for required-edge lookup.
type edgeKey struct {
	Type NodeType
	Rel  Relation
}

// LoadPack reads, validates, and indexes the pack rooted at fsys. The pack.yaml
// document is validated against the JSON Schema BEFORE it is unmarshalled
// (R-SCHEMA, CR-006); templates/*.md are parsed into the pack's template set.
// Taking an fs.FS keeps core free of resolution concerns (R-LEDGER-001): the
// binary decides which directory this is.
func LoadPack(fsys fs.FS) (*Pack, error) {
	data, err := fs.ReadFile(fsys, packFile)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errs.Wrapf(errs.NotFound, err, "read %s", packFile)
		}
		return nil, errs.Wrapf(errs.Unexpected, err, "read %s", packFile)
	}

	s, err := compileSchema(PackSchemaID)
	if err != nil {
		return nil, err
	}
	var spec PackSpec
	if err = s.DecodeYAML(data, &spec); err != nil {
		return nil, errs.Wrapf(errs.Invalid, err, "validate %s", packFile)
	}

	templates, err := loadTemplates(fsys)
	if err != nil {
		return nil, err
	}

	p := &Pack{PackSpec: spec, templates: templates}
	p.index()
	return p, nil
}

// loadTemplates parses the pack's templates/ directory. A pack with no
// templates/ dir yields an empty set (Parse tolerates zero matches), because a
// pack need not ship any template.
func loadTemplates(fsys fs.FS) (*template.Set, error) {
	sub, err := fs.Sub(fsys, "templates")
	if err != nil {
		return nil, errs.Wrapf(errs.Unexpected, err, "open templates dir")
	}
	return template.Parse(sub, templateGlob)
}

// index builds the derived lookup tables. It runs once, after unmarshal.
func (p *Pack) index() {
	p.typeByID = make(map[NodeType]*TypeSpec, len(p.Types))
	for i := range p.Types {
		p.typeByID[p.Types[i].ID] = &p.Types[i]
	}
	p.statusByID = make(map[Status]*StatusSpec, len(p.Statuses))
	for i := range p.Statuses {
		p.statusByID[p.Statuses[i].ID] = &p.Statuses[i]
	}
	p.layerIndex = make(map[Layer]int, len(p.Layers))
	for i, layer := range p.Layers {
		p.layerIndex[layer] = i
	}

	p.relations = make(map[Relation]Relation)
	p.required = make(map[edgeKey]*RequiredWhen)
	p.allow = make(Allowlist)
	for i := range p.Edges {
		p.expandRule(&p.Edges[i])
	}
	p.sortAllow()
}

// expandRule registers one edge rule in both directions: the forward direction
// (from -rel-> to) and the derived inverse (to -inverse-> from). Deriving the
// inverse from the single declaration is what makes desync impossible.
func (p *Pack) expandRule(rule *EdgeRule) {
	p.relations[rule.Rel] = rule.Inverse
	p.relations[rule.Inverse] = rule.Rel

	for _, src := range rule.From {
		for _, dst := range rule.To {
			p.addAllow(src, rule.Rel, dst)
		}
		if rule.RequiredWhen != nil {
			p.required[edgeKey{Type: src, Rel: rule.Rel}] = rule.RequiredWhen
		}
	}
	for _, dst := range rule.To {
		for _, src := range rule.From {
			p.addAllow(dst, rule.Inverse, src)
		}
	}
}

func (p *Pack) addAllow(src NodeType, rel Relation, dst NodeType) {
	if p.allow[src] == nil {
		p.allow[src] = make(map[Relation][]NodeType)
	}
	for _, existing := range p.allow[src][rel] {
		if existing == dst {
			return // union semantics: rules may share a rel without duplicating targets
		}
	}
	p.allow[src][rel] = append(p.allow[src][rel], dst)
}

func (p *Pack) sortAllow() {
	for _, byRel := range p.allow {
		for rel := range byRel {
			targets := byRel[rel]
			sort.Slice(targets, func(i, j int) bool { return targets[i] < targets[j] })
		}
	}
}

// Allowlist returns the derived legality table. The returned map is the pack's
// own; callers must not mutate it.
func (p *Pack) Allowlist() Allowlist { return p.allow }

// Inverse returns the inverse of rel and whether rel is a relation the pack
// declares. A symmetric relation is its own inverse.
func (p *Pack) Inverse(rel Relation) (Relation, bool) {
	inv, ok := p.relations[rel]
	return inv, ok
}

// ValidateTriple reports whether src -[rel]-> dst is legal in this pack,
// dispatching through the derived allowlist (never string matching —
// R-NOSTRINGKEY). Because the allowlist carries both directions of every rule,
// legality is symmetric by construction.
func (p *Pack) ValidateTriple(src NodeType, rel Relation, dst NodeType) error {
	if _, ok := p.typeByID[src]; !ok {
		return errs.Newf(errs.Invalid, "unknown source type %q", src)
	}
	if _, ok := p.typeByID[dst]; !ok {
		return errs.Newf(errs.Invalid, "unknown target type %q", dst)
	}
	for _, target := range p.allow[src][rel] {
		if target == dst {
			return nil
		}
	}
	return errs.Newf(errs.Invalid, "relation %q not allowed from %q to %q", rel, src, dst)
}

// LegalTriples counts the directed (src, rel, dst) triples the pack makes legal,
// both directions included. Reporting it makes the "36% dead edges → 0%" fix
// visible: every declared edge is now writable from either end.
func (p *Pack) LegalTriples() int {
	total := 0
	for _, byRel := range p.allow {
		for _, targets := range byRel {
			total += len(targets)
		}
	}
	return total
}

// Desynced counts legal triples whose inverse is not itself legal. In the
// single-declaration model this is structurally 0; computing it (rather than
// hardcoding 0) keeps it a live regression alarm — mirroring pack_audit.py.
func (p *Pack) Desynced() int {
	desynced := 0
	for src, byRel := range p.allow {
		for rel, targets := range byRel {
			inv, ok := p.relations[rel]
			for _, dst := range targets {
				if !ok || !p.legal(dst, inv, src) {
					desynced++
				}
			}
		}
	}
	return desynced
}

func (p *Pack) legal(src NodeType, rel Relation, dst NodeType) bool {
	for _, target := range p.allow[src][rel] {
		if target == dst {
			return true
		}
	}
	return false
}

// EdgeView is one relation projected for a single source type: the target types
// legal from it, the derived inverse relation, and any required-edge constraint
// that applies when this type is the source. It is the per-type shape `pack show`
// renders — a skill contract, so its field spellings are load-bearing (DR-017).
type EdgeView struct {
	Target       []NodeType    `json:"target" yaml:"target"`
	Inverse      Relation      `json:"inverse" yaml:"inverse"`
	RequiredWhen *RequiredWhen `json:"required_when,omitempty" yaml:"required_when,omitempty"`
}

// TypeProfile is a node type projected with its legal edges. It embeds the
// generated [TypeSpec] — one model, projected, never re-declared (R-NODUP) — and
// adds the derived per-relation [EdgeView] map.
type TypeProfile struct {
	TypeSpec

	Edges map[Relation]EdgeView `json:"edges" yaml:"edges"`
}

// EdgesFor projects the relations legal from t into a map of [EdgeView], keyed by
// relation. Both edge directions appear (a type is a source for the forward
// direction of rules it is `from`, and for the inverse of rules it is `to`).
func (p *Pack) EdgesFor(t NodeType) map[Relation]EdgeView {
	views := make(map[Relation]EdgeView, len(p.allow[t]))
	for rel, targets := range p.allow[t] {
		view := EdgeView{
			Target:  append([]NodeType(nil), targets...),
			Inverse: p.relations[rel],
		}
		if rw, ok := p.required[edgeKey{Type: t, Rel: rel}]; ok {
			view.RequiredWhen = rw
		}
		views[rel] = view
	}
	return views
}

// Profile returns t projected with its legal edges. An unknown type is
// errs.NotFound; the directory is resolved to its default (the type id) when the
// pack left it implicit.
func (p *Pack) Profile(t NodeType) (TypeProfile, error) {
	spec, ok := p.typeByID[t]
	if !ok {
		return TypeProfile{}, errs.Newf(errs.NotFound, "unknown type %q", t)
	}
	profile := TypeProfile{TypeSpec: *spec, Edges: p.EdgesFor(t)}
	if profile.Directory == nil {
		dir := string(t) + "/"
		profile.Directory = &dir
	}
	return profile, nil
}

// Relations returns every relation the pack declares (each rel and its inverse),
// sorted.
func (p *Pack) Relations() []Relation {
	relations := make([]Relation, 0, len(p.relations))
	for rel := range p.relations {
		relations = append(relations, rel)
	}
	sort.Slice(relations, func(i, j int) bool { return relations[i] < relations[j] })
	return relations
}
