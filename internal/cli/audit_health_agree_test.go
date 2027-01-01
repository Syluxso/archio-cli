package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Syluxso/archio-cli/internal/project"
)

const agreeTable = "| Module | May use |\n| --- | --- |\n| cmd/app | nothing in this module |\n\n"

// agreeArch is an arch file with a heading for every section health
// requires. invariants and allowed are the heading lines of the two
// sections audit reads. A rule follows invariants and a table follows
// allowed.
func agreeArch(invariants, allowed string) string {
	var b strings.Builder
	b.WriteString("# Arch\n\n")
	wroteAllowed := false
	for _, section := range sections["arch"] {
		switch section {
		case "Invariants":
			b.WriteString(invariants + "\n\n1. The only `main` package is `cmd/app`.\n\n")
		case "Allowed dependencies":
			b.WriteString(allowed + "\n\n" + agreeTable)
			wroteAllowed = true
		default:
			b.WriteString("## " + section + "\n\nx\n\n")
		}
	}
	if !wroteAllowed {
		b.WriteString(allowed + "\n\n" + agreeTable)
	}
	return b.String()
}

const agreeForbidden = "Allowed dependencies. cmd/app/use.go imports github.com/other/sdk. cmd/app may use: nothing in this module."

// forbiddenImport is an import the allowed-use table does not allow.
var forbiddenImport = map[string]string{"cmd/app/use.go": "package main\n\nimport \"github.com/other/sdk\"\n"}

// secondMain is a main package outside cmd/app, which breaks rule 1.
var secondMain = map[string]string{"cmd/other/main.go": "package main\n"}

// agreeRequired reports whether health requires section in the arch file.
func agreeRequired(section string) bool {
	for _, want := range sections["arch"] {
		if want == section {
			return true
		}
	}
	return false
}

// agreeProject lists the given file keys with the default paths.
func agreeProject(keys ...string) project.Project {
	paths := map[string]string{
		"arch":     "archio.arch.md",
		"audit":    "archio.audit.md",
		"glossary": "archio.glossary.md",
	}
	p := project.Project{Version: 1, Examples: ".archio/examples"}
	for _, key := range keys {
		p.Files = append(p.Files, project.File{Key: key, Path: paths[key]})
	}
	return p
}

// writeAgreeFixture writes project.yaml from p, a glossary, cmd/app, the
// arch file when arch is not empty, the audit file when withAudit is
// true, and the extra files.
func writeAgreeFixture(t *testing.T, dir string, p project.Project, arch string, withAudit bool, extra map[string]string) {
	t.Helper()
	files := map[string]string{
		".archio/project.yaml": project.Write(p),
		"archio.glossary.md":   "# Glossary\n\n## Command\n\nOne action.\n",
		"cmd/app/main.go":      "package main\n",
	}
	if arch != "" {
		files["archio.arch.md"] = arch
	}
	if withAudit {
		files["archio.audit.md"] = "# Audit\n\n## Compliance\n\nx\n\n## Slop\n\nx\n\n## Questions\n\nx\n\n## Report\n\nx\n"
	}
	for rel, body := range extra {
		files[rel] = body
	}
	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A missing arch or audit file is a finding only when its key is in
// files:, no exception names it, and a check that reads it is on.
func TestAuditNamesAMissingFileOnlyWhenACheckReadsIt(t *testing.T) {
	arch := agreeArch("## Invariants", "## Allowed dependencies")
	cases := []struct {
		name      string
		keys      []string
		except    []string
		checks    []string
		arch      string
		withAudit bool
		want      string // a line audit prints, or ""
		notWant   string // a line audit does not print, or ""
		ok        bool   // audit prints ok and exits 0
		healthOK  bool   // health prints ok and exits 0 on the same files
	}{
		{
			name: "no audit key, audit excepted, checks rules and allowed",
			keys: []string{"arch", "glossary"}, except: []string{"audit"}, checks: []string{"rules", "allowed"},
			arch: arch, notWant: "missing file audit", ok: true, healthOK: true,
		},
		{
			name: "no audit key, audit excepted, checks rules",
			keys: []string{"arch", "glossary"}, except: []string{"audit"}, checks: []string{"rules"},
			arch: arch, notWant: "missing file audit", ok: true, healthOK: true,
		},
		{
			name: "no audit key",
			keys: []string{"arch", "glossary"},
			arch: arch, notWant: "missing file audit", ok: true, healthOK: true,
		},
		{
			name: "audit key excepted",
			keys: []string{"arch", "audit", "glossary"}, except: []string{"audit"},
			arch: arch, notWant: "missing file audit", ok: true, healthOK: true,
		},
		{
			name: "audit key, no listed check reads it",
			keys: []string{"arch", "audit", "glossary"}, checks: []string{"rules", "allowed"},
			arch: arch, notWant: "missing file audit", ok: true,
		},
		{
			name: "audit key, files check on",
			keys: []string{"arch", "audit", "glossary"},
			arch: arch, want: "- missing file audit: archio.audit.md\n",
		},
		{
			name: "arch key excepted",
			keys: []string{"arch", "audit", "glossary"}, except: []string{"arch"},
			withAudit: true, notWant: "missing file arch",
		},
		{
			name:      "arch key, rules check on",
			keys:      []string{"arch", "audit", "glossary"},
			withAudit: true, want: "- missing file arch: archio.arch.md\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := agreeProject(tc.keys...)
			p.Exceptions = tc.except
			p.Checks = tc.checks
			writeAgreeFixture(t, dir, p, tc.arch, tc.withAudit, nil)
			out, _, err := run(t, dir, "audit")
			if tc.want != "" && !strings.Contains(out, tc.want) {
				t.Fatalf("audit does not print %q:\n%s", tc.want, out)
			}
			if tc.notWant != "" && strings.Contains(out, tc.notWant) {
				t.Fatalf("audit prints %q:\n%s", tc.notWant, out)
			}
			if tc.ok && (err != nil || !strings.HasSuffix(out, "\nok\n")) {
				t.Fatalf("audit err=%v, want ok:\n%s", err, out)
			}
			if !tc.ok && err == nil {
				t.Fatalf("audit exited 0:\n%s", out)
			}
			if tc.healthOK {
				health, _, err := run(t, dir, "health")
				if err != nil || !strings.HasSuffix(health, "\nok\n") {
					t.Fatalf("health err=%v, want ok:\n%s", err, health)
				}
			}
		})
	}
}

// Health and audit find the same Invariants section. When health prints
// it ok, audit runs the rule. When health prints it missing, audit prints
// the same missing line, because checks: lists rules.
func TestHealthAndAuditReadTheSameHeadings(t *testing.T) {
	forms := []struct {
		name  string
		line  string
		found bool
	}{
		{"one space", "## Invariants", true},
		{"two spaces", "##  Invariants", true},
		{"tab", "##\tInvariants", true},
		{"trailing spaces", "## Invariants  ", true},
		{"indented", "   ## Invariants", true},
		{"name on the next line", "##\nInvariants", false},
	}
	for _, form := range forms {
		t.Run(form.name, func(t *testing.T) {
			dir := t.TempDir()
			p := agreeProject("arch", "audit", "glossary")
			p.Checks = []string{"rules", "allowed"}
			writeAgreeFixture(t, dir, p, agreeArch(form.line, "## Allowed dependencies"), true, secondMain)
			health, _, healthErr := run(t, dir, "health")
			audit, _, auditErr := run(t, dir, "audit")
			if auditErr == nil {
				t.Fatalf("audit exited 0:\n%s\nhealth:\n%s", audit, health)
			}
			if form.found {
				if healthErr != nil || !strings.Contains(health, "\nsection arch: Invariants ok\n") {
					t.Fatalf("health err=%v:\n%s", healthErr, health)
				}
				if !strings.Contains(audit, "rules (1 of 1 checkable)") || !strings.Contains(audit, "cmd/other/main.go is package main.") {
					t.Fatalf("audit does not run the rule:\n%s", audit)
				}
				return
			}
			missing := "missing section arch: Invariants\n"
			if healthErr == nil || !strings.Contains(health, "\n"+missing) {
				t.Fatalf("health err=%v:\n%s", healthErr, health)
			}
			if !strings.Contains(audit, "- "+missing) || strings.Contains(audit, "is package main.") {
				t.Fatalf("audit:\n%s\nhealth:\n%s", audit, health)
			}
		})
	}
}

// The allowed check reads its table under a heading written with two
// spaces or a tab after "##", while health prints ok on the same files.
func TestAuditReadsTheAllowedTableAfterTwoSpacesOrATab(t *testing.T) {
	for name, line := range map[string]string{"two spaces": "##  Allowed dependencies", "tab": "##\tAllowed dependencies"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			p := agreeProject("arch", "audit", "glossary")
			p.Checks = []string{"rules", "allowed"}
			writeAgreeFixture(t, dir, p, agreeArch("## Invariants", line), true, forbiddenImport)
			health, _, err := run(t, dir, "health")
			if err != nil || !strings.HasSuffix(health, "\nok\n") {
				t.Fatalf("health err=%v, want ok:\n%s", err, health)
			}
			out, _, err := run(t, dir, "audit")
			if err == nil || !strings.Contains(out, "allowed (1 rows)") || !strings.Contains(out, "- "+agreeForbidden+"\n") {
				t.Fatalf("err=%v\n%s", err, out)
			}
		})
	}
}

// A section that a listed check needs, or a mapped section, gives the
// missing line health prints. Otherwise audit skips the check with no
// line, as the README says. A section health does not require gives no
// line either, and neither does an arch file that files: does not list.
func TestAuditNamesAMissingSectionAsHealthDoes(t *testing.T) {
	allowedAlias := []project.Alias{{Key: "arch", Want: "Allowed dependencies", Have: "Module dependencies"}}
	rulesAlias := []project.Alias{{Key: "arch", Want: "Invariants", Have: "Rules"}}
	noTable := agreeArch("## Invariants", "## Use table")
	cases := []struct {
		name     string
		keys     []string // the files: keys, or nil for arch, audit, glossary
		arch     string
		checks   []string
		headings []project.Alias
		except   []string
		section  string // the required section the line names
		want     string // the line health and audit both print, or ""
		healthOK bool   // with want "": health prints ok and exits 0 too
	}{
		{
			name: "allowed listed", arch: noTable, checks: []string{"rules", "allowed"},
			section: "Allowed dependencies", want: "missing section arch: Allowed dependencies",
		},
		{
			name: "rules listed", arch: agreeArch("## Rules", "## Allowed dependencies"), checks: []string{"rules"},
			section: "Invariants", want: "missing section arch: Invariants",
		},
		{
			name: "allowed mapped and listed", arch: noTable, checks: []string{"rules", "allowed"}, headings: allowedAlias,
			section: "Allowed dependencies", want: "missing section arch: Allowed dependencies (Module dependencies)",
		},
		{
			name: "allowed mapped, no checks list", arch: noTable, headings: allowedAlias,
			section: "Allowed dependencies", want: "missing section arch: Allowed dependencies (Module dependencies)",
		},
		{
			name: "rules mapped, no checks list", arch: agreeArch("## Other", "## Allowed dependencies"), headings: rulesAlias,
			section: "Invariants", want: "missing section arch: Invariants (Rules)",
		},
		{
			name: "neither listed nor mapped", arch: noTable,
		},
		{
			name: "allowed listed, section excepted", arch: noTable, checks: []string{"rules", "allowed"},
			except: []string{"arch:Allowed dependencies"},
		},
		{
			name: "allowed listed, arch excepted", arch: noTable, checks: []string{"rules", "allowed"},
			except: []string{"arch"},
		},
		{
			name: "rules listed, no arch key", keys: []string{"audit", "glossary"},
			arch: agreeArch("## Rules", "## Allowed dependencies"), checks: []string{"rules", "allowed"},
			healthOK: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := tc.want
			if want != "" && !agreeRequired(tc.section) {
				want = ""
			}
			keys := tc.keys
			if keys == nil {
				keys = []string{"arch", "audit", "glossary"}
			}
			dir := t.TempDir()
			p := agreeProject(keys...)
			p.Checks = tc.checks
			p.Headings = tc.headings
			p.Exceptions = tc.except
			writeAgreeFixture(t, dir, p, tc.arch, true, nil)
			out, _, err := run(t, dir, "audit")
			if want == "" {
				if err != nil || strings.Contains(out, "missing section") || !strings.HasSuffix(out, "\nok\n") {
					t.Fatalf("err=%v\n%s", err, out)
				}
				if tc.healthOK {
					health, _, err := run(t, dir, "health")
					if err != nil || !strings.HasSuffix(health, "\nok\n") {
						t.Fatalf("health err=%v, want ok:\n%s", err, health)
					}
				}
				return
			}
			if err == nil || !strings.Contains(out, "\n- "+want+"\n") || strings.Count(out, "missing section") != 1 {
				t.Fatalf("audit does not print %q once, err=%v:\n%s", want, err, out)
			}
			health, _, err := run(t, dir, "health")
			if err == nil || !strings.Contains(health, "\n"+want+"\n") {
				t.Fatalf("health does not print %q, err=%v:\n%s", want, err, health)
			}
		})
	}
}

// Audit names a missing section only when health requires it, so the two
// still agree when the list of required arch sections changes.
func TestAuditSkipsASectionHealthDoesNotRequire(t *testing.T) {
	saved := sections["arch"]
	t.Cleanup(func() { sections["arch"] = saved })
	var kept []string
	for _, section := range saved {
		if section != "Allowed dependencies" {
			kept = append(kept, section)
		}
	}
	sections["arch"] = kept
	dir := t.TempDir()
	p := agreeProject("arch", "audit", "glossary")
	p.Checks = []string{"rules", "allowed"}
	writeAgreeFixture(t, dir, p, agreeArch("## Invariants", "## Use table"), true, nil)
	out, _, err := run(t, dir, "audit")
	if err != nil || strings.Contains(out, "missing section") || !strings.HasSuffix(out, "\nok\n") {
		t.Fatalf("audit err=%v\n%s", err, out)
	}
	health, _, err := run(t, dir, "health")
	if err != nil || strings.Contains(health, "Allowed dependencies") {
		t.Fatalf("health err=%v\n%s", err, health)
	}
}
