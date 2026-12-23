package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/project"
)

// skipDirs are trees draft does not treat as this codebase.
var skipDirs = map[string]struct{}{
	".git":         {},
	".archio":      {},
	"vendor":       {},
	"node_modules": {},
}

// sourceExt marks a file as code. Markdown, yaml, and config do not count.
var sourceExt = map[string]struct{}{
	".c": {}, ".cc": {}, ".cpp": {}, ".cs": {}, ".go": {}, ".h": {}, ".hh": {},
	".hpp": {}, ".java": {}, ".js": {}, ".jsx": {}, ".kt": {}, ".kts": {},
	".mjs": {}, ".cjs": {}, ".php": {}, ".py": {}, ".rb": {}, ".rs": {},
	".scala": {}, ".swift": {}, ".ts": {}, ".tsx": {},
}

var nodeExt = map[string]struct{}{
	".cjs": {}, ".js": {}, ".jsx": {}, ".mjs": {}, ".ts": {}, ".tsx": {},
}

var draftCmd = &cobra.Command{
	Use:   "draft",
	Short: "Print the brief that fills the archio files from this codebase",
	Long: `Print a brief for an agent that writes the archio files.

draft reads .archio/project.yaml and looks for source files in this
directory. It skips .git, .archio, vendor, and node_modules. It prints
the brief and stops. It does not write the protocol files and it does
not call a model.

When no source file exists, it prints "no codebase to read" and exits 0.
When .archio/project.yaml is missing, it prints "run archio init" and
exits 1.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		data, err := os.ReadFile(filepath.Join(dir, ".archio", "project.yaml"))
		if err != nil {
			if os.IsNotExist(err) {
				fmt.Fprintln(out, "missing .archio/project.yaml")
				fmt.Fprintln(out, "run archio init")
				return exitSilent()
			}
			return err
		}
		p := project.Read(string(data))
		node, found, err := codebase(dir)
		if err != nil {
			return err
		}
		if !found {
			fmt.Fprintln(out, "no codebase to read")
			return nil
		}
		fmt.Fprintln(out, strings.TrimRight(draftBrief(dir, p, node), "\n"))
		return nil
	},
}

// codebase reports whether dir holds source, and whether any of it is Node.
func codebase(dir string) (node bool, found bool, err error) {
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != dir {
				if _, skip := skipDirs[entry.Name()]; skip {
					return filepath.SkipDir
				}
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if _, ok := sourceExt[ext]; !ok {
			return nil
		}
		found = true
		if _, ok := nodeExt[ext]; ok {
			node = true
		}
		return nil
	})
	return node, found, err
}

func draftBrief(dir string, p project.Project, node bool) string {
	var b strings.Builder
	b.WriteString("Build the archio files from this codebase.\n\n")
	b.WriteString("Read the tree. Skip .git, .archio, vendor, and node_modules.\n")
	b.WriteString("Read .archio/examples for the section shape only. Names in those examples are not this repository.\n\n")
	b.WriteString("Write these files:\n")
	for _, file := range p.Files {
		fmt.Fprintf(&b, "- %s\n", file.Path)
	}
	arch := filePath(p, "arch", "archio.arch.md")
	glossary := filePath(p, "glossary", "archio.glossary.md")
	audit := filePath(p, "audit", "archio.audit.md")
	fmt.Fprintf(&b, "\nTake module names, entrances, and rules from this code. A rule in %s has to be something archio health or a test can check.\n", arch)
	fmt.Fprintf(&b, "%s lists only terms this code uses. %s stays the review procedure.\n", glossary, audit)
	var have []string
	for _, file := range p.Files {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file.Path))); err == nil {
			have = append(have, file.Path)
		}
	}
	if len(have) > 0 {
		fmt.Fprintf(&b, "\nThese files already exist: %s. Read them and change only what the code contradicts.\n", strings.Join(have, ", "))
	}
	if node {
		b.WriteString("\nRun archio include node.\n")
	}
	b.WriteString("\nRun archio health. Edit the files until it prints ok.\n")
	return b.String()
}

func filePath(p project.Project, key, fallback string) string {
	for _, file := range p.Files {
		if file.Key == key && file.Path != "" {
			return file.Path
		}
	}
	return fallback
}
