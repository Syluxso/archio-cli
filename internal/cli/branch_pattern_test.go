package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// branchCheckRepo writes the audit fixture and a pr.yaml with pattern,
// commits them on main, and checks out branch.
func branchCheckRepo(t *testing.T, pattern, branch string) string {
	t.Helper()
	dir := t.TempDir()
	writeAuditFixture(t, dir)
	pr := "from: dev\ninto: main\npattern: \"" + pattern + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".archio", "pr.yaml"), []byte(pr), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init", "-b", "main")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-m", "base")
	gitRun(t, dir, "checkout", "-q", "-b", branch)
	return dir
}

// branchPatternEnds fails the test when patternRegexp does not return
// within five seconds. A test calls it before audit reads the same pattern.
func branchPatternEnds(t *testing.T, pattern string) {
	t.Helper()
	done := make(chan string, 1)
	go func() { done <- fmt.Sprint(patternRegexp(prDoc{Pattern: pattern})) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("pattern %q did not end within 5s", pattern)
	}
}

// branchPatternNoPanic fails the test when patternRegexp panics. A test
// calls it before audit reads the same pattern.
func branchPatternNoPanic(t *testing.T, pattern string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("pattern %q panicked: %v", pattern, r)
		}
	}()
	_ = fmt.Sprint(patternRegexp(prDoc{Pattern: pattern}))
}

// branchChecksLine returns the first line of audit's output.
func branchChecksLine(out string) string {
	line, _, _ := strings.Cut(out, "\n")
	return line
}

func TestBranchPatternEnds(t *testing.T) {
	for _, pattern := range []string{"feat/{", "{", "feat/{x", "feat/{{slug}", "feat/{user}-x", "feat/{}"} {
		branchPatternEnds(t, pattern)
	}
}

func TestBranchPatternLoneBraceIsText(t *testing.T) {
	branchPatternEnds(t, "feat/{")
	dir := branchCheckRepo(t, "feat/{", "feat/ok")
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, "- Branch. feat/ok does not match feat/{\n") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	out, _, err = run(t, dir, "audit", "--branch", "feat/{")
	if err != nil || strings.Contains(out, "Branch.") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestBranchPatternUnknownPlaceholder(t *testing.T) {
	branchPatternEnds(t, "feat/{user}-x")
	dir := branchCheckRepo(t, "feat/{user}-x", "feat/ok")
	for _, args := range [][]string{{"audit"}, {"audit", "--branch", "main"}} {
		out, _, err := run(t, dir, args...)
		if err == nil || out != "unknown placeholder {user} in .archio/pr.yaml\n" {
			t.Fatalf("%v: err=%v\n%s", args, err, out)
		}
	}
}

func TestAuditDetachedHeadSkipsTheBranchCheck(t *testing.T) {
	dir := branchCheckRepo(t, "feature/{ticket-id}-{slug}", "wrong_name")
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.HasSuffix(branchChecksLine(out), ", branch") || !strings.Contains(out, "- Branch. wrong_name does not match") {
		t.Fatalf("named branch: err=%v\n%s", err, out)
	}
	gitRun(t, dir, "checkout", "-q", "--detach", "HEAD")
	out, errText, err := run(t, dir, "audit")
	if err != nil || strings.Contains(branchChecksLine(out), "branch") || errText != "branch skipped: detached HEAD (pass --branch)\n" {
		t.Fatalf("detached: err=%v\nstdout:\n%s\nstderr:\n%s", err, out, errText)
	}
	out, _, err = run(t, dir, "audit", "--branch", "wrong_name")
	if err == nil || !strings.HasSuffix(branchChecksLine(out), ", branch") || !strings.Contains(out, "- Branch. wrong_name does not match") {
		t.Fatalf("--branch: err=%v\n%s", err, out)
	}
}

func TestAuditUnbornBranchSkipsTheBranchCheck(t *testing.T) {
	dir := branchCheckRepo(t, "feature/{ticket-id}-{slug}", "work")
	gitRun(t, dir, "checkout", "-q", "--orphan", "wrong_name")
	out, errText, _ := run(t, dir, "audit")
	if strings.Contains(branchChecksLine(out), "branch") || strings.Contains(out, "Branch.") || errText != "branch skipped: no branch name (pass --branch)\n" {
		t.Fatalf("stdout:\n%s\nstderr:\n%s", out, errText)
	}
}

func TestBranchPatternInvalidUTF8IsAnError(t *testing.T) {
	branchPatternNoPanic(t, "feat/\xff")
	dir := branchCheckRepo(t, "feat/{slug}", "feat/ok")
	// Unquoted, so the reader keeps the byte as it is.
	pr := "from: dev\ninto: main\npattern: feat/\xff\n"
	if err := os.WriteFile(filepath.Join(dir, ".archio", "pr.yaml"), []byte(pr), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.HasPrefix(out, "bad pattern in .archio/pr.yaml: ") || strings.Count(out, "\n") != 1 {
		t.Fatalf("err=%v\n%q", err, out)
	}
}

func TestAuditPRFileWithNoPatternChecksNoBranch(t *testing.T) {
	dir := branchCheckRepo(t, "", "wrong_name")
	out, errText, err := run(t, dir, "audit")
	if err != nil || strings.Contains(branchChecksLine(out), "branch") || errText != "" {
		t.Fatalf("err=%v\nstdout:\n%s\nstderr:\n%s", err, out, errText)
	}
}

func TestAuditChecksListLimitsTheBranchCheck(t *testing.T) {
	dir := branchCheckRepo(t, "feature/{ticket-id}-{slug}", "work")
	yaml := filepath.Join(dir, ".archio", "project.yaml")
	base := string(mustRead(t, yaml))
	if err := os.WriteFile(yaml, []byte(base+"checks:\n  - rules\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, dir, "audit", "--branch", "fix/1234-bad")
	if err != nil || strings.Contains(out, "Branch.") || branchChecksLine(out) != "checks: rules (1 of 1 checkable)" {
		t.Fatalf("rules only: err=%v\n%s", err, out)
	}
	if err := os.WriteFile(yaml, []byte(base+"checks:\n  - rules\n  - branch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err = run(t, dir, "audit", "--branch", "fix/1234-bad")
	if err == nil || !strings.Contains(out, "- Branch. fix/1234-bad does not match") || branchChecksLine(out) != "checks: rules (1 of 1 checkable), branch" {
		t.Fatalf("rules and branch: err=%v\n%s", err, out)
	}
}

func TestAuditBranchFlagDropsRefsHeads(t *testing.T) {
	dir := branchCheckRepo(t, "feature/{ticket-id}-{slug}", "work")
	out, _, err := run(t, dir, "audit", "--branch", "refs/heads/feature/1234-x")
	if err != nil || strings.Contains(out, "Branch.") || !strings.HasSuffix(branchChecksLine(out), ", branch") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	out, _, err = run(t, dir, "audit", "--branch", "refs/heads/fix/1234-x")
	if err == nil || !strings.Contains(out, "- Branch. fix/1234-x does not match") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}
