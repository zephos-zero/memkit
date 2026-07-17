package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/zephos-zero/go-boost/errs"

	memkit "github.com/zephos-zero/memkit/core"
)

// configFile is the name of the workspace config an `init` writes.
const configFile = "memkit.yaml"

// newInitCmd scaffolds a memkit workspace: a config file plus a copy of the
// resolved pack. Deliberately minimal this milestone — no store, no pack pin,
// no docs (the store↔pack pin lands in M2).
func (a *app) newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init <dir>",
		Short: "Initialize a memkit workspace (config + a copy of the resolved pack)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runInit(cmd, args[0])
		},
	}
}

func (a *app) runInit(cmd *cobra.Command, dir string) error {
	srcDir, err := a.packDir()
	if err != nil {
		return err
	}
	packName := filepath.Base(srcDir)

	// Never scaffold a broken pack: prove it loads before copying it.
	if _, err := memkit.LoadPack(os.DirFS(srcDir)); err != nil {
		return errs.Wrapf(errs.Invalid, err, "pack %q", packName)
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return errs.Wrapf(errs.Unexpected, err, "create %s", dir)
	}

	packDest := filepath.Join(dir, packsDir, packName)
	// os.CopyFS (Go 1.23+) copies the resolved pack tree; no hand-rolled walk.
	if err := os.CopyFS(packDest, os.DirFS(srcDir)); err != nil {
		return errs.Wrapf(errs.Unexpected, err, "copy pack to %s", packDest)
	}

	config := fmt.Sprintf("# memkit workspace configuration.\npack: %s\n", packName)
	if err := os.WriteFile(filepath.Join(dir, configFile), []byte(config), 0o600); err != nil {
		return errs.Wrapf(errs.Unexpected, err, "write %s", configFile)
	}

	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "initialized: %s, %s\n",
		configFile, filepath.Join(packsDir, packName)); err != nil {
		return errs.Wrap(errs.Unexpected, err, "write init summary")
	}
	return nil
}
