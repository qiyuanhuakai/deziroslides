package store

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/colornames"
	"golang.org/x/net/html"
)

// Read inherited properties at text runs. When editing, preserve the original
// bytes of text, entities, links and every tag whose style was not changed.
// The declaration syntax follows the editor's sanitization allowlist.
func walkRich[T any](raw string, base T, inherit func(T, string, string) T, use func(T, string), rewrite func(string, string) string) string {
	if !strings.ContainsAny(raw, "<&") {
		if use != nil {
			use(base, raw)
		}
		return raw
	}
	stack := []T{base}
	var result strings.Builder
	z := html.NewTokenizer(strings.NewReader(raw))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		var chunk string
		if rewrite != nil {
			chunk = string(z.Raw())
		}
		switch kind {
		case html.StartTagToken, html.SelfClosingTagToken:
			token := z.Token()
			state := stack[len(stack)-1]
			changed := false
			for i, a := range token.Attr {
				if a.Key != "style" {
					continue
				}
				decls := strings.Split(a.Val, ";")
				kept := decls[:0]
				for _, decl := range decls {
					if name, v, ok := strings.Cut(decl, ":"); ok {
						k := strings.ToLower(strings.TrimSpace(name))
						if inherit != nil {
							state = inherit(state, k, v)
						}
						if rewrite != nil {
							if next := rewrite(k, v); next != v {
								changed = true
								if next == "" {
									continue
								}
								decl = name + ":" + next
							}
						}
					}
					kept = append(kept, decl)
				}
				if changed {
					token.Attr[i].Val = strings.Join(kept, ";")
				}
			}
			if changed {
				token.Attr = slices.DeleteFunc(token.Attr, func(a html.Attribute) bool {
					return a.Key == "style" && strings.Trim(a.Val, "; \r\n\t") == ""
				})
				chunk = token.String()
			}
			if kind == html.StartTagToken && !slices.Contains([]string{"br", "img", "hr", "wbr", "input"}, token.Data) {
				stack = append(stack, state)
			}
		case html.EndTagToken:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case html.TextToken:
			if use != nil {
				use(stack[len(stack)-1], string(z.Text()))
			}
		}
		if rewrite != nil {
			result.WriteString(chunk)
		}
	}
	if rewrite != nil {
		return result.String()
	}
	return raw
}

type TextFormat struct {
	Family                string
	MixedFamily           bool
	Size                  float64
	Color                 string
	MixedSize, MixedColor bool
}

func richSize(v string, parent float64) float64 {
	for _, unit := range []struct {
		name  string
		scale float64
	}{
		{"px", 1}, {"pt", 4.0 / 3.0}, {"rem", 16}, {"em", parent}, {"%", parent / 100},
	} {
		if n, ok := strings.CutSuffix(v, unit.name); ok {
			f, err := strconv.ParseFloat(n, 64)
			if x := f * unit.scale; err == nil && x > 0 && !math.IsInf(x, 0) {
				return math.Round(x*1e6) / 1e6
			}
			break
		}
	}
	return parent
}

// CSSColor normalizes supported slide colors, including rgb() and named colors.
func CSSColor(color string) string { return textColor(color) }

// CSSFontSize resolves inline font sizes against their parent, in slide pixels.
func CSSFontSize(v string, parent float64) float64 {
	return richSize(strings.ToLower(strings.TrimSpace(v)), parent)
}

func textColor(color string) string {
	v := strings.ToLower(strings.TrimSpace(color))
	if c, ok := colornames.Map[v]; ok {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	if v == "transparent" {
		return "#00000000"
	}
	if strings.HasPrefix(v, "#") {
		if len(v) == 4 || len(v) == 5 {
			var out strings.Builder
			out.WriteByte('#')
			for _, r := range v[1:] {
				out.WriteRune(r)
				out.WriteRune(r)
			}
			v = out.String()
		}
		if len(v) == 9 && strings.HasSuffix(v, "ff") {
			return v[:7]
		}
	} else if (strings.HasPrefix(v, "rgb(") || strings.HasPrefix(v, "rgba(")) && strings.HasSuffix(v, ")") {
		channels := strings.FieldsFunc(v[strings.IndexByte(v, '(')+1:len(v)-1], func(r rune) bool { return r == ',' || r == ' ' || r == '/' || r == '\t' })
		if len(channels) == 3 || len(channels) == 4 {
			var out strings.Builder
			out.WriteByte('#')
			for i, part := range channels {
				n, pct := strings.CutSuffix(part, "%")
				f, e := strconv.ParseFloat(n, 64)
				if e != nil || math.IsNaN(f) {
					return v
				}
				if pct {
					f = f * 255 / 100
				} else if i == 3 {
					f *= 255
				}
				c := int(math.Round(min(255, max(0, f))))
				if i < 3 || c < 255 {
					fmt.Fprintf(&out, "%02x", c)
				}
			}
			return out.String()
		}
	}
	return v
}

func inheritFormat(f TextFormat, k, v string) TextFormat {
	if k == "font-family" {
		if name := firstFont(v); name != "" && !strings.EqualFold(name, "inherit") {
			f.Family = name
		}
		return f
	}
	v = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(v)), "!important"))
	switch k {
	case "font-size":
		f.Size = richSize(v, f.Size)
	case "color":
		if v != "" && v != "inherit" && v != "currentcolor" && v != "unset" {
			f.Color = textColor(v)
		}
	}
	return f
}

// TextFormatting compares each property independently, including text that
// inherits from a paragraph or the object, and ignores empty formatting tags.
func TextFormatting(objects []O) TextFormat {
	var result TextFormat
	seen := false
	for _, o := range objects {
		style := Obj(o["style"])
		base := TextFormat{Family: cmp.Or(firstFont(Str(style["fontFamily"])), "Segoe UI"), Size: Num(style["fontSize"], 26), Color: textColor(cmp.Or(Str(style["color"]), "#17223b"))}
		hasText := false
		use := func(f TextFormat, text string) {
			if strings.TrimSpace(text) == "" {
				return
			}
			hasText = true
			if !seen {
				result = f
				seen = true
				return
			}
			result.MixedFamily = result.MixedFamily || !strings.EqualFold(result.Family, f.Family)
			result.MixedSize = result.MixedSize || math.Abs(f.Size-result.Size) > 0.000001
			result.MixedColor = result.MixedColor || f.Color != result.Color
		}
		if Str(o["x-kind"]) == "" {
			walkRich(cmp.Or(Str(o["content"]), Str(o["text"])), base, inheritFormat, use, nil)
		}
		if !hasText {
			use(base, "x")
		}
		if result.MixedSize && result.MixedColor && result.MixedFamily {
			break
		}
	}
	return result
}

// Whole-box formatting is explicit. Only remove the requested override so
// later edits inherit the new value. Generic style patches, templates and
// layout changes must retain authors' rich text.
func (e Edit) FormatText(id, key string, patch O) {
	e.FormatTextAt(id, key, patch, nil)
}
func (e Edit) FormatTextAt(id, key string, patch O, shown O) {
	prop := ""
	switch key {
	case "fontFamily":
		prop = "font-family"
	case "fontSize":
		prop = "font-size"
	case "color":
		prop = "color"
	default:
		return
	}
	o := Definition(e.Doc, id)
	if !e.Global() {
		state := e.Plan.At(e.I)
		o = state.S.Elements[id]
		if e.Scope == "from-step" {
			o = state.P.Elements[id]
		}
	}
	if shown != nil {
		o = shown
	}
	if Str(o["x-kind"]) != "" {
		return
	}
	field := "content"
	if o["type"] == "shape" {
		field = "text"
	} else if o["type"] != "text" {
		return
	}
	raw := Str(o[field])
	if !strings.Contains(raw, "<") {
		return
	}
	updated := walkRich(raw, struct{}{}, nil, nil, func(k, v string) string {
		if k == prop {
			return ""
		}
		return v
	})
	if updated != raw {
		patch[field] = updated
	}
}
