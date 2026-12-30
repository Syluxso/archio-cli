package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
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
	hasBase bool  // tsconfig sets baseUrl, so a bare path may be in the tree
	tsErr   error // a tsconfig file exists but cannot be read
	tsUsed  bool  // a TypeScript import was resolved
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
	r.baseURL, r.hasBase, r.tsPaths, r.tsErr = readTSConfig(r.dir)
}

// configProblems names a tsconfig file that cannot be read, once a
// TypeScript import needed it.
func (r *importResolver) configProblems() []string {
	if r.tsErr == nil || !r.tsUsed {
		return nil
	}
	return []string{r.tsErr.Error()}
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
// may hold comments and trailing commas and may extend other files. With no
// tsconfig.json there is nothing to read and no error.
func readTSConfig(dir string) (string, bool, []prefixMap, error) {
	set := tsSettings{seen: map[string]bool{}}
	if err := set.read(dir, "tsconfig.json", 0); err != nil {
		return "", false, nil, err
	}
	// Paths are relative to baseUrl, or with no baseUrl to the file that sets them.
	root := set.pathsDir
	if set.hasBase {
		root = set.baseURL
	}
	var aliases []prefixMap
	for alias, targets := range set.paths {
		if len(targets) == 0 {
			continue
		}
		to := strings.TrimSuffix(targets[0], "*")
		aliases = append(aliases, prefixMap{from: strings.TrimSuffix(alias, "*"), to: cleanRel(path.Join(root, to))})
	}
	sortLongestFirst(aliases)
	return set.baseURL, set.hasBase, aliases, nil
}

// maxExtends is how deep a chain of tsconfig extends is followed.
const maxExtends = 5

// tsSettings holds baseUrl and paths from a tsconfig file and the files it
// extends. As in tsc, the nearest file that sets one of them wins, and paths
// is taken whole, not merged.
type tsSettings struct {
	baseURL  string // a repository path
	hasBase  bool
	paths    map[string][]string
	pathsDir string          // the folder of the file that sets paths
	seen     map[string]bool // files already read; a second read has a lower precedence and changes nothing
}

// read reads one tsconfig file, rel to dir, then the files it extends by a
// relative path. A package name in extends is not followed. A file that is
// not there, such as one in a package that is not installed yet, is skipped.
func (s *tsSettings) read(dir, rel string, depth int) error {
	s.seen[rel] = true
	body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return fmt.Errorf("cannot read %s: %v", rel, err)
	}
	var doc struct {
		Extends         json.RawMessage `json:"extends"`
		CompilerOptions struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	text := stripJSONComments(strings.TrimPrefix(string(body), "\uFEFF"))
	if strings.TrimSpace(text) == "" {
		text = "{}"
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return fmt.Errorf("cannot read %s: %s", rel, jsonProblem(text, err))
	}
	here := path.Dir(rel)
	if !s.hasBase && doc.CompilerOptions.BaseURL != "" {
		s.baseURL, s.hasBase = cleanRel(path.Join(here, doc.CompilerOptions.BaseURL)), true
	}
	if s.paths == nil && doc.CompilerOptions.Paths != nil {
		s.paths, s.pathsDir = doc.CompilerOptions.Paths, here
	}
	var bases []string
	if len(doc.Extends) > 0 && json.Unmarshal(doc.Extends, &bases) != nil {
		var one string
		if json.Unmarshal(doc.Extends, &one) != nil {
			return fmt.Errorf("cannot read %s: extends is not a string or a list of strings", rel)
		}
		bases = []string{one}
	}
	// A later file in an extends list wins over an earlier one.
	for i := len(bases) - 1; i >= 0; i-- {
		base := strings.ReplaceAll(bases[i], `\`, "/") // tsc reads .\base.json as ./base.json
		if !strings.HasPrefix(base, "./") && !strings.HasPrefix(base, "../") {
			continue
		}
		next := path.Join(here, base)
		if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(next))); (err != nil || info.IsDir()) && !strings.HasSuffix(next, ".json") {
			next += ".json"
		}
		if s.seen[next] {
			continue // so a loop ends, and a file that many files extend is read once
		}
		if depth == maxExtends {
			return fmt.Errorf("cannot read %s: extends goes more than %d levels deep", rel, maxExtends)
		}
		if err := s.read(dir, next, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// jsonProblem adds the line number to a JSON syntax error, and names the
// setting of a value with the wrong type.
func jsonProblem(text string, err error) string {
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) && syntax.Offset <= int64(len(text)) {
		return fmt.Sprintf("line %d: %v", 1+strings.Count(text[:syntax.Offset], "\n"), err)
	}
	var wrong *json.UnmarshalTypeError
	if errors.As(err, &wrong) && wrong.Type != nil {
		// Newer Go versions add the alias and the list index to Field, so a
		// value inside paths is named by paths alone.
		switch {
		case wrong.Field == "":
			return "the file is not a JSON object"
		case strings.HasPrefix(wrong.Field, "compilerOptions.paths") && wrong.Type.Kind() != reflect.Map:
			return "compilerOptions.paths: each entry must be a list of strings"
		case wrong.Type.Kind() == reflect.String:
			return wrong.Field + ": expected a string"
		}
		return wrong.Field + ": expected an object"
	}
	return err.Error()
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

// stripJSONComments turns the JSON that tsconfig.json allows into plain JSON.
// Comments and trailing commas become spaces, outside strings only, so a /*
// or // inside a string is kept and a parse error keeps its line number.
func stripJSONComments(text string) string {
	b := []byte(text)
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '"':
			i = jsonStringEnd(b, i)
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '/':
			for ; i < len(b) && b[i] != '\n' && b[i] != '\r'; i++ {
				b[i] = ' '
			}
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '*':
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return string(b) // an open comment is left for the parser to refuse
			}
			stop := i + 2 + end + 2
			for ; i < stop; i++ {
				if b[i] != '\n' {
					b[i] = ' '
				}
			}
			i--
		}
	}
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '"':
			i = jsonStringEnd(b, i)
		case ',':
			next := i + 1
			for next < len(b) && strings.IndexByte(" \t\r\n", b[next]) >= 0 {
				next++
			}
			if next < len(b) && (b[next] == '}' || b[next] == ']') {
				b[i] = ' '
			}
		}
	}
	return string(b)
}

// jsonStringEnd returns the index of the quote that closes the string opened
// at start, or the last index when the string is not closed.
func jsonStringEnd(b []byte, start int) int {
	for i := start + 1; i < len(b); i++ {
		switch b[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return len(b) - 1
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
	text := jsComments.ReplaceAllStringFunc(string(body), func(m string) string {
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
	r.tsUsed = true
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
