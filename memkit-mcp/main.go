// Command memkit-mcp will expose memkit's read surface and gated writes to an
// agent over the Model Context Protocol. At M0 it is a versioned skeleton that
// shares the same output writer as the other faces; its tool surface arrives in
// M8. Building it as its own module from day one lets it release independently.
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error: "+err.Error())
		os.Exit(1)
	}
}
