package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gitFailRepo is the audit fixture as a git repo in its own folder, with
// one commit on main and a clean tree.
func gitFailRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeAuditFixture(t, dir)
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	return dir
}

// gitFailTopic adds branch topic with one commit: an import that the
// allowed-use table forbids. audit --base main finds it. The tree stays
// clean, so audit with no --base reads no change.
func gitFailTopic(t *testing.T, dir string) {
	t.Helper()
	gitRun(t, dir, "checkout", "-q", "-b", "topic")
	body := "package app\n\nimport \"github.com/other/sdk\"\n"
	if err := os.WriteFile(filepath.Join(dir, "cmd", "app", "use.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "import")
}

func gitFailWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAuditStopsWhenGitFails(t *testing.T) {
	dir := gitFailRepo(t)
	gitFailWrite(t, filepath.Join(dir, "leftover.cfg"), "x\n")
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, "leftover.cfg") {
		t.Fatalf("working git: err=%v\n%s", err, out)
	}
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "missing"))
	for _, args := range [][]string{{"audit"}, {"audit", "--base", "main"}} {
		out, _, err := run(t, dir, args...)
		if err == nil || !strings.HasPrefix(out, "git status: fatal: not a git repository") || strings.Count(out, "\n") != 1 {
			t.Fatalf("%v with a broken GIT_DIR: err=%v\n%s", args, err, out)
		}
	}
}

func TestAuditStopsOnADotGitFileWithNoGitdir(t *testing.T) {
	// A pruned worktree leaves a .git file that points to a missing folder.
	dir := t.TempDir()
	writeAuditFixture(t, dir)
	gitFailWrite(t, filepath.Join(dir, ".git"), "gitdir: "+filepath.ToSlash(filepath.Join(t.TempDir(), "gone"))+"\n")
	for _, args := range [][]string{{"audit"}, {"audit", "--base", "main"}} {
		out, _, err := run(t, dir, args...)
		if err == nil || !strings.HasPrefix(out, "git status: fatal: not a git repository") || strings.Count(out, "\n") != 1 {
			t.Fatalf("%v: err=%v\n%s", args, err, out)
		}
	}
}

func TestAuditRefusesABaseThatIsAnOption(t *testing.T) {
	dir := gitFailRepo(t)
	gitFailTopic(t, dir)
	out, _, err := run(t, dir, "audit", "--base", "main")
	if err == nil || !strings.Contains(out, "github.com/other/sdk") {
		t.Fatalf("--base main: err=%v\n%s", err, out)
	}
	for _, base := range []string{"--output=../out", "--relative=nowhere", "-p"} {
		out, _, err := run(t, dir, "audit", "--base="+base)
		if err == nil || out != "unknown ref "+base+"\n" {
			t.Fatalf("--base=%s: err=%v\n%s", base, err, out)
		}
	}
	parent := filepath.Dir(dir)
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "repo" {
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("audit wrote next to the repo: %v", names)
	}
}

func TestAuditRefusesAnEmptyBase(t *testing.T) {
	dir := gitFailRepo(t)
	gitFailTopic(t, dir)
	for _, args := range [][]string{{"audit", "--base", ""}, {"audit", "--base="}, {"audit", "--base", " "}} {
		out, _, err := run(t, dir, args...)
		if err == nil || out != "--base is empty\n" {
			t.Fatalf("%q: err=%v\n%s", args, err, out)
		}
	}
}

func TestAuditNamesTheGitErrorInAShallowClone(t *testing.T) {
	src := gitFailRepo(t)
	gitFailTopic(t, src)
	// main moves on after topic starts, so a depth 1 clone has no merge base.
	gitRun(t, src, "checkout", "-q", "main")
	gitFailWrite(t, filepath.Join(src, "later.md"), "# Later\n")
	gitRun(t, src, "add", "-A")
	gitRun(t, src, "commit", "-q", "-m", "later")
	gitRun(t, src, "checkout", "-q", "topic")
	url := filepath.ToSlash(src)
	if !strings.HasPrefix(url, "/") {
		url = "/" + url
	}
	shallow := filepath.Join(t.TempDir(), "shallow")
	gitRun(t, src, "clone", "-q", "--depth", "1", "--no-single-branch", "file://"+url, shallow)
	gitRun(t, shallow, "checkout", "-q", "-b", "topic", "origin/topic")
	out, _, err := run(t, shallow, "audit", "--base", "origin/main")
	if err == nil || !strings.Contains(out, "no merge base") || strings.Contains(out, "unknown ref") {
		t.Fatalf("shallow: err=%v\n%s", err, out)
	}
	out, _, err = run(t, shallow, "audit", "--base", "no-such-ref")
	if err == nil || out != "unknown ref no-such-ref\n" {
		t.Fatalf("missing ref: err=%v\n%s", err, out)
	}
}

func TestAuditBaseAsksOnlyAboutNewHeadings(t *testing.T) {
	// Guards the --base diff of the terms check. If that diff failed, the
	// check would read the whole arch file and ask about Old heading too.
	dir := gitFailRepo(t)
	arch := filepath.Join(dir, "archio.arch.md")
	gitFailWrite(t, arch, auditFixtureArch+"\n## Old heading\n\nText.\n")
	gitRun(t, dir, "commit", "-q", "-am", "old heading")
	gitRun(t, dir, "checkout", "-q", "-b", "topic")
	gitFailWrite(t, arch, auditFixtureArch+"\n## Old heading\n\nText.\n\n## Brand new heading\n\nText.\n")
	gitRun(t, dir, "commit", "-q", "-am", "new heading")
	out, _, err := run(t, dir, "audit", "--base", "main")
	if err == nil || !strings.Contains(out, "- Brand new heading is not in archio.glossary.md.") || strings.Contains(out, "Old heading") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}
