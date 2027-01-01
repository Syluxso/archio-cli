package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Syluxso/archio-cli/internal/project"
)

// .archio/project.yaml is read as YAML: a top-level key ends the list above
// it, so key order does not change a result. A list written on one line is
// a list. A file that lists no files is an error, not a pass.

const projectYAMLAudit = "# Audit\n\n## Compliance\n\n## Slop\n\n## Questions\n\n## Report\n"

const projectYAMLArch = "# A\n\n## Allowed dependencies\n\n| Module | May use |\n| --- | --- |\n| core | nothing |\n| billing | core |\n"

func TestProjectYAMLModuleRootAfterAList(t *testing.T) {
	files := "files:\n  arch: arch.md\n  audit: audit.md\n"
	cases := map[string]string{
		"at the top":       "version: 1\nmodule_root: app\n" + files + "exceptions:\n  []\nchecks:\n  - allowed\n",
		"after files":      "version: 1\n" + files + "module_root: app\nexceptions:\n  []\nchecks:\n  - allowed\n",
		"after exceptions": "version: 1\n" + files + "exceptions:\n  []\nmodule_root: app\nchecks:\n  - allowed\n",
		"after checks":     "version: 1\n" + files + "exceptions:\n  []\nchecks:\n  - allowed\nmodule_root: app\n",
		"indentless list":  "version: 1\n" + files + "exceptions:\n  []\nchecks:\n- allowed\nmodule_root: app\n",
	}
	for name, yaml := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, map[string]string{
				".archio/project.yaml": yaml,
				"arch.md":              projectYAMLArch,
				"audit.md":             projectYAMLAudit,
				"app/core/bad.py":      "from app.billing import y\n",
			})
			out, _, err := run(t, dir, "audit")
			if err == nil || !strings.Contains(out, "app/core/bad.py imports app/billing.") {
				t.Fatalf("err=%v\n%s", err, out)
			}
		})
	}
}

func TestProjectYAMLReadsEachShape(t *testing.T) {
	arch := []project.File{{Key: "arch", Path: "arch.md"}}
	cases := map[string]struct {
		text string
		want project.Project
	}{
		"key after a list": {
			text: "version: 1\nfiles:\n  arch: arch.md\nchecks:\n  - allowed\nmodule_root: app\nexamples: docs/examples\n",
			want: project.Project{Version: 1, Examples: "docs/examples", ModuleRoot: "app", Files: arch, Checks: []string{"allowed"}},
		},
		"indentless list": {
			text: "files:\n  arch: arch.md\nchecks:\n- rules\n- allowed\nmodule_root: app\n",
			want: project.Project{Version: 1, Examples: ".archio/examples", ModuleRoot: "app", Files: arch, Checks: []string{"rules", "allowed"}},
		},
		"lists on one line": {
			text: "files:\n  arch: arch.md\nexceptions: [tests, \"arch:Runtime shape, part two\"]\n" +
				"headings: [\"arch:Invariants=Rules\"]\nchecks: [rules, allowed]\nterms_from: []\n",
			want: project.Project{
				Version:    1,
				Examples:   ".archio/examples",
				Files:      arch,
				Exceptions: []string{"tests", "arch:Runtime shape, part two"},
				Headings:   []project.Alias{{Key: "arch", Want: "Invariants", Have: "Rules"}},
				Checks:     []string{"rules", "allowed"},
			},
		},
		"unknown key after a list": {
			text: "files:\n  arch: arch.md\nexceptions:\n  - tests\nowner: platform-team\nchecks:\n  - rules\nlabel: x\n",
			want: project.Project{Version: 1, Examples: ".archio/examples", Files: arch, Exceptions: []string{"tests"}, Checks: []string{"rules"}},
		},
		"the block form Write emits": {
			text: project.Write(project.Project{
				Version:    1,
				Examples:   ".archio/examples",
				ModuleRoot: "app",
				Files:      arch,
				Exceptions: []string{"tests", "arch:Runtime shape"},
				Headings:   []project.Alias{{Key: "arch", Want: "Invariants", Have: "Rules"}},
				Checks:     []string{"rules"},
				TermsFrom:  []string{"docs/terms.md"},
			}),
			want: project.Project{
				Version:    1,
				Examples:   ".archio/examples",
				ModuleRoot: "app",
				Files:      arch,
				Exceptions: []string{"tests", "arch:Runtime shape"},
				Headings:   []project.Alias{{Key: "arch", Want: "Invariants", Have: "Rules"}},
				Checks:     []string{"rules"},
				TermsFrom:  []string{"docs/terms.md"},
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := project.Read(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got  %#v\nwant %#v", got, tc.want)
			}
		})
	}
}

func TestProjectYAMLEmptyListOnOneLine(t *testing.T) {
	for _, list := range []string{"exceptions: []", "headings: []", "checks: []", "terms_from: []"} {
		t.Run(list, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, map[string]string{
				".archio/project.yaml": "version: 1\nfiles:\n  glossary: terms.md\n" + list + "\n",
				"terms.md":             "# Terms\n",
			})
			out, _, err := run(t, dir, "health")
			if err != nil || out != "file glossary: terms.md ok\nok\n" {
				t.Fatalf("err=%v\n%s", err, out)
			}
		})
	}
}

func TestProjectYAMLWithNoListedFile(t *testing.T) {
	cases := map[string]string{
		"empty":               "",
		"a lone brace":        "{\n",
		"flow style":          "{version: 1, files: {arch: archio.arch.md}}\n",
		"files with no entry": "version: 1\nfiles:\nexceptions:\n  []\n",
	}
	for name, yaml := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, map[string]string{".archio/project.yaml": yaml})
			for _, command := range []string{"health", "audit"} {
				out, _, err := run(t, dir, command)
				if err == nil || out != "no files listed in .archio/project.yaml\n" {
					t.Fatalf("%s: err=%v\n%s", command, err, out)
				}
			}
		})
	}
}

func TestProjectYAMLRenderKeepsAnUnknownKeyOutOfTheLists(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".archio/project.yaml": "version: 1\nexamples: .archio/examples\nfiles:\n  arch: arch.md\nexceptions:\n  - tests\nowner: platform-team\n",
		".archio/ticket.yaml":  "movements:\n  - \"Todo -> Done\"\n",
	})
	if out, errText, err := run(t, dir, "compose", "render", "ticket"); err != nil {
		t.Fatalf("err=%v stderr=%s\n%s", err, errText, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".archio", "project.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	p := project.Read(string(data))
	if !reflect.DeepEqual(p.Exceptions, []string{"tests"}) || filePath(p, "ticket", "") != "archio.ticket.md" {
		t.Fatalf("project.yaml:\n%s", data)
	}
}
