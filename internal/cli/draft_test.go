package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDraftMissingProject(t *testing.T) {
	dir := t.TempDir()
	out, _, err := run(t, dir, "draft")
	if err == nil {
		t.Fatal("draft without project.yaml exited 0")
	}
	if !strings.Contains(out, "run archio init") {
		t.Fatalf("stdout: %s", out)
	}
}

func TestDraftNoCodebase(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "draft")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "no codebase to read" {
		t.Fatalf("stdout: %s", out)
	}
}

func TestDraftGoBrief(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "vendor"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vendor", "skip.go"), []byte("package skip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "draft")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"Build the archio files from this codebase.",
		"- archio.arch.md",
		"- archio.audit.md",
		"- archio.glossary.md",
		"- archio.tests.example.md",
		"A rule in archio.arch.md",
		"The main language is Go. No pack exists for Go.",
		"Run archio health.",
	} {
		if !strings.Contains(out, line) {
			t.Fatalf("missing %q in:\n%s", line, out)
		}
	}
	if strings.Contains(out, "include node") {
		t.Fatalf("go tree asked for node:\n%s", out)
	}
	keepAt := strings.Index(out, "Keep these files")
	keepEnd := strings.Index(out[keepAt:], "\n\n")
	keep := out[keepAt : keepAt+keepEnd]
	if !strings.Contains(keep, "archio.pr.md") || strings.Contains(keep, "archio.arch.md") {
		t.Fatalf("keep block:\n%s", keep)
	}
}

func TestDraftNodeAndExistingFile(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.ts"), []byte("export {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "archio.arch.md"), []byte("# arch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "draft")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Run archio include node.") {
		t.Fatalf("stdout: %s", out)
	}
	if !strings.Contains(out, "Keep these files. Do not rename their headings. Add a project.yaml headings: line instead:") {
		t.Fatalf("stdout: %s", out)
	}
	if !strings.Contains(out, "- archio.arch.md") || !strings.Contains(out, "- archio.pr.md") {
		t.Fatalf("stdout: %s", out)
	}
}
