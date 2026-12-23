package cli

import (
	"strconv"
	"strings"
)

func writePR(doc prDoc) string {
	lines := []string{
		"from: " + quoteYAML(doc.From),
		"into: " + quoteYAML(doc.Into),
		"pattern: " + quoteYAML(doc.Pattern),
	}
	lines = append(lines, writeList("types", doc.Types)...)
	lines = append(lines, writeList("sections", doc.Sections)...)
	lines = append(lines, writeList("constraints", doc.Constraints)...)
	return strings.Join(lines, "\n") + "\n"
}

func writeTicket(doc ticketDoc) string {
	lines := writeList("movements", doc.Movements)
	lines = append(lines, writeList("constraints", doc.Constraints)...)
	return strings.Join(lines, "\n") + "\n"
}

func writeList(key string, values []string) []string {
	if len(values) == 0 {
		return nil
	}
	lines := []string{key + ":"}
	for _, value := range values {
		lines = append(lines, "  - "+quoteYAML(value))
	}
	return lines
}

func readPR(text string) prDoc {
	var doc prDoc
	lists := map[string]*[]string{
		"types":       &doc.Types,
		"sections":    &doc.Sections,
		"constraints": &doc.Constraints,
	}
	readCompose(text, func(key, value string) {
		switch key {
		case "from":
			doc.From = value
		case "into":
			doc.Into = value
		case "pattern":
			doc.Pattern = value
		}
	}, lists)
	return doc
}

func readTicket(text string) ticketDoc {
	var doc ticketDoc
	lists := map[string]*[]string{
		"movements":   &doc.Movements,
		"constraints": &doc.Constraints,
	}
	readCompose(text, func(key, value string) {}, lists)
	return doc
}

func readCompose(text string, scalar func(key, value string), lists map[string]*[]string) {
	section := ""
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, "\r")
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if strings.HasPrefix(trim, "- ") || trim == "-" {
			if dst := lists[section]; dst != nil {
				item := strings.TrimSpace(strings.TrimPrefix(trim, "-"))
				if item != "" {
					*dst = append(*dst, unquoteYAML(item))
				}
			}
			continue
		}
		key, value, ok := strings.Cut(trim, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if value == "" {
			if _, isList := lists[key]; isList {
				section = key
			}
			continue
		}
		section = ""
		scalar(key, unquoteYAML(value))
	}
}

func quoteYAML(value string) string {
	if value == "" || strings.ContainsAny(value, ":#") || strings.ContainsAny(value, " \t") {
		return strconv.Quote(value)
	}
	return value
}

func unquoteYAML(value string) string {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		text, err := strconv.Unquote(value)
		if err == nil {
			return text
		}
	}
	return value
}
