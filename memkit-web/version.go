package main

import (
	"github.com/spf13/cobra"

	"github.com/zephos-zero/go-boost/buildinfo"
	"github.com/zephos-zero/go-boost/render"
)

// version is set at release time via -ldflags "-X main.version=<v>". It is
// deliberately empty by default: a hardcoded fallback semver makes every
// `go install`-built binary claim a version it is not. buildinfo.Resolve falls
// back to the module version the toolchain stamps in, then to a devel sentinel.
var version string

// newRootCmd builds the memkit-web command tree. At M0 it carries only the
// version subcommand; the server and editor are added in M9.
func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "memkit-web",
		Short:         "memkit-web — the human (web) face of memkit",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newVersionCmd())
	return root
}

func newVersionCmd() *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the memkit-web version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f, err := render.ParseFormat(output)
			if err != nil {
				return err
			}
			return render.Write(cmd.OutOrStdout(), f,
				buildinfo.Info{Name: "memkit-web", Version: buildinfo.Resolve(version)})
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "text", "output format: text|json|yaml")
	return cmd
}
