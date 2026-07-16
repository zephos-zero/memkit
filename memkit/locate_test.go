package main

import (
	"path/filepath"
	"testing"
)

func TestSourceString(t *testing.T) {
	tests := []struct {
		src  source
		want string
	}{
		{sourceDefault, "default"},
		{sourceConfig, "config"},
		{sourceEnv, "env"},
		{sourceArg, "arg"},
		{source(99), "unknown"},
	}
	for _, tt := range tests {
		if got := tt.src.String(); got != tt.want {
			t.Errorf("source(%d).String() = %q, want %q", int(tt.src), got, tt.want)
		}
	}
}

func TestResolveStorePrecedence(t *testing.T) {
	tests := []struct {
		name       string
		cands      candidates
		wantPath   string
		wantSource source
	}{
		{"arg beats env and config", candidates{arg: "/a", env: "/e", config: "/c"}, "/a", sourceArg},
		{"env beats config", candidates{env: "/e", config: "/c"}, "/e", sourceEnv},
		{"config used alone", candidates{config: "/c"}, "/c", sourceConfig},
		{"supplied path is cleaned", candidates{arg: "/a/../a/store/"}, "/a/store", sourceArg},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveStore(tt.cands)
			if err != nil {
				t.Fatalf("resolveStore() error = %v", err)
			}
			if got.path != tt.wantPath || got.source != tt.wantSource {
				t.Errorf("resolveStore() = {%q, %s}, want {%q, %s}", got.path, got.source, tt.wantPath, tt.wantSource)
			}
		})
	}
}

func TestResolveStoreDefaultXDG(t *testing.T) {
	t.Run("honors XDG_DATA_HOME", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", "/data")
		got, err := resolveStore(candidates{})
		if err != nil {
			t.Fatalf("resolveStore() error = %v", err)
		}
		want := filepath.Join("/data", "memkit", "store")
		if got.path != want || got.source != sourceDefault {
			t.Errorf("resolveStore() = {%q, %s}, want {%q, default}", got.path, got.source, want)
		}
	})

	t.Run("falls back to ~/.local/share", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", "")
		t.Setenv("HOME", "/home/tester")
		got, err := resolveStore(candidates{})
		if err != nil {
			t.Fatalf("resolveStore() error = %v", err)
		}
		want := filepath.Join("/home/tester", ".local", "share", "memkit", "store")
		if got.path != want {
			t.Errorf("resolveStore() default = %q, want %q", got.path, want)
		}
	})
}

func TestResolvePack(t *testing.T) {
	tests := []struct {
		name       string
		cands      candidates
		wantPath   string
		wantSource source
	}{
		{"bare name under packs/", candidates{arg: "engineering"}, filepath.Join("packs", "engineering"), sourceArg},
		{"explicit path cleaned", candidates{env: "./custom/pack/"}, "custom/pack", sourceEnv},
		{"nothing supplied", candidates{}, "", sourceDefault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolvePack(tt.cands)
			if got.path != tt.wantPath || got.source != tt.wantSource {
				t.Errorf("resolvePack() = {%q, %s}, want {%q, %s}", got.path, got.source, tt.wantPath, tt.wantSource)
			}
		})
	}
}
