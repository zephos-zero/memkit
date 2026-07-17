package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/zephos-zero/go-boost/errs"
	"github.com/zephos-zero/go-boost/xdg"
)

// appName is this binary's own directory segment under the XDG base dirs.
const appName = "memkit"

// packsDir is the conventional directory an initialized workspace keeps packs
// in; a bare pack name resolves under it, and default discovery scans it.
const packsDir = "packs"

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
// supplied the result is sourceDefault with an empty path: choosing a default is
// deferred to discoverDefaultPack, run lazily only when a command actually needs
// the pack (so `memkit version` does no filesystem discovery).
func resolvePack(c candidates) resolvedLocation {
	v, src := c.pick()
	if src == sourceDefault {
		return resolvedLocation{source: sourceDefault}
	}
	if isBareName(v) {
		return resolvedLocation{path: filepath.Join(packsDir, v), source: src}
	}
	return resolvedLocation{path: filepath.Clean(v), source: src}
}

// packDir returns the directory of the active pack. When a tier supplied a pack
// it is used directly; otherwise discovery kicks in. Resolution is a binary
// concern (CR-010 / R-LEDGER-001) — core is handed the already-resolved location.
func (a *app) packDir() (string, error) {
	if a.cfg.pack.source != sourceDefault {
		return a.cfg.pack.path, nil
	}
	return discoverDefaultPack()
}

// discoverDefaultPack resolves a pack when no tier supplied one, by scanning
// ./packs for exactly one entry. It is deliberately structural: a hardcoded
// default name (e.g. "engineering") would embed a pack value in the binary,
// the very R-DECOUPLE violation this design exists to prevent.
func discoverDefaultPack() (string, error) {
	entries, err := os.ReadDir(packsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", errs.Newf(errs.NotFound,
				"no pack given and no ./%s directory; pass --pack or set %s", packsDir, envPack)
		}
		return "", errs.Wrapf(errs.Unexpected, err, "read ./%s", packsDir)
	}
	var packs []string
	for _, entry := range entries {
		if entry.IsDir() {
			packs = append(packs, entry.Name())
		}
	}
	switch len(packs) {
	case 0:
		return "", errs.Newf(errs.NotFound,
			"no pack found in ./%s; pass --pack or set %s", packsDir, envPack)
	case 1:
		return filepath.Join(packsDir, packs[0]), nil
	default:
		return "", errs.Newf(errs.Invalid,
			"multiple packs in ./%s (%s); select one with --pack or %s",
			packsDir, strings.Join(packs, ", "), envPack)
	}
}

// isBareName reports whether ref is a simple pack name (no path separators, and
// not a relative marker), as opposed to an explicit directory path.
func isBareName(ref string) bool {
	if ref == "" || ref == "." || ref == ".." {
		return false
	}
	return !strings.ContainsRune(ref, '/') && !strings.ContainsRune(ref, filepath.Separator)
}
