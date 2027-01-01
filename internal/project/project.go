// Package project reads and writes .archio/project.yaml.
package project

import (
	"strconv"
	"strings"
)

// File is one path the health check looks for.
type File struct {
	Key  string
	Path string
}

// Alias maps a required heading to the heading a repository already uses.
type Alias struct {
	Key  string
	Want string
	Have string
}

// Project is the yaml init writes.
type Project struct {
	Version    int
	Examples   string
	ModuleRoot string
	Files      []File
	Exceptions []string
	Headings   []Alias
	Checks     []string
	TermsFrom  []string
}

// Default is the project init writes when no yaml exists yet.
func Default() Project {
	return Project{
		Version:  1,
		Examples: ".archio/examples",
		Files: []File{
			{Key: "arch", Path: "archio.arch.md"},
			{Key: "audit", Path: "archio.audit.md"},
			{Key: "glossary", Path: "archio.glossary.md"},
			{Key: "tests", Path: "archio.tests.example.md"},
			{Key: "pr", Path: "archio.pr.md"},
		},
	}
}

// Write renders p in the small yaml subset init uses.
func Write(p Project) string {
	lines := []string{
		"version: " + strconv.Itoa(p.Version),
		"examples: " + p.Examples,
	}
	if p.ModuleRoot != "" {
		lines = append(lines, "module_root: "+p.ModuleRoot)
	}
	lines = append(lines, "files:")
	for _, file := range p.Files {
		lines = append(lines, "  "+file.Key+": "+file.Path)
	}
	lines = append(lines, "exceptions:")
	if len(p.Exceptions) == 0 {
		lines = append(lines, "  []")
	} else {
		for _, item := range p.Exceptions {
			lines = append(lines, "  - "+quote(item))
		}
	}
	if len(p.Headings) > 0 {
		lines = append(lines, "headings:")
		for _, item := range p.Headings {
			lines = append(lines, "  - "+quote(item.Key+":"+item.Want+"="+item.Have))
		}
	}
	lines = append(lines, writeNames("checks", p.Checks)...)
	lines = append(lines, writeNames("terms_from", p.TermsFrom)...)
	return strings.Join(lines, "\n") + "\n"
}

func writeNames(key string, values []string) []string {
	if len(values) == 0 {
		return nil
	}
	lines := []string{key + ":"}
	for _, value := range values {
		lines = append(lines, "  - "+quote(value))
	}
	return lines
}

// Read parses the yaml subset Write emits. A line it does not know is ignored.
func Read(text string) Project {
	p := Project{Version: 1, Examples: ".archio/examples"}
	section := ""
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// A line with no leading space is a top-level key, so it ends the
		// open section. A "- " item may still sit there under its list key.
		listItem := line == "-" || strings.HasPrefix(line, "- ")
		if raw[0] != ' ' && raw[0] != '\t' && (section == "files" || !listItem) {
			section = ""
		}
		switch line {
		case "files:", "exceptions:", "headings:", "checks:", "terms_from:":
			section = strings.TrimSuffix(line, ":")
			continue
		}
		if key, items, ok := inlineList(line); ok {
			for _, item := range items {
				addItem(&p, key, item)
			}
			continue
		}
		switch section {
		case "files":
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			value = unquote(strings.TrimSpace(value))
			if key != "" && value != "" {
				p.Files = append(p.Files, File{Key: key, Path: value})
			}
		case "exceptions", "headings", "checks", "terms_from":
			addItem(&p, section, line)
		default:
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			value = unquote(strings.TrimSpace(value))
			switch key {
			case "version":
				n, err := strconv.Atoi(value)
				if err == nil {
					p.Version = n
				}
			case "examples":
				p.Examples = value
			case "module_root":
				p.ModuleRoot = value
			}
		}
	}
	return p
}

// addItem reads one item of a list section: a "- item" line, or one item of
// an inline list.
func addItem(p *Project, section, line string) {
	switch section {
	case "exceptions":
		if line == "[]" {
			return
		}
		item := strings.TrimSpace(strings.TrimLeft(line, "-"))
		if item != "" {
			p.Exceptions = append(p.Exceptions, unquote(item))
		}
	case "headings":
		item := unquote(strings.TrimSpace(strings.TrimLeft(line, "-")))
		key, rest, ok := strings.Cut(item, ":")
		want, have, ok2 := strings.Cut(rest, "=")
		if !ok || !ok2 {
			return
		}
		key, want, have = strings.TrimSpace(key), strings.TrimSpace(want), strings.TrimSpace(have)
		if key != "" && want != "" && have != "" {
			p.Headings = append(p.Headings, Alias{Key: key, Want: want, Have: have})
		}
	case "checks":
		item := unquote(strings.TrimSpace(strings.TrimLeft(line, "-")))
		if item != "" && item != "[]" {
			p.Checks = append(p.Checks, item)
		}
	case "terms_from":
		item := unquote(strings.TrimSpace(strings.TrimLeft(line, "-")))
		if item != "" && item != "[]" {
			p.TermsFrom = append(p.TermsFrom, item)
		}
	}
}

// inlineList reads a list key with its items on one line, such as
// `exceptions: []` or `checks: [rules, allowed]`. A comma inside double
// quotes stays in its item.
func inlineList(line string) (string, []string, bool) {
	key, value, _ := strings.Cut(line, ":")
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)
	switch key {
	case "exceptions", "headings", "checks", "terms_from":
	default:
		return "", nil, false
	}
	if !strings.HasPrefix(value, "[") || !strings.HasSuffix(value, "]") {
		return "", nil, false
	}
	var items []string
	body := value[1 : len(value)-1]
	start, quoted, escaped := 0, false, false
	for i := 0; i <= len(body); i++ {
		switch {
		case i == len(body) || (body[i] == ',' && !quoted):
			if item := strings.TrimSpace(body[start:i]); item != "" {
				items = append(items, item)
			}
			start = i + 1
		case escaped:
			escaped = false
		case body[i] == '\\' && quoted:
			escaped = true
		case body[i] == '"':
			quoted = !quoted
		}
	}
	return key, items, true
}

// Except reports whether id is listed. Comparison ignores case, backticks,
// and a curly apostrophe.
func Except(p Project, id string) bool {
	want := norm(id)
	for _, item := range p.Exceptions {
		if norm(item) == want {
			return true
		}
	}
	return false
}

func norm(value string) string {
	value = strings.ReplaceAll(value, "’", "'")
	value = strings.ReplaceAll(value, "`", "")
	return strings.ToLower(value)
}

func quote(value string) string {
	if strings.ContainsAny(value, ":#") || strings.ContainsAny(value, " \t") {
		return strconv.Quote(value)
	}
	return value
}

func unquote(value string) string {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		text, err := strconv.Unquote(value)
		if err == nil {
			return text
		}
	}
	return value
}

// Norm is the comparison form of a heading or an exception id.
func Norm(value string) string { return norm(value) }

// Heading returns the repository heading for a required heading.
// With no alias, it returns want.
func Heading(p Project, key, want string) string {
	need := norm(key + ":" + want)
	for _, item := range p.Headings {
		if norm(item.Key+":"+item.Want) == need && item.Have != "" {
			return item.Have
		}
	}
	return want
}
