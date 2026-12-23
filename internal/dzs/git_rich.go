package dzs

import (
	"maps"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Ordered declarations keep cascade order (including repeated properties).
// Keep text, entities, and unsupported HTML verbatim: tokenizing must never
// normalize markup just because the user changed a word elsewhere.
var styleTag = regexp.MustCompile(`^<([a-z][a-z0-9-]*) style="([^"]+)">$`)
var separator = regexp.MustCompile(`;[ \t]*[a-zA-Z-]+:`)
var cssKey = regexp.MustCompile(`^[a-zA-Z-]+$`)
var tagKey = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func richTag(raw string) Object {
	parts := styleTag.FindStringSubmatch(raw)
	if parts == nil {
		return nil
	}
	var declarations []any
	css := parts[2]
	// A semicolon inside an HTML entity (e.g. &quot;) is not a CSS separator.
	body := strings.TrimSuffix(css, ";")
	start := 0
	spaced := strings.Contains(body, ": ")
	for _, sep := range append(separator.FindAllStringIndex(body, -1), []int{len(body)}) {
		part := body[start:sep[0]]
		start = sep[0] + 1
		key, value, ok := strings.Cut(part, ":")
		if !ok || !cssKey.MatchString(strings.TrimSpace(key)) {
			return nil
		}
		if spaced {
			key = strings.TrimPrefix(key, " ")
			value = strings.TrimPrefix(value, " ")
		}
		declarations = append(declarations, Object{key: value})
	}
	result := Object{"tag": parts[1], "style": declarations}
	if spaced {
		result["spaced"] = true
	}
	if strings.HasSuffix(css, ";") {
		result["trailingSemicolon"] = true
	}
	return result
}

func richTokens(content string) any {
	if !strings.Contains(content, ` style="`) {
		return content
	}
	z := html.NewTokenizer(strings.NewReader(content))
	var tokens []any
	styled := false
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := string(z.Raw())
		if kind == html.StartTagToken {
			if tag := richTag(raw); tag != nil {
				tokens = append(tokens, tag)
				styled = true
				continue
			}
		}
		tokens = append(tokens, raw)
	}
	if !styled {
		return content
	}
	// A truncated tag or invalid input may have left a partial last token.
	if s, err := joinRich(tokens); err != nil || s != content {
		return content
	}
	return Object{"$richText": tokens}
}

func joinRich(tokens []any) (string, error) {
	var out strings.Builder
	for _, tok := range tokens {
		if text, ok := tok.(string); ok {
			out.WriteString(text)
			continue
		}
		node := obj(tok)
		tag := str(node["tag"])
		props := array(node["style"])
		if !tagKey.MatchString(tag) || props == nil || len(skip(node, "tag", "style", "trailingSemicolon", "spaced")) != 0 {
			return "", invalid("/content/$richText")
		}
		for _, flag := range []string{"spaced", "trailingSemicolon"} {
			if _, ok := node[flag].(bool); has(node, flag) && !ok {
				return "", invalid("/content/$richText/" + flag)
			}
		}
		out.WriteString("<" + tag + ` style="`)
		for i, prop := range props {
			if len(obj(prop)) != 1 {
				return "", invalid("/content/$richText/style")
			}
			if i > 0 {
				out.WriteByte(';')
				if node["spaced"] == true {
					out.WriteByte(' ')
				}
			}
			for k, v := range obj(prop) {
				value, ok := v.(string)
				if !cssKey.MatchString(strings.TrimSpace(k)) || !ok || strings.ContainsAny(value, `"<>`) {
					return "", invalid("/content/$richText/style")
				}
				out.WriteString(k + ":")
				if node["spaced"] == true {
					out.WriteByte(' ')
				}
				out.WriteString(value)
			}
		}
		if node["trailingSemicolon"] == true {
			out.WriteByte(';')
		}
		out.WriteString(`">`)
	}
	return out.String(), nil
}

func encodeRich(v Object) Object {
	return editRich(v).(Object)
}
func editRich(v any) any {
	switch value := v.(type) {
	case Object:
		out := maps.Clone(value)
		for k, x := range value {
			if strings.HasPrefix(k, "x-") {
				continue
			}
			if s, ok := x.(string); ok && k == "content" {
				out[k] = richTokens(s)
			} else {
				out[k] = editRich(x)
			}
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, x := range value {
			out[i] = editRich(x)
		}
		return out
	}
	return v
}
func decodeRich(v any) error {
	switch value := v.(type) {
	case Object:
		for k, x := range value {
			if strings.HasPrefix(k, "x-") {
				continue
			}
			if k == "content" && has(obj(x), "$richText") {
				parts := array(obj(x)["$richText"])
				if parts == nil || len(obj(x)) != 1 {
					return invalid("/content/$richText")
				}
				text, e := joinRich(parts)
				if e != nil {
					return e
				}
				value[k] = text
			} else if e := decodeRich(x); e != nil {
				return e
			}
		}
	case []any:
		for _, x := range value {
			if e := decodeRich(x); e != nil {
				return e
			}
		}
	}
	return nil
}
