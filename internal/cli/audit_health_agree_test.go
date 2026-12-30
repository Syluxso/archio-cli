package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Syluxso/archio-cli/internal/project"
)

// agreeArch is an arch file with every section health requires.
// invariants and allowed are the heading lines of the two sections that
// audit reads.
func agreeArch(invariants, allowed string) string {
	return "# Arch\n\n## Bird's-eye view\n\nx\n\n## Runtime shape\n\nx\n\n## Module map\n\nx\n\n" +
		invariants + "\n\n1. The only `main` package is `cmd/app`.\n\n" +
		allowed + "\n\n| Module | May use |\n| --- | --- |\n| cmd/app | nothing in this module |\n\n" +
		"## Where a new thing goes\n\nx\n\n## Entrance points\n\nx\n"
}

const agreeForbidden = "Allowed dependencies. cmd/app/use.go imports github.com/other/sdk. cmd/app may use: nothing in this module."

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
// arch file when arch is not empty, and the audit file when withAudit is
// true. forbidden adds an import the allowed-use table does not allow.
func writeAgreeFixture(t *testing.T, dir string, p project.Project, arch string, withAudit, forbidden bool) {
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
	if forbidden {
		files["cmd/app/use.go"] = "package main\n\nimport \"github.com/other/sdk\"\n"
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
			writeAgreeFixture(t, dir, p, tc.arch, tc.withAudit, false)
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

// Health and audit find the same Allowed dependencies section. When health
// prints it ok, audit reads the table. When health prints it missing,
// audit prints the same missing line, because checks: lists allowed.
func TestHealthAndAuditReadTheSameHeadings(t *testing.T) {
	forms := []struct {
		name  string
		line  string
		found bool
	}{
		{"one space", "## Allowed dependencies", true},
		{"two spaces", "##  Allowed dependencies", true},
		{"tab", "##\tAllowed dependencies", true},
		{"trailing spaces", "## Allowed dependencies  ", true},
		{"indented", "   ## Allowed dependencies", true},
		{"name on the next line", "##\nAllowed dependencies", false},
	}
	for _, form := range forms {
		t.Run(form.name, func(t *testing.T) {
			dir := t.TempDir()
			p := agreeProject("arch", "audit", "glossary")
			p.Checks = []string{"rules", "allowed"}
			writeAgreeFixture(t, dir, p, agreeArch("## Invariants", form.line), true, true)
			health, _, healthErr := run(t, dir, "health")
			audit, _, auditErr := run(t, dir, "audit")
			if auditErr == nil {
				t.Fatalf("audit exited 0:\n%s\nhealth:\n%s", audit, health)
			}
			if form.found {
				if healthErr != nil || !strings.Contains(health, "\nsection arch: Allowed dependencies ok\n") {
					t.Fatalf("health err=%v:\n%s", healthErr, health)
				}
				if !strings.Contains(audit, "- "+agreeForbidden+"\n") {
					t.Fatalf("audit does not name the import:\n%s", audit)
				}
				return
			}
			missing := "missing section arch: Allowed dependencies\n"
			if healthErr == nil || !strings.Contains(health, "\n"+missing) {
				t.Fatalf("health err=%v:\n%s", healthErr, health)
			}
			if !strings.Contains(audit, "- "+missing) || strings.Contains(audit, agreeForbidden) {
				t.Fatalf("audit:\n%s\nhealth:\n%s", audit, health)
			}
		})
	}
}

// The rules check reads an Invariants heading written with two spaces or
// a tab, as health does.
func TestAuditReadsInvariantsAfterTwoSpacesOrATab(t *testing.T) {
	for name, line := range map[string]string{"two spaces": "##  Invariants", "tab": "##\tInvariants"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeAgreeFixture(t, dir, agreeProject("arch", "audit", "glossary"), agreeArch(line, "## Allowed dependencies"), true, false)
			if err := os.MkdirAll(filepath.Join(dir, "cmd", "other"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "cmd", "other", "main.go"), []byte("package main\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out, _, err := run(t, dir, "audit")
			if err == nil || !strings.Contains(out, "rules (1 of 1 checkable)") || !strings.Contains(out, "cmd/other/main.go is package main.") {
				t.Fatalf("err=%v\n%s", err, out)
			}
		})
	}
}

// A section that a listed check needs, or a mapped section, gives the
// missing line health prints. Otherwise audit skips the check with no
// line, as the README says.
func TestAuditNamesAMissingSectionAsHealthDoes(t *testing.T) {
	alias := []project.Alias{{Key: "arch", Want: "Allowed dependencies", Have: "Module dependencies"}}
	noTable := agreeArch("## Invariants", "## Use table")
	cases := []struct {
		name     string
		arch     string
		checks   []string
		headings []project.Alias
		except   []string
		want     string // the line health and audit both print, or ""
	}{
		{
			name: "allowed listed", arch: noTable, checks: []string{"rules", "allowed"},
			want: "missing section arch: Allowed dependencies",
		},
		{
			name: "rules listed", arch: agreeArch("## Rules", "## Allowed dependencies"), checks: []string{"rules"},
			want: "missing section arch: Invariants",
		},
		{
			name: "allowed mapped and listed", arch: noTable, checks: []string{"rules", "allowed"}, headings: alias,
			want: "missing section arch: Allowed dependencies (Module dependencies)",
		},
		{
			name: "allowed mapped, no checks list", arch: noTable, headings: alias,
			want: "missing section arch: Allowed dependencies (Module dependencies)",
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
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := agreeProject("arch", "audit", "glossary")
			p.Checks = tc.checks
			p.Headings = tc.headings
			p.Exceptions = tc.except
			writeAgreeFixture(t, dir, p, tc.arch, true, false)
			out, _, err := run(t, dir, "audit")
			if tc.want == "" {
				if err != nil || strings.Contains(out, "missing section") || !strings.HasSuffix(out, "\nok\n") {
					t.Fatalf("err=%v\n%s", err, out)
				}
				return
			}
			if err == nil || !strings.Contains(out, "\n- "+tc.want+"\n") || strings.Count(out, "missing section") != 1 {
				t.Fatalf("audit does not print %q once, err=%v:\n%s", tc.want, err, out)
			}
			health, _, err := run(t, dir, "health")
			if err == nil || !strings.Contains(health, "\n"+tc.want+"\n") {
				t.Fatalf("health does not print %q, err=%v:\n%s", tc.want, err, health)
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
	writeAgreeFixture(t, dir, p, agreeArch("## Invariants", "## Use table"), true, false)
	out, _, err := run(t, dir, "audit")
	if err != nil || strings.Contains(out, "missing section") || !strings.HasSuffix(out, "\nok\n") {
		t.Fatalf("audit err=%v\n%s", err, out)
	}
	health, _, err := run(t, dir, "health")
	if err != nil || strings.Contains(health, "Allowed dependencies") {
		t.Fatalf("health err=%v\n%s", err, health)
	}
}
