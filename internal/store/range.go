package store

import (
	"html"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Ranges are half-open Unicode code point offsets in the displayed text.
// Never allow the replacement to become HTML, or rewrite unrelated tags.
func editRange(node, c O) (O, error) {
	key := Str(c["field"])
	if key == "" {
		key = "content"
	}
	bad := func(k string) (O, error) { return nil, issue("INVALID_COMMAND", "/edit_text_range/"+k) }
	rich := false
	switch key {
	case "content", "backContent", "text", "label":
		rich = true
	case "caption", "source":
	default:
		return bad("field")
	}
	raw, ok := node[key].(string)
	if !ok {
		return bad("field")
	}
	text, runs := visibleRuns(raw, rich)
	i, j := Num(c["start"], -1), Num(c["end"], -1)
	start, end := int(i), int(j)
	if i != float64(start) || j != float64(end) || start < 0 || end < start || end > len(text) {
		return bad("start")
	}
	expected, ok := c["expected"].(string)
	if !ok {
		return bad("expected")
	}
	if string(text[start:end]) != expected {
		return nil, issue("CONFLICT", "/expected", Str(node["id"]), key)
	}
	replacement, replace := c["replacement"].(string)
	if replace != Has(c, "replacement") || !replace && len(Obj(c["format"])) == 0 || start == end && !replace {
		return bad("replacement")
	}
	if protectedMasterToken(text, start, end) {
		return bad("start")
	}
	if Has(c, "format") && (!rich || len(Obj(c["format"])) == 0) {
		return bad("format")
	}
	style, ok := inlineFormat(Obj(c["format"]))
	if !ok {
		return bad("format")
	}
	if replace && replacement == expected && style == "" {
		return O{}, nil
	}
	value := []rune(replacement)
	if !replace {
		value = text[start:end]
	}
	escape := func(v []rune) string {
		if rich {
			return html.EscapeString(string(v))
		}
		return string(v)
	}
	inserted := func(v []rune) string {
		if style == "" || len(v) == 0 {
			return escape(v)
		}
		return `<span style="` + html.EscapeString(style) + `">` + escape(v) + `</span>`
	}
	var out strings.Builder
	covered := 0
	added := false
	for _, run := range runs {
		if start == end && !added && run.lo >= 0 && start >= run.lo && start <= run.hi {
			out.WriteString(escape(text[run.lo:start]))
			out.WriteString(inserted(value))
			out.WriteString(escape(text[start:run.hi]))
			added = true
			continue
		}
		if start == end || run.lo < 0 || run.lo >= end || run.hi <= start {
			out.WriteString(run.raw)
			continue
		}
		a, b := max(run.lo, start), min(run.hi, end)
		stop := len(value)
		if b < end {
			stop = min(stop, b-start)
		}
		out.WriteString(escape(text[run.lo:a]))
		out.WriteString(inserted(value[min(stop, a-start):stop]))
		out.WriteString(escape(text[b:run.hi]))
		covered += b - a
	}
	// Paragraph boundaries and explicit <br> are markup. Never silently drop a
	// requested boundary edit, or insert text outside an empty formatted block.
	if covered != end-start {
		return bad("end")
	}
	if start == end && !added {
		if raw != "" {
			return bad("start")
		}
		out.WriteString(inserted(value))
	}
	return O{key: out.String()}, nil
}

// A bounded scan keeps the CSS allow-list local to the actual edit. A
// repeated Unicode class in a one-pass regexp builds 128 large rune tables
// even in processes that never edit text.
func safeFamily(s string) bool {
	count, visible := 0, false
	for _, r := range s {
		count++
		if count > 128 {
			return false
		}
		switch r {
		case ' ':
			continue
		case '.', '_', '+', '-':
		default:
			if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) {
				return false
			}
		}
		visible = true
	}
	return visible
}

func inlineFormat(patch O) (string, bool) {
	var css []string
	for _, name := range slices.Sorted(maps.Keys(patch)) {
		v := patch[name]
		s := Str(v)
		switch name {
		case "fontFamily":
			if !safeFamily(s) {
				return "", false
			}
			css = append(css, "font-family:"+s)
		case "color", "highlight":
			if !keyColor.MatchString(s) {
				return "", false
			}
			if name == "highlight" {
				name = "background-color"
			}
			css = append(css, name+":"+s)
		case "fontSize":
			if n := Num(v, 0); n > 0 && n <= 2048 {
				css = append(css, "font-size:"+strconv.FormatFloat(n, 'f', -1, 64)+"px")
			} else {
				return "", false
			}
		case "fontWeight":
			if n := Num(v, 0); n >= 100 && n <= 900 && float64(int(n)) == n {
				css = append(css, "font-weight:"+strconv.Itoa(int(n)))
			} else {
				return "", false
			}
		case "italic":
			if v == true {
				css = append(css, "font-style:italic")
			} else if v == false {
				css = append(css, "font-style:normal")
			} else {
				return "", false
			}
		case "decoration":
			if !slices.Contains([]string{"none", "underline", "line-through", "underline line-through"}, s) {
				return "", false
			}
			css = append(css, "text-decoration:"+s)
		case "baseline":
			if s != "sub" && s != "super" {
				return "", false
			}
			css = append(css, "vertical-align:"+s)
		default:
			return "", false
		}
	}
	return strings.Join(css, ";"), true
}
