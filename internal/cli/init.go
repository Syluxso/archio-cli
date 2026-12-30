package cli

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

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
copies the examples again.`,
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
			if found, ok := findName(dir, candidate); ok {
				p.Files[i].Path = found
				fmt.Fprintf(cmd.OutOrStdout(), "found %s: %s\n", file.Key, found)
				break
			}
		}
	}
	return p
}

// findName looks for a file that matches candidate without regard to case,
// so glossary.md matches GLOSSARY.md. It returns the name as it is on disk.
func findName(dir, candidate string) (string, bool) {
	folder, name := path.Split(candidate)
	entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(folder)))
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(entry.Name(), name) {
			return folder + entry.Name(), true
		}
	}
	return "", false
}
