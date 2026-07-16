// Command memkit is the memkit command-line interface: the primary face for
// creating, querying, and maintaining a typed, load-bearing knowledge store. It
// builds the same core stack the MCP and web faces use.
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		// CR-005: the process layer maps any error to exit status 1. os.Exit is
		// confined to main so the command tree's deferred cleanup still runs.
		fmt.Fprintln(os.Stderr, "error: "+err.Error())
		os.Exit(1)
	}
}
