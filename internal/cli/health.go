package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/project"
)

// sections are the headings health requires. glossary has none. A tests
// path that does not end in .md is checked only as a file.
var sections = map[string][]string{
	"arch": {
		"Bird's-eye view",
		"Runtime shape",
		"Module map",
		"Invariants",
		"Allowed dependencies",
		"Where a new thing goes",
		"Entrance points",
	},
	"audit": {"Compliance", "Slop", "Questions", "Report"},
	"tests": {"What to check", "How to keep it in sync"},
}

var headingRE = regexp.MustCompile(`(?m)^##\s+(.+?)\s*$`)

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Check the protocol files named in .archio/project.yaml",
	Long: `Read .archio/project.yaml and check each listed file.

For arch, audit, and a markdown tests file, health also checks the
required headings. It prints "ok" when nothing is missing. A missing
file or heading is one line on stdout, and the command exits 1.

An exception in the yaml silences one finding. The value is a file key,
or key:Section:

	exceptions:
	  - tests
	  - "arch:Runtime shape"`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		yamlPath := filepath.Join(dir, ".archio", "project.yaml")
		data, err := os.ReadFile(yamlPath)
		if err != nil {
			if os.IsNotExist(err) {
				fmt.Fprintln(out, "missing .archio/project.yaml")
				fmt.Fprintln(out, "run archio init")
				return exitSilent()
			}
			return err
		}
		p := project.Read(string(data))
		var findings []string
		for _, file := range p.Files {
			if project.Except(p, file.Key) {
				continue
			}
			full := filepath.Join(dir, filepath.FromSlash(file.Path))
			body, err := os.ReadFile(full)
			if err != nil {
				if os.IsNotExist(err) {
					findings = append(findings, fmt.Sprintf("missing file %s: %s", file.Key, file.Path))
					continue
				}
				return err
			}
			want := sections[file.Key]
			if file.Key == "tests" && !strings.HasSuffix(file.Path, ".md") {
				want = nil
			}
			if len(want) == 0 {
				continue
			}
			found := headings(string(body))
			for _, section := range want {
				if project.Except(p, file.Key+":"+section) {
					continue
				}
				if _, ok := found[project.Norm(section)]; !ok {
					findings = append(findings, fmt.Sprintf("missing section %s: %s", file.Key, section))
				}
			}
		}
		if len(findings) == 0 {
			fmt.Fprintln(out, "ok")
			return nil
		}
		for _, line := range findings {
			fmt.Fprintln(out, line)
		}
		return exitSilent()
	},
}

func headings(text string) map[string]struct{} {
	found := map[string]struct{}{}
	for _, match := range headingRE.FindAllStringSubmatch(text, -1) {
		found[project.Norm(match[1])] = struct{}{}
	}
	return found
}
