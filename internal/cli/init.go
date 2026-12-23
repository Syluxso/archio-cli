package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/bundle"
	"github.com/Syluxso/archio-cli/internal/project"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create .archio and copy the protocol examples",
	Long: `Create .archio in the current directory.

init writes .archio/project.yaml when that file is absent. It copies the
protocol examples into .archio/examples. It writes archio.pr.md when that
file is absent, and it does not replace it. It does not write the other
protocol files into the project root. A second run keeps the existing
yaml and copies the examples again.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		archio := filepath.Join(dir, ".archio")
		if err := os.MkdirAll(archio, 0o755); err != nil {
			return err
		}
		examples := filepath.Join(archio, "examples")
		if err := os.RemoveAll(examples); err != nil {
			return err
		}
		if _, err := copyTree(bundle.FS, "examples", examples); err != nil {
			return err
		}
		yamlPath := filepath.Join(archio, "project.yaml")
		if _, err := os.Stat(yamlPath); err == nil {
			fmt.Fprintln(cmd.OutOrStdout(), ".archio/project.yaml already exists")
		} else if os.IsNotExist(err) {
			if err := os.WriteFile(yamlPath, []byte(project.Write(project.Default())), 0o644); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "wrote .archio/project.yaml")
		} else {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "wrote .archio/examples")
		return seedPullRequest(cmd, dir)
	},
}
