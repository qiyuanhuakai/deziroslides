package store

import (
	"fmt"
	htmltext "html"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// SearchQuery explicitly opts into shared definitions, notes and titles.
// A lookup addresses authored fields, never rendered copies or asset bytes.
type SearchQuery struct {
	Find        string `json:"find"`
	Replacement string `json:"replacement"`
	Scene       string `json:"scene_id,omitempty"`
	Exact       bool   `json:"match_case,omitempty"`
	Word        bool   `json:"whole_word,omitempty"`
	Shared      bool   `json:"shared,omitempty"`
	Notes       bool   `json:"notes,omitempty"`
	Titles      bool   `json:"titles,omitempty"`
	Font        bool   `json:"font,omitempty"`
}
type Match struct {
	Source, Owner, Slide, Scene, Element, Step, Field string
	Text                                              string
	Start, End                                        int
	Locked                                            bool
}
type SearchResults struct {
	Matches          []Match
	Fonts            []string
	Changed, Skipped int
}

type docField struct {
	source             changeTarget
	object             O
	key                string
	rich, locked, font bool
}

func walkSearchFields(doc O, opt SearchQuery, visit func(docField)) {
	walk := func(t changeTarget, o O, key string, rich, locked, font bool) {
		if Str(o[key]) == "" {
			return
		}
		t.field = key
		t.category = "text"
		if t.element != "" && t.scene != "" && len(List(doc["protections"])) > 0 {
			t.instance = elementInstance(Find(doc, "scenes", t.scene), t.element)
		}
		if font || opt.Font && rich {
			t.field = "style.fontFamily"
			t.category = "style"
		}
		if key == "note" {
			t.category = "notes"
		}
		if opt.Font && !rich && !font || !opt.Font && font {
			return
		}
		visit(docField{t, o, key, rich, locked, font})
	}
	var styles func(t changeTarget, o O, locked bool)
	styles = func(t changeTarget, o O, locked bool) {
		if !opt.Font || o == nil {
			return
		}
		walk(t, o, "fontFamily", false, locked, true)
		for _, key := range []string{"style", "styles", "appearance", "textStyle", "headerStyle", "cellStyle", "rowStyles", "columnStyles", "partStyles", "titleStyle", "sourceStyle", "axisStyle", "legendStyle", "labelStyle", "seriesStyles", "pointStyles", "cellStyles", "x-defaultTextStyle"} {
			values := Obj(o[key])
			if values == nil {
				continue
			}
			if strings.HasSuffix(key, "Styles") || key == "styles" {
				for _, role := range slices.Sorted(maps.Keys(values)) {
					styles(t, Obj(values[role]), locked)
				}
			} else {
				styles(t, values, locked)
			}
		}
	}
	labels := func(t changeTarget, o O, locked bool) {
		if opt.Titles {
			walk(t, o, "title", false, locked, false)
		}
		if opt.Notes {
			walk(t, o, "note", false, locked, false)
		}
	}
	element := func(t changeTarget, o O, locked bool) {
		if o == nil {
			return
		}
		locked = locked || o["locked"] == true || o["x-locked"] == true
		for _, field := range []string{"content", "text", "backContent", "label", "caption"} {
			rich := field == "content" || field == "text" || field == "backContent" || field == "label"
			walk(t, o, field, rich, locked, false)
		}
		styles(t, o, locked)
		for _, entry := range List(Obj(o["data"])["items"]) {
			item := Obj(entry)
			walk(t, item, "caption", false, locked, false)
			styles(t, item, locked)
		}
		for _, entry := range List(o["panels"]) {
			panel := Obj(entry)
			walk(t, panel, "caption", false, locked, false)
			styles(t, panel, locked)
		}
	}
	slides := map[string]string{}
	for _, item := range List(doc["slides"]) {
		o := Obj(item)
		id, sid := Str(o["id"]), Str(o["sceneId"])
		slides[sid] = id
		if opt.Scene != "" && sid != opt.Scene {
			continue
		}
		t := changeTarget{collection: "slides", record: id, slide: id, scene: sid}
		labels(t, o, false)
		styles(t, o, false)
	}
	protected := func(o O) bool { return o["locked"] == true || o["x-locked"] == true }
	scene := func(sc O) {
		sid := Str(sc["id"])
		if opt.Scene != "" && sid != opt.Scene {
			return
		}
		t := changeTarget{collection: "scenes", record: sid, slide: slides[sid], scene: sid}
		styles(t, sc, false)
		locks := map[string]bool{}
		var objects []O
		for _, v := range List(Obj(sc["base"])["elements"]) {
			objects = append(objects, Obj(v))
		}
		for _, v := range List(sc["steps"]) {
			for _, raw := range List(Obj(v)["ops"]) {
				if o := Obj(Obj(raw)["element"]); o != nil {
					objects = append(objects, o)
				}
			}
		}
		parents := map[string]string{}
		for _, o := range objects {
			id := Str(o["id"])
			locks[id] = protected(o)
			parents[id] = Str(o["parentId"])
		}
		fixed := func(id string) bool {
			for i := 0; id != "" && i <= len(parents); i++ {
				if locks[id] {
					return true
				}
				id = parents[id]
			}
			return false
		}
		for _, v := range List(Obj(sc["base"])["elements"]) {
			o := Obj(v)
			t.element = Str(o["id"])
			element(t, o, fixed(t.element))
		}
		for _, v := range List(sc["steps"]) {
			st := Obj(v)
			t.step = Str(st["id"])
			t.element = ""
			labels(t, st, false)
			for _, raw := range List(st["ops"]) {
				op := Obj(raw)
				if o := Obj(op["element"]); o != nil {
					t.element = Str(o["id"])
					element(t, o, fixed(t.element))
				}
				t.element = Str(op["targetId"])
				element(t, Obj(op["set"]), fixed(t.element))
			}
		}
	}
	if doc["scenes"] == nil {
		scene(doc)
	}
	for _, v := range List(doc["scenes"]) {
		scene(Obj(v))
	}
	if !opt.Shared || opt.Scene != "" {
		return
	}
	meta := Obj(doc["meta"])
	mt := changeTarget{collection: "meta"}
	labels(mt, meta, false)
	styles(mt, meta, false)
	if opt.Font && meta != nil && Str(meta["x-defaultFont"]) == "" {
		// Legacy scenes inherit Segoe UI. Expose the implicit font without
		// materializing a field in a preview or changing any individual item.
		defaults := O{"x-defaultFont": "Segoe UI"}
		walk(mt, defaults, "x-defaultFont", false, false, true)
		if defaults["x-defaultFont"] != "Segoe UI" {
			meta["x-defaultFont"] = defaults["x-defaultFont"]
		}
	} else {
		walk(mt, meta, "x-defaultFont", false, false, true)
	}
	for _, kind := range []string{"themes", "masters", "layouts", "components"} {
		for _, row := range List(doc[kind]) {
			o := Obj(row)
			t := changeTarget{collection: kind, record: Str(o["id"])}
			styles(t, o, protected(o))
			if kind == "masters" {
				for _, key := range []string{"header", "footer", "numberFormat"} {
					walk(t, o, key, false, protected(o), false)
				}
			}
			for _, items := range [][]any{List(o["elements"]), List(Obj(o["base"])["elements"]), List(o["slots"])} {
				for _, entry := range items {
					node := Obj(entry)
					t.element = Str(node["id"])
					element(t, node, protected(o))
				}
			}
		}
	}
}

type fieldRun struct {
	raw    string
	lo, hi int
}
type hitRange struct {
	start, end int
	replace    bool
}

// Keep markup, URLs, CSS and entities outside the edited text nodes intact.
// Positions are rune offsets even for CJK strings and combining characters.
func visibleRuns(raw string, rich bool) ([]rune, []fieldRun) {
	if !rich || !strings.ContainsAny(raw, "<&") {
		r := []rune(raw)
		return r, []fieldRun{{raw, 0, len(r)}}
	}
	tk := html.NewTokenizer(strings.NewReader(raw))
	var chars []rune
	var runs []fieldRun
	muted := ""
	pending := false
	for {
		kind := tk.Next()
		if kind == html.ErrorToken {
			break
		}
		run := fieldRun{raw: string(tk.Raw()), lo: -1}
		switch kind {
		case html.TextToken:
			if muted == "" {
				text := string(tk.Text())
				if pending && strings.TrimSpace(text) == "" {
					break
				}
				if pending {
					chars = append(chars, '\n')
					pending = false
				}
				run.lo = len(chars)
				chars = append(chars, []rune(text)...)
				run.hi = len(chars)
			}
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			tag := tk.Token().Data
			if muted != "" {
				if kind == html.EndTagToken && tag == muted {
					muted = ""
				}
				break
			}
			switch tag {
			case "script", "style", "iframe", "object", "template", "svg", "audio", "video":
				if kind == html.StartTagToken {
					muted = tag
				}
			case "br":
				if kind != html.EndTagToken {
					chars = append(chars, '\n')
					pending = false
				}
			case "p", "li", "h1", "h2", "h3", "h4", "h5", "h6", "pre", "div", "blockquote":
				if kind == html.EndTagToken || len(chars) > 0 && chars[len(chars)-1] != '\n' {
					pending = true
				}
			}
		}
		runs = append(runs, run)
	}
	return chars, runs
}

func replaceRuns(plain []rune, runs []fieldRun, hits []hitRange, replacement string, rich bool) string {
	value := []rune(replacement)
	var out strings.Builder
	first := 0
	for _, r := range runs {
		if r.lo < 0 {
			out.WriteString(r.raw)
			continue
		}
		for first < len(hits) && hits[first].end <= r.lo {
			first++
		}
		at := r.lo
		changed := false
		var content strings.Builder
		for _, hit := range hits[first:] {
			if hit.start >= r.hi {
				break
			}
			if !hit.replace {
				continue
			}
			changed = true
			i, j := max(hit.start, r.lo), min(hit.end, r.hi)
			content.WriteString(string(plain[at:i]))
			// Retain formatting boundaries. Extra text inherits the last run.
			stop := len(value)
			if j < hit.end {
				stop = min(stop, j-hit.start)
			}
			content.WriteString(string(value[min(i-hit.start, stop):stop]))
			at = j
		}
		if !changed {
			out.WriteString(r.raw)
			continue
		}
		content.WriteString(string(plain[at:r.hi]))
		s := content.String()
		if rich {
			s = htmltext.EscapeString(s)
		}
		out.WriteString(s)
	}
	return out.String()
}

func searchPreview(chars []rune, a, b int) string {
	start, end := max(0, a-18), min(len(chars), b+30)
	sample := strings.ReplaceAll(string(chars[start:end]), "\n", " ")
	if start > 0 {
		sample = "…" + sample
	}
	if end < len(chars) {
		sample += "…"
	}
	return sample
}
func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_'
}
func findVisible(rx *regexp.Regexp, runes []rune, whole bool) []hitRange {
	raw := string(runes)
	var out []hitRange
	byteAt, at := 0, 0
	for _, pair := range rx.FindAllStringIndex(raw, -1) {
		start := at + utf8.RuneCountInString(raw[byteAt:pair[0]])
		end := start + utf8.RuneCountInString(raw[pair[0]:pair[1]])
		byteAt, at = pair[1], end
		if whole && (start > 0 && isWordChar(runes[start-1]) || end < len(runes) && isWordChar(runes[end])) {
			continue
		}
		out = append(out, hitRange{start, end, false})
	}
	return out
}

// A single pass builds the preview or updates a detached working copy.
// which is a zero-based match index, -1 means all matches.
func searchFields(plan *Plan, doc O, opt SearchQuery, which int, apply bool) (SearchResults, error) {
	result := SearchResults{}
	if opt.Find == "" && !opt.Font || len(opt.Find) > 8192 || len(opt.Replacement) > 1<<20 || strings.ContainsAny(opt.Find, "\r\n") || which < -1 {
		return result, issue("INVALID_COMMAND", "/find")
	}
	if opt.Font && apply && (strings.TrimSpace(opt.Find) == "" || strings.TrimSpace(opt.Replacement) == "" || strings.ContainsAny(opt.Replacement, ",;{}<>\n\r\x00")) {
		return result, issue("INVALID_COMMAND", "/replacement")
	}
	pattern := regexp.QuoteMeta(opt.Find)
	if !opt.Exact {
		pattern = "(?i)" + pattern
	}
	rx, err := regexp.Compile(pattern)
	if err != nil {
		return result, err
	}
	names := map[string]string{}
	var over bool
	var growth int64
	walkSearchFields(doc, opt, func(f docField) {
		if over {
			return
		}
		raw := Str(f.object[f.key])
		t := f.source
		locked := f.locked
		if level, _ := ruleLevel(plan, t); level == "locked" {
			locked = true
		}
		push := func(text string, i, j int) bool {
			if len(result.Matches) >= 100000 {
				over = true
				return false
			}
			k := len(result.Matches)
			result.Matches = append(result.Matches, Match{t.collection, t.record, t.slide, t.scene, t.element, t.step, f.key, text, i, j, locked})
			if locked {
				result.Skipped++
				return false
			}
			if which != -1 && which != k {
				return false
			}
			growth += int64(len(opt.Replacement))
			if growth > 64<<20 {
				over = true
				return false
			}
			result.Changed++
			return apply
		}
		if opt.Font {
			replace := func(prop, value string) string {
				if prop != "font-family" {
					return value
				}
				parts := strings.Split(value, ",")
				changed := false
				for i, part := range parts {
					name := strings.Trim(strings.TrimSpace(part), "'\"")
					if name == "" {
						continue
					}
					names[strings.ToLower(name)] = name
					if strings.EqualFold(name, opt.Find) && push(value, 0, 0) {
						parts[i] = strings.Replace(part, name, opt.Replacement, 1)
						changed = true
					}
				}
				if !changed {
					return value
				}
				return strings.Join(parts, ",")
			}
			next := ""
			if f.font {
				next = replace("font-family", raw)
			} else {
				next = walkRich(raw, struct{}{}, nil, nil, replace)
			}
			if apply && next != raw {
				f.object[f.key] = next
			}
			return
		}
		chars, runs := visibleRuns(raw, f.rich)
		hits := findVisible(rx, chars, opt.Word)
		changed := false
		for i, h := range hits {
			if (f.source.collection == "masters" || f.object["x-timeFields"] == true) && protectedMasterToken(chars, h.start, h.end) {
				continue
			}
			if push(searchPreview(chars, h.start, h.end), h.start, h.end) {
				hits[i].replace = true
				changed = true
			}
			if over {
				break
			}
		}
		if changed && !over {
			f.object[f.key] = replaceRuns(chars, runs, hits, opt.Replacement, f.rich)
		}
	})
	if over {
		return SearchResults{}, issue("LIMIT_EXCEEDED", "/find")
	}
	for _, key := range slices.Sorted(maps.Keys(names)) {
		result.Fonts = append(result.Fonts, names[key])
	}
	if which >= len(result.Matches) {
		return result, issue("NOT_FOUND", fmt.Sprintf("/matches/%d", which))
	}
	return result, nil
}
func protectedMasterToken(chars []rune, start, end int) bool {
	for i := max(0, start-24); i < end; i++ {
		if chars[i] != '{' {
			continue
		}
		for j := i + 1; j < min(i+25, len(chars)); j++ {
			if chars[j] == '}' {
				if j >= start && slices.Contains([]string{"page", "pages", "page:02", "title", "document", "section", "progress", "date", "time", "time:seconds", "datetime"}, string(chars[i+1:j])) {
					return true
				}
				break
			}
		}
	}
	return false
}
func (p *Plan) FindDocument(opt SearchQuery) (SearchResults, error) {
	return searchFields(p, p.Doc, opt, -1, false)
}
func (s *Store) ReplaceDocument(rev uint64, opt SearchQuery, which int) (SearchResults, error) {
	var res SearchResults
	_, err := s.change(rev, false, func(doc O, p *Plan) error {
		var err error
		res, err = searchFields(p, doc, opt, which, true)
		return err
	}, func(p, next *Plan) error {
		if err := unchangedLocks(p, next); err != nil {
			return err
		}
		return enforceEffects(p, next, Task{}, nil)
	})
	return res, err
}
