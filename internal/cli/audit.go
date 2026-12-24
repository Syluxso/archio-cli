package cli

import (
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/project"
)

// audit reads the protocol files and the current change. It prints the three
// lists named in archio.audit.md. A finding cites a rule or a checklist line
// that is already in those files.
var auditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Print compliance, slop, and questions for the current change",
	Long: `Read the protocol files and the current change, then print three lists.

Compliance names a numbered rule the change makes false, or an allowed-use
row it breaks. Slop names a checklist line from archio.audit.md when the
change adds a file the protocol does not ask for. Questions names a new
heading that archio.glossary.md does not define, when the audit file asks
that question.

The command reads the diff when this directory is a git repository. Otherwise
it reads the tree. It does not edit files and it does not read tickets.
Exit 0 prints ok. Exit 1 means a list is not empty.`,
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
		proj := project.Read(string(data))
		archPath := filePath(proj, "arch", "archio.arch.md")
		auditPath := filePath(proj, "audit", "archio.audit.md")
		glossaryPath := filePath(proj, "glossary", "archio.glossary.md")
		archText, err := readOptional(filepath.Join(dir, archPath))
		if err != nil {
			return err
		}
		auditText, err := readOptional(filepath.Join(dir, auditPath))
		if err != nil {
			return err
		}
		var compliance, slop, questions []string
		if archText == "" {
			compliance = append(compliance, "missing file arch: "+archPath)
		}
		if auditText == "" {
			compliance = append(compliance, "missing file audit: "+auditPath)
		}
		changed, usedGit, err := changeFiles(dir)
		if err != nil {
			return err
		}
		if archText != "" {
			compliance = append(compliance, checkNumberedRules(dir, archText, changed, usedGit)...)
			if auditMentions(auditText, "Compliance", "allowed") {
				compliance = append(compliance, checkAllowedUse(dir, archText, changed)...)
			}
		}
		if usedGit && auditText != "" && auditMentions(auditText, "Questions", "glossary") {
			glossary, err := readOptional(filepath.Join(dir, glossaryPath))
			if err != nil {
				return err
			}
			questions = append(questions, checkNewTerms(dir, glossary, glossaryPath, changed)...)
		}
		if usedGit && auditText != "" && auditMentions(auditText, "Slop", "file") {
			slop = append(slop, checkUnaskedFiles(archText, auditText, changed)...)
		}
		return printAudit(out, compliance, slop, questions)
	},
}

type numberedRule struct {
	Number int
	Text   string
}

func checkNumberedRules(dir, arch string, changed []string, usedGit bool) []string {
	rules := parseInvariants(arch)
	var problems []string
	for _, rule := range rules {
		if path, ok := mainPackageRule(rule.Text); ok {
			for _, rel := range goFilesIn(dir, changed, usedGit) {
				name, err := goPackageName(filepath.Join(dir, filepath.FromSlash(rel)))
				if err != nil || name != "main" {
					continue
				}
				if rel == path || strings.HasPrefix(rel, strings.TrimSuffix(path, "/")+"/") {
					continue
				}
				problems = append(problems, fmt.Sprintf("%d. %s %s is package main.", rule.Number, rule.Text, rel))
			}
		}
		if module, ok := goModRule(rule.Text); ok {
			if !fileInChange("go.mod", changed, usedGit) {
				continue
			}
			body, err := os.ReadFile(filepath.Join(dir, "go.mod"))
			if err != nil {
				continue
			}
			for _, got := range parseDirectRequires(string(body)) {
				if got != module {
					problems = append(problems, fmt.Sprintf("%d. %s go.mod requires %s.", rule.Number, rule.Text, got))
				}
			}
		}
	}
	return problems
}

func checkAllowedUse(dir, arch string, changed []string) []string {
	table := parseAllowedUse(arch)
	if len(table) == 0 {
		return nil
	}
	var problems []string
	for _, rel := range changed {
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			continue
		}
		mod := moduleForPath(rel, table)
		if mod == "" {
			continue
		}
		imports, err := goImports(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		for _, imp := range imports {
			if isStdlib(imp) || importAllowed(imp, table[mod]) {
				continue
			}
			list := "nothing in this module"
			if len(table[mod]) > 0 {
				list = strings.Join(table[mod], ", ")
			}
			problems = append(problems, fmt.Sprintf("Allowed dependencies. %s imports %s. %s may use: %s.", rel, imp, mod, list))
		}
	}
	return problems
}

func checkNewTerms(dir, glossary, glossaryPath string, changed []string) []string {
	if glossary == "" {
		return nil
	}
	known := headingSet(glossary)
	var problems []string
	seen := map[string]struct{}{}
	for _, rel := range changed {
		base := filepath.Base(rel)
		if rel == glossaryPath || base == "archio.audit.md" || !strings.HasPrefix(base, "archio.") || !strings.HasSuffix(base, ".md") {
			continue
		}
		var headings []string
		headings = addedHeadings(dir, rel)
		for _, heading := range headings {
			if _, ok := known[project.Norm(heading)]; ok {
				continue
			}
			if _, ok := seen[heading]; ok {
				continue
			}
			seen[heading] = struct{}{}
			problems = append(problems, fmt.Sprintf("%s is not in %s.", heading, glossaryPath))
		}
	}
	return problems
}

// checkUnaskedFiles reports a new file when no protocol sentence names it.
// A file under .archio, a protocol file, and a Go file next to a module in
// the allowed-use table are asked for.
func checkUnaskedFiles(arch, audit string, changed []string) []string {
	blob := arch + "\n" + audit
	var problems []string
	for _, rel := range changed {
		if rel == "" || strings.HasPrefix(rel, ".archio/") || strings.HasPrefix(rel, ".git/") {
			continue
		}
		if strings.HasSuffix(rel, ".md") || strings.HasSuffix(rel, ".go") || rel == "go.mod" || rel == "go.sum" {
			continue
		}
		base := filepath.Base(rel)
		if strings.Contains(blob, base) || strings.Contains(blob, rel) {
			continue
		}
		problems = append(problems, "Slop. "+rel+" is not named in the protocol files.")
	}
	return problems
}

func printAudit(out io.Writer, compliance, slop, questions []string) error {
	fmt.Fprintln(out, "## Compliance")
	for _, line := range compliance {
		fmt.Fprintln(out, "- "+line)
	}
	fmt.Fprintln(out, "## Slop")
	for _, line := range slop {
		fmt.Fprintln(out, "- "+line)
	}
	fmt.Fprintln(out, "## Questions")
	for _, line := range questions {
		fmt.Fprintln(out, "- "+line)
	}
	if len(compliance)+len(slop)+len(questions) == 0 {
		fmt.Fprintln(out, "ok")
		return nil
	}
	return exitSilent()
}

func parseInvariants(arch string) []numberedRule {
	var rules []numberedRule
	in := false
	for _, raw := range strings.Split(arch, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") {
			in = project.Norm(strings.TrimPrefix(line, "## ")) == project.Norm("Invariants")
			continue
		}
		if !in {
			continue
		}
		number, text, ok := strings.Cut(line, ". ")
		n, err := strconv.Atoi(number)
		if !ok || err != nil || text == "" {
			continue
		}
		rules = append(rules, numberedRule{Number: n, Text: strings.TrimSpace(text)})
	}
	return rules
}

var mainRuleRE = regexp.MustCompile("(?i)only\\s+`main`\\s+package is\\s+`([^`]+)`")
var goModRuleRE = regexp.MustCompile("(?i)`go\\.mod` require block lists only `([^`]+)`")

func mainPackageRule(text string) (string, bool) {
	match := mainRuleRE.FindStringSubmatch(text)
	if match == nil {
		return "", false
	}
	return filepath.ToSlash(match[1]), true
}

func goModRule(text string) (string, bool) {
	match := goModRuleRE.FindStringSubmatch(text)
	if match == nil {
		return "", false
	}
	return match[1], true
}

func parseAllowedUse(arch string) map[string][]string {
	table := map[string][]string{}
	in := false
	for _, raw := range strings.Split(arch, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") {
			if in {
				break
			}
			in = project.Norm(strings.TrimPrefix(line, "## ")) == project.Norm("Allowed dependencies")
			continue
		}
		if !in || !strings.HasPrefix(line, "|") {
			continue
		}
		cells := splitRow(line)
		if len(cells) < 2 || cells[0] == "Module" || strings.Trim(cells[0], "- ") == "" {
			continue
		}
		var allowed []string
		if !strings.Contains(strings.ToLower(cells[1]), "nothing") {
			for _, part := range strings.Split(cells[1], ",") {
				part = strings.Trim(part, " `")
				if part != "" {
					allowed = append(allowed, part)
				}
			}
		}
		table[strings.Trim(cells[0], " `")] = allowed
	}
	return table
}

func splitRow(line string) []string {
	line = strings.Trim(line, "|")
	parts := strings.Split(line, "|")
	var cells []string
	for _, part := range parts {
		cells = append(cells, strings.TrimSpace(part))
	}
	return cells
}

func moduleForPath(rel string, table map[string][]string) string {
	rel = filepath.ToSlash(rel)
	best := ""
	for key := range table {
		if rel == key || strings.HasPrefix(rel, key+"/") {
			if len(key) > len(best) {
				best = key
			}
		}
	}
	return best
}

func importAllowed(imp string, allowed []string) bool {
	for _, item := range allowed {
		if imp == item || strings.HasSuffix(imp, "/"+item) || strings.HasSuffix(item, "/"+imp) {
			return true
		}
	}
	return false
}

func auditMentions(text, section, word string) bool {
	in := false
	want := project.Norm(section)
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") {
			in = project.Norm(strings.TrimPrefix(line, "## ")) == want
			continue
		}
		if in && strings.Contains(project.Norm(line), project.Norm(word)) {
			return true
		}
	}
	return false
}

func changeFiles(dir string) ([]string, bool, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return treeFiles(dir), false, nil
	}
	cmd := exec.Command("git", "status", "--porcelain", "-uall")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return treeFiles(dir), false, nil
	}
	var files []string
	for _, raw := range strings.Split(string(out), "\n") {
		if len(raw) < 4 {
			continue
		}
		path := strings.TrimSpace(raw[3:])
		if i := strings.LastIndex(path, " -> "); i >= 0 {
			path = strings.TrimSpace(path[i+4:])
		}
		path = strings.Trim(path, `"`)
		if path != "" {
			files = append(files, filepath.ToSlash(path))
		}
	}
	return files, true, nil
}

func treeFiles(dir string) []string {
	var files []string
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", ".archio", "vendor", "node_modules":
				if path != dir {
					return filepath.SkipDir
				}
			}
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files
}

func goFilesIn(dir string, changed []string, usedGit bool) []string {
	if !usedGit {
		var files []string
		for _, rel := range changed {
			if strings.HasSuffix(rel, ".go") {
				files = append(files, rel)
			}
		}
		return files
	}
	return goFilesAmong(changed)
}

func goFilesAmong(changed []string) []string {
	var files []string
	for _, rel := range changed {
		if strings.HasSuffix(rel, ".go") {
			files = append(files, rel)
		}
	}
	return files
}

func fileInChange(name string, changed []string, usedGit bool) bool {
	if !usedGit {
		return true
	}
	for _, rel := range changed {
		if rel == name {
			return true
		}
	}
	return false
}

func addedHeadings(dir, rel string) []string {
	cmd := exec.Command("git", "diff", "--unified=0", "--no-ext-diff", "HEAD", "--", rel)
	cmd.Dir = dir
	out, err := cmd.Output()
	text := string(out)
	if err != nil || strings.TrimSpace(text) == "" {
		body, readErr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if readErr != nil {
			return nil
		}
		text = string(body)
		var headings []string
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "## ") {
				headings = append(headings, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "## ")))
			}
		}
		return headings
	}
	var headings []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "+## ") {
			headings = append(headings, strings.TrimSpace(strings.TrimPrefix(line, "+## ")))
		}
	}
	return headings
}

func headingSet(text string) map[string]struct{} {
	found := map[string]struct{}{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## ") {
			found[project.Norm(strings.TrimSpace(strings.TrimPrefix(line, "## ")))] = struct{}{}
		}
	}
	return found
}

func goPackageName(path string) (string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly)
	if err != nil {
		return "", err
	}
	return file.Name.Name, nil
}

func goImports(path string) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var imports []string
	for _, spec := range file.Imports {
		value, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		imports = append(imports, value)
	}
	return imports, nil
}

func parseDirectRequires(text string) []string {
	return directRequires(text)
}

func directRequires(text string) []string {
	var got []string
	inBlock := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "require (":
			inBlock = true
		case inBlock && line == ")":
			inBlock = false
		case strings.HasPrefix(line, "require ") && !inBlock:
			fields := strings.Fields(line)
			if len(fields) >= 2 && !strings.Contains(line, "indirect") {
				got = append(got, fields[1])
			}
		case inBlock && line != "" && !strings.HasPrefix(line, "//") && !strings.Contains(line, "indirect"):
			fields := strings.Fields(line)
			if len(fields) > 0 {
				got = append(got, fields[0])
			}
		}
	}
	return got
}

func isStdlib(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

func readOptional(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(data), nil
}
