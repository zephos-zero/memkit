package memkit_test

import (
	"strings"
	"testing"

	memkit "github.com/zephos-zero/memkit/core"
)

func lint(t *testing.T, files map[string]string) []memkit.Finding {
	t.Helper()
	return loadFrom(t, files).Lint()
}

func hasCode(findings []memkit.Finding, code memkit.FindingCode) bool {
	for _, f := range findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

// base is a small pack that lints clean; each rule test mutates one thing.
const base = `
name: t
version: 1
schema_version: 1
layers: [raw, domain]
statuses: [{id: draft}]
default_status: draft
types:
  - {id: note, layer: raw}
  - {id: person, layer: domain}
edges:
  - {rel: authored, inverse: authored_by, from: [person], to: [note]}
`

func TestBasePackLintsClean(t *testing.T) {
	if findings := lint(t, map[string]string{"pack.yaml": base}); len(findings) != 0 {
		t.Fatalf("base pack should lint clean, got %+v", findings)
	}
}

func TestLintRules(t *testing.T) {
	cases := []struct {
		name string
		pack string
		code memkit.FindingCode
	}{
		{
			name: "dangling target type",
			pack: replaceEdges(`- {rel: authored, inverse: authored_by, from: [person], to: [ghost]}`),
			code: memkit.CodeDanglingType,
		},
		{
			name: "unknown layer",
			pack: replaceTypes("- {id: note, layer: raw}\n  - {id: person, layer: nowhere}"),
			code: memkit.CodeUnknownLayer,
		},
		{
			name: "unknown default_status",
			pack: strings.Replace(base, "default_status: draft", "default_status: ghost", 1),
			code: memkit.CodeUnknownStatus,
		},
		{
			name: "asymmetric self-inverse",
			pack: replaceEdges(`- {rel: rel, inverse: rel, from: [person], to: [note]}`),
			code: memkit.CodeAsymmetricSelf,
		},
		{
			name: "inverse conflict",
			pack: replaceEdges("- {rel: authored, inverse: authored_by, from: [person], to: [note]}\n" +
				"  - {rel: authored, inverse: wrote_by, from: [person], to: [note]}"),
			code: memkit.CodeInverseConflict,
		},
		{
			name: "relation collision",
			pack: replaceEdges("- {rel: a, inverse: b, from: [person], to: [note]}\n" +
				"  - {rel: c, inverse: a, from: [note], to: [person]}"),
			code: memkit.CodeRelationCollision,
		},
		{
			name: "layer_flow violation",
			pack: replaceEdges(`- {rel: authored, inverse: authored_by, from: [person], to: [note], layer_flow: same}`),
			code: memkit.CodeLayerFlow,
		},
		{
			name: "directory collision",
			pack: replaceTypes("- {id: note, layer: raw, directory: same/}\n  - {id: person, layer: domain, directory: same/}"),
			code: memkit.CodeDirectoryCollide,
		},
		{
			name: "duplicate id",
			pack: replaceTypes("- {id: note, layer: raw}\n  - {id: person, layer: domain}\n  - {id: person, layer: domain}"),
			code: memkit.CodeDuplicateID,
		},
		{
			name: "unknown relation in unit",
			pack: replaceTypes("- {id: note, layer: raw}\n  - {id: person, layer: domain, unit: {closure: [{rel: ghostrel, dir: out}]}}"),
			code: memkit.CodeUnknownRelation,
		},
		{
			name: "unconnectable type",
			pack: replaceTypes("- {id: note, layer: raw}\n  - {id: person, layer: domain}\n  - {id: lonely, layer: domain}"),
			code: memkit.CodeUnconnectable,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			findings := lint(t, map[string]string{"pack.yaml": tc.pack})
			if !hasCode(findings, tc.code) {
				t.Fatalf("want finding %q, got %+v", tc.code, findings)
			}
		})
	}
}

func TestMissingPartialRule(t *testing.T) {
	findings := lint(t, map[string]string{
		"pack.yaml":             base,
		"templates/decision.md": `{{ template "_ghost" . }}`,
		"templates/_default.md": "body\n",
	})
	if !hasCode(findings, memkit.CodeMissingPartial) {
		t.Fatalf("want missing_partial, got %+v", findings)
	}
}

// replaceEdges swaps the base pack's single edge line for the given edges block.
func replaceEdges(edges string) string {
	return strings.Replace(base,
		"- {rel: authored, inverse: authored_by, from: [person], to: [note]}",
		edges, 1)
}

// replaceTypes swaps the base pack's two type lines for the given types block.
func replaceTypes(types string) string {
	return strings.Replace(base,
		"- {id: note, layer: raw}\n  - {id: person, layer: domain}",
		types, 1)
}
