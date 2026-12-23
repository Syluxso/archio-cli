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
	"pr":    {"Branch", "What", "Diagram", "NOTES"},
}

var headingRE = regexp.MustCompile(`(?m)^##\s+(.+?)\s*$`)

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Check the protocol files named in .archio/project.yaml",
	Long: `Read .archio/project.yaml and check each listed file.

For arch, audit, pr, and a markdown tests file, health also checks the
required headings. Each check is one line: "file … ok", "section … ok",
or "skipped" when an exception silences it. A missing file or heading
is a "missing" line. When nothing is missing, the last line is "ok"
and the command exits 0. Otherwise it exits 1.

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
		var lines []string
		failed := false
		for _, file := range p.Files {
			if project.Except(p, file.Key) {
				lines = append(lines, fmt.Sprintf("skipped file %s: %s", file.Key, file.Path))
				continue
			}
			full := filepath.Join(dir, filepath.FromSlash(file.Path))
			body, err := os.ReadFile(full)
			if err != nil {
				if os.IsNotExist(err) {
					lines = append(lines, fmt.Sprintf("missing file %s: %s", file.Key, file.Path))
					failed = true
					continue
				}
				return err
			}
			lines = append(lines, fmt.Sprintf("file %s: %s ok", file.Key, file.Path))
			want, err := sectionsFor(dir, file.Key)
			if err != nil {
				return err
			}
			if file.Key == "tests" && !strings.HasSuffix(file.Path, ".md") {
				want = nil
			}
			if len(want) == 0 {
				continue
			}
			found := headings(string(body))
			for _, section := range want {
				if project.Except(p, file.Key+":"+section) {
					lines = append(lines, fmt.Sprintf("skipped section %s: %s", file.Key, section))
					continue
				}
				if _, ok := found[project.Norm(section)]; !ok {
					lines = append(lines, fmt.Sprintf("missing section %s: %s", file.Key, section))
					failed = true
					continue
				}
				lines = append(lines, fmt.Sprintf("section %s: %s ok", file.Key, section))
			}
		}
		for _, line := range lines {
			fmt.Fprintln(out, line)
		}
		if failed {
			return exitSilent()
		}
		fmt.Fprintln(out, "ok")
		return nil
	},
}

// sectionsFor uses .archio/pr.yaml or .archio/ticket.yaml when that file
// exists, so the headings follow the composed rules. Otherwise it uses
// the built-in list.
func sectionsFor(dir, key string) ([]string, error) {
	switch key {
	case "pr":
		data, err := os.ReadFile(filepath.Join(dir, ".archio", "pr.yaml"))
		if err == nil {
			return prSectionNames(readPR(string(data))), nil
		}
		if os.IsNotExist(err) {
			return sections["pr"], nil
		}
		return nil, err
	case "ticket":
		data, err := os.ReadFile(filepath.Join(dir, ".archio", "ticket.yaml"))
		if err == nil {
			return ticketSectionNames(readTicket(string(data))), nil
		}
		if os.IsNotExist(err) {
			return sections["ticket"], nil
		}
		return nil, err
	default:
		return sections[key], nil
	}
}

func headings(text string) map[string]struct{} {
	found := map[string]struct{}{}
	for _, match := range headingRE.FindAllStringSubmatch(text, -1) {
		found[project.Norm(match[1])] = struct{}{}
	}
	return found
}
