package main

import (
	"path/filepath"
	"strings"

	"github.com/zephos-zero/go-boost/xdg"
)

// appName is this binary's own directory segment under the XDG base dirs.
const appName = "memkit"

// source identifies which precedence tier supplied a resolved location. The CLI
// dispatches on the typed value (never a string) — for example, to nudge only
// when a path came from an explicit argument.
type source int

const (
	// sourceDefault is the zero value: no tier supplied a value, so a built-in
	// default was used (XDG for the store, ./packs/<name> for a pack).
	sourceDefault source = iota
	sourceConfig         // from a config file
	sourceEnv            // from an environment variable
	sourceArg            // from an explicit command-line argument
)

var sourceNames = [...]string{ //nolint:gochecknoglobals // immutable lookup table backing source.String
	sourceDefault: "default",
	sourceConfig:  "config",
	sourceEnv:     "env",
	sourceArg:     "arg",
}

func (s source) String() string {
	if int(s) >= 0 && int(s) < len(sourceNames) {
		return sourceNames[s]
	}
	return "unknown"
}

// candidates holds the raw location inputs the CLI gathered from its precedence
// tiers. An empty string means "not supplied at that tier". The highest tier
// present wins: arg › env › config › (built-in default).
type candidates struct {
	arg    string
	env    string
	config string
}

// resolvedLocation is a resolved path together with the tier that supplied it.
type resolvedLocation struct {
	path   string
	source source
}

func (c candidates) pick() (string, source) {
	switch {
	case c.arg != "":
		return c.arg, sourceArg
	case c.env != "":
		return c.env, sourceEnv
	case c.config != "":
		return c.config, sourceConfig
	default:
		return "", sourceDefault
	}
}

// resolveStore resolves the store directory the core will be handed. When no
// tier supplies a value it defaults to <data dir>/memkit/store — a knowledge
// store is durable, user-curated data. The data dir is native per OS (XDG on
// Unix, %LocalAppData% on Windows).
func resolveStore(c candidates) (resolvedLocation, error) {
	if v, src := c.pick(); src != sourceDefault {
		return resolvedLocation{path: filepath.Clean(v), source: src}, nil
	}
	data, err := xdg.DataHome()
	if err != nil {
		return resolvedLocation{}, err
	}
	return resolvedLocation{path: filepath.Join(data, appName, "store"), source: sourceDefault}, nil
}

// resolvePack resolves the pack directory. A bare name (no path separator)
// resolves under ./packs/<name>; an explicit path is cleaned. With nothing
// supplied the result is sourceDefault with an empty path — choosing a default
// pack is pack-loading behavior that arrives in M1.
func resolvePack(c candidates) resolvedLocation {
	v, src := c.pick()
	if src == sourceDefault {
		// TODO(M1): default pack selection/discovery lands with the pack loader.
		return resolvedLocation{source: sourceDefault}
	}
	if isBareName(v) {
		return resolvedLocation{path: filepath.Join("packs", v), source: src}
	}
	return resolvedLocation{path: filepath.Clean(v), source: src}
}

// isBareName reports whether ref is a simple pack name (no path separators, and
// not a relative marker), as opposed to an explicit directory path.
func isBareName(ref string) bool {
	if ref == "" || ref == "." || ref == ".." {
		return false
	}
	return !strings.ContainsRune(ref, '/') && !strings.ContainsRune(ref, filepath.Separator)
}
