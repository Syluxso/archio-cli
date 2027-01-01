package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Python import reader must see what Python's ast module sees: no import
// inside a string, and every import after a string, wherever the string
// opens. A UTF-8 byte order mark at the start of a file changes no result.

const pyStringsYAML = "version: 1\nexamples: .archio/examples\nfiles:\n  arch: arch.md\n  audit: audit.md\nexceptions:\n  []\n"

const pyStringsAudit = "# Audit\n\n## Compliance\n\n## Slop\n\n## Questions\n\n## Report\n"

const pyStringsArch = "# A\n\n## Allowed dependencies\n\n| Module | May use |\n| --- | --- |\n" +
	"| app/core | nothing |\n| app/billing | app/core |\n| app/mail | nothing |\n"

const pyStringsLine = "Allowed dependencies. app/core/a.py imports app/billing. app/core may use: nothing in this module."

func TestPythonImportAfterAString(t *testing.T) {
	cases := map[string]string{
		"no string":               "def f():\n    from app.billing import y\n",
		"docstring at line start": "def f():\n    \"\"\"Doc.\n    more\n    \"\"\"\n    from app.billing import y\n",
		"string opened mid-line":  "PROMPT = \"\"\"\\\nsome words\n\"\"\"\n\n\ndef f():\n    from app.billing import y\n",
		"sql string":              "QUERY = text(\"\"\"\n    select 1\n\"\"\")\n\n\ndef g():\n    from app.billing import y\n",
		"single quotes":           "QUERY = text('''\n    select 1\n''')\nfrom app.billing import y\n",
		"byte order mark":         "\uFEFFfrom app.billing import y\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, map[string]string{
				".archio/project.yaml": pyStringsYAML,
				"audit.md":             pyStringsAudit,
				"arch.md":              pyStringsArch,
				"app/core/a.py":        body,
			})
			out, _, err := run(t, dir, "audit")
			if err == nil || !strings.Contains(out, pyStringsLine) {
				t.Fatalf("err=%v\n%s", err, out)
			}
		})
	}
}

// pyASTFixture holds the string shapes the reader must step over. The want
// list in TestPyImportsMatchPythonAST is what Python's ast module returns for
// this file as app/core/a.py, with each module written as archio writes it.
const pyASTFixture = `"""Module docstring on one line."""
import os
"""A docstring opened at the line start
from inside.a.docstring import x
"""
from app.billing import y

PROMPT = """\
from here on, this line is prose.
"""
import app.mail


def f():
    '''Function docstring.'''
    SQL = text('''
        select 1
    ''')
    from app.core import z
    MARK = '"""'  # a triple quote inside a one-quote string
    from app.mail.service import send
    HASH = "#"; NOTE = """opened after a hash in a string
from inside.a.string import x
"""
    import app.audit as audit_log
    ESCAPED = """a \""" inside"""
    from .sibling import thing
    COUNT = 1  # a """ inside a comment
    import json, app.reports
`

func TestPyImportsMatchPythonAST(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.py")
	if err := os.WriteFile(path, []byte(pyASTFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := pyImports(path, "app/core/a.py")
	if err != nil {
		t.Fatal(err)
	}
	want := "os,app/billing,app/mail,app/core,app/mail/service,app/audit,app/core/sibling,json,app/reports"
	if strings.Join(got, ",") != want {
		t.Fatalf("got  %s\nwant %s", strings.Join(got, ","), want)
	}
}

func TestTypeScriptImportAfterAByteOrderMark(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".archio/project.yaml": pyStringsYAML,
		"audit.md":             pyStringsAudit,
		"arch.md":              "# A\n\n## Allowed dependencies\n\n| Module | May use |\n| --- | --- |\n| src/core | nothing |\n| src/pages | src/core |\n",
		"src/pages/home.ts":    "export const p = 1;\n",
		"src/core/a.ts":        "\uFEFFimport { p } from '../pages/home';\n",
	})
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, "src/core/a.ts imports src/pages/home. src/core may use: nothing in this module.") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestProjectFileAfterAByteOrderMark(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".archio/project.yaml": "\uFEFFmodule_root: app\n" + pyStringsYAML,
		"audit.md":             pyStringsAudit,
		"arch.md":              "# A\n\n## Allowed dependencies\n\n| Module | May use |\n| --- | --- |\n| core | nothing |\n| billing | core |\n",
		"app/core/a.py":        "from app.billing import y\n",
	})
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, pyStringsLine) {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestArchFileAfterAByteOrderMark(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		".archio/project.yaml": pyStringsYAML,
		"audit.md":             pyStringsAudit,
		"arch.md": "\uFEFF## Allowed dependencies\n\n| Module | May use |\n| --- | --- |\n| app/core | nothing |\n| app/billing | app/core |\n" +
			"\n## Invariants\n\n1. The only `main` package is `cmd/app`.\n",
		"app/core/a.py": "from app.billing import y\n",
	})
	out, _, err := run(t, dir, "audit")
	if err == nil || !strings.Contains(out, pyStringsLine) {
		t.Fatalf("err=%v\n%s", err, out)
	}
}
