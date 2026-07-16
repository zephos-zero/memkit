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

// newVersionCmd prints this binary's identity and version, honoring -o.
func (a *app) newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the memkit version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return render.Write(cmd.OutOrStdout(), a.cfg.format,
				buildinfo.Info{Name: "memkit", Version: buildinfo.Resolve(version)})
		},
	}
}
