// Command flamconf is a multi-platform dotfile manager.
package main

import (
	"fmt"
	"os"

	"github.com/capitnflam/flamconf/internal/cli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if err := cli.NewRootCmd(version).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
