package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const filesCheckArch = "# Arch\n\n## Allowed dependencies\n\n| Module | May use |\n| --- | --- |\n| app/core | nothing |\n| app/billing | app/core |\n| app/mail | nothing |\n\n## Where a new thing goes\n\nNew migrations go in `migrations/versions/`.\nShared types live in `app/core/types.py`.\nEach module keeps its logic in `service.py`.\n"

// filesCheckFixture writes the protocol files, the checks, and the extra
// files, then commits them on main.
func filesCheckFixture(t *testing.T, dir string, checks []string, files map[string]string) {
	t.Helper()
	yaml := "version: 1\nexamples: .archio/examples\nfiles:\n  arch: archio.arch.md\n  audit: archio.audit.md\n  glossary: archio.glossary.md\nexceptions:\n  []\nchecks:\n"
	for _, name := range checks {
		yaml += "  - " + name + "\n"
	}
	tree := map[string]string{
		".archio/project.yaml":    yaml,
		"archio.arch.md":          filesCheckArch,
		"archio.audit.md":         "# Audit\n\n## Compliance\n\n## Slop\n\n## Questions\n\n## Report\n",
		"archio.glossary.md":      "# Glossary\n\n## Core\n\nThe core.\n",
		"app/billing/__init__.py": "y = 1\n",
	}
	for rel, body := range files {
		tree[rel] = body
	}
	writeTree(t, dir, tree)
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")
}

func filesCheckSlop(out string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "- Slop. ") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestFilesCheckSkipsEditedAndDeletedFiles(t *testing.T) {
	dir := t.TempDir()
	filesCheckFixture(t, dir, []string{"files"}, map[string]string{
		"app/util/html.py":  "a = 1\n",
		"app/util/plain.py": "b = 1\n",
	})
	writeTree(t, dir, map[string]string{"app/util/html.py": "a = 1\n# one comment\n"})
	if err := os.Remove(filepath.Join(dir, "app", "util", "plain.py")); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err != nil || !strings.HasPrefix(out, "checks: files\n") || len(filesCheckSlop(out)) > 0 || !strings.HasSuffix(out, "ok\n") {
		t.Fatalf("working tree: err=%v\n%s", err, out)
	}
	gitRun(t, dir, "checkout", "-q", "-b", "feat/x")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "edit")
	out, _, err = run(t, dir, "audit", "--base", "main")
	if err != nil || !strings.HasPrefix(out, "checks: files\n") || len(filesCheckSlop(out)) > 0 || !strings.HasSuffix(out, "ok\n") {
		t.Fatalf("--base main: err=%v\n%s", err, out)
	}
}

func TestFilesCheckStillNamesNewFiles(t *testing.T) {
	dir := t.TempDir()
	filesCheckFixture(t, dir, []string{"files"}, map[string]string{
		"app/util/html.py":  "a = 1\nb = 2\nc = 3\n",
		"app/util/plain.py": "d = 4\ne = 5\nf = 6\n",
	})
	writeTree(t, dir, map[string]string{
		"app/util/loose.py":  "g = 7\n",
		"app/util/staged.py": "h = 8\n",
		"app/util/intent.py": "i = 9\n",
	})
	gitRun(t, dir, "add", "app/util/staged.py")
	gitRun(t, dir, "add", "-N", "app/util/intent.py")
	gitRun(t, dir, "mv", "app/util/html.py", "app/util/page.py")
	want := []string{
		"- Slop. app/util/intent.py is not named in the protocol files.",
		"- Slop. app/util/loose.py is not named in the protocol files.",
		"- Slop. app/util/page.py is not named in the protocol files.",
		"- Slop. app/util/staged.py is not named in the protocol files.",
	}
	out, _, err := run(t, dir, "audit")
	if got := sortedLines(filesCheckSlop(out)); err == nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("working tree: err=%v got %q\n%s", err, got, out)
	}
	gitRun(t, dir, "checkout", "-q", "-b", "feat/x")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "new")
	gitRun(t, dir, "mv", "app/util/plain.py", "app/util/text.py")
	writeTree(t, dir, map[string]string{"app/util/loose.py": "g = 7\nj = 10\n"})
	want = append(want, "- Slop. app/util/text.py is not named in the protocol files.")
	out, _, err = run(t, dir, "audit", "--base", "main")
	if got := sortedLines(filesCheckSlop(out)); err == nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("--base main: err=%v got %q\n%s", err, got, out)
	}
}

func sortedLines(lines []string) []string {
	out := append([]string(nil), lines...)
	sort.Strings(out)
	return out
}

func TestFilesCheckCountsANamedFolder(t *testing.T) {
	dir := t.TempDir()
	filesCheckFixture(t, dir, []string{"files"}, nil)
	writeTree(t, dir, map[string]string{
		"db/migrations/versions/0002_add_col.py": "rev = \"0002\"\n",
		"db/migrations/other/0003_add_col.py":    "rev = \"0003\"\n",
	})
	want := []string{"- Slop. db/migrations/other/0003_add_col.py is not named in the protocol files."}
	out, _, err := run(t, dir, "audit")
	if got := filesCheckSlop(out); err == nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("working tree: err=%v got %q\n%s", err, got, out)
	}
	gitRun(t, dir, "checkout", "-q", "-b", "feat/new")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "new")
	out, _, err = run(t, dir, "audit", "--base", "main")
	if got := filesCheckSlop(out); err == nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("--base main: err=%v got %q\n%s", err, got, out)
	}
}

func TestFilesCheckMatchesWholeNames(t *testing.T) {
	cases := []struct {
		text string
		rel  string
		slop bool
	}{
		{filesCheckArch, "app/x/s.py", true},
		{filesCheckArch, "app/x/brandnew_widget.py", true},
		{filesCheckArch, "app/x/service.py", false},
		{filesCheckArch, "app/x/my_service.py", true},
		{filesCheckArch, "app/core/types.py", false},
		{filesCheckArch, "lib/core/types.py", true},
		{filesCheckArch, "db/migrations/versions/0002_add_col.py", false},
		{filesCheckArch, "migrations/versions/0002_add_col.py", false},
		{filesCheckArch, "db/versions/0002_add_col.py", true},
		{"Shared types live in core/types.py.", "app/core/types.py", false},
		{"Put helpers in tools/. Start with ./app/main.py. The runner is run.sh.", "tools/a/b.sh", false},
		{"Put helpers in tools/. Start with ./app/main.py. The runner is run.sh.", "app/main.py", false},
		{"Put helpers in tools/. Start with ./app/main.py. The runner is run.sh.", "bin/run.sh", false},
		{"Put helpers in tools/. Start with ./app/main.py. The runner is run.sh.", "bin/trun.sh", true},
		{"Put helpers in tools/. Start with ./app/main.py. The runner is run.sh.", "run.sh.bak", true},
		{"Put helpers in tools/. Start with ./app/main.py. The runner is run.sh.", "tools.sh", true},
		{"Names: `app/core/my file.py` and «über.py».", "app/core/my file.py", false},
		{"Names: `app/core/my file.py` and «über.py».", "app/x/über.py", false},
		{"Names: `app/core/my file.py` and «über.py».", "app/x/ber.py", true},
		{filesCheckArch, "vendor/lib/", true},
		{"The vendored code goes in `lib/`.", "vendor/lib/", false},
		{"Shared types live in `/app/core/types.py`.", "app/core/types.py", false},
		{"Shared types live in `/app/core/types.py`.", "lib/core/types.py", true},
	}
	for _, tc := range cases {
		got := checkUnaskedFiles(tc.text, "", []string{tc.rel})
		if (len(got) > 0) != tc.slop {
			t.Errorf("%q in %q: slop=%v, want %v", tc.rel, tc.text, len(got) > 0, tc.slop)
		}
	}
}

func TestFilesCheckQuotesAControlCharacter(t *testing.T) {
	got := checkUnaskedFiles(filesCheckArch, "", []string{"app/x/a\nb.py", "app/x/ü.py"})
	want := []string{
		`Slop. "app/x/a\nb.py" is not named in the protocol files.`,
		"Slop. app/x/ü.py is not named in the protocol files.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFilesCheckReadsANonASCIIPath(t *testing.T) {
	dir := t.TempDir()
	filesCheckFixture(t, dir, []string{"allowed", "files"}, nil)
	writeTree(t, dir, map[string]string{"app/core/ü.py": "from app.billing import y\n"})
	for _, args := range [][]string{{"audit"}, {"audit", "--base", "main"}} {
		if len(args) > 1 {
			gitRun(t, dir, "checkout", "-q", "-b", "feat/u")
			gitRun(t, dir, "add", "-A")
			gitRun(t, dir, "commit", "-q", "-m", "u")
		}
		out, _, err := run(t, dir, args...)
		if err == nil || !strings.Contains(out, "- Allowed dependencies. app/core/ü.py imports app/billing.") {
			t.Fatalf("%v: err=%v\n%s", args, err, out)
		}
		want := []string{"- Slop. app/core/ü.py is not named in the protocol files."}
		if got := filesCheckSlop(out); !reflect.DeepEqual(got, want) {
			t.Fatalf("%v: got %q\n%s", args, got, out)
		}
	}
}

func TestFilesCheckReadsACommittedPathWithASpace(t *testing.T) {
	dir := t.TempDir()
	filesCheckFixture(t, dir, []string{"allowed", "files"}, nil)
	writeTree(t, dir, map[string]string{"app/core/my file.py": "from app.billing import y\n"})
	for _, args := range [][]string{{"audit"}, {"audit", "--base", "main"}} {
		if len(args) > 1 {
			gitRun(t, dir, "checkout", "-q", "-b", "feat/s")
			gitRun(t, dir, "add", "-A")
			gitRun(t, dir, "commit", "-q", "-m", "s")
		}
		out, _, err := run(t, dir, args...)
		if err == nil || !strings.Contains(out, "- Allowed dependencies. app/core/my file.py imports app/billing.") {
			t.Fatalf("%v: err=%v\n%s", args, err, out)
		}
		want := []string{"- Slop. app/core/my file.py is not named in the protocol files."}
		if got := filesCheckSlop(out); !reflect.DeepEqual(got, want) {
			t.Fatalf("%v: got %q\n%s", args, got, out)
		}
	}
}
