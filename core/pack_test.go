package memkit_test

import (
	"testing"
	"testing/fstest"

	"github.com/zephos-zero/go-boost/errs"

	memkit "github.com/zephos-zero/memkit/core"
)

// minimalPack is a small valid pack used to exercise the query surface in
// isolation from the (large) engineering pack.
const minimalPack = `
name: test
version: 1
schema_version: 1
layers: [raw, domain]
statuses:
  - {id: draft}
default_status: draft
types:
  - {id: note, layer: raw}
  - {id: person, layer: domain}
edges:
  - rel: authored
    inverse: authored_by
    from: [person]
    to: [note]
`

func loadFrom(t *testing.T, files map[string]string) *memkit.Pack {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	pack, err := memkit.LoadPack(fsys)
	if err != nil {
		t.Fatalf("LoadPack: %v", err)
	}
	return pack
}

func TestLoadAndQueryMinimalPack(t *testing.T) {
	pack := loadFrom(t, map[string]string{"pack.yaml": minimalPack})

	// The single declaration makes both directions legal.
	if err := pack.ValidateTriple("person", "authored", "note"); err != nil {
		t.Errorf("person -authored-> note should be legal: %v", err)
	}
	if err := pack.ValidateTriple("note", "authored_by", "person"); err != nil {
		t.Errorf("derived inverse note -authored_by-> person should be legal: %v", err)
	}
	if err := pack.ValidateTriple("note", "authored", "person"); err == nil {
		t.Error("note -authored-> person should be illegal")
	}

	if inv, ok := pack.Inverse("authored"); !ok || inv != "authored_by" {
		t.Errorf("Inverse(authored) = %q, %v", inv, ok)
	}
	if got := pack.Desynced(); got != 0 {
		t.Errorf("Desynced = %d, want 0", got)
	}
	if got := pack.LegalTriples(); got != 2 {
		t.Errorf("LegalTriples = %d, want 2 (both directions)", got)
	}
}

func TestParseVocabularyIsTheOneDoor(t *testing.T) {
	pack := loadFrom(t, map[string]string{"pack.yaml": minimalPack})

	if nt, err := pack.ParseNodeType("person"); err != nil || nt != "person" {
		t.Errorf("ParseNodeType(person) = %q, %v", nt, err)
	}
	if _, err := pack.ParseNodeType("nope"); !errs.Is(err, errs.NotFound) {
		t.Errorf("ParseNodeType(nope) should be NotFound, got %v", err)
	}
	if _, err := pack.ParseRelation("authored"); err != nil {
		t.Errorf("ParseRelation(authored): %v", err)
	}
	if _, err := pack.ParseRelation("nope"); !errs.Is(err, errs.NotFound) {
		t.Errorf("ParseRelation(nope) should be NotFound, got %v", err)
	}
	if _, err := pack.ParseStatus("draft"); err != nil {
		t.Errorf("ParseStatus(draft): %v", err)
	}
	if _, err := pack.ParseStatus("nope"); !errs.Is(err, errs.NotFound) {
		t.Errorf("ParseStatus(nope) should be NotFound, got %v", err)
	}
}

func TestProfileUnknownTypeIsNotFound(t *testing.T) {
	pack := loadFrom(t, map[string]string{"pack.yaml": minimalPack})
	if _, err := pack.Profile("nosuchtype"); !errs.Is(err, errs.NotFound) {
		t.Fatalf("Profile(nosuchtype) should be NotFound, got %v", err)
	}
}

func TestValidateBeforeUnmarshal(t *testing.T) {
	// A schema-invalid pack (missing required `edges`) is rejected as Invalid
	// before any unmarshal — proving R-SCHEMA / CR-006.
	fsys := fstest.MapFS{"pack.yaml": &fstest.MapFile{Data: []byte(`
name: test
version: 1
schema_version: 1
layers: [raw]
statuses: [{id: draft}]
default_status: draft
types: [{id: note, layer: raw}]
`)}}
	_, err := memkit.LoadPack(fsys)
	if !errs.Is(err, errs.Invalid) {
		t.Fatalf("LoadPack of schema-invalid pack should be Invalid, got %v", err)
	}
}

func TestMissingPackFileIsNotFound(t *testing.T) {
	_, err := memkit.LoadPack(fstest.MapFS{})
	if !errs.Is(err, errs.NotFound) {
		t.Fatalf("LoadPack with no pack.yaml should be NotFound, got %v", err)
	}
}
