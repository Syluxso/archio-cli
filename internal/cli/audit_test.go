package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const auditFixtureArch = `# archio.arch.md

## Invariants

1. The only ` + "`main`" + ` package is ` + "`cmd/app`" + `.

## Allowed dependencies

| Module | May use |
| --- | --- |
| cmd/app | nothing in this module |
`

const auditFixtureAudit = `# archio.audit.md

## Compliance

- Does the change make a numbered rule in archio.arch.md false?
- Are new dependencies listed in the allowed-use table?

## Slop

- Does this change add a file it does not need?

## Questions

- Is a new term missing from archio.glossary.md?
`

func writeAuditFixture(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".archio"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "version: 1\nexamples: .archio/examples\nfiles:\n  arch: archio.arch.md\n  audit: archio.audit.md\n  glossary: archio.glossary.md\nexceptions:\n  []\n"
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "archio.arch.md"), []byte(auditFixtureArch), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "archio.audit.md"), []byte(auditFixtureAudit), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "archio.glossary.md"), []byte("# archio.glossary.md\n\n## Command\n\nOne action.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd", "app", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAuditCleanTree(t *testing.T) {
	dir := t.TempDir()
	writeAuditFixture(t, dir)
	out, errText, err := run(t, dir, "audit")
	if err != nil {
		t.Fatalf("err=%v stderr=%s\n%s", err, errText, out)
	}
	for _, heading := range []string{"## Compliance", "## Slop", "## Questions"} {
		if !strings.Contains(out, heading) {
			t.Fatalf("missing %s in:\n%s", heading, out)
		}
	}
	if !strings.HasSuffix(out, "ok\n") {
		t.Fatalf("stdout:\n%s", out)
	}
}

func TestAuditNamesABrokenRule(t *testing.T) {
	dir := t.TempDir()
	writeAuditFixture(t, dir)
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "other"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd", "other", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err == nil {
		t.Fatal("violating tree exited 0")
	}
	if !strings.Contains(out, "1. The only `main` package is `cmd/app`.") || !strings.Contains(out, "cmd/other/main.go") {
		t.Fatalf("stdout:\n%s", out)
	}
	if strings.HasSuffix(out, "ok\n") {
		t.Fatalf("stdout ended ok:\n%s", out)
	}
}

func TestAuditMissingProject(t *testing.T) {
	dir := t.TempDir()
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, "run archio init") {
		t.Fatalf("err=%v stdout=%s", err, out)
	}
}
