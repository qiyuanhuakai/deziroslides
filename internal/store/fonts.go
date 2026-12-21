package store

import (
	"cmp"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/fontlist"
	"golang.org/x/net/html"
)

type FontUse struct {
	Scene    string `json:"scene"`
	ID       string `json:"id"`
	Step     int    `json:"step"`
	Family   string `json:"family"`
	Embedded bool   `json:"embedded"`
	Code     string `json:"code,omitempty"`
	Glyphs   string `json:"glyphs,omitempty"`
}

func faceName(v string) string  { return strings.Trim(strings.TrimSpace(v), "'\"") }
func firstFont(v string) string { name, _, _ := strings.Cut(v, ","); return faceName(name) }

// Visit the family on each rich-text run. Editors keep the original markup,
// so replacement only serializes tags whose font declarations changed.
func inlineFamilies(raw, base string, use func(string, string), rewrite func(string) string) string {
	if !strings.ContainsAny(raw, "<&") {
		if use != nil {
			use(base, raw)
		}
		return raw
	}
	stack := []string{base}
	var result strings.Builder
	tokenizer := html.NewTokenizer(strings.NewReader(raw))
	for {
		typ := tokenizer.Next()
		if typ == html.ErrorToken {
			break
		}
		chunk := string(tokenizer.Raw())
		switch typ {
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			family := stack[len(stack)-1]
			changed := false
			for i, a := range token.Attr {
				if a.Key == "style" {
					declarations := strings.Split(a.Val, ";")
					for j, decl := range declarations {
						key, v, ok := strings.Cut(decl, ":")
						if ok && strings.EqualFold(strings.TrimSpace(key), "font-family") {
							family = firstFont(v)
							if rewrite != nil {
								if next := rewrite(v); next != v {
									changed = true
									declarations[j] = key + ":" + next
								}
							}
						}
					}
					token.Attr[i].Val = strings.Join(declarations, ";")
				}
			}
			if changed {
				chunk = token.String()
			}
			if typ == html.StartTagToken && !slices.Contains([]string{"br", "img", "hr", "wbr", "input"}, token.Data) {
				stack = append(stack, family)
			}
		case html.EndTagToken:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case html.TextToken:
			if use != nil {
				use(stack[len(stack)-1], string(tokenizer.Text()))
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

func visitFonts(o O, use func(family, text string)) {
	kind := Str(o["x-kind"])
	if o["type"] == "group" || kind == "equation" {
		return
	}
	family := firstFont(Str(Obj(o["style"])["fontFamily"]))
	if family == "" {
		family = "Segoe UI"
	}
	if caption := Str(o["x-caption"]); caption != "" {
		use(family, caption)
	}
	switch kind {
	case "image", "svg":
	case "figure":
		for _, v := range List(Obj(o["x-data"])["items"]) {
			use(family, Str(Obj(v)["caption"]))
		}
	case "code", "markdown":
		use(family, Str(o["x-source"]))
	case "table", "chart":
		use(family, "0")
		var collect func(any)
		collect = func(value any) {
			switch v := value.(type) {
			case string:
				use(family, v)
			case []any:
				for _, child := range v {
					collect(child)
				}
			case O:
				for _, field := range []string{"label", "name", "title", "rows", "columns", "values", "cells", "value", "unit"} {
					if val, ok := v[field]; ok {
						collect(val)
					}
				}
			}
		}
		collect(o["x-dataset"])
	default:
		inlineFamilies(cmp.Or(Str(o["content"]), Str(o["text"]), Str(o["label"])), family, use, nil)
	}
	if back := Str(o["backContent"]); back != "" {
		inlineFamilies(back, family, use, nil)
	}
}

func needsFont(doc O, family string) bool {
	for _, obj := range allObjects(doc) {
		found := false
		visitFonts(obj, func(name, text string) {
			if strings.EqualFold(name, family) {
				found = true
			}
		})
		if found {
			return true
		}
	}
	for _, step := range List(doc["steps"]) {
		for _, v := range List(Obj(step)["ops"]) {
			set := Obj(Obj(v)["set"])
			if strings.EqualFold(firstFont(Str(Obj(set["style"])["fontFamily"])), family) {
				return true
			}
			found := false
			for _, key := range []string{"text", "content", "backContent"} {
				inlineFamilies(Str(set[key]), "", func(name, text string) {
					if strings.EqualFold(name, family) {
						found = true
					}
				}, nil)
			}
			if found {
				return true
			}
		}
	}
	return false
}

// FontReport inspects visible faces at each stop. Never return the text
// itself, only the missing code points and the first affected stop.
func (p *Plan) FontReport() []FontUse {
	inspector := fontlist.Inspector{}
	embedded := map[string]bool{}
	var assets []any
	if p.Book != nil {
		assets = List(p.Doc["assets"])
	} else {
		for _, v := range Obj(Obj(p.Doc["meta"])["x-assets"]) {
			assets = append(assets, v)
		}
	}
	for _, v := range assets {
		a := Obj(v)
		if !strings.HasPrefix(Str(a["mediaType"]), "font/") || a["private"] == true {
			continue
		}
		bytes, release, err := dzs.AssetBytes(a)
		if err != nil {
			continue
		}
		m, e := fontlist.Inspect(bytes)
		release()
		if e == nil && m.Embeddable {
			inspector.Add(m)
			embedded[strings.ToLower(m.Family)] = true
		}
	}
	type key struct{ scene, id, family string }
	first := map[key]int{}
	uses := []FontUse{}
	check := func(local *Plan, id string) {
		for i := 0; i <= len(local.Steps); i++ {
			s := local.At(i).S
			sid, step := id, i
			if len(local.Stops) > i {
				sid = local.Stops[i].SceneID
				step = local.Stops[i].Index
			}
			for _, name := range s.Order {
				if !s.Shown(name) {
					continue
				}
				obj := s.Elements[name]
				style := Obj(obj["style"])
				visitFonts(obj, func(family, text string) {
					if family == "" || text == "" {
						return
					}
					k := key{sid, name, family}
					index, ok := first[k]
					if !ok {
						index = len(uses)
						first[k] = index
						uses = append(uses, FontUse{Scene: sid, ID: name, Step: step, Family: family, Embedded: embedded[strings.ToLower(family)]})
					}
					u := &uses[index]
					if u.Code == "FONT_MISSING" {
						return
					}
					missing, glyphs := inspector.Missing(family, text, int(Num(style["fontWeight"], 400)), style["fontStyle"] == "italic" || style["italic"] == true)
					if !missing && glyphs == "" {
						return
					}
					if u.Code == "" {
						u.Step = step
					}
					if missing {
						u.Code = "FONT_MISSING"
						return
					}
					u.Code = "GLYPH_MISSING"
					var newGlyphs strings.Builder
					known := map[rune]bool{}
					for _, ch := range u.Glyphs + glyphs {
						if known[ch] {
							continue
						}
						known[ch] = true
						newGlyphs.WriteRune(ch)
					}
					u.Glyphs = newGlyphs.String()
				})
			}
		}
	}
	if p.Book != nil {
		for _, row := range List(p.Doc["scenes"]) {
			id := Str(Obj(row)["id"])
			check(p.Book.Scenes[id], id)
		}
	} else {
		check(p, "")
	}
	return uses
}

func replaceFont(d O, from, to string) error {
	if strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" || strings.ContainsAny(to, ";{}\x00\r\n") {
		return issue("INVALID_FONT", "/replacement")
	}
	swap := func(value string) string {
		fields := strings.Split(value, ",")
		changed := false
		for i, name := range fields {
			if strings.EqualFold(faceName(name), from) {
				fields[i] = to
				changed = true
			}
		}
		if changed {
			return strings.Join(fields, ",")
		}
		return value
	}
	var walk func(any)
	walk = func(x any) {
		switch v := x.(type) {
		case []any:
			for _, item := range v {
				walk(item)
			}
		case O:
			for k, val := range v {
				switch k {
				case "fontFamily":
					v[k] = swap(Str(val))
				case "text", "content", "backContent", "label":
					if raw := Str(val); strings.Contains(strings.ToLower(raw), "font-family") {
						v[k] = inlineFamilies(raw, "", nil, swap)
					}
				case "note", "datasets", "assets", "references", "variables", "events", "bindings", "data":
				default:
					if !strings.HasPrefix(k, "x-") {
						walk(val)
					}
				}
			}
		}
	}
	walk(d)
	// Older documents and unstyled objects inherit a renderer default.
	// Changing the document default avoids materialising that style on every
	// object and keeps explicit theme and master bindings editable.
	meta := Obj(d["meta"])
	if family := cmp.Or(Str(meta["x-defaultFont"]), "Segoe UI"); strings.EqualFold(firstFont(family), from) {
		meta["x-defaultFont"] = swap(family)
	}
	return nil
}
