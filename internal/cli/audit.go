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
	"unicode"
	"unicode/utf8"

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
it reads the tree. --base <ref> also reads git diff <ref>...HEAD, for a
clean CI checkout. --branch <name> checks that name against .archio/pr.yaml.

The command does not edit files and it does not read tickets.
Exit 0 prints ok. Exit 1 means a list is not empty, or nothing was checked.`,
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
		var summary []string
		if archText == "" {
			compliance = append(compliance, "missing file arch: "+archPath)
		}
		if auditText == "" {
			compliance = append(compliance, "missing file audit: "+auditPath)
		}
		changed, added, usedGit, err := changeFiles(dir, auditBase)
		if err != nil {
			fmt.Fprintln(out, "unknown ref "+auditBase)
			return exitSilent()
		}
		invariants := project.Heading(proj, "arch", "Invariants")
		allowedHeading := project.Heading(proj, "arch", "Allowed dependencies")
		if enabled(proj, "rules") && archText != "" && (sectionPresent(archText, invariants) || len(parseInvariants(archText, invariants)) > 0) {
			problems, readN, checkN := checkNumberedRules(dir, archText, invariants, changed, usedGit)
			compliance = append(compliance, problems...)
			summary = append(summary, fmt.Sprintf("rules (%d of %d checkable)", checkN, readN))
		}
		if enabled(proj, "allowed") && archText != "" {
			table := parseAllowedUse(archText, allowedHeading, proj.ModuleRoot)
			if len(table) > 0 {
				compliance = append(compliance, checkAllowedUse(dir, table, changed)...)
				summary = append(summary, fmt.Sprintf("allowed (%d rows)", len(table)))
			}
		}
		if enabled(proj, "terms") && usedGit {
			glossary, err := readOptional(filepath.Join(dir, glossaryPath))
			if err != nil {
				return err
			}
			if glossary != "" {
				questions = append(questions, checkNewTerms(dir, proj, glossary, glossaryPath, changed)...)
				summary = append(summary, "terms")
			}
		}
		if enabled(proj, "files") && usedGit && auditText != "" {
			slop = append(slop, checkUnaskedFiles(archText, auditText, added)...)
			summary = append(summary, "files")
		}
		if prText, err := readOptional(filepath.Join(dir, ".archio", "pr.yaml")); err != nil {
			return err
		} else if prText != "" && usedGit {
			name := auditBranch
			if name == "" {
				name = currentBranch(dir)
			}
			if line := checkBranch(name, readPR(prText)); line != "" {
				compliance = append(compliance, line)
			}
			summary = append(summary, "branch")
		}
		return printAudit(out, summary, compliance, slop, questions)
	},
}

func init() {
	auditCmd.Flags().StringVar(&auditBase, "base", "", "git ref to diff against, as ref...HEAD")
	auditCmd.Flags().StringVar(&auditBranch, "branch", "", "branch name to check against .archio/pr.yaml")
}

var (
	auditBase   string
	auditBranch string
)

func enabled(p project.Project, name string) bool {
	if len(p.Checks) == 0 {
		return true
	}
	for _, item := range p.Checks {
		if project.Norm(item) == name {
			return true
		}
	}
	return false
}

type numberedRule struct {
	Number int
	Text   string
}

func checkNumberedRules(dir, arch, heading string, changed []string, usedGit bool) ([]string, int, int) {
	rules := parseInvariants(arch, heading)
	readN := len(rules)
	checkN := 0
	var problems []string
	for _, rule := range rules {
		if rule.Number == 0 {
			continue
		}
		matched := false
		if path, ok := mainPackageRule(rule.Text); ok {
			matched = true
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
			matched = true
			if !fileInChange("go.mod", changed, usedGit) {
				if matched {
					checkN++
				}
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
		if matched {
			checkN++
		}
	}
	return problems, readN, checkN
}

func checkAllowedUse(dir string, table map[string]useRow, changed []string) []string {
	if len(table) == 0 {
		return nil
	}
	resolver := &importResolver{dir: dir}
	var problems []string
	for _, rel := range changed {
		lang := sourceLang(rel)
		if lang == "" {
			continue
		}
		mod := moduleForPath(rel, table)
		if mod == "" {
			continue
		}
		var imports []string
		var err error
		full := filepath.Join(dir, filepath.FromSlash(rel))
		switch lang {
		case "go":
			imports, err = goImports(full)
		case "py":
			imports, err = pyImports(full, rel)
		case "php":
			imports, err = resolver.phpImports(full)
		case "ts":
			imports, err = resolver.tsImports(full, rel)
		}
		if err != nil {
			continue
		}
		row := table[mod]
		for _, imp := range imports {
			switch lang {
			case "py":
				owner := moduleForPath(imp, table)
				if owner == "" {
					continue
				}
				if denyMatch(imp, row.Deny) || denyMatch(owner, row.Deny) {
					problems = append(problems, fmt.Sprintf("Allowed dependencies. %s imports %s. %s must not use %s.", rel, imp, mod, imp))
					continue
				}
				if owner == mod || importAllowed(owner, row.Allow) || importAllowed(imp, row.Allow) {
					continue
				}
				problems = append(problems, fmt.Sprintf("Allowed dependencies. %s imports %s. %s may use: %s.", rel, imp, mod, allowList(row)))
			case "php", "ts":
				// The deny column also names packages and namespaces outside
				// the table, such as Illuminate\Support\Facades\DB or @angular/http.
				if denyMatch(imp, slashed(row.Deny)) {
					problems = append(problems, fmt.Sprintf("Allowed dependencies. %s imports %s. %s must not use %s.", rel, imp, mod, imp))
					continue
				}
				owner := moduleForPath(imp, table)
				if owner == "" || owner == mod || importAllowed(owner, row.Allow) || importAllowed(imp, row.Allow) {
					continue
				}
				problems = append(problems, fmt.Sprintf("Allowed dependencies. %s imports %s. %s may use: %s.", rel, imp, mod, allowList(row)))
			default:
				if denyMatch(imp, row.Deny) {
					problems = append(problems, fmt.Sprintf("Allowed dependencies. %s imports %s. Must not use %s.", rel, imp, imp))
					continue
				}
				if isStdlib(imp) || importAllowed(imp, row.Allow) {
					continue
				}
				problems = append(problems, fmt.Sprintf("Allowed dependencies. %s imports %s. %s may use: %s.", rel, imp, mod, allowList(row)))
			}
		}
	}
	return problems
}

// slashed writes a PHP namespace in a deny cell with / so it matches an import.
func slashed(list []string) []string {
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = strings.ReplaceAll(item, `\`, "/")
	}
	return out
}

func allowList(row useRow) string {
	if len(row.Allow) == 0 {
		return "nothing in this module"
	}
	return strings.Join(row.Allow, ", ")
}

func isPyTest(rel string) bool {
	base := filepath.Base(rel)
	return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")
}

func checkNewTerms(dir string, proj project.Project, glossary, glossaryPath string, changed []string) []string {
	if glossary == "" {
		return nil
	}
	known := knownTerms(glossary)
	skip := requiredHeadingNorms(proj)
	want := map[string]struct{}{project.Norm(filePath(proj, "arch", "archio.arch.md")): {}}
	for _, key := range proj.TermsFrom {
		if project.Norm(key) == "audit" || project.Norm(key) == "pr" {
			continue
		}
		want[project.Norm(filePath(proj, key, ""))] = struct{}{}
	}
	var problems []string
	seen := map[string]struct{}{}
	for _, rel := range changed {
		if !termSource(proj, rel, want) {
			continue
		}
		for _, heading := range addedHeadings(dir, rel, auditBase) {
			if _, ok := known[project.Norm(heading)]; ok {
				continue
			}
			if _, ok := skip[project.Norm(heading)]; ok {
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

func termSource(proj project.Project, rel string, want map[string]struct{}) bool {
	rel = filepath.ToSlash(rel)
	if rel == "" || strings.HasPrefix(rel, ".archio/") || strings.HasPrefix(rel, ".git/") {
		return false
	}
	if proj.Examples != "" && (rel == filepath.ToSlash(proj.Examples) || strings.HasPrefix(rel, filepath.ToSlash(proj.Examples)+"/")) {
		return false
	}
	base := filepath.Base(rel)
	if base == "archio.audit.md" || base == "archio.pr.md" || !strings.HasSuffix(base, ".md") {
		return false
	}
	_, ok := want[project.Norm(rel)]
	return ok
}

func requiredHeadingNorms(proj project.Project) map[string]struct{} {
	skip := map[string]struct{}{}
	for key, list := range sections {
		for _, heading := range list {
			skip[project.Norm(heading)] = struct{}{}
			skip[project.Norm(project.Heading(proj, key, heading))] = struct{}{}
		}
	}
	return skip
}

// checkUnaskedFiles reports a new file when no protocol sentence names it.
// A file under .archio, a protocol file, and a Go file next to a module in
// the allowed-use table are asked for.
func checkUnaskedFiles(arch, audit string, added []string) []string {
	blob := arch + "\n" + audit
	var problems []string
	for _, rel := range added {
		if rel == "" || strings.HasPrefix(rel, ".archio/") || strings.HasPrefix(rel, ".git/") {
			continue
		}
		if strings.HasSuffix(rel, ".md") || strings.HasSuffix(rel, ".go") || rel == "go.mod" || rel == "go.sum" {
			continue
		}
		if namedInText(blob, rel) {
			continue
		}
		name := rel
		if strings.ContainsFunc(rel, unicode.IsControl) {
			name = strconv.Quote(rel)
		}
		problems = append(problems, "Slop. "+name+" is not named in the protocol files.")
	}
	return problems
}

// namedInText reports whether text names rel: the whole path, a tail of it
// that starts at a slash (such as the base name), or a folder that holds it.
// A folder name ends in a slash, as in migrations/versions/. A name counts
// only as a whole word, so types.py does not name s.py.
func namedInText(text, rel string) bool {
	parts := strings.Split(rel, "/")
	for i := range parts {
		if wordInText(text, strings.Join(parts[i:], "/")) {
			return true
		}
	}
	for i := 0; i < len(parts)-1; i++ {
		for j := i + 1; j < len(parts); j++ {
			if wordInText(text, strings.Join(parts[i:j], "/")+"/") {
				return true
			}
		}
	}
	return false
}

// wordInText reports whether name occurs in text with no path character
// right before or after it. A leading ./ or /, and a full stop after the
// name, are allowed. An empty name is never in the text.
func wordInText(text, name string) bool {
	if name == "" {
		return false
	}
	for from := 0; from < len(text); {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(name)
		head := text[:start]
		if strings.HasSuffix(head, "./") {
			head = strings.TrimSuffix(head, "./")
		} else {
			head = strings.TrimSuffix(head, "/")
		}
		before, _ := utf8.DecodeLastRuneInString(head)
		after, _ := utf8.DecodeRuneInString(strings.TrimLeft(text[end:], "."))
		if !pathRune(before) && !pathRune(after) {
			return true
		}
		from = start + 1
	}
	return false
}

func pathRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' || r == '/'
}

func printAudit(out io.Writer, summary, compliance, slop, questions []string) error {
	fmt.Fprintln(out, "checks: "+strings.Join(summary, ", "))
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
	if len(summary) == 0 && len(compliance)+len(slop)+len(questions) == 0 {
		fmt.Fprintln(out, "nothing checked")
		return exitSilent()
	}
	if len(summary) == 0 {
		fmt.Fprintln(out, "nothing checked")
		return exitSilent()
	}
	if len(compliance)+len(slop)+len(questions) == 0 {
		fmt.Fprintln(out, "ok")
		return nil
	}
	return exitSilent()
}

func parseInvariants(arch, heading string) []numberedRule {
	var rules []numberedRule
	in := false
	want := project.Norm(heading)
	for _, raw := range strings.Split(arch, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") {
			in = project.Norm(strings.TrimPrefix(line, "## ")) == want
			continue
		}
		if !in {
			continue
		}
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			rules = append(rules, numberedRule{Text: strings.TrimSpace(line[2:])})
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

func sectionPresent(text, heading string) bool {
	want := project.Norm(heading)
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") && project.Norm(strings.TrimPrefix(line, "## ")) == want {
			return true
		}
	}
	return false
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

type useRow struct {
	Allow []string
	Deny  []string
}

func parseAllowedUse(arch, heading, moduleRoot string) map[string]useRow {
	type rawRow struct {
		name string
		may  string
		deny string
	}
	var raws []rawRow
	in := false
	want := project.Norm(heading)
	for _, raw := range strings.Split(arch, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") {
			if in {
				break
			}
			in = project.Norm(strings.TrimPrefix(line, "## ")) == want
			continue
		}
		if !in || !strings.HasPrefix(line, "|") {
			continue
		}
		cells := splitRow(line)
		if len(cells) < 2 || project.Norm(cells[0]) == "module" || strings.Trim(cells[0], "- ") == "" {
			continue
		}
		deny := ""
		if len(cells) >= 3 {
			deny = cells[2]
		}
		raws = append(raws, rawRow{name: strings.Trim(cells[0], " `"), may: cells[1], deny: deny})
	}
	keys := map[string]string{}
	for _, row := range raws {
		keys[project.Norm(row.name)] = moduleKey(row.name, moduleRoot)
	}
	table := map[string]useRow{}
	for _, row := range raws {
		key := moduleKey(row.name, moduleRoot)
		_, allow := cleanMayUse(row.may, keys, moduleRoot)
		table[key] = useRow{Allow: allow, Deny: cleanDeny(row.deny)}
	}
	return table
}

func moduleKey(name, moduleRoot string) string {
	name = strings.Trim(name, " `")
	if moduleRoot != "" && !strings.Contains(name, "/") {
		return filepath.ToSlash(filepath.Join(moduleRoot, name))
	}
	return filepath.ToSlash(name)
}

func stripNotes(cell string) string {
	var b strings.Builder
	depth := 0
	for _, r := range cell {
		switch r {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func cellWords(cell string) []string {
	var words []string
	for _, word := range strings.FieldsFunc(cell, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	}) {
		word = strings.Trim(word, ".,;:`")
		if word != "" {
			words = append(words, word)
		}
	}
	return words
}

func cleanMayUse(cell string, keys map[string]string, moduleRoot string) (bool, []string) {
	cleaned := stripNotes(cell)
	if strings.HasPrefix(strings.ToLower(cleaned), "nothing") {
		return true, nil
	}
	var allow []string
	seen := map[string]struct{}{}
	for _, word := range cellWords(cleaned) {
		if path, ok := keys[project.Norm(word)]; ok {
			if _, dup := seen[path]; dup {
				continue
			}
			seen[path] = struct{}{}
			allow = append(allow, path)
			continue
		}
		if strings.Contains(word, "/") || strings.Contains(word, ".") {
			path := moduleKey(word, "")
			if _, dup := seen[path]; dup {
				continue
			}
			seen[path] = struct{}{}
			allow = append(allow, path)
		}
	}
	return false, allow
}

func cleanDeny(cell string) []string {
	cleaned := stripNotes(cell)
	var deny []string
	for _, word := range cellWords(cleaned) {
		deny = append(deny, strings.Trim(word, " `"))
	}
	return deny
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

func moduleForPath(rel string, table map[string]useRow) string {
	rel = filepath.ToSlash(rel)
	best := ""
	for key := range table {
		if project.Norm(rel) == project.Norm(key) || strings.HasPrefix(project.Norm(rel), project.Norm(key)+"/") {
			if len(key) > len(best) {
				best = key
			}
		}
	}
	return best
}

func importAllowed(imp string, allowed []string) bool {
	for _, item := range allowed {
		if project.Norm(imp) == project.Norm(item) || strings.HasSuffix(project.Norm(imp), "/"+project.Norm(item)) || strings.HasSuffix(project.Norm(item), "/"+project.Norm(imp)) {
			return true
		}
		if strings.HasPrefix(project.Norm(imp), project.Norm(item)+"/") {
			return true
		}
	}
	return false
}

func denyMatch(imp string, deny []string) bool {
	for _, item := range deny {
		item = strings.Trim(item, " `")
		if item == "" {
			continue
		}
		if project.Norm(imp) == project.Norm(item) || strings.HasPrefix(imp, item+"/") || strings.HasPrefix(project.Norm(imp), project.Norm(item)+"/") {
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

// changeFiles returns every changed path, and the paths the change adds.
// Outside git it returns the tree and no added paths.
func changeFiles(dir, base string) ([]string, []string, bool, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if base != "" {
			return nil, nil, false, fmt.Errorf("unknown ref")
		}
		return treeFiles(dir), nil, false, nil
	}
	var files, added []string
	if base != "" {
		text, err := gitOutput(dir, "diff", "--name-status", "-z", base+"...HEAD")
		if err != nil {
			return nil, nil, true, err
		}
		files, added = diffNames(text)
	}
	text, err := gitOutput(dir, "status", "--porcelain", "-z", "-uall")
	if err != nil {
		if base != "" {
			return uniquePaths(files), uniquePaths(added), true, nil
		}
		return treeFiles(dir), nil, false, nil
	}
	// With -z each entry is "XY path". A rename or copy entry is followed
	// by its old path.
	entries := strings.Split(text, "\x00")
	for i := 0; i < len(entries); i++ {
		raw := entries[i]
		if len(raw) < 4 {
			continue
		}
		code, path := raw[:2], filepath.ToSlash(raw[3:])
		if strings.ContainsAny(code, "RC") {
			i++
		}
		files = append(files, path)
		if code == "??" || strings.ContainsAny(code, "ARC") {
			added = append(added, path)
		}
	}
	return uniquePaths(files), uniquePaths(added), true, nil
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// diffNames reads git diff --name-status -z: a status, then the path. A
// rename or copy has the old path, then the new one. It returns every path
// in the diff (for R and C the new path), and the added paths: status A,
// and the new path of R and C.
func diffNames(text string) ([]string, []string) {
	var files, added []string
	fields := strings.Split(text, "\x00")
	for i := 0; i+1 < len(fields); i++ {
		status := fields[i]
		if status == "" {
			continue
		}
		i++
		if (status[0] == 'R' || status[0] == 'C') && i+1 < len(fields) {
			i++
		}
		path := filepath.ToSlash(fields[i])
		if path == "" {
			continue
		}
		files = append(files, path)
		if status[0] == 'A' || status[0] == 'R' || status[0] == 'C' {
			added = append(added, path)
		}
	}
	return files, added
}

func uniquePaths(paths []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, path := range paths {
		if path == "" {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	return out
}

func currentBranch(dir string) string {
	text, err := gitOutput(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(text)
}

func checkBranch(name string, doc prDoc) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "HEAD" || name == doc.From || name == doc.Into {
		return ""
	}
	if doc.Pattern == "" {
		return ""
	}
	re := patternRegexp(doc)
	if re.MatchString(name) {
		return ""
	}
	return fmt.Sprintf("Branch. %s does not match %s", name, doc.Pattern)
}

func patternRegexp(doc prDoc) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	rest := doc.Pattern
	for rest != "" {
		switch {
		case strings.HasPrefix(rest, "{type}"):
			parts := make([]string, 0, len(doc.Types))
			for _, item := range doc.Types {
				if item != "" {
					parts = append(parts, regexp.QuoteMeta(item))
				}
			}
			if len(parts) == 0 {
				b.WriteString(`(?:$)`)
			} else {
				b.WriteString("(?:" + strings.Join(parts, "|") + ")")
			}
			rest = strings.TrimPrefix(rest, "{type}")
		case strings.HasPrefix(rest, "{ticket-id}"):
			b.WriteString(`[A-Za-z]*-?[0-9]+`)
			rest = strings.TrimPrefix(rest, "{ticket-id}")
		case strings.HasPrefix(rest, "{slug}"):
			b.WriteString(`[a-z0-9]+(?:-[a-z0-9]+)*`)
			rest = strings.TrimPrefix(rest, "{slug}")
		default:
			i := strings.Index(rest, "{")
			if i < 0 {
				b.WriteString(regexp.QuoteMeta(rest))
				rest = ""
				continue
			}
			b.WriteString(regexp.QuoteMeta(rest[:i]))
			rest = rest[i:]
		}
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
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

func addedHeadings(dir, rel, base string) []string {
	var headings []string
	if base != "" {
		if text, err := gitOutput(dir, "diff", "--unified=0", "--no-ext-diff", base+"...HEAD", "--", rel); err == nil {
			headings = append(headings, plusHeadings(text)...)
		}
	}
	text, err := gitOutput(dir, "diff", "--unified=0", "--no-ext-diff", "HEAD", "--", rel)
	if err != nil || strings.TrimSpace(text) == "" {
		if base != "" && len(headings) > 0 {
			return headings
		}
		body, readErr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if readErr != nil {
			return headings
		}
		for _, line := range strings.Split(string(body), "\n") {
			headings = append(headings, markdownHeading(line)...)
		}
		return headings
	}
	return append(headings, plusHeadings(text)...)
}

func plusHeadings(diff string) []string {
	var headings []string
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+") {
			headings = append(headings, markdownHeading(strings.TrimPrefix(line, "+"))...)
		}
	}
	return headings
}

func markdownHeading(line string) []string {
	line = strings.TrimSpace(line)
	for _, prefix := range []string{"### ", "## "} {
		if strings.HasPrefix(line, prefix) {
			return []string{strings.TrimSpace(strings.TrimPrefix(line, prefix))}
		}
	}
	return nil
}

func knownTerms(glossary string) map[string]struct{} {
	found := map[string]struct{}{}
	add := func(value string) {
		value = strings.Trim(value, " `")
		if value != "" {
			found[project.Norm(value)] = struct{}{}
		}
	}
	for _, raw := range strings.Split(glossary, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "### "):
			add(strings.TrimPrefix(line, "### "))
		case strings.HasPrefix(line, "## "):
			add(strings.TrimPrefix(line, "## "))
		case strings.HasPrefix(line, "|"):
			cells := splitRow(line)
			if len(cells) == 0 || strings.Trim(cells[0], "- ") == "" {
				continue
			}
			add(cells[0])
		default:
			rest := line
			if strings.HasPrefix(rest, "- ") || strings.HasPrefix(rest, "* ") {
				rest = strings.TrimSpace(rest[2:])
			}
			if strings.HasPrefix(rest, "**") {
				end := strings.Index(rest[2:], "**")
				if end >= 0 {
					add(rest[2 : 2+end])
				}
			}
		}
	}
	return found
}

func pyImports(path, rel string) ([]string, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var imports []string
	quote := ""
	for _, raw := range strings.Split(string(body), "\n") {
		line := raw
		if quote != "" {
			if strings.Contains(line, quote) {
				quote = ""
			}
			continue
		}
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if strings.HasPrefix(trim, `"""`) || strings.HasPrefix(trim, "'''") {
			mark := trim[:3]
			rest := trim[3:]
			if !strings.Contains(rest, mark) {
				quote = mark
			}
			continue
		}
		if i := strings.Index(trim, "#"); i >= 0 {
			trim = strings.TrimSpace(trim[:i])
		}
		switch {
		case strings.HasPrefix(trim, "import "):
			for _, part := range strings.Split(strings.TrimPrefix(trim, "import "), ",") {
				name := strings.TrimSpace(part)
				name = strings.Split(name, " as ")[0]
				name = strings.TrimSpace(name)
				if name != "" {
					imports = append(imports, dottedPath(name))
				}
			}
		case strings.HasPrefix(trim, "from "):
			rest := strings.TrimPrefix(trim, "from ")
			mod, _, _ := strings.Cut(rest, " import ")
			mod = strings.TrimSpace(mod)
			if mod == "" {
				continue
			}
			if strings.HasPrefix(mod, ".") {
				imports = append(imports, relativePy(rel, mod))
				continue
			}
			imports = append(imports, dottedPath(mod))
		}
	}
	return imports, nil
}

func dottedPath(name string) string {
	return strings.ReplaceAll(name, ".", "/")
}

func relativePy(rel, mod string) string {
	n := 0
	for n < len(mod) && mod[n] == '.' {
		n++
	}
	rest := mod[n:]
	dir := filepath.ToSlash(filepath.Dir(rel))
	parts := []string{}
	if dir != "." && dir != "" {
		parts = strings.Split(dir, "/")
	}
	up := n - 1
	if up > len(parts) {
		up = len(parts)
	}
	parts = parts[:len(parts)-up]
	if rest != "" {
		parts = append(parts, strings.Split(rest, ".")...)
	}
	return strings.Join(parts, "/")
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
