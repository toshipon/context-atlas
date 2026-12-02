// Command atlas indexes a project and retrieves bounded, evidence-backed context from it.
package main

import (
	"os"

	"github.com/toshipon/context-atlas/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], cli.DefaultIO()))
}
