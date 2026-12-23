// archio is the command line for the archio protocol. It writes the
// project file, checks the protocol files, copies a language starter,
// and prints the rules for one topic.
package main

import (
	"os"

	"github.com/Syluxso/archio-cli/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
