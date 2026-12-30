package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/bundle"
	"github.com/Syluxso/archio-cli/internal/project"
)

const pullRequestFile = "archio.pr.md"

// seedPullRequest writes the mapped pr file when it is absent. It does not
// replace a file that is already there. It refuses a write outside dir or
// through a symlink. init and include both call it.
func seedPullRequest(cmd *cobra.Command, dir string) error {
	path := mappedPath(dir, "pr", pullRequestFile)
	dest := filepath.Join(dir, filepath.FromSlash(path))
	if _, err := os.Stat(dest); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	dest, err := writePath(dir, path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	data, err := fs.ReadFile(bundle.FS, "examples/archio.pr.example.md")
	if err != nil {
		return err
	}
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", path)
	return nil
}

// mappedPath returns the path .archio/project.yaml maps for key, or
// fallback when the yaml or the key is missing.
func mappedPath(dir, key, fallback string) string {
	data, err := os.ReadFile(filepath.Join(dir, ".archio", "project.yaml"))
	if err != nil {
		return fallback
	}
	return filePath(project.Read(string(data)), key, fallback)
}
