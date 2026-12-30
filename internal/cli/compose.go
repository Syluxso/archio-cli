package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/project"
)

var composeCmd = &cobra.Command{
	Use:   "compose",
	Short: "Ask for pr or ticket rules and render the protocol files",
	Long: `Ask questions and write .archio/pr.yaml or .archio/ticket.yaml.

The yaml is the source of truth. compose render writes the mapped pr or
ticket file from it. Types, sections, and movement rules are whatever
the user supplies. There is no fixed list.

Flags skip the questions. With no flags, compose reads the answers from stdin.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var composePRCmd = &cobra.Command{
	Use:   "pr",
	Short: "Write .archio/pr.yaml from questions or flags",
	Long: `Write .archio/pr.yaml.

Questions, in order: branch from, merge into, branch pattern, types,
sections, constraints. Each question shows its default in brackets.
Press enter to keep that default, or type a replacement. The types
question is skipped when the pattern has no {type}. Types, sections,
and constraints are comma-separated. The constraints default is none.

Flags: --from, --into, --pattern, --type, --section, --constraint.
Repeat --type, --section, and --constraint for more than one value.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		doc, err := prDocFrom(cmd)
		if err != nil {
			return err
		}
		return writeCompose(cmd, ".archio/pr.yaml", writePR(doc))
	},
}

var composeTicketCmd = &cobra.Command{
	Use:   "ticket",
	Short: "Write .archio/ticket.yaml from questions or flags",
	Long: `Write .archio/ticket.yaml.

The question asks for movement rules, one per line, and stops on an empty
line. Press enter on the first line to keep the default rules. A typed
line replaces the defaults. A constraint question follows. The constraints
default is none.

Flags: --movement and --constraint. Repeat each for more than one value.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		doc, err := ticketDocFrom(cmd)
		if err != nil {
			return err
		}
		return writeCompose(cmd, ".archio/ticket.yaml", writeTicket(doc))
	},
}

var composeRenderCmd = &cobra.Command{
	Use:   "render [pr|ticket]",
	Short: "Write archio.pr.md and archio.ticket.md from the yaml",
	Long: `Write the protocol markdown from the yaml under .archio/.

With no argument, render writes every file whose yaml exists. pr writes
the mapped pr file from .archio/pr.yaml. ticket writes the mapped ticket
file from .archio/ticket.yaml. The default paths are archio.pr.md and
archio.ticket.md. When .archio/project.yaml exists and does not map the
file, render adds the default path under files: and keeps every other
line. Render does not write through a symlink or outside the current
directory.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		which := ""
		if len(args) == 1 {
			which = args[0]
			if which != "pr" && which != "ticket" {
				fmt.Fprintln(cmd.ErrOrStderr(), "render pr or render ticket")
				return exitSilent()
			}
		}
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		wrote := 0
		if which == "" || which == "pr" {
			n, err := renderPR(cmd, dir, which == "pr")
			if err != nil {
				return err
			}
			wrote += n
		}
		if which == "" || which == "ticket" {
			n, err := renderTicket(cmd, dir, which == "ticket")
			if err != nil {
				return err
			}
			wrote += n
		}
		if wrote == 0 {
			if which == "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "missing .archio/pr.yaml")
				fmt.Fprintln(cmd.ErrOrStderr(), "missing .archio/ticket.yaml")
			}
			return exitSilent()
		}
		return nil
	},
}

func init() {
	composePRCmd.Flags().String("from", "", "branch the work starts from")
	composePRCmd.Flags().String("into", "", "branch the work merges into")
	composePRCmd.Flags().String("pattern", "", "branch pattern")
	composePRCmd.Flags().StringArray("type", nil, "branch type (repeatable)")
	composePRCmd.Flags().StringArray("section", nil, "pull request section (repeatable)")
	composePRCmd.Flags().StringArray("constraint", nil, "extra constraint (repeatable)")
	composeTicketCmd.Flags().StringArray("movement", nil, "movement rule (repeatable)")
	composeTicketCmd.Flags().StringArray("constraint", nil, "extra constraint (repeatable)")
	composeCmd.AddCommand(composePRCmd, composeTicketCmd, composeRenderCmd)
}

// defaultPR is what compose pr uses when the answer is an empty line.
var defaultPR = prDoc{
	From:     "main",
	Into:     "main",
	Pattern:  "{type}/{ticket-id}-{slug}",
	Types:    []string{"feat", "fix", "chore"},
	Sections: []string{"What", "Diagram", "NOTES"},
}

// defaultMovements is what compose ticket uses when the first line is empty.
var defaultMovements = []string{"Backlog -> Build", "Build -> Done"}

type prDoc struct {
	From, Into, Pattern string
	Types               []string
	Sections            []string
	Constraints         []string
}

type ticketDoc struct {
	Movements   []string
	Constraints []string
}

func prDocFrom(cmd *cobra.Command) (prDoc, error) {
	if cmd.Flags().Changed("from") || cmd.Flags().Changed("into") || cmd.Flags().Changed("pattern") || cmd.Flags().Changed("type") || cmd.Flags().Changed("section") || cmd.Flags().Changed("constraint") {
		from, _ := cmd.Flags().GetString("from")
		into, _ := cmd.Flags().GetString("into")
		pattern, _ := cmd.Flags().GetString("pattern")
		types, _ := cmd.Flags().GetStringArray("type")
		sections, _ := cmd.Flags().GetStringArray("section")
		constraints, _ := cmd.Flags().GetStringArray("constraint")
		doc := prDoc{From: strings.TrimSpace(from), Into: strings.TrimSpace(into), Pattern: strings.TrimSpace(pattern), Types: cleanList(types), Sections: cleanList(sections), Constraints: cleanList(constraints)}
		if doc.From == "" || doc.Into == "" || doc.Pattern == "" {
			fmt.Fprintln(cmd.ErrOrStderr(), "from, into, and pattern are required")
			return prDoc{}, exitSilent()
		}
		return doc, nil
	}
	in := bufio.NewScanner(cmd.InOrStdin())
	ask := func(label string) (string, error) {
		fmt.Fprintln(cmd.ErrOrStderr(), label)
		if !in.Scan() {
			if err := in.Err(); err != nil {
				return "", err
			}
			return "", io.EOF
		}
		return strings.TrimSpace(in.Text()), nil
	}
	from, err := ask(fmt.Sprintf("Branch from [%s]:", defaultPR.From))
	if err != nil {
		return prDoc{}, err
	}
	into, err := ask(fmt.Sprintf("Merge into [%s]:", defaultPR.Into))
	if err != nil {
		return prDoc{}, err
	}
	pattern, err := ask(fmt.Sprintf("Branch pattern [%s]:", defaultPR.Pattern))
	if err != nil {
		return prDoc{}, err
	}
	pattern = answerOr(pattern, defaultPR.Pattern)
	types := ""
	if strings.Contains(pattern, "{type}") {
		types, err = ask(fmt.Sprintf("Types, comma-separated [%s]:", strings.Join(defaultPR.Types, ", ")))
		if err != nil {
			return prDoc{}, err
		}
	}
	sections, err := ask(fmt.Sprintf("Sections, comma-separated [%s]:", strings.Join(defaultPR.Sections, ", ")))
	if err != nil {
		return prDoc{}, err
	}
	constraints, err := ask("Constraints, comma-separated [none]:")
	if err != nil {
		return prDoc{}, err
	}
	doc := prDoc{
		From:        answerOr(from, defaultPR.From),
		Into:        answerOr(into, defaultPR.Into),
		Pattern:     pattern,
		Types:       typesFor(pattern, types),
		Sections:    listOr(sections, defaultPR.Sections),
		Constraints: listOr(constraints, nil),
	}
	return doc, nil
}

func ticketDocFrom(cmd *cobra.Command) (ticketDoc, error) {
	if cmd.Flags().Changed("movement") || cmd.Flags().Changed("constraint") {
		movements, _ := cmd.Flags().GetStringArray("movement")
		constraints, _ := cmd.Flags().GetStringArray("constraint")
		doc := ticketDoc{Movements: cleanList(movements), Constraints: cleanList(constraints)}
		if len(doc.Movements) == 0 {
			fmt.Fprintln(cmd.ErrOrStderr(), "at least one movement rule is required")
			return ticketDoc{}, exitSilent()
		}
		return doc, nil
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Movement rule. Empty first line uses [%s]. A typed line replaces the defaults. Empty line ends:\n", strings.Join(defaultMovements, ", "))
	in := bufio.NewScanner(cmd.InOrStdin())
	var movements []string
	first := true
	for in.Scan() {
		line := strings.TrimSpace(in.Text())
		if line == "" {
			if first {
				movements = append([]string(nil), defaultMovements...)
			}
			break
		}
		first = false
		movements = append(movements, line)
	}
	if err := in.Err(); err != nil {
		return ticketDoc{}, err
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "Constraints, comma-separated [none]:")
	constraints := ""
	if in.Scan() {
		constraints = strings.TrimSpace(in.Text())
	} else if err := in.Err(); err != nil {
		return ticketDoc{}, err
	}
	doc := ticketDoc{Movements: movements, Constraints: listOr(constraints, nil)}
	if len(doc.Movements) == 0 {
		fmt.Fprintln(cmd.ErrOrStderr(), "at least one movement rule is required")
		return ticketDoc{}, exitSilent()
	}
	return doc, nil
}

func writeCompose(cmd *cobra.Command, rel, body string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	path, err := writePath(dir, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", rel)
	return nil
}

func renderPR(cmd *cobra.Command, dir string, required bool) (int, error) {
	path := filepath.Join(dir, ".archio", "pr.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if required {
				fmt.Fprintln(cmd.ErrOrStderr(), "missing .archio/pr.yaml")
			}
			return 0, nil
		}
		return 0, err
	}
	doc := readPR(string(data))
	return writeRendered(cmd, dir, "pr", pullRequestFile, renderPRMarkdown(doc))
}

func renderTicket(cmd *cobra.Command, dir string, required bool) (int, error) {
	path := filepath.Join(dir, ".archio", "ticket.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if required {
				fmt.Fprintln(cmd.ErrOrStderr(), "missing .archio/ticket.yaml")
			}
			return 0, nil
		}
		return 0, err
	}
	doc := readTicket(string(data))
	return writeRendered(cmd, dir, "ticket", "archio.ticket.md", renderTicketMarkdown(doc))
}

// writeRendered writes body to the path .archio/project.yaml maps for key,
// or to fallback. When the key is missing there, it first adds that path
// to the yaml, so a refused yaml write leaves the file unwritten.
func writeRendered(cmd *cobra.Command, dir, key, fallback, body string) (int, error) {
	rel := mappedPath(dir, key, fallback)
	path, err := writePath(dir, rel)
	if err != nil {
		return 0, err
	}
	if err := ensureProjectFile(dir, key, rel); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return 0, err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", rel)
	return 1, nil
}

func ensureProjectFile(dir, key, path string) error {
	yamlPath := filepath.Join(dir, ".archio", "project.yaml")
	data, err := os.ReadFile(yamlPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	text := string(data)
	for _, file := range project.Read(text).Files {
		if file.Key == key {
			return nil
		}
	}
	if err := checkWrite(dir, yamlPath); err != nil {
		return err
	}
	return os.WriteFile(yamlPath, []byte(addFileLine(text, key, path)), 0o644)
}

// addFileLine adds "key: path" as the last entry of the files: block, with
// the indent and line end of that block. Every other line stays as it is.
// A text with no files: line gets one at its end.
func addFileLine(text, key, path string) string {
	lines := strings.SplitAfter(text, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "files:" {
			continue
		}
		eol := "\n"
		if strings.HasSuffix(line, "\r\n") {
			eol = "\r\n"
		}
		indent, at := "  ", i+1
		for j := i + 1; j < len(lines); j++ {
			body := strings.TrimSpace(lines[j])
			if body == "" || strings.HasPrefix(body, "#") {
				continue
			}
			if lines[j][0] != ' ' && lines[j][0] != '\t' {
				break
			}
			indent = lines[j][:len(lines[j])-len(strings.TrimLeft(lines[j], " \t"))]
			at = j + 1
		}
		if !strings.HasSuffix(lines[at-1], "\n") {
			lines[at-1] += eol
		}
		entry := indent + key + ": " + path + eol
		return strings.Join(lines[:at], "") + entry + strings.Join(lines[at:], "")
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text + "files:\n  " + key + ": " + path + "\n"
}

func prSectionNames(doc prDoc) []string {
	names := []string{"Branch"}
	names = append(names, doc.Sections...)
	if len(doc.Constraints) > 0 {
		names = append(names, "Constraints")
	}
	return names
}

func ticketSectionNames(doc ticketDoc) []string {
	names := []string{"Movements"}
	if len(doc.Constraints) > 0 {
		names = append(names, "Constraints")
	}
	return names
}

func renderPRMarkdown(doc prDoc) string {
	var b strings.Builder
	b.WriteString("# archio.pr.md\n\n")
	b.WriteString("Generated from .archio/pr.yaml. Edit the yaml and run archio compose render.\n\n")
	b.WriteString("## Branch\n\n")
	fmt.Fprintf(&b, "From `%s` into `%s`.\n\n", doc.From, doc.Into)
	fmt.Fprintf(&b, "Pattern: `%s`\n", doc.Pattern)
	if len(doc.Types) > 0 {
		fmt.Fprintf(&b, "\nTypes: %s\n", strings.Join(doc.Types, ", "))
	}
	b.WriteString("\n")
	for _, section := range doc.Sections {
		fmt.Fprintf(&b, "## %s\n\nFill this section.\n\n", section)
	}
	if len(doc.Constraints) > 0 {
		b.WriteString("## Constraints\n\n")
		for _, item := range doc.Constraints {
			fmt.Fprintf(&b, "- %s\n", item)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func renderTicketMarkdown(doc ticketDoc) string {
	var b strings.Builder
	b.WriteString("# archio.ticket.md\n\n")
	b.WriteString("Generated from .archio/ticket.yaml. Edit the yaml and run archio compose render.\n\n")
	b.WriteString("## Movements\n\n")
	for _, item := range doc.Movements {
		fmt.Fprintf(&b, "- %s\n", item)
	}
	b.WriteString("\n")
	if len(doc.Constraints) > 0 {
		b.WriteString("## Constraints\n\n")
		for _, item := range doc.Constraints {
			fmt.Fprintf(&b, "- %s\n", item)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func typesFor(pattern, answer string) []string {
	if !strings.Contains(pattern, "{type}") {
		return nil
	}
	return listOr(answer, defaultPR.Types)
}

func answerOr(got, fallback string) string {
	if strings.TrimSpace(got) == "" {
		return fallback
	}
	return strings.TrimSpace(got)
}

func listOr(got string, fallback []string) []string {
	if strings.TrimSpace(got) == "" {
		if len(fallback) == 0 {
			return nil
		}
		out := make([]string, len(fallback))
		copy(out, fallback)
		return out
	}
	return splitComma(got)
}

func splitComma(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func cleanList(values []string) []string {
	var out []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}
