package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zephos-zero/go-boost/errs"
)

// miniPack is a minimal valid pack used as a CLI test fixture.
const miniPack = `
name: mini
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

// writePack writes a pack directory under dir/packs/<name>.
func writePack(t *testing.T, dir, name, body string) {
	t.Helper()
	packDir := filepath.Join(dir, "packs", name)
	if err := os.MkdirAll(packDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "pack.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// run executes the command tree with args, capturing stdout.
func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestDiscoverDefaultPack(t *testing.T) {
	t.Run("none is not found", func(t *testing.T) {
		t.Chdir(t.TempDir())
		if _, err := discoverDefaultPack(); !errs.Is(err, errs.NotFound) {
			t.Fatalf("want NotFound, got %v", err)
		}
	})

	t.Run("exactly one is used", func(t *testing.T) {
		dir := t.TempDir()
		writePack(t, dir, "only", miniPack)
		t.Chdir(dir)
		got, err := discoverDefaultPack()
		if err != nil {
			t.Fatalf("discoverDefaultPack: %v", err)
		}
		if got != filepath.Join("packs", "only") {
			t.Fatalf("got %q, want packs/only", got)
		}
	})

	t.Run("several require a choice", func(t *testing.T) {
		dir := t.TempDir()
		writePack(t, dir, "a", miniPack)
		writePack(t, dir, "b", miniPack)
		t.Chdir(dir)
		_, err := discoverDefaultPack()
		if !errs.Is(err, errs.Invalid) {
			t.Fatalf("want Invalid, got %v", err)
		}
		if !strings.Contains(err.Error(), "--pack") {
			t.Errorf("error should guide the user to --pack: %v", err)
		}
	})
}

func TestPackLintCommand(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "mini", miniPack)
	t.Chdir(dir)

	out, err := run(t, "pack", "lint")
	if err != nil {
		t.Fatalf("pack lint: %v (out=%q)", err, out)
	}
	if !strings.Contains(out, "PACK OK") || !strings.Contains(out, "0 desynced") {
		t.Fatalf("unexpected lint output: %q", out)
	}
}

func TestPackShowCommand(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "mini", miniPack)
	t.Chdir(dir)

	out, err := run(t, "pack", "show", "person", "-o", "json")
	if err != nil {
		t.Fatalf("pack show: %v", err)
	}
	var profile struct {
		ID    string `json:"id"`
		Edges map[string]struct {
			Target  []string `json:"target"`
			Inverse string   `json:"inverse"`
		} `json:"edges"`
	}
	if err := json.Unmarshal([]byte(out), &profile); err != nil {
		t.Fatalf("decode profile: %v (out=%q)", err, out)
	}
	if profile.ID != "person" {
		t.Errorf("id = %q, want person", profile.ID)
	}
	edge, ok := profile.Edges["authored"]
	if !ok || edge.Inverse != "authored_by" || len(edge.Target) != 1 || edge.Target[0] != "note" {
		t.Errorf("edges.authored = %+v, want target [note] inverse authored_by", edge)
	}
}

func TestPackShowUnknownTypeIsNotFound(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "mini", miniPack)
	t.Chdir(dir)

	_, err := run(t, "pack", "show", "nosuchtype")
	if !errs.Is(err, errs.NotFound) {
		t.Fatalf("want NotFound, got %v", err)
	}
	if !strings.Contains(err.Error(), `unknown type "nosuchtype"`) {
		t.Errorf("error message = %v", err)
	}
}

func TestInitCopiesResolvedPack(t *testing.T) {
	dir := t.TempDir()
	writePack(t, dir, "mini", miniPack)
	t.Chdir(dir)

	out, err := run(t, "init", "--pack", "mini", "workspace")
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if !strings.Contains(out, "initialized: memkit.yaml, "+filepath.Join("packs", "mini")) {
		t.Fatalf("unexpected init output: %q", out)
	}
	// The config and a copy of the pack must exist.
	if _, err := os.Stat(filepath.Join(dir, "workspace", "memkit.yaml")); err != nil {
		t.Errorf("memkit.yaml not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "workspace", "packs", "mini", "pack.yaml")); err != nil {
		t.Errorf("pack not copied: %v", err)
	}
}
