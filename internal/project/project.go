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

// Project is the yaml init writes.
type Project struct {
	Version    int
	Examples   string
	Files      []File
	Exceptions []string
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
		"files:",
	}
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
	return strings.Join(lines, "\n") + "\n"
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
		switch line {
		case "files:":
			section = "files"
			continue
		case "exceptions:":
			section = "exceptions"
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
		case "exceptions":
			if line == "[]" {
				continue
			}
			item := strings.TrimSpace(strings.TrimLeft(line, "-"))
			if item != "" {
				p.Exceptions = append(p.Exceptions, unquote(item))
			}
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
			}
		}
	}
	return p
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
