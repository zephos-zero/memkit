package memkit_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/zephos-zero/go-boost/errs"

	memkit "github.com/zephos-zero/memkit/core"
)

// engineeringPack loads the shipped reference pack — the milestone's headline
// artifact, and the pack `memkit init` copies.
func engineeringPack(t *testing.T) *memkit.Pack {
	t.Helper()
	pack, err := memkit.LoadPack(os.DirFS("../packs/engineering"))
	if err != nil {
		t.Fatalf("LoadPack(engineering): %v", err)
	}
	return pack
}

func TestEngineeringPackIsCleanAndDesyncFree(t *testing.T) {
	pack := engineeringPack(t)
	report := pack.LintReport()
	if report.HasErrors() {
		t.Fatalf("engineering pack has lint errors: %+v", report.Findings)
	}
	if len(report.Findings) != 0 {
		t.Fatalf("engineering pack has findings: %+v", report.Findings)
	}
	if report.Types != 29 {
		t.Errorf("Types = %d, want 29", report.Types)
	}
	if report.Desynced != 0 {
		t.Errorf("Desynced = %d, want 0 (structural)", report.Desynced)
	}
	if report.LegalTriples == 0 {
		t.Error("LegalTriples should be non-zero")
	}
}

func TestEngineeringPackNewEdgesAreWritableBothWays(t *testing.T) {
	pack := engineeringPack(t)
	cases := []struct{ src, rel, dst string }{
		{"person", "member_of", "team"},
		{"team", "has_member", "person"},
		{"coe", "affects", "service"},
		{"service", "affected_by", "coe"},
		{"decision", "supersedes", "decision"},
		{"requirement", "scopes", "product"},
		{"product", "scoped_by", "requirement"},
		// A triple that was desynced (dead) on the old two-sided model:
		{"service", "documented_in", "confluence-page"},
		{"confluence-page", "documents", "service"},
	}
	for _, c := range cases {
		if err := pack.ValidateTriple(memkit.NodeType(c.src), memkit.Relation(c.rel), memkit.NodeType(c.dst)); err != nil {
			t.Errorf("%s -%s-> %s should be legal: %v", c.src, c.rel, c.dst, err)
		}
	}
}

func TestDecisionProfileSkillContract(t *testing.T) {
	pack := engineeringPack(t)
	profile, err := pack.Profile("decision")
	if err != nil {
		t.Fatalf("Profile(decision): %v", err)
	}

	// pack show decision -o json | jq '.edges.supersedes'
	// == {"target":["decision"],"inverse":"superseded_by"}
	supersedes, err := json.Marshal(profile.Edges["supersedes"])
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(supersedes), `{"target":["decision"],"inverse":"superseded_by"}`; got != want {
		t.Errorf(".edges.supersedes = %s, want %s", got, want)
	}

	// pack show decision -o json | jq '.edges.chosen.required_when'
	// == {"status":["accepted","active"],"min":1}
	chosen := profile.Edges["chosen"]
	if chosen.RequiredWhen == nil {
		t.Fatal(".edges.chosen has no required_when")
	}
	rw, err := json.Marshal(chosen.RequiredWhen)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(rw), `{"status":["accepted","active"],"min":1}`; got != want {
		t.Errorf(".edges.chosen.required_when = %s, want %s", got, want)
	}
}

func TestProfileUnknownTypeIsNotFoundOnEngineering(t *testing.T) {
	pack := engineeringPack(t)
	if _, err := pack.Profile("nosuchtype"); !errs.Is(err, errs.NotFound) {
		t.Fatalf("Profile(nosuchtype) should be NotFound, got %v", err)
	}
}
