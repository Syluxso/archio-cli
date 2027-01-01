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

init writes .archio/project.yaml when that file is absent. On that first
write it looks for ARCHITECTURE.md, docs/ARCHITECTURE.md, GLOSSARY.md,
docs/GLOSSARY.md, AUDIT.md, and audit.md. A hit replaces that path and
prints found <key>: <path>. It copies the protocol examples into
.archio/examples. It writes the mapped pr file when that file is absent,
and it does not replace it. The default path is archio.pr.md. It does not
write the other protocol files. A second run keeps the existing yaml and
the files in .archio/examples, and copies only the missing examples.
init does not write through a symlink or outside the current directory.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		archio := filepath.Join(dir, ".archio")
		examples := filepath.Join(archio, "examples")
		if err := checkWrite(dir, examples); err != nil {
			return err
		}
		if err := os.MkdirAll(archio, 0o755); err != nil {
			return err
		}
		if _, err := copyTree(bundle.FS, "examples", dir, examples); err != nil {
			return err
		}
		yamlPath := filepath.Join(archio, "project.yaml")
		if _, err := os.Stat(yamlPath); err == nil {
			fmt.Fprintln(cmd.OutOrStdout(), ".archio/project.yaml already exists")
		} else if os.IsNotExist(err) {
			if err := checkWrite(dir, yamlPath); err != nil {
				return err
			}
			mapped := detect(dir, project.Default(), cmd)
			if err := os.WriteFile(yamlPath, []byte(project.Write(mapped)), 0o644); err != nil {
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

var detectCandidates = map[string][]string{
	"arch":     {"ARCHITECTURE.md", "docs/ARCHITECTURE.md"},
	"glossary": {"GLOSSARY.md", "docs/GLOSSARY.md"},
	"audit":    {"AUDIT.md", "audit.md"},
}

func detect(dir string, p project.Project, cmd *cobra.Command) project.Project {
	for i, file := range p.Files {
		for _, candidate := range detectCandidates[file.Key] {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(candidate))); err == nil {
				p.Files[i].Path = candidate
				fmt.Fprintf(cmd.OutOrStdout(), "found %s: %s\n", file.Key, candidate)
				break
			}
		}
	}
	return p
}
