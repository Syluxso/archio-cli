// Package cli wires the cobra commands.
package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// Version is the build shown by archio --version.
var Version = "0.1.0"

// silent is an exit that already printed its own lines. Execute does not
// add an "error:" prefix for it.
type silent int

func (silent) Error() string { return "" }

func exitSilent() error { return silent(1) }

var root = &cobra.Command{
	Use:           "archio",
	Short:         "Command line for the archio protocol",
	Version:       Version,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(initCmd, healthCmd, includeCmd, howtoCmd, draftCmd, composeCmd, auditCmd)
}

// Execute runs the root command. A command that already printed its result
// returns a silent error, and this prints nothing more. Any other error is
// printed on stderr as "error: ...".
func Execute() error {
	if err := root.Execute(); err != nil {
		var code silent
		if errors.As(err, &code) {
			return err
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		return err
	}
	return nil
}
