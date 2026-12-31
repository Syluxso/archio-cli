package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Syluxso/archio-cli/internal/project"
)

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func TestAuditReportsAForbiddenImportWithoutTheAuditFile(t *testing.T) {
	dir := t.TempDir()
	writeAuditFixture(t, dir)
	if err := os.Remove(filepath.Join(dir, "archio.audit.md")); err != nil {
		t.Fatal(err)
	}
	body := "package app\n\nimport \"github.com/other/sdk\"\n"
	if err := os.WriteFile(filepath.Join(dir, "cmd", "app", "use.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err == nil {
		t.Fatal("forbidden import exited 0")
	}
	if !strings.Contains(out, "missing file audit:") || !strings.Contains(out, "github.com/other/sdk") {
		t.Fatalf("stdout:\n%s", out)
	}
}

func TestAuditChecksListLimitsTheRun(t *testing.T) {
	dir := t.TempDir()
	writeAuditFixture(t, dir)
	yaml := filepath.Join(dir, ".archio", "project.yaml")
	data, err := os.ReadFile(yaml)
	if err != nil {
		t.Fatal(err)
	}
	next := string(data) + "checks:\n  - rules\n"
	if err := os.WriteFile(yaml, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	body := "package app\n\nimport \"github.com/other/sdk\"\n"
	if err := os.WriteFile(filepath.Join(dir, "cmd", "app", "use.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err != nil {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if !strings.Contains(out, "checks: rules (1 of 1 checkable)") || strings.Contains(out, "allowed") || strings.Contains(out, "github.com/other/sdk") {
		t.Fatalf("stdout:\n%s", out)
	}
}

func TestAuditBulletRulesAreNotCheckable(t *testing.T) {
	dir := t.TempDir()
	writeAuditFixture(t, dir)
	arch := "# arch\n\n## Invariants\n\n- One bullet.\n- Two bullet.\n"
	if err := os.WriteFile(filepath.Join(dir, "archio.arch.md"), []byte(arch), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err != nil {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if !strings.Contains(out, "rules (0 of 2 checkable)") {
		t.Fatalf("stdout:\n%s", out)
	}
}

func TestAuditNothingChecked(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".archio"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "version: 1\nexamples: .archio/examples\nfiles:\n  arch: missing.md\nexceptions:\n  []\n"
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, "nothing checked") || strings.HasSuffix(out, "ok\n") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestAuditGlossaryIgnoresExamplesAndReadsBoldTerms(t *testing.T) {
	dir := t.TempDir()
	gitRun(t, dir, "init")
	yaml := "version: 1\nexamples: .archio/examples\nfiles:\n  arch: ARCHITECTURE.md\n  glossary: GLOSSARY.md\nexceptions:\n  []\n"
	if err := os.MkdirAll(filepath.Join(dir, ".archio", "examples"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".archio", "examples", "archio.arch.example.md"), []byte("## Bird's-eye view\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "GLOSSARY.md"), []byte("# G\n\n## Command\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	arch := "# A\n\n## Invariants\n\n## Shipping window\n"
	if err := os.WriteFile(filepath.Join(dir, "ARCHITECTURE.md"), []byte(arch), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, "Shipping window is not in GLOSSARY.md.") || strings.Contains(out, "Bird's-eye view is not") || strings.Contains(out, "Invariants is not") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "GLOSSARY.md"), []byte("# G\n\n- **Shipping window** is the cutoff.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	quiet, _, _ := run(t, dir, "audit")
	if strings.Contains(quiet, "Shipping window is not") {
		t.Fatalf("quiet=\n%s", quiet)
	}
}

func TestAuditBaseSeesACommittedImport(t *testing.T) {
	dir := t.TempDir()
	writeAuditFixture(t, dir)
	gitRun(t, dir, "init", "-b", "main")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-m", "base")
	gitRun(t, dir, "checkout", "-b", "topic")
	body := "package app\n\nimport \"github.com/other/sdk\"\n"
	if err := os.WriteFile(filepath.Join(dir, "cmd", "app", "use.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", "cmd/app/use.go")
	gitRun(t, dir, "commit", "-m", "import")
	plain, _, err := run(t, dir, "audit")
	if err != nil || strings.Contains(plain, "github.com/other/sdk") {
		t.Fatalf("plain err=%v\n%s", err, plain)
	}
	out, _, err := run(t, dir, "audit", "--base", "main")
	if err == nil || !strings.Contains(out, "github.com/other/sdk") {
		t.Fatalf("base err=%v\n%s", err, out)
	}
	bad, _, err := run(t, dir, "audit", "--base", "no-such-ref")
	if err == nil || strings.Contains(bad, "ok") || !strings.Contains(bad, "unknown ref no-such-ref") {
		t.Fatalf("err=%v\n%s", err, bad)
	}
}

func TestHeadingAliasPassesHealthAndAudit(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".archio"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "" +
		"version: 1\nexamples: .archio/examples\nfiles:\n  arch: ARCHITECTURE.md\nexceptions:\n  []\nheadings:\n" +
		"  - \"arch:Invariants=Rules\"\n  - \"arch:Zones=Module dependencies\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	arch := "# A\n\n## Rules\n\n1. One.\n\n## Module dependencies\n\n| Module | May use |\n| --- | --- |\n| cmd/app | nothing in this module |\n"
	if err := os.WriteFile(filepath.Join(dir, "ARCHITECTURE.md"), []byte(arch), 0o644); err != nil {
		t.Fatal(err)
	}
	// The other required arch headings are still missing. Alias the two that exist
	// by also excepting the rest, then check the two aliased lines.
	p := project.Read(yaml)
	p.Exceptions = []string{
		"arch:Bird's-eye view",
		"arch:Runtime shape",
		"arch:Where a new thing goes",
		"arch:Entrance points",
	}
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(project.Write(p)), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "health")
	if err != nil {
		t.Fatalf("health err=%v\n%s", err, out)
	}
	if !strings.Contains(out, "section arch: Invariants (Rules) ok") || !strings.Contains(out, "section arch: Zones (Module dependencies) ok") {
		t.Fatalf("stdout:\n%s", out)
	}
	body := "package app\n\nimport \"github.com/other/sdk\"\n"
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd", "app", "use.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	audited, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(audited, "github.com/other/sdk") {
		t.Fatalf("err=%v\n%s", err, audited)
	}
}

func TestHealthNamesAMissingAlias(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".archio"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "version: 1\nexamples: .archio/examples\nfiles:\n  arch: ARCHITECTURE.md\nexceptions:\n  []\nheadings:\n  - \"arch:Zones=Module dependencies\"\n"
	p := project.Read(yaml)
	for _, section := range []string{"Bird's-eye view", "Runtime shape", "Invariants", "Where a new thing goes", "Entrance points"} {
		p.Exceptions = append(p.Exceptions, "arch:"+section)
	}
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(project.Write(p)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ARCHITECTURE.md"), []byte("# A\n\n## Other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "health")
	if err == nil || !strings.Contains(out, "missing section arch: Zones (Module dependencies)") || !strings.Contains(out, "Other") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestInitDetectsExistingNames(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ARCHITECTURE.md"), []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "GLOSSARY.md"), []byte("# G\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "init")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "found arch: ARCHITECTURE.md") || !strings.Contains(out, "found glossary: GLOSSARY.md") {
		t.Fatalf("stdout:\n%s", out)
	}
	p := project.Read(string(mustRead(t, filepath.Join(dir, ".archio", "project.yaml"))))
	got := map[string]string{}
	for _, file := range p.Files {
		got[file.Key] = file.Path
	}
	if got["arch"] != "ARCHITECTURE.md" || got["glossary"] != "GLOSSARY.md" || got["audit"] != "archio.audit.md" || got["pr"] != "archio.pr.md" {
		t.Fatalf("map: %#v", got)
	}
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	again := project.Read(string(mustRead(t, filepath.Join(dir, ".archio", "project.yaml"))))
	if again.Files[0].Path != "ARCHITECTURE.md" {
		t.Fatal("second init changed the map")
	}
}

func TestSeedUsesTheMappedPRPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".github"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".github", "pull_request_template.md"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := project.Default()
	p.Files[4].Path = ".github/pull_request_template.md"
	if err := os.MkdirAll(filepath.Join(dir, ".archio"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(project.Write(p)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "archio.pr.md")); err == nil {
		t.Fatal("init wrote a second pr file")
	}
	kept := string(mustRead(t, filepath.Join(dir, ".github", "pull_request_template.md")))
	if kept != "keep\n" {
		t.Fatalf("template changed: %s", kept)
	}

	dir = t.TempDir()
	p = project.Default()
	p.Files[4].Path = "docs/PULL.md"
	if err := os.MkdirAll(filepath.Join(dir, ".archio"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(project.Write(p)), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "init")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "wrote docs/PULL.md") {
		t.Fatalf("stdout:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "archio.pr.md")); err == nil {
		t.Fatal("seeded the root name")
	}
}

func TestZonesTableUsesThePathColumn(t *testing.T) {
	arch := "# A\n\n## Zones\n\n| Zone | Path | May use | Must not use |\n| --- | --- | --- | --- |\n| billing | src/services/billing | src/services/inventory | net/http |\n"
	table := parseAllowedUse(arch, "Zones", "")
	row := table["src/services/billing"]
	if strings.Join(row.Allow, ",") != "src/services/inventory" || strings.Join(row.Deny, ",") != "net/http" {
		t.Fatalf("%#v", row)
	}
	if _, ok := table["billing"]; ok {
		t.Fatal("zone name used as the key")
	}
}

func TestModuleRootKeepsNotes(t *testing.T) {
	arch := "# A\n\n## Allowed dependencies\n\n| Module | May use |\n| --- | --- |\n| `billing` | inventory (nothing else from that module), Users. Read access only |\n| inventory | nothing in this module |\n| users | nothing in this module |\n"
	table := parseAllowedUse(arch, "Allowed dependencies", "src/services")
	row := table["src/services/billing"]
	if strings.Join(row.Allow, ",") != "src/services/inventory,src/services/users" {
		t.Fatalf("allow: %#v", row.Allow)
	}
}

func TestPythonForbiddenImport(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".archio"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "version: 1\nexamples: .archio/examples\nmodule_root: shop\nfiles:\n  arch: arch.md\nexceptions:\n  []\n"
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	arch := "# A\n\n## Allowed dependencies\n\n| Module | May use |\n| --- | --- |\n| billing | inventory |\n| inventory | nothing in this module |\n| orders | nothing in this module |\n"
	if err := os.WriteFile(filepath.Join(dir, "arch.md"), []byte(arch), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "shop", "billing"), 0o755); err != nil {
		t.Fatal(err)
	}
	py := "import os\nfrom shop.inventory.service import take\ndef run():\n    from shop.orders.service import place\nfrom ..orders import place\n"
	if err := os.WriteFile(filepath.Join(dir, "shop", "billing", "service.py"), []byte(py), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, "shop/orders") || strings.Contains(out, "imports shop/inventory") || strings.Contains(out, "imports os") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestMustNotUseColumn(t *testing.T) {
	arch := "# A\n\n## Allowed dependencies\n\n| Module | May use | Must not use |\n| --- | --- | --- |\n| internal/cli | internal/project | net/http, net |\n| internal/transport | internal/project | |\n| internal/project | nothing in this module | |\n"
	table := parseAllowedUse(arch, "Allowed dependencies", "")
	if len(table["internal/cli"].Deny) != 2 || len(table["internal/transport"].Deny) != 0 {
		t.Fatalf("deny: %#v", table)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".archio"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "version: 1\nexamples: .archio/examples\nfiles:\n  arch: arch.md\nexceptions:\n  []\n"
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "arch.md"), []byte(arch), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "internal", "cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "internal", "transport"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal", "cli", "net.go"), []byte("package cli\n\nimport \"net/http\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "internal", "transport", "net.go"), []byte("package transport\n\nimport \"net/http\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, "internal/cli/net.go") || !strings.Contains(out, "Must not use") || strings.Contains(out, "internal/transport/net.go") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestBranchPattern(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".archio"), 0o755); err != nil {
		t.Fatal(err)
	}
	pr := "from: main\ninto: main\npattern: feature/{ticket-id}-{slug}\n"
	if err := os.WriteFile(filepath.Join(dir, ".archio", "pr.yaml"), []byte(pr), 0o644); err != nil {
		t.Fatal(err)
	}
	yaml := "version: 1\nexamples: .archio/examples\nfiles:\n  arch: arch.md\nexceptions:\n  []\n"
	if err := os.WriteFile(filepath.Join(dir, ".archio", "project.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "arch.md"), []byte("# A\n\n## Invariants\n\n1. One.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "archio.audit.md"), []byte("# Audit\n\n## Files\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init", "-b", "main")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-m", "base")
	okOut, _, err := run(t, dir, "audit", "--branch", "feature/123-add-export")
	if err != nil || strings.Contains(okOut, "Branch.") {
		t.Fatalf("err=%v\n%s", err, okOut)
	}
	bad, _, err := run(t, dir, "audit", "--branch", "feat/123-x")
	if err == nil || !strings.Contains(bad, "Branch. feat/123-x does not match feature/{ticket-id}-{slug}") {
		t.Fatalf("err=%v\n%s", err, bad)
	}
	missing, _, err := run(t, dir, "audit", "--branch", "feature/add-export")
	if err == nil || !strings.Contains(missing, "feature/add-export") {
		t.Fatalf("err=%v\n%s", err, missing)
	}
	onMain, _, err := run(t, dir, "audit")
	if err != nil || strings.Contains(onMain, "Branch.") {
		t.Fatalf("err=%v\n%s", err, onMain)
	}
}

func TestDraftNamesTheMainLanguage(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := run(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.py", "b.py", "c.py", "static.js"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, _, err := run(t, dir, "draft")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "include node") || !strings.Contains(out, "No pack exists for Python.") {
		t.Fatalf("stdout:\n%s", out)
	}
}

func TestComposeSkipsTypesWhenThePatternHasNone(t *testing.T) {
	dir := t.TempDir()
	out, errText, err := run(t, dir, "compose", "pr", "--from", "main", "--into", "main", "--pattern", "feature/{ticket-id}-{slug}")
	if err != nil {
		t.Fatalf("err=%v stderr=%s stdout=%s", err, errText, out)
	}
	body := string(mustRead(t, filepath.Join(dir, ".archio", "pr.yaml")))
	if strings.Contains(body, "types:") || !strings.Contains(body, "feature/{ticket-id}-{slug}") {
		t.Fatalf("yaml:\n%s", body)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
