package cli

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The architecture rules, as tests. archio.arch.md says them. This file makes
// them fail a build.
//
// The test reads the Go source and the module file. It does not need a
// network. If it fails, the change broke a rule. The message says which rule.
// Adding an allowed import is a design decision, not a fix.

const modulePath = "github.com/Syluxso/archio-cli"

// mayUse is the allowed-use table in archio.arch.md. The standard library is
// allowed in every module and is not listed here.
var mayUse = map[string][]string{
	"cmd/archio": {
		modulePath + "/internal/cli",
	},
	"internal/cli": {
		modulePath + "/internal/bundle",
		modulePath + "/internal/project",
		"github.com/spf13/cobra",
	},
	"internal/project": {},
	"internal/bundle":  {},
}

var productCommands = []string{"compose", "draft", "health", "howto", "include", "init"}

var protocolFiles = []string{
	"archio.arch.md",
	"archio.audit.md",
	"archio.glossary.md",
	"archio.tests.example.md",
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate this test file")
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}

func TestTheScanCoversTheModule(t *testing.T) {
	root := moduleRoot(t)
	files := goFiles(t, root)
	got := map[string]struct{}{}
	for _, file := range files {
		got[file] = struct{}{}
	}
	for _, need := range []string{
		"cmd/archio/main.go",
		"internal/cli/root.go",
		"internal/project/project.go",
		"internal/bundle/bundle.go",
	} {
		if _, ok := got[need]; !ok {
			t.Fatalf("scan missed %s, so the rules would prove nothing", need)
		}
	}
	if len(files) < 10 {
		t.Fatalf("scan found %d Go files, so the rules would prove nothing", len(files))
	}
}

func TestOnlyCmdArchioIsMain(t *testing.T) {
	root := moduleRoot(t)
	var mains []string
	for _, rel := range goFiles(t, root) {
		name := packageName(t, filepath.Join(root, rel))
		if name != "main" {
			continue
		}
		if !strings.HasPrefix(rel, "cmd/archio/") {
			mains = append(mains, rel)
		}
	}
	if len(mains) > 0 {
		t.Fatalf("rule 1: the only main package is cmd/archio:\n%s", strings.Join(mains, "\n"))
	}
	if packageName(t, filepath.Join(root, "cmd/archio/main.go")) != "main" {
		t.Fatal("rule 1: cmd/archio/main.go is not package main")
	}
}

func TestRootRegistersOnlyTheProductCommands(t *testing.T) {
	var got []string
	for _, cmd := range root.Commands() {
		if cmd.Name() == "help" {
			continue
		}
		got = append(got, cmd.Name())
	}
	sort.Strings(got)
	want := append([]string(nil), productCommands...)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("rule 2: commands are %s, want %s", strings.Join(got, ", "), strings.Join(want, ", "))
	}
}

func TestImportsStayInsideTheAllowedUseTable(t *testing.T) {
	root := moduleRoot(t)
	var problems []string
	for _, rel := range goFiles(t, root) {
		// The allow-use table covers the files in the binary. Tests may
		// import the flag package cobra already uses.
		if strings.HasSuffix(rel, "_test.go") {
			continue
		}
		problems = append(problems, findImportViolations(rel, importsOf(t, filepath.Join(root, rel)))...)
	}
	if len(problems) > 0 {
		t.Fatalf("allowed-use table:\n\n%s\n\nSee archio.arch.md, Allowed dependencies.", strings.Join(problems, "\n"))
	}
}

func TestTheAllowedUseTableNamesEveryModule(t *testing.T) {
	root := moduleRoot(t)
	real := map[string]struct{}{}
	for _, rel := range goFiles(t, root) {
		if mod := moduleOf(rel); mod != "" {
			real[mod] = struct{}{}
		}
	}
	if len(real) != len(mayUse) {
		t.Fatalf("allowed-use table and the tree disagree: tree %v, table %v", keys(real), keysOf(mayUse))
	}
	for mod := range real {
		if _, ok := mayUse[mod]; !ok {
			t.Fatalf("%s has Go files and no line in the allowed-use table", mod)
		}
	}
	for mod, allowed := range mayUse {
		for _, path := range allowed {
			if !strings.HasPrefix(path, modulePath+"/") {
				continue
			}
			dir := filepath.Join(root, strings.TrimPrefix(path, modulePath+"/"))
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("%s may use %s, and that directory does not exist", mod, path)
			}
		}
	}
}

func TestAPlantedImportViolationIsCaught(t *testing.T) {
	planted := []struct {
		what    string
		path    string
		imports []string
	}{
		{"the process importing cobra", "cmd/archio/main.go", []string{"github.com/spf13/cobra"}},
		{"project importing a command", "internal/project/project.go", []string{modulePath + "/internal/cli"}},
		{"the bundle importing cobra", "internal/bundle/bundle.go", []string{"github.com/spf13/cobra"}},
		{"a command importing another SDK", "internal/cli/root.go", []string{"github.com/other/sdk"}},
	}
	for _, item := range planted {
		t.Run(item.what, func(t *testing.T) {
			if len(findImportViolations(item.path, item.imports)) == 0 {
				t.Fatalf("not caught: %s", item.what)
			}
		})
	}
}

func TestALegitimateImportIsNotFlagged(t *testing.T) {
	allowed := []struct {
		what    string
		path    string
		imports []string
	}{
		{"the process calling the commands", "cmd/archio/main.go", []string{"os", modulePath + "/internal/cli"}},
		{"a command using cobra and the bundle", "internal/cli/root.go", []string{"github.com/spf13/cobra", modulePath + "/internal/bundle", "fmt"}},
		{"project using the standard library", "internal/project/project.go", []string{"strings", "strconv"}},
		{"the bundle embedding files", "internal/bundle/bundle.go", []string{"embed"}},
	}
	for _, item := range allowed {
		t.Run(item.what, func(t *testing.T) {
			if problems := findImportViolations(item.path, item.imports); len(problems) > 0 {
				t.Fatalf("wrongly flagged: %s\n%s", item.what, strings.Join(problems, "\n"))
			}
		})
	}
}

func TestGoModRequiresOnlyCobra(t *testing.T) {
	root := moduleRoot(t)
	text := string(readFile(t, filepath.Join(root, "go.mod")))
	got := directRequires(text)
	if strings.Join(got, ",") != "github.com/spf13/cobra" {
		t.Fatalf("rule 9: direct requires are %s", strings.Join(got, ", "))
	}
}

func TestASecondDirectRequireIsCaught(t *testing.T) {
	text := "module example\n\ngo 1.26.0\n\nrequire github.com/spf13/cobra v1.10.1\n\nrequire other.example/sdk v1.0.0\n"
	got := directRequires(text)
	if len(got) < 2 {
		t.Fatalf("not caught: %v", got)
	}
}

func TestOnlyTheNodePackExists(t *testing.T) {
	root := moduleRoot(t)
	dir := filepath.Join(root, "internal", "bundle", "packs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	if strings.Join(names, ",") != "node" {
		t.Fatalf("rule 6: packs are %s", strings.Join(names, ", "))
	}
	if _, err := os.Stat(filepath.Join(dir, "node")); err != nil {
		t.Fatal("rule 6: internal/bundle/packs/node does not exist")
	}
}

func TestInitDoesNotWriteProtocolFiles(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	assertProtocolFilesAbsent(t, dir, "rule 3: init wrote a protocol file")
	pr := filepath.Join(dir, "archio.pr.md")
	body, err := os.ReadFile(pr)
	if err != nil {
		t.Fatal("rule 10: init did not write archio.pr.md")
	}
	if !strings.Contains(string(body), "## Branch") {
		t.Fatal("rule 10: archio.pr.md has no Branch section")
	}
	if err := os.WriteFile(pr, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	kept, err := os.ReadFile(pr)
	if err != nil {
		t.Fatal(err)
	}
	if string(kept) != "keep\n" {
		t.Fatal("rule 10: init replaced archio.pr.md")
	}
}

func TestDraftDoesNotWriteProtocolFiles(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, dir, "draft"); err != nil {
		t.Fatal(err)
	}
	assertProtocolFilesAbsent(t, dir, "rule 8: draft wrote a protocol file")
}

func assertProtocolFilesAbsent(t *testing.T, dir, why string) {
	t.Helper()
	var found []string
	for _, name := range protocolFiles {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			found = append(found, name)
		}
	}
	if len(found) > 0 {
		t.Fatalf("%s: %s", why, strings.Join(found, ", "))
	}
}

func findImportViolations(rel string, imports []string) []string {
	mod := moduleOf(rel)
	var problems []string
	if mod == "" {
		problems = append(problems, rel+" is outside cmd/archio, internal/cli, internal/project, and internal/bundle")
		return problems
	}
	allowed := map[string]struct{}{}
	for _, path := range mayUse[mod] {
		allowed[path] = struct{}{}
	}
	for _, path := range imports {
		if isStdlib(path) {
			continue
		}
		if _, ok := allowed[path]; ok {
			continue
		}
		list := "nothing in this module"
		if len(mayUse[mod]) > 0 {
			list = strings.Join(mayUse[mod], ", ")
		}
		problems = append(problems, fmt.Sprintf("%s imports %s. %s may use: %s. Adding to the allowed-use table is a design decision.", rel, path, mod, list))
	}
	return problems
}

func moduleOf(rel string) string {
	rel = filepath.ToSlash(rel)
	switch {
	case strings.HasPrefix(rel, "cmd/archio/"):
		return "cmd/archio"
	case strings.HasPrefix(rel, "internal/cli/"):
		return "internal/cli"
	case strings.HasPrefix(rel, "internal/project/"):
		return "internal/project"
	case strings.HasPrefix(rel, "internal/bundle/"):
		return "internal/bundle"
	default:
		return ""
	}
}

func isStdlib(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

func goFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", ".archio", "vendor":
				if path != root {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".go") {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	return files
}

func importsOf(t *testing.T, path string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	var imports []string
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		imports = append(imports, path)
	}
	return imports
}

func packageName(t *testing.T, path string) string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly)
	if err != nil {
		t.Fatal(err)
	}
	return file.Name.Name
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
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

func keys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func keysOf(set map[string][]string) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
