package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/zephos-zero/go-boost/errs"
	"github.com/zephos-zero/go-boost/render"

	memkit "github.com/zephos-zero/memkit/core"
)

// loadPack resolves the active pack directory and loads it. The CLI resolves a
// location; core validates and models the contents — the binary never embeds a
// pack value (R-DECOUPLE).
func (a *app) loadPack() (*memkit.Pack, error) {
	dir, err := a.packDir()
	if err != nil {
		return nil, err
	}
	return memkit.LoadPack(os.DirFS(dir))
}

// newPackCmd builds the `pack` command group for inspecting the active pack.
func (a *app) newPackCmd() *cobra.Command {
	pack := &cobra.Command{
		Use:   "pack",
		Short: "Inspect the active pack",
	}
	pack.AddCommand(a.newPackLintCmd(), a.newPackShowCmd())
	return pack
}

// newPackLintCmd validates the pack and reports findings, exiting non-zero when
// any finding is an error.
func (a *app) newPackLintCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "lint",
		Short: "Validate the pack and report findings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			pack, err := a.loadPack()
			if err != nil {
				return err
			}
			report := pack.LintReport()
			if err := render.Write(cmd.OutOrStdout(), a.cfg.format, report); err != nil {
				return err
			}
			if report.HasErrors() {
				return errs.New(errs.FailedPrecondition, "pack lint found errors")
			}
			return nil
		},
	}
}

// newPackShowCmd shows one type's profile and its legal edges.
func (a *app) newPackShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <type>",
		Short: "Show a type's profile and legal edges",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pack, err := a.loadPack()
			if err != nil {
				return err
			}
			// ParseNodeType is the one door a raw type name passes through; an
			// unknown name is not_found → exit 1 (CR-005).
			nodeType, err := pack.ParseNodeType(args[0])
			if err != nil {
				return err
			}
			profile, err := pack.Profile(nodeType)
			if err != nil {
				return err
			}
			return render.Write(cmd.OutOrStdout(), a.cfg.format, profile)
		},
	}
}
