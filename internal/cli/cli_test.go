package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/project"
)

func run(t *testing.T, dir string, args ...string) (string, string, error) {
	t.Helper()
	t.Chdir(dir)
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	root.SetArgs(args)
	resetFlags(root)
	err := root.Execute()
	return out.String(), errb.String(), err
}

func resetFlags(cmd *cobra.Command) {
	// Cobra keeps flag values on the command. Clear them so one test does
	// not answer the next test's questions. Reflection avoids a direct
	// pflag import.
	set := cmd.Flags()
	visit := reflect.ValueOf(set).MethodByName("VisitAll")
	fn := visit.Type().In(0)
	visit.Call([]reflect.Value{reflect.MakeFunc(fn, func(args []reflect.Value) []reflect.Value {
		flag := args[0].Elem()
		flag.FieldByName("Changed").SetBool(false)
		value := flag.FieldByName("Value")
		if value.Kind() == reflect.Interface && !value.IsNil() {
			concrete := value.Elem()
			if method := concrete.MethodByName("Replace"); method.IsValid() {
				method.Call([]reflect.Value{reflect.Zero(method.Type().In(0))})
			} else if method := concrete.MethodByName("Set"); method.IsValid() {
				method.Call([]reflect.Value{reflect.ValueOf(flag.FieldByName("DefValue").String())})
			}
		}
		return nil
	})})
	for _, child := range cmd.Commands() {
		resetFlags(child)
	}
}

func TestInitWritesProjectFile(t *testing.T) {
	dir := t.TempDir()
	out, errText, err := run(t, dir, "init")
	if err != nil {
		t.Fatal(err)
	}
	if errText != "" {
		t.Fatalf("stderr: %s", errText)
	}
	if !strings.Contains(out, "wrote .archio/project.yaml") {
		t.Fatalf("stdout: %s", out)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".archio", "project.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	p := project.Read(string(data))
	got := map[string]string{}
	for _, file := range p.Files {
		got[file.Key] = file.Path
	}
	for key, path := range map[string]string{
		"arch":     "archio.arch.md",
		"audit":    "archio.audit.md",
		"glossary": "archio.glossary.md",
		"tests":    "archio.tests.example.md",
		"pr":       "archio.pr.md",
	} {
		if got[key] != path {
			t.Fatalf("%s = %q", key, got[key])
		}
	}
	if p.Examples != ".archio/examples" {
		t.Fatalf("examples = %q", p.Examples)
	}
	example, err := os.ReadFile(filepath.Join(dir, ".archio", "examples", "archio.arch.example.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(example), "Invariants") {
		t.Fatal("example missing Invariants")
	}
}

func TestHealthPassListsEachCheck(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"arch", "audit", "glossary", "tests"} {
		src := filepath.Join(dir, ".archio", "examples", "archio."+name+".example.md")
		if name == "tests" {
			src = filepath.Join(dir, ".archio", "examples", "archio.tests.example.md")
		}
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(dir, "archio."+name+".md")
		if name == "tests" {
			dest = filepath.Join(dir, "archio.tests.example.md")
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, _, err := run(t, dir, "health")
	if err != nil {
		t.Fatalf("health failed:\n%s", out)
	}
	for _, line := range []string{
		"file arch: archio.arch.md ok",
		"section arch: Bird's-eye view ok",
		"file glossary: archio.glossary.md ok",
		"section tests: How to keep it in sync ok",
		"file pr: archio.pr.md ok",
		"section pr: Branch ok",
		"section pr: What ok",
		"section pr: Diagram ok",
		"section pr: NOTES ok",
	} {
		if !strings.Contains(out, line) {
			t.Fatalf("missing %q in:\n%s", line, out)
		}
	}
	if !strings.HasSuffix(out, "ok\n") {
		t.Fatalf("stdout does not end with ok:\n%s", out)
	}
}

func TestHealthMissingFileThenException(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "health")
	if err == nil {
		t.Fatal("health with missing files exited 0")
	}
	if !strings.Contains(out, "missing file arch: archio.arch.md") {
		t.Fatalf("stdout: %s", out)
	}
	yamlPath := filepath.Join(dir, ".archio", "project.yaml")
	data, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	next := strings.Replace(string(data), "exceptions:\n  []", "exceptions:\n  - arch", 1)
	if err := os.WriteFile(yamlPath, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	quiet, _, err := run(t, dir, "health")
	if err == nil {
		t.Fatal("other files are still missing")
	}
	if strings.Contains(quiet, "missing file arch:") {
		t.Fatalf("arch was not silenced:\n%s", quiet)
	}
	if !strings.Contains(quiet, "skipped file arch: archio.arch.md") {
		t.Fatalf("arch skip was not reported:\n%s", quiet)
	}
}

func TestHealthMissingSectionThenException(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	arch := "# archio.arch.md\n\n## Invariants\n\n1. One rule.\n"
	if err := os.WriteFile(filepath.Join(dir, "archio.arch.md"), []byte(arch), 0o644); err != nil {
		t.Fatal(err)
	}
	yamlPath := filepath.Join(dir, ".archio", "project.yaml")
	data, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	next := strings.Replace(string(data), "exceptions:\n  []", "exceptions:\n  - audit\n  - glossary\n  - tests", 1)
	if err := os.WriteFile(yamlPath, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "health")
	if err == nil {
		t.Fatal("expected a missing section")
	}
	if !strings.Contains(out, "missing section arch: Bird's-eye view") {
		t.Fatalf("stdout: %s", out)
	}
	next = strings.Replace(next, "  - tests", "  - tests\n  - \"arch:Bird's-eye view\"", 1)
	if err := os.WriteFile(yamlPath, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	quiet, _, err := run(t, dir, "health")
	if err == nil {
		t.Fatal("other sections are still missing")
	}
	if strings.Contains(quiet, "missing section arch: Bird's-eye view") {
		t.Fatalf("section was not silenced:\n%s", quiet)
	}
	if !strings.Contains(quiet, "skipped section arch: Bird's-eye view") {
		t.Fatalf("section skip was not reported:\n%s", quiet)
	}
}

func TestIncludeNode(t *testing.T) {
	dir := t.TempDir()
	out, _, err := run(t, dir, "include", "node")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "wrote test/archio.architecture.test.js") {
		t.Fatalf("stdout: %s", out)
	}
	body, err := os.ReadFile(filepath.Join(dir, "test", "archio.architecture.test.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "Starter architecture test for Node") {
		t.Fatal("starter text missing")
	}
	again, _, err := run(t, dir, "include", "node")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(again, "node pack already present") {
		t.Fatalf("stdout: %s", again)
	}
}

func TestHowto(t *testing.T) {
	dir := t.TempDir()
	arch, _, err := run(t, dir, "howto", "arch")
	if err != nil {
		t.Fatal(err)
	}
	audit, _, err := run(t, dir, "howto", "audit")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(arch, "archio.arch.md") || !strings.Contains(arch, "Invariants") {
		t.Fatalf("arch howto: %s", arch)
	}
	for _, word := range []string{"Compliance", "Slop", "Questions"} {
		if !strings.Contains(audit, word) {
			t.Fatalf("audit howto missing %s: %s", word, audit)
		}
	}
	pr, _, err := run(t, dir, "howto", "pr")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"Branch", "What", "Diagram", "NOTES"} {
		if !strings.Contains(pr, word) {
			t.Fatalf("pr howto missing %s: %s", word, pr)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	dir := t.TempDir()
	_, errText, err := run(t, dir, "include")
	if err == nil || !strings.Contains(errText, "name a language") {
		t.Fatalf("include: err=%v stderr=%s", err, errText)
	}
	_, errText, err = run(t, dir, "include", "python")
	if err == nil || !strings.Contains(errText, "no language pack: python") {
		t.Fatalf("python: err=%v stderr=%s", err, errText)
	}
	_, errText, err = run(t, dir, "howto")
	if err == nil || !strings.Contains(errText, "topics: arch, audit, pr") {
		t.Fatalf("howto: err=%v stderr=%s", err, errText)
	}
	_, _, err = run(t, dir, "nope")
	if err == nil || !strings.Contains(err.Error(), `unknown command "nope"`) {
		t.Fatalf("unknown command: err=%v", err)
	}
	var code silent
	if errors.As(err, &code) {
		t.Fatal("unknown command should not be a silent exit")
	}
}
