package main

import (
	"github.com/spf13/cobra"

	"github.com/zephos-zero/go-boost/buildinfo"
	"github.com/zephos-zero/go-boost/render"
)

// version is the CLI build version, overridable at build time with
// -ldflags "-X main.version=<v>".
var version = "0.0.1"

// newVersionCmd prints this binary's identity and version, honoring -o.
func (a *app) newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the memkit version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return render.Write(cmd.OutOrStdout(), a.cfg.format,
				buildinfo.Info{Name: "memkit", Version: version})
		},
	}
}
