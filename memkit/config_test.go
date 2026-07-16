package main

import (
	"bytes"
	"strings"
	"testing"
)

// execute runs the root command with the given args, returning captured
// stdout and stderr. Each call builds a fresh command tree with fresh state.
func execute(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := newRootCmd()
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(&errOut)
	err = root.Execute()
	return out.String(), errOut.String(), err
}

func TestNudgeFiresOnStoreArg(t *testing.T) {
	t.Setenv(envStore, "") // ensure the env tier is empty
	_, stderr, err := execute(t, "--store", "/tmp/s", "version")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := "tip: set MEMKIT_STORE=/tmp/s to avoid passing --store on every command"
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
}

func TestNudgeSilentOnStoreEnv(t *testing.T) {
	t.Setenv(envStore, "/tmp/s") // store comes from env, not the arg
	_, stderr, err := execute(t, "version")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if strings.Contains(stderr, "tip:") {
		t.Errorf("stderr = %q, want no nudge on the env path", stderr)
	}
}

func TestVersionText(t *testing.T) {
	t.Setenv(envStore, "")
	stdout, _, err := execute(t, "version")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got := strings.TrimSpace(stdout); got != "memkit v0.0.0-devel" {
		t.Errorf("version text = %q, want %q", got, "memkit v0.0.0-devel")
	}
}

func TestVersionJSON(t *testing.T) {
	t.Setenv(envStore, "")
	stdout, _, err := execute(t, "version", "-o", "json")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(stdout, `"name": "memkit"`) || !strings.Contains(stdout, `"version": "0.0.0-devel"`) {
		t.Errorf("version json = %q, want name and version fields", stdout)
	}
}

func TestBadOutputFormatErrors(t *testing.T) {
	t.Setenv(envStore, "")
	_, _, err := execute(t, "version", "-o", "xml")
	if err == nil {
		t.Fatal("expected an error for an unknown output format")
	}
	if !strings.Contains(err.Error(), "unknown output format") {
		t.Errorf("err = %v, want it to mention the unknown output format", err)
	}
}
