package memkit

import (
	"embed"

	"github.com/zephos-zero/go-boost/errs"
	"github.com/zephos-zero/go-boost/schema"
)

// PackSchemaID is the "$id" the pack schema declares. It is the key the pack
// document is validated against.
const PackSchemaID = "urn:zephos-zero:memkit:schema:pack"

// schemaFS embeds the JSON Schemas that are the source of truth for memkit's
// machine-facing shapes (R-SCHEMA). The generated Go types in pack.gen.go are
// derived from these files; do not hand-edit the generated types.
//
//go:embed *.schema.yaml
var schemaFS embed.FS

// Regenerate the Go types from the schemas. Pinned to a released generator so
// the output is reproducible; the staleness gate (`make generate` +
// `git diff --exit-code -- '*.gen.go'`) proves the committed output is current.
// Pack-authored vocabulary carries `goJSONSchema` custom types (NodeType,
// Relation, Status, Layer) defined in vocabulary.go — the generator emits the
// bare type names into this package, so no enum ever bakes a pack value into a
// binary.
//
//go:generate go run github.com/atombender/go-jsonschema@v0.23.1 --package memkit --only-models --capitalization ID --schema-root-type urn:zephos-zero:memkit:schema:pack=PackSpec --output pack.gen.go pack.schema.yaml

// compileSchema builds a compiled JSON Schema for id from the embedded schema
// documents.
func compileSchema(id string) (*schema.Schema, error) {
	c := schema.NewCompiler()
	if err := c.AddFS(schemaFS, "*.schema.yaml"); err != nil {
		return nil, errs.Wrap(errs.Unexpected, err, "load embedded schemas")
	}
	return c.Compile(id)
}
