// Package template is memkit's note-body template engine, a thin wrapper over
// text/template whose syntax IS the spec. A pack's templates/*.md files are
// parsed as one named set: a file whose name begins with "_" is a partial
// (_default is the pack default, used when a type has no template of its own);
// any other file is a per-type override named for the type it renders.
//
// The engine knows nothing about packs or notes — Parse takes an fs.FS and
// Render takes any data — so core depends on core/template and never the
// reverse, keeping the import graph acyclic.
package template

import (
	"bytes"
	"io/fs"
	"path"
	"sort"
	"strings"
	"text/template"
	"text/template/parse"

	"github.com/zephos-zero/go-boost/errs"
)

// ext is the file extension a template file must carry to be parsed.
const ext = ".md"

// partialPrefix marks a template file as a partial rather than a renderable
// entry. "_default" is the conventional pack-default body.
const partialPrefix = "_"

// Set is a parsed collection of templates that can render each other as
// partials. The zero value is not usable; build one with [Parse].
type Set struct {
	root *template.Template
}

// Parse reads every file in fsys matching glob, strips the ".md" extension to
// name each template, and parses them into one set that can cross-reference by
// name (`{{template "_frontmatter" .}}`). A glob that matches nothing yields an
// empty, usable set — a pack need not ship any template.
func Parse(fsys fs.FS, glob string) (*Set, error) {
	matches, err := fs.Glob(fsys, glob)
	if err != nil {
		return nil, errs.Wrapf(errs.Invalid, err, "template: glob %q", glob)
	}
	sort.Strings(matches)

	root := template.New("")
	for _, file := range matches {
		if path.Ext(file) != ext {
			continue
		}
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, errs.Wrapf(errs.Unexpected, err, "template: read %q", file)
		}
		name := strings.TrimSuffix(path.Base(file), ext)
		if _, err := root.New(name).Parse(string(data)); err != nil {
			return nil, errs.Wrapf(errs.Invalid, err, "template: parse %q", file)
		}
	}
	return &Set{root: root}, nil
}

// Render executes the named template with data and returns the result.
func (s *Set) Render(name string, data any) (string, error) {
	if s.root.Lookup(name) == nil {
		return "", errs.Newf(errs.NotFound, "template: no template named %q", name)
	}
	var buf bytes.Buffer
	if err := s.root.ExecuteTemplate(&buf, name, data); err != nil {
		return "", errs.Wrapf(errs.Invalid, err, "template: render %q", name)
	}
	return buf.String(), nil
}

// Has reports whether a template of the given name is defined in the set.
func (s *Set) Has(name string) bool {
	return s.root.Lookup(name) != nil
}

// Names returns every defined template name, sorted.
func (s *Set) Names() []string {
	var names []string
	for _, t := range s.root.Templates() {
		if t.Name() == "" {
			continue // the anonymous root holds no body
		}
		names = append(names, t.Name())
	}
	sort.Strings(names)
	return names
}

// Partials returns the names of templates that are partials (name begins with
// "_"), sorted.
func (s *Set) Partials() []string {
	var names []string
	for _, name := range s.Names() {
		if strings.HasPrefix(name, partialPrefix) {
			names = append(names, name)
		}
	}
	return names
}

// MissingRef is a `{{template "Ref"}}` invocation, appearing in template In,
// whose target is not defined in the set.
type MissingRef struct {
	In  string
	Ref string
}

// MissingRefs statically finds every partial a template invokes that the set
// does not define, by walking each template's parse tree for template-invocation
// nodes. text/template only reports such a gap at execution time; this surfaces
// it as data the linter can turn into a finding. Results are sorted by (In, Ref).
func (s *Set) MissingRefs() []MissingRef {
	var missing []MissingRef
	for _, t := range s.root.Templates() {
		if t.Name() == "" || t.Tree == nil || t.Root == nil {
			continue
		}
		for _, ref := range invokedTemplates(t.Root) {
			if s.root.Lookup(ref) == nil {
				missing = append(missing, MissingRef{In: t.Name(), Ref: ref})
			}
		}
	}
	sort.Slice(missing, func(i, j int) bool {
		if missing[i].In != missing[j].In {
			return missing[i].In < missing[j].In
		}
		return missing[i].Ref < missing[j].Ref
	})
	return missing
}

// invokedTemplates walks a parse tree and returns the names of every template
// invoked via {{template "name"}} or {{block "name"}}.
func invokedTemplates(node parse.Node) []string {
	var refs []string
	var walk func(parse.Node)
	walk = func(n parse.Node) {
		switch node := n.(type) {
		case *parse.ListNode:
			if node == nil {
				return
			}
			for _, child := range node.Nodes {
				walk(child)
			}
		case *parse.TemplateNode:
			refs = append(refs, node.Name)
		case *parse.IfNode:
			walk(node.List)
			walk(node.ElseList)
		case *parse.RangeNode:
			walk(node.List)
			walk(node.ElseList)
		case *parse.WithNode:
			walk(node.List)
			walk(node.ElseList)
		}
	}
	walk(node)
	return refs
}
