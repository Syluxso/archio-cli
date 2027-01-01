package cli

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Imports for PHP and TypeScript or JavaScript files. Each import comes back as
// a repository path when it points into this tree, so it can be matched against
// the allowed-use table. Anything else comes back as written: a PHP namespace
// with / in place of \, or a package name such as @angular/core.

// sourceLang names the import reader for a file, or "" when there is none.
// Tests and type declarations are skipped, as Go and Python tests are.
func sourceLang(rel string) string {
	base := filepath.Base(rel)
	switch filepath.Ext(rel) {
	case ".go":
		if strings.HasSuffix(base, "_test.go") {
			return ""
		}
		return "go"
	case ".py":
		if isPyTest(rel) {
			return ""
		}
		return "py"
	case ".php":
		if strings.HasSuffix(base, "Test.php") || strings.HasPrefix(filepath.ToSlash(rel), "tests/") || strings.Contains(filepath.ToSlash(rel), "/tests/") {
			return ""
		}
		return "php"
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts":
		if strings.HasSuffix(base, ".d.ts") || jsTestName.MatchString(base) {
			return ""
		}
		return "ts"
	}
	return ""
}

var jsTestName = regexp.MustCompile(`\.(spec|test)\.[cm]?[jt]sx?$`)

// importResolver reads composer.json and tsconfig.json once per audit.
type importResolver struct {
	dir     string
	loaded  bool
	psr4    []prefixMap // PHP namespace prefix → directory
	tsPaths []prefixMap // tsconfig paths alias prefix → directory
	baseURL string
	hasBase bool // tsconfig sets baseUrl, so a bare path may be in the tree
}

type prefixMap struct {
	from string
	to   string
}

func (r *importResolver) load() {
	if r.loaded {
		return
	}
	r.loaded = true
	r.psr4 = readComposerPSR4(r.dir)
	r.baseURL, r.hasBase, r.tsPaths = readTSConfig(r.dir)
}

// readComposerPSR4 returns the autoload and autoload-dev psr-4 prefixes,
// longest first.
func readComposerPSR4(dir string) []prefixMap {
	body, err := os.ReadFile(filepath.Join(dir, "composer.json"))
	if err != nil {
		return nil
	}
	var doc struct {
		Autoload struct {
			PSR4 map[string]json.RawMessage `json:"psr-4"`
		} `json:"autoload"`
		AutoloadDev struct {
			PSR4 map[string]json.RawMessage `json:"psr-4"`
		} `json:"autoload-dev"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return nil
	}
	var out []prefixMap
	for _, block := range []map[string]json.RawMessage{doc.Autoload.PSR4, doc.AutoloadDev.PSR4} {
		for ns, raw := range block {
			var one string
			var many []string
			if json.Unmarshal(raw, &one) == nil {
				many = []string{one}
			} else if json.Unmarshal(raw, &many) != nil || len(many) == 0 {
				continue
			}
			out = append(out, prefixMap{from: strings.Trim(ns, `\`), to: cleanRel(many[0])})
		}
	}
	sortLongestFirst(out)
	return out
}

// readTSConfig returns baseUrl and the paths aliases of tsconfig.json, which
// may hold comments.
func readTSConfig(dir string) (string, bool, []prefixMap) {
	body, err := os.ReadFile(filepath.Join(dir, "tsconfig.json"))
	if err != nil {
		return "", false, nil
	}
	var doc struct {
		CompilerOptions struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if json.Unmarshal([]byte(stripJSONComments(string(body))), &doc) != nil {
		return "", false, nil
	}
	base := ""
	if doc.CompilerOptions.BaseURL != "" {
		base = cleanRel(doc.CompilerOptions.BaseURL)
	}
	var aliases []prefixMap
	for alias, targets := range doc.CompilerOptions.Paths {
		if len(targets) == 0 {
			continue
		}
		to := strings.TrimSuffix(targets[0], "*")
		aliases = append(aliases, prefixMap{from: strings.TrimSuffix(alias, "*"), to: cleanRel(path.Join(base, to))})
	}
	sortLongestFirst(aliases)
	return base, doc.CompilerOptions.BaseURL != "", aliases
}

func sortLongestFirst(list []prefixMap) {
	sort.Slice(list, func(i, j int) bool {
		if len(list[i].from) != len(list[j].from) {
			return len(list[i].from) > len(list[j].from)
		}
		return list[i].from < list[j].from
	})
}

// cleanRel turns ./app/ or app into app. The tree root is "".
func cleanRel(p string) string {
	p = path.Clean(filepath.ToSlash(p))
	if p == "." || p == "/" {
		return ""
	}
	return strings.TrimPrefix(p, "./")
}

var (
	jsonLineComment  = regexp.MustCompile(`(?m)^\s*//.*$`)
	jsonBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	jsonTrailComma   = regexp.MustCompile(`,(\s*[}\]])`)
)

func stripJSONComments(text string) string {
	text = jsonBlockComment.ReplaceAllString(text, "")
	text = jsonLineComment.ReplaceAllString(text, "")
	return jsonTrailComma.ReplaceAllString(text, "$1")
}

// phpImports reads the use statements before the first class, interface,
// trait, or enum. A use inside a class body is a trait, not an import.
// Grouped uses (use App\Models\{A, B};) and aliases are read.
func (r *importResolver) phpImports(full string) ([]string, error) {
	body, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	r.load()
	text := phpBlockComment.ReplaceAllString(string(body), "")
	var imports []string
	var stmt strings.Builder
	inUse := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if !inUse {
			if strings.HasPrefix(line, "//") || (strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "#[")) {
				continue
			}
			if phpTypeDecl.MatchString(line) {
				break
			}
			if !strings.HasPrefix(line, "use ") {
				continue
			}
			inUse = true
			stmt.Reset()
		}
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		stmt.WriteString(line)
		stmt.WriteString(" ")
		if strings.Contains(line, ";") {
			inUse = false
			for _, name := range phpUseNames(stmt.String()) {
				imports = append(imports, r.phpPath(name))
			}
		}
	}
	return imports, nil
}

var (
	phpBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	phpTypeDecl     = regexp.MustCompile(`^((final|abstract|readonly)\s+)*(class|interface|trait|enum)\s`)
)

// phpUseNames returns the full names in one use statement, without a leading \.
func phpUseNames(stmt string) []string {
	stmt = strings.TrimSpace(stmt)
	stmt = strings.TrimPrefix(stmt, "use ")
	stmt, _, _ = strings.Cut(stmt, ";")
	stmt = strings.TrimSpace(stmt)
	for _, kind := range []string{"function ", "const "} {
		stmt = strings.TrimPrefix(stmt, kind)
	}
	prefix := ""
	if open := strings.Index(stmt, "{"); open >= 0 {
		prefix = strings.TrimSpace(stmt[:open])
		stmt = strings.TrimSuffix(strings.TrimSpace(stmt[open+1:]), "}")
	}
	var names []string
	for _, part := range strings.Split(stmt, ",") {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		name := fields[0]
		if name == "function" || name == "const" {
			if len(fields) < 2 {
				continue
			}
			name = fields[1]
		}
		name = strings.Trim(prefix+name, `\ `)
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

// phpPath maps a class name to its file path through composer psr-4, without
// the .php. A name no prefix claims comes back with / in place of \.
func (r *importResolver) phpPath(name string) string {
	for _, m := range r.psr4 {
		if name == m.from || strings.HasPrefix(name, m.from+`\`) {
			rest := strings.TrimPrefix(strings.TrimPrefix(name, m.from), `\`)
			return cleanRel(path.Join(m.to, strings.ReplaceAll(rest, `\`, "/")))
		}
	}
	return strings.ReplaceAll(name, `\`, "/")
}

// tsImports reads import and export ... from, side-effect imports, import(),
// and require(). Comments are removed first.
func (r *importResolver) tsImports(full, rel string) ([]string, error) {
	body, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	r.load()
	text := jsComments.ReplaceAllStringFunc(stripBOM(body), func(m string) string {
		if strings.HasPrefix(m, "/") {
			return ""
		}
		return m // a string literal holding // or /*
	})
	var imports []string
	for _, re := range []*regexp.Regexp{jsFrom, jsBare, jsCall} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			imports = append(imports, r.tsPath(rel, m[1]))
		}
	}
	return imports, nil
}

var (
	// A string literal is matched too, so a // inside quotes is kept.
	jsComments = regexp.MustCompile("(?s)'(?:[^'\\\\\\n]|\\\\.)*'|\"(?:[^\"\\\\\\n]|\\\\.)*\"|`(?:[^`\\\\]|\\\\.)*`|/\\*.*?\\*/|//[^\\n]*")
	jsFrom     = regexp.MustCompile(`(?m)^\s*(?:import|export)\s[^;'"]*?\sfrom\s*['"]([^'"]+)['"]`)
	jsBare     = regexp.MustCompile(`(?m)^\s*import\s*['"]([^'"]+)['"]`)
	jsCall     = regexp.MustCompile(`\b(?:import|require)\s*\(\s*['"]([^'"]+)['"]\s*\)`)
)

// tsPath resolves a specifier: a relative path against the file, a tsconfig
// paths alias, or a baseUrl path that exists. A package name comes back as
// written.
func (r *importResolver) tsPath(rel, spec string) string {
	if strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") || spec == "." || spec == ".." {
		return cleanRel(path.Join(path.Dir(filepath.ToSlash(rel)), spec))
	}
	for _, m := range r.tsPaths {
		if spec == strings.TrimSuffix(m.from, "/") || strings.HasPrefix(spec, m.from) {
			return cleanRel(path.Join(m.to, strings.TrimPrefix(spec, m.from)))
		}
	}
	if r.hasBase {
		candidate := path.Join(r.baseURL, spec)
		if existsAsSource(filepath.Join(r.dir, filepath.FromSlash(candidate))) {
			return cleanRel(candidate)
		}
	}
	return spec
}

func existsAsSource(full string) bool {
	if info, err := os.Stat(full); err == nil && info.IsDir() {
		return true
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".mts"} {
		if _, err := os.Stat(full + ext); err == nil {
			return true
		}
	}
	return false
}
