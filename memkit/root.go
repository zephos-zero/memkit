package main

import (
	"github.com/spf13/cobra"
)

// app holds the CLI's parsed persistent flags and the configuration resolved
// from them, shared with every subcommand.
type app struct {
	cfgFile string
	store   string
	pack    string
	output  string

	cfg resolvedConfig
}

// newRootCmd builds the memkit command tree. Its PersistentPreRunE resolves the
// store, pack, and output-format settings once, before any subcommand runs, so
// the store-arg nudge fires exactly once per invocation.
func newRootCmd() *cobra.Command {
	a := &app{}
	root := &cobra.Command{
		Use:   "memkit",
		Short: "memkit — a typed, load-bearing knowledge store",
		// Errors are reported once by main; cobra should neither reprint them
		// nor dump usage on an operational failure.
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := a.resolve(cmd)
			if err != nil {
				return err
			}
			a.cfg = cfg
			return nil
		},
	}

	f := root.PersistentFlags()
	f.StringVar(&a.cfgFile, "config", "", "config file (default: discover in XDG config dir)")
	f.StringVar(&a.store, "store", "", "path to the note store (default: XDG data dir)")
	f.StringVar(&a.pack, "pack", "", "pack name or directory")
	f.StringVarP(&a.output, "output", "o", "text", "output format: text|json|yaml")

	root.AddCommand(a.newVersionCmd(), a.newInitCmd(), a.newPackCmd())
	return root
}
