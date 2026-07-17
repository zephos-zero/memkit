package template_test

import (
	"testing"
	"testing/fstest"

	"github.com/zephos-zero/memkit/core/template"
)

func parse(t *testing.T, files map[string]string) *template.Set {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	set, err := template.Parse(fsys, "*.md")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return set
}

func TestRenderWithPartial(t *testing.T) {
	set := parse(t, map[string]string{
		"_frontmatter.md": "# {{ .title }}\n",
		"decision.md":     "{{ template \"_frontmatter\" . }}\n## Context\n",
	})
	got, err := set.Render("decision", map[string]any{"title": "ADR 1"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	want := "# ADR 1\n\n## Context\n"
	if got != want {
		t.Fatalf("Render = %q, want %q", got, want)
	}
}

func TestPartialsAndNames(t *testing.T) {
	set := parse(t, map[string]string{
		"_default.md":     "d\n",
		"_frontmatter.md": "f\n",
		"decision.md":     "x\n",
	})
	if got := set.Partials(); len(got) != 2 || got[0] != "_default" || got[1] != "_frontmatter" {
		t.Fatalf("Partials = %v, want [_default _frontmatter]", got)
	}
	names := set.Names()
	if len(names) != 3 {
		t.Fatalf("Names = %v, want 3 names", names)
	}
	if !set.Has("decision") || set.Has("nope") {
		t.Fatalf("Has: decision=%v nope=%v", set.Has("decision"), set.Has("nope"))
	}
}

func TestMissingRefsFindsUndefinedPartial(t *testing.T) {
	set := parse(t, map[string]string{
		"decision.md": "{{ template \"_ghost\" . }}\n",
	})
	missing := set.MissingRefs()
	if len(missing) != 1 {
		t.Fatalf("MissingRefs = %v, want one", missing)
	}
	if missing[0].In != "decision" || missing[0].Ref != "_ghost" {
		t.Fatalf("MissingRefs[0] = %+v, want {decision _ghost}", missing[0])
	}
}

func TestMissingRefsCleanWhenPartialPresent(t *testing.T) {
	set := parse(t, map[string]string{
		"_frontmatter.md": "# {{ .title }}\n",
		"decision.md":     "{{ template \"_frontmatter\" . }}\n",
	})
	if missing := set.MissingRefs(); len(missing) != 0 {
		t.Fatalf("MissingRefs = %v, want none", missing)
	}
}

func TestParseEmptySetIsUsable(t *testing.T) {
	set, err := template.Parse(fstest.MapFS{}, "*.md")
	if err != nil {
		t.Fatalf("Parse empty: %v", err)
	}
	if names := set.Names(); len(names) != 0 {
		t.Fatalf("Names on empty set = %v", names)
	}
	if _, err := set.Render("nope", nil); err == nil {
		t.Fatal("Render of undefined template should error")
	}
}

func TestParseSyntaxErrorIsReported(t *testing.T) {
	_, err := template.Parse(
		fstest.MapFS{"bad.md": &fstest.MapFile{Data: []byte("{{ .unterminated ")}},
		"*.md",
	)
	if err == nil {
		t.Fatal("expected a parse error for malformed template")
	}
}

func TestSlots(t *testing.T) {
	body := "# Title\n\n> [!todo] Fill the context\ntext\n> [!todo]\n"
	slots := template.Slots(body)
	if len(slots) != 2 {
		t.Fatalf("Slots = %v, want 2", slots)
	}
	if slots[0].Hint != "Fill the context" || slots[0].Line != 3 {
		t.Fatalf("Slots[0] = %+v", slots[0])
	}
	if slots[1].Hint != "" || slots[1].Line != 5 {
		t.Fatalf("Slots[1] = %+v", slots[1])
	}
}
