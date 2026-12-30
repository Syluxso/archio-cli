package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Syluxso/archio-cli/internal/project"
)

// safetyLink makes a symlink, or skips the test where the system does not
// allow one.
func safetyLink(t *testing.T, target, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("no symlink here: %v", err)
	}
}

func safetyAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err == nil {
		t.Fatalf("%s was written", path)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func safetyRefused(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

// safetyYAML is the project.yaml that init writes in an empty directory,
// with the given paths in place of the defaults. A ticket path is added.
func safetyYAML(paths map[string]string) string {
	p := project.Default()
	for i, file := range p.Files {
		if path, ok := paths[file.Key]; ok {
			p.Files[i].Path = path
		}
	}
	if path, ok := paths["ticket"]; ok {
		p.Files = append(p.Files, project.File{Key: "ticket", Path: path})
	}
	return project.Write(p)
}

var safetyComposePR = []string{"compose", "pr", "--from", "main", "--into", "main", "--pattern", "feat/{slug}", "--section", "Summary", "--constraint", "TEXT FROM pr.yaml"}

func TestInitRefusesALinkedArchioDir(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"examples/keep.md": "team file\n"})
	safetyLink(t, outside, filepath.Join(dir, ".archio"))
	out, _, err := run(t, dir, "init")
	safetyRefused(t, err, "will not write through a symlink: .archio")
	if out != "" {
		t.Fatalf("stdout: %s", out)
	}
	safetyAbsent(t, filepath.Join(outside, "project.yaml"))
	safetyAbsent(t, filepath.Join(outside, "examples", "archio.arch.example.md"))
	if got := string(readFile(t, filepath.Join(outside, "examples", "keep.md"))); got != "team file\n" {
		t.Fatalf("keep.md = %q", got)
	}
	_, _, err = run(t, dir, safetyComposePR...)
	safetyRefused(t, err, "will not write through a symlink: .archio")
	safetyAbsent(t, filepath.Join(outside, "pr.yaml"))
}

func TestInitAndIncludeRefuseADanglingPRLink(t *testing.T) {
	for _, args := range [][]string{{"init"}, {"include", "node"}} {
		t.Run(args[0], func(t *testing.T) {
			dir := t.TempDir()
			outside := t.TempDir()
			safetyLink(t, filepath.Join(outside, "pr.md"), filepath.Join(dir, "archio.pr.md"))
			_, _, err := run(t, dir, args...)
			safetyRefused(t, err, "will not write through a symlink: archio.pr.md")
			safetyAbsent(t, filepath.Join(outside, "pr.md"))
		})
	}
}

func TestRenderRefusesALinkedPRFile(t *testing.T) {
	for _, inside := range []bool{false, true} {
		name := "outside"
		if inside {
			name = "template"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(t.TempDir(), "rcfile")
			link := target
			if inside {
				target = filepath.Join(dir, ".github", "pull_request_template.md")
				link = filepath.Join(".github", "pull_request_template.md")
			}
			writeTree(t, filepath.Dir(target), map[string]string{filepath.Base(target): "export PATH=/usr/bin\n"})
			safetyLink(t, link, filepath.Join(dir, "archio.pr.md"))
			// init keeps a file that is there. It does not write it.
			if _, errText, err := run(t, dir, "init"); err != nil {
				t.Fatalf("init: %v %s", err, errText)
			}
			if _, errText, err := run(t, dir, safetyComposePR...); err != nil {
				t.Fatalf("compose pr: %v %s", err, errText)
			}
			out, _, err := run(t, dir, "compose", "render", "pr")
			safetyRefused(t, err, "will not write through a symlink: archio.pr.md")
			if out != "" {
				t.Fatalf("stdout: %s", out)
			}
			if got := string(readFile(t, target)); got != "export PATH=/usr/bin\n" {
				t.Fatalf("the link target changed:\n%s", got)
			}
		})
	}
}

func TestRenderRefusesALinkedProjectYAML(t *testing.T) {
	dir := t.TempDir()
	shared := filepath.Join(t.TempDir(), "shared.yaml")
	yaml := safetyYAML(nil)
	writeTree(t, filepath.Dir(shared), map[string]string{filepath.Base(shared): yaml})
	writeTree(t, dir, map[string]string{".archio/ticket.yaml": "movements:\n  - \"Todo -> Done\"\n"})
	safetyLink(t, shared, filepath.Join(dir, ".archio", "project.yaml"))
	out, _, err := run(t, dir, "compose", "render", "ticket")
	safetyRefused(t, err, "will not write through a symlink: .archio/project.yaml")
	if out != "" {
		t.Fatalf("stdout: %s", out)
	}
	if got := string(readFile(t, shared)); got != yaml {
		t.Fatalf("the link target changed:\n%s", got)
	}
	safetyAbsent(t, filepath.Join(dir, "archio.ticket.md"))
}

func TestWritesRefuseAMappedPathOutside(t *testing.T) {
	abs := filepath.ToSlash(filepath.Join(t.TempDir(), "abs.md"))
	for _, tc := range []struct {
		name string
		pr   string
		args []string
	}{
		{"init parent", "../outside-the-repo.md", []string{"init"}},
		{"include parent", "../outside-the-repo.md", []string{"include", "node"}},
		{"render parent", "../outside-the-repo.md", []string{"compose", "render", "pr"}},
		{"init absolute", abs, []string{"init"}},
		{"render absolute", abs, []string{"compose", "render", "pr"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := t.TempDir()
			dir := filepath.Join(parent, "repo")
			writeTree(t, dir, map[string]string{".archio/project.yaml": safetyYAML(map[string]string{"pr": tc.pr})})
			if tc.args[0] == "compose" {
				if _, errText, err := run(t, dir, safetyComposePR...); err != nil {
					t.Fatalf("compose pr: %v %s", err, errText)
				}
			}
			_, _, err := run(t, dir, tc.args...)
			safetyRefused(t, err, "will not write outside this directory: "+tc.pr)
			safetyAbsent(t, filepath.Join(parent, "outside-the-repo.md"))
			safetyAbsent(t, filepath.FromSlash(abs))
			safetyAbsent(t, filepath.Join(dir, filepath.FromSlash(abs)))
			safetyAbsent(t, filepath.Join(dir, "archio.pr.md"))
		})
	}
}

func TestRenderWritesTheMappedFiles(t *testing.T) {
	dir := t.TempDir()
	yaml := safetyYAML(map[string]string{"pr": ".github/pull_request_template.md", "ticket": "docs/ticket.md"})
	writeTree(t, dir, map[string]string{
		".archio/project.yaml":             yaml,
		".github/pull_request_template.md": "## Summary\n\nOld text.\n",
	})
	if _, errText, err := run(t, dir, safetyComposePR...); err != nil {
		t.Fatalf("compose pr: %v %s", err, errText)
	}
	if _, errText, err := run(t, dir, "compose", "ticket", "--movement", "Todo -> Done"); err != nil {
		t.Fatalf("compose ticket: %v %s", err, errText)
	}
	out, errText, err := run(t, dir, "compose", "render")
	if err != nil {
		t.Fatalf("render: %v %s", err, errText)
	}
	if out != "wrote .github/pull_request_template.md\nwrote docs/ticket.md\n" {
		t.Fatalf("stdout:\n%s", out)
	}
	pr := string(readFile(t, filepath.Join(dir, ".github", "pull_request_template.md")))
	for _, part := range []string{"## Branch", "## Summary", "TEXT FROM pr.yaml"} {
		if !strings.Contains(pr, part) {
			t.Fatalf("pr file missing %q:\n%s", part, pr)
		}
	}
	if ticket := string(readFile(t, filepath.Join(dir, "docs", "ticket.md"))); !strings.Contains(ticket, "- Todo -> Done") {
		t.Fatalf("ticket file:\n%s", ticket)
	}
	safetyAbsent(t, filepath.Join(dir, "archio.pr.md"))
	safetyAbsent(t, filepath.Join(dir, "archio.ticket.md"))
	if got := string(readFile(t, filepath.Join(dir, ".archio", "project.yaml"))); got != yaml {
		t.Fatalf("project.yaml changed:\n%s", got)
	}
	health, _, _ := run(t, dir, "health")
	for _, line := range []string{"file pr: .github/pull_request_template.md ok", "section pr: Branch ok", "section pr: Summary ok"} {
		if !strings.Contains(health, line) {
			t.Fatalf("health missing %q:\n%s", line, health)
		}
	}
}

func TestRenderKeepsEveryLineOfProjectYAML(t *testing.T) {
	initYAML := safetyYAML(nil)
	for _, tc := range []struct {
		name, before, after string
	}{
		{
			"comment and unknown key",
			"# team note: keep this comment\nowner: platform-team\n" + initYAML,
			"# team note: keep this comment\nowner: platform-team\n" +
				strings.Replace(initYAML, "  pr: archio.pr.md\n", "  pr: archio.pr.md\n  ticket: archio.ticket.md\n", 1),
		},
		{
			"crlf, wide indent, comment after the entries, no last line end",
			"version: 1\r\nfiles:\r\n    arch: arch.md\r\n    # keep this note\r\n\r\nexceptions:\r\n  - tests",
			"version: 1\r\nfiles:\r\n    arch: arch.md\r\n    ticket: archio.ticket.md\r\n    # keep this note\r\n\r\nexceptions:\r\n  - tests",
		},
		{
			"files block at the end with no last line end",
			"version: 1\nfiles:\n  arch: arch.md",
			"version: 1\nfiles:\n  arch: arch.md\n  ticket: archio.ticket.md\n",
		},
		{
			"no files block",
			"version: 1\nexamples: .archio/examples",
			"version: 1\nexamples: .archio/examples\nfiles:\n  ticket: archio.ticket.md\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, map[string]string{
				".archio/project.yaml": tc.before,
				".archio/ticket.yaml":  "movements:\n  - \"Todo -> Done\"\n",
			})
			out, errText, err := run(t, dir, "compose", "render", "ticket")
			if err != nil || out != "wrote archio.ticket.md\n" {
				t.Fatalf("err=%v stderr=%s stdout=%s", err, errText, out)
			}
			if got := string(readFile(t, filepath.Join(dir, ".archio", "project.yaml"))); got != tc.after {
				t.Fatalf("project.yaml:\n%q\nwant:\n%q", got, tc.after)
			}
		})
	}
}

func TestSecondInitKeepsExamples(t *testing.T) {
	dir := t.TempDir()
	if _, errText, err := run(t, dir, "init"); err != nil {
		t.Fatalf("init: %v %s", err, errText)
	}
	examples := filepath.Join(dir, ".archio", "examples")
	arch := filepath.Join(examples, "archio.arch.example.md")
	edited := string(readFile(t, arch)) + "\nA line the team added.\n"
	writeTree(t, examples, map[string]string{
		"mine/notes.md":          "team notes\n",
		"archio.arch.example.md": edited,
	})
	missing := filepath.Join(examples, "archio.pr.example.md")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	out, errText, err := run(t, dir, "init")
	if err != nil {
		t.Fatalf("second init: %v %s", err, errText)
	}
	if out != ".archio/project.yaml already exists\nwrote .archio/examples\n" {
		t.Fatalf("stdout:\n%s", out)
	}
	if got := string(readFile(t, filepath.Join(examples, "mine", "notes.md"))); got != "team notes\n" {
		t.Fatalf("notes.md = %q", got)
	}
	if got := string(readFile(t, arch)); got != edited {
		t.Fatalf("the edit to the arch example is gone:\n%s", got)
	}
	if !strings.Contains(string(readFile(t, missing)), "Branch") {
		t.Fatal("the missing pr example was not copied again")
	}
}

func TestIncludeRefusesAPathLikeName(t *testing.T) {
	for _, name := range []string{"..", ".", "node/test", "Node"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			out, errText, err := run(t, dir, "include", name)
			if err == nil || errText != "no language pack: "+name+"\n" || out != "" {
				t.Fatalf("err=%v stderr=%q stdout=%q", err, errText, out)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Fatalf("include %s wrote %d entries", name, len(entries))
			}
		})
	}
}
