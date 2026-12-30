package cli

import (
	"fmt"
	"strings"
	"testing"
)

func TestTSConfigShapesKeepTheirAliases(t *testing.T) {
	base := `{"compilerOptions": {"baseUrl": ".", "paths": {"@app/*": ["src/*"]}}}`
	cases := []struct {
		name  string
		files map[string]string
		specs map[string]string // import → the path it resolves to
	}{
		{"block comment and trailing comma", map[string]string{
			"tsconfig.json": "/* comment */\n{\"compilerOptions\": {\"baseUrl\": \"./\", \"paths\": {\"@app/*\": [\"src/*\"]},}}\n",
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"whole-line comment", map[string]string{
			"tsconfig.json": "{\n  // aliases\n  \"compilerOptions\": {\"baseUrl\": \".\", \"paths\": {\"@app/*\": [\"src/*\"]}}\n}\n",
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"a /* inside a string", map[string]string{
			"tsconfig.json": `{"compilerOptions":{"baseUrl":".","paths":{"@/*":["src/*"]}},"include":["src/**/*.ts"]}`,
		}, map[string]string{"@/orders/index": "src/orders/index"}},
		{"end-of-line comment", map[string]string{
			"tsconfig.json": "{\n  \"compilerOptions\": {\n    \"baseUrl\": \".\", // so @app works\n    \"paths\": { \"@app/*\": [\"src/*\"] }\n  }\n}\n",
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"a // inside a string and a comment after a trailing comma", map[string]string{
			"tsconfig.json": "{\n  \"$schema\": \"https://json.schemastore.org/tsconfig\",\n  \"compilerOptions\": {\n    \"paths\": { \"@app/*\": [\"./src/*\"] }, // the last option\n  },\n}\n",
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"a byte order mark", map[string]string{
			"tsconfig.json": "\uFEFF" + base,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"extends a relative file", map[string]string{
			"tsconfig.json":      `{ "extends": "./tsconfig.base.json" }`,
			"tsconfig.base.json": base,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"extends with no .json, baseUrl relative to that file", map[string]string{
			"tsconfig.json":     `{ "extends": "./configs/base" }`,
			"configs/base.json": `{"compilerOptions": {"baseUrl": "..", "paths": {"@app/*": ["src/*"]}}}`,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"extends a name that is also a folder", map[string]string{
			"tsconfig.json":  `{ "extends": "./base" }`,
			"base.json":      base,
			"base/README.md": "a folder next to base.json\n",
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"paths with no baseUrl are relative to the file that sets them", map[string]string{
			"tsconfig.json":              `{ "extends": "./configs/tsconfig.base.json" }`,
			"configs/tsconfig.base.json": `{"compilerOptions": {"paths": {"@app/*": ["../src/*"]}}}`,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"two steps, baseUrl from the first file and paths from the last", map[string]string{
			"tsconfig.json":      `{ "extends": "./tsconfig.app.json", "compilerOptions": {"baseUrl": "src"} }`,
			"tsconfig.app.json":  `{ "extends": "./tsconfig.base.json" }`,
			"tsconfig.base.json": `{"compilerOptions": {"baseUrl": "lib", "paths": {"@app/*": ["*"]}}}`,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"the nearest paths wins whole", map[string]string{
			"tsconfig.json":      `{ "extends": "./tsconfig.base.json", "compilerOptions": {"paths": {"@app/*": ["src/*"]}} }`,
			"tsconfig.base.json": `{"compilerOptions": {"baseUrl": ".", "paths": {"@app/*": ["lib/*"], "@old/*": ["old/*"]}}}`,
		}, map[string]string{"@app/orders/index": "src/orders/index", "@old/x": "@old/x"}},
		{"a later file in an extends list wins", map[string]string{
			"tsconfig.json": `{ "extends": ["./a.json", "./b.json"] }`,
			"a.json":        `{"compilerOptions": {"baseUrl": ".", "paths": {"@app/*": ["lib/*"]}}}`,
			"b.json":        base,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"a package in extends is not followed", map[string]string{
			"tsconfig.json": `{"extends": "@tsconfig/node20/tsconfig.json", "compilerOptions": {"baseUrl": ".", "paths": {"@app/*": ["src/*"]}}}`,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"a missing extends file is skipped, as for a package not installed yet", map[string]string{
			"tsconfig.json": `{"extends": "./node_modules/gts/tsconfig-google.json", "compilerOptions": {"baseUrl": ".", "paths": {"@app/*": ["src/*"]}}}`,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"an extends loop ends", map[string]string{
			"tsconfig.json": `{ "extends": "./a.json", "compilerOptions": {"baseUrl": "."} }`,
			"a.json":        `{ "extends": "./tsconfig.json", "compilerOptions": {"paths": {"@app/*": ["src/*"]}} }`,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"extends with backslashes", map[string]string{
			"tsconfig.json":     `{ "extends": ".\\configs\\base.json" }`,
			"configs/base.json": `{"compilerOptions": {"baseUrl": "..", "paths": {"@app/*": ["src/*"]}}}`,
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"comments in a file with CR line ends", map[string]string{
			"tsconfig.json": "{\r  // aliases\r  \"compilerOptions\": {\r    \"baseUrl\": \".\", // so @app works\r    \"paths\": { \"@app/*\": [\"src/*\"] }\r  }\r}\r",
		}, map[string]string{"@app/orders/index": "src/orders/index"}},
		{"a file that many files extend is read once", wideExtends(40), map[string]string{"@app/orders/index": "src/orders/index"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, tc.files)
			r := &importResolver{dir: dir}
			r.load()
			for spec, want := range tc.specs {
				if got := r.tsPath("src/billing/pay.ts", spec); got != want {
					t.Errorf("%s: got %s, want %s", spec, got, want)
				}
			}
		})
	}
}

// wideExtends writes a chain of 5 extends levels where each file lists the
// next file width times. Read again at each step, that is width^5 reads.
func wideExtends(width int) map[string]string {
	files := map[string]string{"l5.json": `{"compilerOptions": {"baseUrl": ".", "paths": {"@app/*": ["src/*"]}}}`}
	for level := 0; level < 5; level++ {
		name := "tsconfig.json"
		if level > 0 {
			name = fmt.Sprintf("l%d.json", level)
		}
		list := strings.TrimSuffix(strings.Repeat(fmt.Sprintf(`"./l%d.json",`, level+1), width), ",")
		files[name] = `{"extends": [` + list + `]}`
	}
	return files
}

// tsTree writes a project with two modules that may use nothing, and a
// billing file that imports orders through the alias @app.
func tsTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{
		".archio/project.yaml": importsYAML,
		"archio.audit.md":      "# Audit\n",
		"arch.md":              "# A\n\n## Allowed dependencies\n\n| Module | May use |\n| --- | --- |\n| src/billing | nothing |\n| src/orders | nothing |\n",
		"src/orders/index.ts":  "export const x = 1;\n",
		"src/billing/pay.ts":   "import { x } from \"@app/orders/index\";\nexport const y = x;\n",
	}
	for rel, body := range files {
		all[rel] = body
	}
	writeTree(t, dir, all)
	return dir
}

const tsBreak = "src/billing/pay.ts imports src/orders/index. src/billing may use: nothing in this module."

func TestTSConfigAliasBreaksAreCaught(t *testing.T) {
	cases := map[string]map[string]string{
		"a /* inside a string": {
			"tsconfig.json": `{"compilerOptions":{"baseUrl":".","paths":{"@app/*":["src/*"]}},"include":["src/**/*.ts"]}`,
		},
		"end-of-line comment": {
			"tsconfig.json": "{\n  \"compilerOptions\": {\n    \"baseUrl\": \".\", // so @app works\n    \"paths\": { \"@app/*\": [\"src/*\"] }\n  }\n}\n",
		},
		"extends": {
			"tsconfig.json":      `{ "extends": "./tsconfig.base.json" }`,
			"tsconfig.base.json": `{ "compilerOptions": { "baseUrl": ".", "paths": { "@app/*": ["src/*"] } } }`,
		},
		"extends a package file that is not installed": {
			"tsconfig.json": `{"extends": "./node_modules/gts/tsconfig-google.json", "compilerOptions": {"baseUrl": ".", "paths": {"@app/*": ["src/*"]}}}`,
		},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			out, _, err := run(t, tsTree(t, files), "audit")
			if err == nil || !strings.Contains(out, tsBreak) {
				t.Fatalf("want %q and exit 1, got err=%v:\n%s", tsBreak, err, out)
			}
			if strings.Contains(out, "cannot read") {
				t.Fatalf("unexpected cannot read line:\n%s", out)
			}
		})
	}
}

func TestTSConfigThatCannotBeReadIsNamed(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"a missing comma", map[string]string{
			"tsconfig.json": "{\n  \"compilerOptions\": {\n    \"baseUrl\": \".\"\n    \"paths\": { \"@app/*\": [\"src/*\"] }\n  }\n}\n",
		}, "cannot read tsconfig.json: line 4: invalid character"},
		{"a comment that is not closed", map[string]string{
			"tsconfig.json": "{ \"compilerOptions\": { \"baseUrl\": \".\" } } /* open\n",
		}, "cannot read tsconfig.json: line 1: invalid character"},
		{"paths that is not a list", map[string]string{
			"tsconfig.json": `{"compilerOptions": {"baseUrl": ".", "paths": {"@app/*": "src/*"}}}`,
		}, "cannot read tsconfig.json: compilerOptions.paths: each entry must be a list of strings"},
		{"a paths entry that holds a number", map[string]string{
			"tsconfig.json": `{"compilerOptions": {"baseUrl": ".", "paths": {"@app/*": [1]}}}`,
		}, "cannot read tsconfig.json: compilerOptions.paths: each entry must be a list of strings"},
		{"baseUrl that is not a string", map[string]string{
			"tsconfig.json": `{"compilerOptions": {"baseUrl": 1}}`,
		}, "cannot read tsconfig.json: compilerOptions.baseUrl: expected a string"},
		{"a file that is not an object", map[string]string{
			"tsconfig.json": `[]`,
		}, "cannot read tsconfig.json: the file is not a JSON object"},
		{"extends that is not a string", map[string]string{
			"tsconfig.json": `{"extends": 5}`,
		}, "cannot read tsconfig.json: extends is not a string or a list of strings"},
		{"a base file that does not parse", map[string]string{
			"tsconfig.json":      `{ "extends": "./tsconfig.base.json" }`,
			"tsconfig.base.json": "{\n  \"compilerOptions\": {\n",
		}, "cannot read tsconfig.base.json: line 3: unexpected end of JSON input"},
		{"a chain more than 5 levels deep", map[string]string{
			"tsconfig.json": `{ "extends": "./c1.json" }`,
			"c1.json":       `{ "extends": "./c2.json" }`,
			"c2.json":       `{ "extends": "./c3.json" }`,
			"c3.json":       `{ "extends": "./c4.json" }`,
			"c4.json":       `{ "extends": "./c5.json" }`,
			"c5.json":       `{ "extends": "./c6.json" }`,
			"c6.json":       `{"compilerOptions": {"baseUrl": "."}}`,
		}, "cannot read c5.json: extends goes more than 5 levels deep"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, _, err := run(t, tsTree(t, tc.files), "audit")
			if err == nil || !strings.Contains(out, "\n- "+tc.want) {
				t.Fatalf("want %q and exit 1, got err=%v:\n%s", tc.want, err, out)
			}
			if n := strings.Count(out, "cannot read"); n != 1 {
				t.Fatalf("want one cannot read line, got %d:\n%s", n, out)
			}
		})
	}
}

func TestTSConfigIsNeededOnlyForATypeScriptImport(t *testing.T) {
	dir := tsTree(t, map[string]string{
		"tsconfig.json":      "{ not json",
		"src/billing/pay.ts": "export const y = 1;\n",
	})
	out, _, err := run(t, dir, "audit")
	if err != nil || strings.Contains(out, "cannot read") {
		t.Fatalf("a file with no import needs no tsconfig, got err=%v:\n%s", err, out)
	}
	for name, body := range map[string]string{"empty": "", "comments only": "// nothing set yet\n"} {
		t.Run(name, func(t *testing.T) {
			out, _, err := run(t, tsTree(t, map[string]string{"tsconfig.json": body}), "audit")
			if err != nil || strings.Contains(out, "cannot read") {
				t.Fatalf("got err=%v:\n%s", err, out)
			}
		})
	}
}
