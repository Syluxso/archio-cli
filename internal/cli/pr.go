package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/bundle"
)

const pullRequestFile = "archio.pr.md"

// seedPullRequest writes archio.pr.md when it is absent. It does not replace
// a file that is already there. init and include both call it.
func seedPullRequest(cmd *cobra.Command, dir string) error {
	dest := filepath.Join(dir, pullRequestFile)
	if _, err := os.Stat(dest); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	data, err := fs.ReadFile(bundle.FS, "examples/archio.pr.example.md")
	if err != nil {
		return err
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", pullRequestFile)
	return nil
}
