package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/bundle"
	"github.com/Syluxso/archio-cli/internal/project"
)

// skipDirs are trees draft does not treat as this codebase.
var skipDirs = map[string]struct{}{
	".git":         {},
	".archio":      {},
	"vendor":       {},
	"node_modules": {},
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
		counts, err := codebase(dir)
		if err != nil {
			return err
		}
		if len(counts) == 0 {
			fmt.Fprintln(out, "no codebase to read")
			return nil
		}
		fmt.Fprintln(out, strings.TrimRight(draftBrief(dir, p, counts), "\n"))
		return nil
	},
}

// codebase counts source files by language name.
func codebase(dir string) (map[string]int, error) {
	counts := map[string]int{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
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
		lang, ok := languageOf(strings.ToLower(filepath.Ext(entry.Name())))
		if !ok {
			return nil
		}
		counts[lang]++
		return nil
	})
	return counts, err
}

func languageOf(ext string) (string, bool) {
	if _, ok := nodeExt[ext]; ok {
		return "Node", true
	}
	switch ext {
	case ".go":
		return "Go", true
	case ".py":
		return "Python", true
	case ".c", ".h":
		return "C", true
	case ".cc", ".cpp", ".hh", ".hpp":
		return "C++", true
	case ".cs":
		return "C#", true
	case ".java":
		return "Java", true
	case ".kt", ".kts":
		return "Kotlin", true
	case ".php":
		return "PHP", true
	case ".rb":
		return "Ruby", true
	case ".rs":
		return "Rust", true
	case ".scala":
		return "Scala", true
	case ".swift":
		return "Swift", true
	default:
		return "", false
	}
}

func mainLanguage(counts map[string]int) string {
	best := ""
	n := 0
	for name, count := range counts {
		if count > n || (count == n && (best == "" || name < best)) {
			best = name
			n = count
		}
	}
	return best
}

func packName(lang string) string {
	switch lang {
	case "Node":
		return "node"
	default:
		return strings.ToLower(lang)
	}
}

func draftBrief(dir string, p project.Project, counts map[string]int) string {
	var b strings.Builder
	b.WriteString("Build the archio files from this codebase.\n\n")
	b.WriteString("Read the tree. Skip .git, .archio, vendor, and node_modules.\n")
	b.WriteString("Read .archio/examples for the section shape only. Names in those examples are not this repository.\n\n")
	var missing, have []string
	for _, file := range p.Files {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file.Path))); err == nil {
			have = append(have, file.Path)
		} else {
			missing = append(missing, file.Path)
		}
	}
	if len(missing) > 0 {
		b.WriteString("Write these files:\n")
		for _, path := range missing {
			fmt.Fprintf(&b, "- %s\n", path)
		}
	}
	if len(have) > 0 {
		if len(missing) > 0 {
			b.WriteString("\n")
		}
		b.WriteString("Keep these files. Do not rename their headings. Add a project.yaml headings: line instead:\n")
		for _, path := range have {
			fmt.Fprintf(&b, "- %s\n", path)
		}
	}
	arch := filePath(p, "arch", "archio.arch.md")
	glossary := filePath(p, "glossary", "archio.glossary.md")
	audit := filePath(p, "audit", "archio.audit.md")
	fmt.Fprintf(&b, "\nList every source directory before you write a sentence. Zones is one row per directory. Fill May use from the import lines.\n")
	fmt.Fprintf(&b, "Write as many numbered rules as there are facts. Do not stop at a handful. A rule in %s names a file, a symbol, or a command you opened.\n", arch)
	fmt.Fprintf(&b, "%s lists the word in the code, then the class or table name. %s stays the review procedure.\n", glossary, audit)
	b.WriteString("Bird's-eye view and Entrance points name the same entrances.\n")
	b.WriteString("Do not copy an example sentence into the file.\n")
	lang := mainLanguage(counts)
	pack := packName(lang)
	if _, err := fs.Stat(bundle.FS, "packs/"+pack); err == nil {
		fmt.Fprintf(&b, "\nThe main language is %s.\nRun archio include %s.\n", lang, pack)
	} else {
		fmt.Fprintf(&b, "\nThe main language is %s. No pack exists for %s.\n", lang, lang)
	}
	b.WriteString("\nRun archio health. It checks the headings. You check that every directory has a row and that every rule names something you opened.\n")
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
