// Command memkit-web will serve the human-facing editor and instance API for a
// memkit store. At M0 it is a versioned skeleton that shares the same output
// writer as the other faces; the server and SPA arrive in M9. Building it as
// its own module from day one lets it release independently.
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
