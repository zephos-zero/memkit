package main

import (
	"github.com/spf13/cobra"

	"github.com/zephos-zero/go-boost/buildinfo"
	"github.com/zephos-zero/go-boost/render"
)

// version is the binary's build version, overridable via -ldflags "-X main.version=<v>".
var version = "0.0.1"

// newRootCmd builds the memkit-mcp command tree. At M0 it carries only the
// version subcommand; the MCP tool surface is added in M8.
func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "memkit-mcp",
		Short:         "memkit-mcp — the agent (MCP) face of memkit",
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
		Short: "Print the memkit-mcp version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f, err := render.ParseFormat(output)
			if err != nil {
				return err
			}
			return render.Write(cmd.OutOrStdout(), f,
				buildinfo.Info{Name: "memkit-mcp", Version: version})
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "text", "output format: text|json|yaml")
	return cmd
}
