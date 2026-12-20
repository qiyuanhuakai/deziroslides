package store

import (
	"fmt"
	"strings"
)

// ParseBibTeX handles quoted, braced and bare fields (including nested
// capitalization braces) without evaluating TeX or following any URLs.
func ParseBibTeX(text string) ([]O, error) {
	i := 0
	space := func() {
		for i < len(text) && strings.ContainsRune(" \n\r\t", rune(text[i])) {
			i++
		}
	}
	invalid := func() error { return issue("INVALID_BIBTEX", fmt.Sprintf("/bibtex/%d", i)) }
	take := func(delim string) string {
		start := i
		for i < len(text) && !strings.ContainsRune(delim, rune(text[i])) {
			i++
		}
		return strings.TrimSpace(text[start:i])
	}
	block := func() (string, bool) {
		if i >= len(text) {
			return "", false
		}
		open := text[i]
		if open != '"' && open != '{' && open != '(' {
			return take("#,)}"), true
		}
		close := open
		if open == '{' {
			close = '}'
		}
		if open == '(' {
			close = ')'
		}
		i++
		start := i
		depth := 0
		for i < len(text) {
			current := text[i]
			i++
			if current == '\\' && i < len(text) {
				i++
				continue
			}
			if current == close && depth == 0 {
				return text[start : i-1], true
			}
			if current == '{' || open == '(' && current == '(' {
				depth++
			}
			if current == '}' || open == '(' && current == ')' {
				depth--
			}
		}
		return "", false
	}
	out := []O{}
	seen := map[string]bool{}
	for i < len(text) {
		if text[i] == '%' {
			take("\n")
			continue
		}
		if text[i] != '@' {
			i++
			continue
		}
		i++
		kind := strings.ToLower(take("{("))
		if kind == "" || i >= len(text) {
			return nil, invalid()
		}
		if kind == "comment" || kind == "string" || kind == "preamble" {
			if _, ok := block(); !ok {
				return nil, invalid()
			}
			continue
		}
		close := byte('}')
		if text[i] == '(' {
			close = ')'
		}
		i++
		key := take(",)}")
		if key == "" || i >= len(text) || text[i] != ',' {
			return nil, invalid()
		}
		entry := O{"id": Unique("ref"), "key": key, "kind": kind}
		i++
		for {
			space()
			if i >= len(text) {
				return nil, invalid()
			}
			if text[i] == close {
				i++
				break
			}
			if text[i] == ',' {
				i++
				continue
			}
			field := strings.ToLower(take("=,)}"))
			if field == "" || i >= len(text) || text[i] != '=' {
				return nil, invalid()
			}
			i++
			var full strings.Builder
			for {
				space()
				s, ok := block()
				if !ok {
					return nil, invalid()
				}
				full.WriteString(s)
				space()
				if i >= len(text) || text[i] != '#' {
					break
				}
				i++
			}
			value := strings.TrimSpace(strings.NewReplacer("{", "", "}", "", "\\&", "&", "\\%", "%").Replace(full.String()))
			value = strings.Join(strings.Fields(value), " ")
			switch field {
			case "title", "year", "journal", "volume", "number", "pages", "publisher", "url":
				entry[field] = value
			case "booktitle":
				if entry["journal"] == nil {
					entry["journal"] = value
				}
			case "author":
				entry["author"] = strings.ReplaceAll(value, " and ", ", ")
			case "doi":
				entry["doi"] = NormalizeDOI(value)
			}
		}
		if doi := Str(entry["doi"]); doi != "" {
			if seen[doi] {
				continue
			}
			seen[doi] = true
		}
		out = append(out, entry)
	}
	if len(out) == 0 {
		return nil, invalid()
	}
	return out, nil
}
