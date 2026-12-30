package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Syluxso/archio-cli/internal/project"
)

const smallFixYAML = "version: 1\nexamples: .archio/examples\nfiles:\n  arch: arch.md\n  audit: audit.md\nexceptions:\n  []\n"

const smallFixAudit = "# Audit\n\n## Compliance\n\n## Slop\n\n## Questions\n\n## Report\n"

// smallFixTree writes a project with one allowed-use table and the given
// files. It is not a git repository, so audit reads the whole tree.
func smallFixTree(t *testing.T, rows string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{
		".archio/project.yaml": smallFixYAML,
		"audit.md":             smallFixAudit,
		"arch.md":              "# A\n\n## Allowed dependencies\n\n| Module | May use | Must not use |\n| --- | --- | --- |\n" + rows,
	}
	for rel, body := range files {
		all[rel] = body
	}
	writeTree(t, dir, all)
	return dir
}

func smallFixSilent(t *testing.T, err error, out string) {
	t.Helper()
	var code silent
	if err == nil || !errors.As(err, &code) {
		t.Fatalf("want exit 1 after the printed lines, got err=%v\n%s", err, out)
	}
}

func TestCellSentenceIsNotAList(t *testing.T) {
	arch := "# A\n\n## Allowed dependencies\n\n| Module | May use | Must not use |\n| --- | --- | --- |\n" +
		"| events | nothing | |\n| operators | events | |\n| scheduler | events | |\n" +
		"| callbacks | events, operators (the audit row), scheduler (the wake). A module that queues a callback adds callbacks to its own line | |\n" +
		"| billing | events. It must never use operators | |\n" +
		"| core | nothing | net/http (only the transport may), net. Never at any time |\n"
	table := parseAllowedUse(arch, "Allowed dependencies", "")
	for _, item := range []struct {
		row   string
		allow []string
		deny  []string
	}{
		{"callbacks", []string{"events", "operators", "scheduler"}, nil},
		{"billing", []string{"events"}, nil},
		{"core", nil, []string{"net/http", "net"}},
	} {
		got := table[item.row]
		if !reflect.DeepEqual(got.Allow, item.allow) || !reflect.DeepEqual(got.Deny, item.deny) {
			t.Fatalf("%s: allow %q deny %q, want allow %q deny %q", item.row, got.Allow, got.Deny, item.allow, item.deny)
		}
	}
}

func TestCellSentenceDoesNotAllowAForbiddenImport(t *testing.T) {
	rows := "| app/core | nothing | |\n| app/billing | app/core. It must never use app/mail | |\n| app/mail | nothing | |\n"
	dir := smallFixTree(t, rows, map[string]string{
		"app/mail/__init__.py": "z = 1\n",
		"app/billing/b.py":     "from app.mail import z\n",
	})
	out, _, err := run(t, dir, "audit")
	smallFixSilent(t, err, out)
	if !strings.Contains(out, "- Allowed dependencies. app/billing/b.py imports app/mail. app/billing may use: app/core.\n") {
		t.Fatalf("stdout:\n%s", out)
	}
}

func TestCellSentenceDoesNotRefuseAnAllowedPackage(t *testing.T) {
	rows := "| internal/core | nothing | net/http (only the transport may), net. Never at any time |\n"
	dir := smallFixTree(t, rows, map[string]string{
		"go.mod":             "module example.com/m\n\ngo 1.22\n",
		"internal/core/a.go": "package core\n\nimport \"time\"\n\nvar _ = time.Now\n",
	})
	out, _, err := run(t, dir, "audit")
	if err != nil || !strings.HasSuffix(out, "ok\n") {
		t.Fatalf("time: err=%v\n%s", err, out)
	}
	writeTree(t, dir, map[string]string{"internal/core/a.go": "package core\n\nimport \"net/http\"\n\nvar _ = http.Get\n"})
	out, _, err = run(t, dir, "audit")
	smallFixSilent(t, err, out)
	if !strings.Contains(out, "- Allowed dependencies. internal/core/a.go imports net/http. Must not use net/http.\n") {
		t.Fatalf("net/http: stdout:\n%s", out)
	}
}

func TestAuditNamesAGoFileThatDoesNotParse(t *testing.T) {
	rows := "| internal/core | nothing in this module | |\n| internal/billing | internal/core | |\n"
	dir := smallFixTree(t, rows, map[string]string{
		"go.mod":                "module example.com/m\n\ngo 1.22\n",
		"internal/billing/b.go": "package billing\n\nconst B = 1\n",
		"internal/core/a.go":    "package core\n\nimport (\n\t\"fmt\n\t\"example.com/m/internal/billing\"\n)\n\nvar _ = fmt.Sprint(billing.B)\n",
	})
	out, _, err := run(t, dir, "audit")
	smallFixSilent(t, err, out)
	if !strings.Contains(out, "- cannot read imports of internal/core/a.go: 4:2: ") || strings.Contains(out, dir) {
		t.Fatalf("stdout:\n%s", out)
	}
	if strings.Count(out, "internal/core/a.go") != 1 {
		t.Fatalf("want one line for the file:\n%s", out)
	}
}

func TestAuditSkipsADeletedFile(t *testing.T) {
	// A deleted file is in git's change list, and it cannot be read. That
	// is not a finding.
	rows := "| internal/core | nothing in this module | |\n"
	dir := smallFixTree(t, rows, map[string]string{
		"go.mod":                "module example.com/m\n\ngo 1.22\n",
		"internal/core/gone.go": "package core\n",
		"internal/core/a.go":    "package core\n",
	})
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	if err := os.Remove(filepath.Join(dir, "internal", "core", "gone.go")); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err != nil || strings.Contains(out, "cannot read") || !strings.HasSuffix(out, "ok\n") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestAuditNamesAFolderItCannotRead(t *testing.T) {
	rows := "| cmd/app | nothing in this module | |\n| internal/core | nothing in this module | |\n"
	dir := smallFixTree(t, rows, map[string]string{
		"go.mod":                "module example.com/x\n\ngo 1.22\n",
		"cmd/app/main.go":       "package main\n\nimport _ \"example.com/x/internal/core\"\n\nfunc main() {}\n",
		"internal/core/core.go": "package core\n",
	})
	out, _, err := run(t, dir, "audit")
	smallFixSilent(t, err, out)
	if !strings.Contains(out, "- Allowed dependencies. cmd/app/main.go imports example.com/x/internal/core.") {
		t.Fatalf("readable folder: stdout:\n%s", out)
	}
	locked := filepath.Join(dir, "cmd", "app")
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadDir(locked); err == nil {
		t.Skip("the folder is still readable (root, or a file system without modes)")
	}
	out, _, err = run(t, dir, "audit")
	smallFixSilent(t, err, out)
	if !strings.Contains(out, "- cannot read cmd/app: permission denied\n") || strings.HasSuffix(out, "ok\n") {
		t.Fatalf("unreadable folder: stdout:\n%s", out)
	}
}

func TestHealthAndAuditNameAPathThatIsNotARegularFile(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".archio/project.yaml": "version: 1\nexamples: .archio/examples\nfiles:\n  arch: archio.arch.md\nexceptions:\n  []\n",
	})
	if err := os.Mkdir(filepath.Join(dir, "archio.arch.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "health")
	smallFixSilent(t, err, out)
	if out != "not a regular file arch: archio.arch.md\n" {
		t.Fatalf("health stdout:\n%s", out)
	}
	_, _, err = run(t, dir, "audit")
	if err == nil || !strings.Contains(err.Error(), "not a regular file: ") {
		t.Fatalf("audit: err=%v", err)
	}
}

func TestAuditHelpMatchesTheReadme(t *testing.T) {
	out, _, err := run(t, t.TempDir(), "audit", "--help")
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(out), " ")
	for _, want := range []string{
		"Slop names a new file the protocol does not ask for.",
		"Questions names a new heading that the glossary does not define.",
	} {
		if !strings.Contains(flat, want) {
			t.Fatalf("help lacks %q:\n%s", want, out)
		}
	}
	for _, stale := range []string{"checklist line", "asks that question"} {
		if strings.Contains(flat, stale) {
			t.Fatalf("help still says %q:\n%s", stale, out)
		}
	}
}

func TestHealthHintListsOneHeadingPerLine(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".archio/project.yaml": "version: 1\nexamples: .archio/examples\nfiles:\n  audit: archio.audit.md\nexceptions:\n  []\n",
		"archio.audit.md":      "# Audit\n\n## Compliance\n\n## Slop\n\n## Steps, tools, blueprints\n\n## Versioning\n\n## Report\n",
	})
	out, _, err := run(t, dir, "health")
	smallFixSilent(t, err, out)
	hint := "add to project.yaml headings: - \"audit:Questions=<one of these>\"\n" +
		"headings in archio.audit.md:\n  Steps, tools, blueprints\n  Versioning\n"
	if !strings.Contains(out, "missing section audit: Questions\n") || !strings.HasSuffix(out, hint) {
		t.Fatalf("stdout:\n%s", out)
	}
}

func TestInitFindsALowerCaseGlossary(t *testing.T) {
	for _, name := range []string{"glossary.md", "docs/glossary.md", "Glossary.md"} {
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"ARCHITECTURE.md": "# A\n", name: "# G\n"})
		out, _, err := run(t, dir, "init")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "found glossary: "+name+"\n") {
			t.Fatalf("%s: stdout:\n%s", name, out)
		}
		p := project.Read(string(mustRead(t, filepath.Join(dir, ".archio", "project.yaml"))))
		got := ""
		for _, file := range p.Files {
			if file.Key == "glossary" {
				got = file.Path
			}
		}
		if got != name {
			t.Fatalf("%s: project.yaml glossary is %q", name, got)
		}
	}
}

func TestMayUseCellEndsAtAnySentence(t *testing.T) {
	arch := "# A\n\n## Allowed dependencies\n\n| Module | May use | Must not use |\n| --- | --- | --- |\n" +
		"| events | nothing | |\n| operators | events | |\n" +
		"| billing | events. it must never use operators | |\n" +
		"| mail | events. `operators` is never used | |\n" +
		"| ui | events, e.g. operators | |\n" +
		"| core | nothing | net/http, e.g. Illuminate\\Support\\Facades\\DB |\n" +
		"| web | nothing | os/exec. `syscall` too |\n"
	table := parseAllowedUse(arch, "Allowed dependencies", "")
	for _, row := range []string{"billing", "mail"} {
		if got := table[row].Allow; !reflect.DeepEqual(got, []string{"events"}) {
			t.Fatalf("%s: allow %q, want [events]", row, got)
		}
	}
	has := func(list []string, want string) bool {
		for _, item := range list {
			if item == want {
				return true
			}
		}
		return false
	}
	if got := table["ui"].Allow; !has(got, "operators") {
		t.Fatalf("ui: allow %q, want operators after e.g.", got)
	}
	if got := table["core"].Deny; !has(got, `Illuminate\Support\Facades\DB`) {
		t.Fatalf("core: deny %q, want the namespace after e.g.", got)
	}
	if got := table["web"].Deny; !has(got, "syscall") {
		t.Fatalf("web: deny %q, want syscall", got)
	}
}

func TestAuditNamesAFolderOnlyWhenATreeCheckRuns(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".archio/project.yaml": "version: 1\nexamples: .archio/examples\nfiles:\n  arch: arch.md\n  audit: audit.md\nexceptions:\n  []\nchecks:\n  - terms\n",
		"audit.md":             smallFixAudit,
		"arch.md":              "# A\n",
		"locked/a.go":          "package locked\n",
	})
	locked := filepath.Join(dir, "locked")
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadDir(locked); err == nil {
		t.Skip("the folder is still readable (root, or a file system without modes)")
	}
	out, _, err := run(t, dir, "audit")
	smallFixSilent(t, err, out)
	if strings.Contains(out, "cannot read") || !strings.HasSuffix(out, "nothing checked\n") {
		t.Fatalf("stdout:\n%s", out)
	}
}

func TestInitPrefersTheExactName(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"Audit.md": "# A\n", "audit.md": "# A\n"})
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Skip("the file system does not keep two names that differ only in case")
	}
	out, _, err := run(t, dir, "init")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "found audit: audit.md\n") {
		t.Fatalf("stdout:\n%s", out)
	}
}

func TestInitSkipsABrokenLink(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"ARCHITECTURE.md": "# A\n"})
	if err := os.Symlink("missing.md", filepath.Join(dir, "glossary.md")); err != nil {
		t.Skipf("no symlink: %v", err)
	}
	out, _, err := run(t, dir, "init")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "found glossary") {
		t.Fatalf("stdout:\n%s", out)
	}
}
