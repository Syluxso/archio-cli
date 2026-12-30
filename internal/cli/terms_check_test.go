package cli

import (
	"reflect"
	"strings"
	"testing"
)

const termsCheckYAML = "version: 1\nexamples: .archio/examples\nfiles:\n  arch: archio.arch.md\n  audit: archio.audit.md\n  glossary: archio.glossary.md\nexceptions:\n  []\nchecks:\n  - terms\n"

const termsCheckArch = "# Arch\n\n## Owner\n\nThe owner.\n\n## Job queue\n\nx\n"

const termsCheckGlossary = "# Glossary\n\n| Word | Meaning |\n| --- | --- |\n| Owner | The owner. |\n"

// termsCheckFixture writes the protocol files and the given files, commits
// them on main, and starts the branch feat/x.
func termsCheckFixture(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	tree := map[string]string{
		".archio/project.yaml": termsCheckYAML,
		"archio.audit.md":      "# Audit\n\n## Compliance\n\n## Slop\n\n## Questions\n\n## Report\n",
	}
	for rel, body := range files {
		tree[rel] = body
	}
	writeTree(t, dir, tree)
	gitRun(t, dir, "init", "-q", "-b", "main")
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "base")
	gitRun(t, dir, "checkout", "-q", "-b", "feat/x")
}

func termsQuestions(out string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasSuffix(line, " is not in archio.glossary.md.") {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestTermsCheckBaseEditWithNoNewHeadingAsksNothing(t *testing.T) {
	dir := t.TempDir()
	termsCheckFixture(t, dir, map[string]string{
		"archio.arch.md":     termsCheckArch,
		"archio.glossary.md": termsCheckGlossary,
	})
	writeTree(t, dir, map[string]string{"archio.arch.md": strings.Replace(termsCheckArch, "The owner.", "The owner of the repo.", 1)})
	gitRun(t, dir, "commit", "-q", "-am", "edit")
	out, _, err := run(t, dir, "audit", "--base", "main")
	if err != nil || !strings.HasPrefix(out, "checks: terms\n") || len(termsQuestions(out)) > 0 || !strings.HasSuffix(out, "ok\n") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestTermsCheckEditAsksOnlyTheAddedHeading(t *testing.T) {
	dir := t.TempDir()
	termsCheckFixture(t, dir, map[string]string{
		"archio.arch.md":     termsCheckArch,
		"archio.glossary.md": termsCheckGlossary,
	})
	writeTree(t, dir, map[string]string{"archio.arch.md": termsCheckArch + "\n## Retry budget\n\nx\n"})
	want := []string{"- Retry budget is not in archio.glossary.md."}
	out, _, err := run(t, dir, "audit")
	if err == nil || !reflect.DeepEqual(termsQuestions(out), want) {
		t.Fatalf("working tree: err=%v\n%s", err, out)
	}
	gitRun(t, dir, "commit", "-q", "-am", "heading")
	out, _, err = run(t, dir, "audit", "--base", "main")
	if err == nil || !reflect.DeepEqual(termsQuestions(out), want) {
		t.Fatalf("--base main: err=%v\n%s", err, out)
	}
}

func TestTermsCheckReadsAColoredDiff(t *testing.T) {
	dir := t.TempDir()
	termsCheckFixture(t, dir, map[string]string{
		"archio.arch.md":     termsCheckArch,
		"archio.glossary.md": termsCheckGlossary,
	})
	gitRun(t, dir, "config", "color.ui", "always")
	writeTree(t, dir, map[string]string{"archio.arch.md": termsCheckArch + "\n## Retry budget\n\nx\n"})
	want := []string{"- Retry budget is not in archio.glossary.md."}
	out, _, err := run(t, dir, "audit")
	if err == nil || !reflect.DeepEqual(termsQuestions(out), want) {
		t.Fatalf("working tree: err=%v\n%s", err, out)
	}
	gitRun(t, dir, "commit", "-q", "-am", "heading")
	out, _, err = run(t, dir, "audit", "--base", "main")
	if err == nil || !reflect.DeepEqual(termsQuestions(out), want) {
		t.Fatalf("--base main: err=%v\n%s", err, out)
	}
}

func TestTermsCheckReadsAFileThatHeadDoesNotHoldWhole(t *testing.T) {
	dir := t.TempDir()
	termsCheckFixture(t, dir, map[string]string{"archio.glossary.md": termsCheckGlossary})
	writeTree(t, dir, map[string]string{"archio.arch.md": termsCheckArch})
	want := []string{"- Job queue is not in archio.glossary.md."}
	for _, args := range [][]string{{"audit"}, {"audit", "--base", "main"}} {
		out, _, err := run(t, dir, args...)
		if err == nil || !reflect.DeepEqual(termsQuestions(out), want) {
			t.Fatalf("%v: err=%v\n%s", args, err, out)
		}
	}
}

func TestTermsCheckReadsABoldFirstCellButNotTheHeaderRow(t *testing.T) {
	dir := t.TempDir()
	termsCheckFixture(t, dir, map[string]string{
		"archio.arch.md":     "# Arch\n",
		"archio.glossary.md": "# Glossary\n\n| Word | Meaning |\n| --- | --- |\n| **Owner** | The owner. |\n",
	})
	writeTree(t, dir, map[string]string{"archio.arch.md": "# Arch\n\n## Owner\n\nx\n\n## Word\n\nx\n"})
	gitRun(t, dir, "commit", "-q", "-am", "add")
	out, _, err := run(t, dir, "audit", "--base", "main")
	want := []string{"- Word is not in archio.glossary.md."}
	if err == nil || !reflect.DeepEqual(termsQuestions(out), want) {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestKnownTermsSkipsHeaderRowsAndBoldSentences(t *testing.T) {
	glossary := "# Glossary\n\n" +
		"| Word | Meaning |\n| --- | --- |\n| **Owner** | The owner. |\n| **`Job queue`** | The queue. |\n| Plain | A plain cell. |\n| Batch size | Rows per run. |\n| - | - |\n| ** | x |\n| **** | y |\n\n" +
		"| Term | Note |\n|:---|---:|\n| `Retry budget` | Tries left. |\n\n" +
		"| Name | Use |\n--- | ---\n| Dock | Where trucks wait. |\n| - | - |\n\n" +
		"**x() and y.done state one outcome twice.** More words.\n\n" +
		"- **Shipping window** is the cutoff.\n"
	got := knownTerms(glossary)
	for _, term := range []string{"owner", "job queue", "plain", "batch size", "retry budget", "dock", "shipping window"} {
		if _, ok := got[term]; !ok {
			t.Errorf("%q is not a known term", term)
		}
	}
	for _, term := range []string{"word", "term", "name", "**owner**", "x() and y.done state one outcome twice."} {
		if _, ok := got[term]; ok {
			t.Errorf("%q is a known term", term)
		}
	}
	top := knownTerms("| Word | Meaning |\n| --- | --- |\n| Owner | The owner. |\n")
	if _, ok := top["word"]; ok {
		t.Errorf("the header row on the first line gives the known term \"word\"")
	}
	if _, ok := top["owner"]; !ok {
		t.Errorf("\"owner\" under a header on the first line is not a known term")
	}
}
