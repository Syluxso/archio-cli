package cli

import (
	"fmt"
	"os"
	"path/filepath"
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

// sectionHeading returns the text of a "##" heading line: "##", a space or
// a tab, then the text. Spaces around the line and the text do not count.
// Health and audit both read section headings with it, so they find the
// same sections.
func sectionHeading(line string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "##")
	if !ok || rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
		return "", false
	}
	text := strings.TrimSpace(rest)
	return text, text != ""
}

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
					if file.Key == "tests" {
						lines = append(lines, fmt.Sprintf("drop %s from files: in project.yaml", file.Key))
					}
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
			found, order := headingList(string(body))
			missing := false
			claimed := map[string]struct{}{}
			for _, section := range want {
				have := project.Heading(p, file.Key, section)
				claimed[project.Norm(have)] = struct{}{}
				label := sectionLabel(file.Key, section, have)
				if project.Except(p, file.Key+":"+section) {
					lines = append(lines, "skipped section "+label)
					continue
				}
				if _, ok := found[project.Norm(have)]; !ok {
					lines = append(lines, "missing section "+label)
					failed = true
					missing = true
					continue
				}
				lines = append(lines, "section "+label+" ok")
			}
			if missing {
				var spare []string
				for _, heading := range order {
					if _, ok := claimed[project.Norm(heading)]; ok {
						continue
					}
					spare = append(spare, heading)
				}
				if len(spare) > 0 {
					lines = append(lines, fmt.Sprintf("add to project.yaml headings: - \"%s:%s=<one of these>\"", file.Key, firstMissing(want, p, file.Key, found)))
					lines = append(lines, "headings in "+file.Path+": "+strings.Join(spare, ", "))
				}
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
	found, _ := headingList(text)
	return found
}

func headingList(text string) (map[string]struct{}, []string) {
	found := map[string]struct{}{}
	var order []string
	for _, line := range strings.Split(text, "\n") {
		heading, ok := sectionHeading(line)
		if !ok {
			continue
		}
		order = append(order, heading)
		found[project.Norm(heading)] = struct{}{}
	}
	return found, order
}

func sectionLabel(key, want, have string) string {
	if project.Norm(want) == project.Norm(have) {
		return fmt.Sprintf("%s: %s", key, want)
	}
	return fmt.Sprintf("%s: %s (%s)", key, want, have)
}

func firstMissing(want []string, p project.Project, key string, found map[string]struct{}) string {
	for _, section := range want {
		have := project.Heading(p, key, section)
		if project.Except(p, key+":"+section) {
			continue
		}
		if _, ok := found[project.Norm(have)]; !ok {
			return section
		}
	}
	if len(want) > 0 {
		return want[0]
	}
	return "heading"
}
