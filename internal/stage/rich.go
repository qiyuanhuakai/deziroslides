package stage

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/egoist/mygo/ui/syntax"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"golang.org/x/net/html"
)

func fontName(raw string) string {
	name, _, _ := strings.Cut(raw, ",")
	return strings.Trim(strings.TrimSpace(name), "\"'")
}

func cssRun(a *rt.Attributes, css string, size float32) {
	for d := range strings.SplitSeq(css, ";") {
		k, v, ok := strings.Cut(d, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "!important"))
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "font-size":
			parent := size
			if a.Size > 0 {
				parent = a.Size
			}
			a.Size = max(.1, min(2048, float32(store.CSSFontSize(v, float64(parent)))))
		case "font-family":
			a.Font = fontName(v)
		case "font-weight":
			if v == "bold" || v == "bolder" {
				a.Weight = 700
			} else if v == "normal" {
				a.Weight = 400
			} else if n, err := strconv.Atoi(v); err == nil {
				a.Weight = max(100, min(900, n))
			}
		case "font-style":
			a.Italic = v == "italic" || v == "oblique"
		case "color":
			if c, ok := paintColor(v); ok {
				a.Color = c
			}
		case "background-color", "background":
			if c, ok := paintColor(v); ok {
				a.Background = c
			}
		case "text-decoration", "text-decoration-line":
			a.Underline = strings.Contains(v, "underline")
			a.Strikethrough = strings.Contains(v, "line-through")
		case "vertical-align":
			if v == "sub" || v == "super" {
				a.Tag = v
			}
		}
	}
}

// ParseText translates the document's safe inline vocabulary to MyGo runs.
// Paste parsers are intentionally unsuitable for existing document data:
// they normally drop the source fonts and inherit the editor's theme.
func ParseText(raw string, size float32) rt.Text {
	if !strings.ContainsAny(raw, "<&") {
		return rt.NewText(raw)
	}
	type entry struct {
		tag string
		a   rt.Attributes
	}
	stack := []entry{{}}
	var paragraphs []rt.Paragraph
	var p rt.Paragraph
	var lists []rt.ListKind
	pending := false
	flush := func() {
		paragraphs = append(paragraphs, p)
		p = rt.Paragraph{}
		pending = false
	}
	add := func(v string, a rt.Attributes) {
		if pending {
			flush()
		}
		first := true
		for line := range strings.SplitSeq(v, "\n") {
			if !first {
				flush()
			}
			first = false
			if line != "" {
				p.Runs = append(p.Runs, rt.Run{Text: line, Attributes: a})
			}
		}
	}
	z := html.NewTokenizer(strings.NewReader(raw))
	var muted string
	for {
		typ := z.Next()
		if typ == html.ErrorToken {
			break
		}
		if muted != "" {
			if typ == html.EndTagToken && z.Token().Data == muted {
				muted = ""
			}
			continue
		}
		if typ == html.TextToken {
			t := string(z.Text())
			if pending && strings.TrimSpace(t) == "" {
				continue
			}
			add(t, stack[len(stack)-1].a)
			continue
		}
		if typ != html.StartTagToken && typ != html.SelfClosingTagToken && typ != html.EndTagToken {
			continue
		}
		el := z.Token()
		tag := el.Data
		block := slices.Contains([]string{"p", "div", "li", "h1", "h2", "h3", "h4", "h5", "h6", "pre", "blockquote"}, tag)
		if typ == html.EndTagToken {
			if block {
				pending = true
			}
			if (tag == "ol" || tag == "ul") && len(lists) > 0 {
				lists = lists[:len(lists)-1]
			}
			for j := len(stack) - 1; j >= 1; j-- {
				if stack[j].tag == tag {
					stack = stack[:j]
					break
				}
			}
			continue
		}
		if block && (pending || len(p.Runs) > 0) {
			flush()
		}
		a := stack[len(stack)-1].a
		switch tag {
		case "script", "style", "iframe", "object", "template", "svg", "video", "audio":
			if typ == html.StartTagToken {
				muted = tag
			}
			continue
		case "br":
			flush()
			continue
		case "hr", "img", "wbr", "meta", "link", "input":
			continue
		case "ol":
			lists = append(lists, rt.Numbers)
		case "ul":
			lists = append(lists, rt.Bullets)
		case "li":
			if len(lists) > 0 {
				p.Style.List = lists[len(lists)-1]
				p.Style.Indent = len(lists) - 1
			}
		case "h1", "h2", "h3", "h4", "h5", "h6":
			p.Style.Heading = int(tag[1] - '0')
		case "blockquote":
			p.Style.Quote = true
		case "pre":
			p.Style.CodeBlock = true
		case "b", "strong":
			a.Weight = 700
		case "u":
			a.Underline = true
		case "i", "em":
			a.Italic = true
		case "s", "strike", "del":
			a.Strikethrough = true
		case "mark":
			a.Background = s.RGB(253, 225, 97)
		case "code":
			a.Code = true
		case "sub":
			a.Tag = "sub"
		case "sup":
			a.Tag = "super"
		}
		for _, attr := range el.Attr {
			switch attr.Key {
			case "style":
				cssRun(&a, attr.Val, size)
			case "color":
				if c, ok := paintColor(attr.Val); ok {
					a.Color = c
				}
			case "href":
				if tag == "a" && (strings.HasPrefix(attr.Val, "https://") || strings.HasPrefix(attr.Val, "http://") || strings.HasPrefix(attr.Val, "mailto:")) {
					a.Link = attr.Val
				}
			}
		}
		if typ == html.StartTagToken && len(stack) < 256 {
			stack = append(stack, entry{tag, a})
		}
	}
	if len(p.Runs) > 0 || len(paragraphs) == 0 || pending {
		flush()
	}
	return rt.TextOf(paragraphs...)
}

// EncodeText only serializes a changed selection. Untouched objects retain
// their exact source bytes. Do not emit browser metadata into slide text.
func EncodeText(text rt.Text) string {
	// The native editor's HTML encoder omits application tags. Preserve
	// baseline shifts explicitly; keep the encoder's escaping of user text.
	var paras []rt.Paragraph
	marker := ""
	i := -1
	for _, para := range text.Paragraphs() {
		i++
		for j, run := range para.Runs {
			if run.Attributes.Tag != "super" && run.Attributes.Tag != "sub" {
				continue
			}
			if marker == "" {
				for _, v := range text.Paragraphs() {
					v.Runs = slices.Clone(v.Runs)
					paras = append(paras, v)
				}
				raw := text.HTML()
				marker = "\uE000"
				for strings.Contains(raw, marker) {
					marker += "\uE001"
				}
			}
			tag := "sup"
			if run.Attributes.Tag == "sub" {
				tag = "sub"
			}
			paras[i].Runs[j].Text = marker + tag + marker + run.Text + marker + "/" + tag + marker
		}
	}
	if marker != "" {
		text = rt.TextOf(paras...)
	}
	raw := strings.TrimPrefix(text.HTML(), `<meta charset="utf-8">`)
	if marker != "" {
		for _, tag := range []string{"sup", "sub", "/sup", "/sub"} {
			raw = strings.ReplaceAll(raw, marker+tag+marker, "<"+tag+">")
		}
	}
	if strings.HasPrefix(raw, "<p>") && strings.HasSuffix(raw, "</p>") && strings.Count(raw, "<p>") == 1 {
		raw = raw[3 : len(raw)-4]
	}
	return raw
}

func codeText(raw, language string, numbers bool, marked, theme string) rt.Text {
	ink := [6]string{"#8090a5", "#ad5bdf", "#159976", "#3787e5", "#75899b", "#db7733"}
	switch theme {
	case "dark":
		ink = [6]string{"#a6b8d1", "#e0aaff", "#73e2bf", "#86c1ff", "#a3b7ce", "#ffbc7d"}
	case "light":
		ink = [6]string{"#526479", "#76319b", "#006b4f", "#1257b3", "#536674", "#9b4609"}
	case "plain":
		ink = [6]string{"#526479"}
	}
	lang := syntax.LanguageNamed(language)
	var state uint64
	lines := strings.Split(raw, "\n")
	markedLines := map[int]bool{}
	for v := range strings.SplitSeq(marked, ",") {
		one, two, _ := strings.Cut(strings.TrimSpace(v), "-")
		a, _ := strconv.Atoi(one)
		b, _ := strconv.Atoi(two)
		for i := max(a, 1); i <= min(max(a, b), len(lines)); i++ {
			markedLines[i] = true
		}
	}
	pp := make([]rt.Paragraph, 0, len(lines))
	var tokens []syntax.Token
	for i, line := range lines {
		para := rt.Paragraph{Style: rt.ParagraphStyle{CodeBlock: true}}
		put := func(t string, c string) {
			a := rt.Attributes{Code: true}
			if c != "" {
				a.Color = colorOf(c, "", 1)
			}
			if markedLines[i+1] {
				a.Background = s.RGBA(247, 185, 56, .24)
			}
			para.Runs = append(para.Runs, rt.Run{Text: t, Attributes: a})
		}
		if numbers {
			put(fmt.Sprintf("%*d  ", len(strconv.Itoa(len(lines))), i+1), ink[0])
		}
		pos := 0
		if lang != nil && lang.Tokenizer != nil {
			tokens, state = lang.Tokenizer.Tokenize(line, state, tokens[:0])
			for _, tok := range tokens {
				c := ""
				switch tok.Kind {
				case syntax.TokenKeyword, syntax.TokenTag:
					c = ink[1]
				case syntax.TokenString, syntax.TokenRegexp:
					c = ink[2]
				case syntax.TokenType, syntax.TokenFunction:
					c = ink[3]
				case syntax.TokenComment:
					c = ink[4]
				case syntax.TokenNumber, syntax.TokenConstant:
					c = ink[5]
				}
				if tok.End > pos && tok.End <= len(line) {
					put(line[pos:tok.End], c)
					pos = tok.End
				}
			}
		}
		if pos < len(line) {
			put(line[pos:], "")
		}
		pp = append(pp, para)
	}
	return rt.TextOf(pp...)
}
func spanRows(k layoutKey, inline *mathRuns, painter *ui.Painter) ([]ui.Span, string) {
	var raw rt.Text
	switch k.kind {
	case "code":
		raw = codeText(k.text, k.language, k.numbers, k.marked, k.codeTheme)
	case "markdown":
		raw = rt.ParseMarkdown(k.text)
	default:
		raw = ParseText(k.text, k.size)
	}
	var spans []ui.Span
	var text strings.Builder
	add := func(t string, look s.Attr) {
		if t != "" {
			text.WriteString(t)
			spans = append(spans, ui.Span{Text: t, Style: look})
			if inline != nil {
				inline.index += utf8.RuneCountInString(t)
			}
		}
	}
	count := 0
	for i, p := range raw.Paragraphs() {
		if i > 0 {
			add("\n", s.Of())
		}
		if p.Style.List != rt.NoList {
			lead := "•  "
			if p.Style.List == rt.Numbers {
				count++
				lead = fmt.Sprintf("%d. ", count)
			}
			add(strings.Repeat("  ", min(16, p.Style.Indent))+lead, s.Of())
		} else {
			count = 0
		}
		if p.Style.Quote {
			add("│  ", s.TextColor(s.RGB(106, 127, 163)))
		}
		for _, run := range p.Runs {
			a := run.Attributes
			var look []s.Attr
			if p.Style.Heading > 0 {
				look = append(look, s.FontWeight(s.Bold), s.FontSize(k.size*max(1.05, 1.9-float32(p.Style.Heading)*.16)))
			}
			if (a.Code || p.Style.CodeBlock) && k.kind != "code" {
				look = append(look, s.Font("monospace"))
			}
			if a.Link != "" {
				look = append(look, s.TextColor(s.RGB(55, 134, 226)), s.Underline(true))
			}
			if a.Font != "" {
				look = append(look, s.Font(a.Font))
			}
			if a.Size > 0 {
				look = append(look, s.FontSize(a.Size*k.ratio))
			}
			if a.Weight > 0 {
				look = append(look, s.FontWeight(s.Weight(a.Weight)))
			}
			if a.Italic {
				look = append(look, s.Italic(true))
			}
			if a.Underline {
				look = append(look, s.Underline(true))
			}
			if a.Strikethrough {
				look = append(look, s.Strikethrough(true))
			}
			if a.Color.A > 0 {
				look = append(look, s.TextColor(a.Color))
			}
			if a.Background.A > 0 {
				look = append(look, s.Background(a.Background))
			}
			if a.Tag == "super" || a.Tag == "sub" {
				shift := k.size * .34
				if a.Tag == "sub" {
					shift = -k.size * .19
				}
				look = append(look, s.BaselineShift(shift), s.FontSize(.72*k.size))
			}
			style := s.Of(look...)
			if inline != nil && !a.Code && !p.Style.CodeBlock && strings.Contains(run.Text, "$") {
				size := k.size
				if a.Size > 0 {
					size = a.Size * k.ratio
				}
				inline.split(painter, run.Text, size, a.Color, func(v string) { add(v, style) }, func(box formulaBox) {
					spans = append(spans, ui.Span{Text: "\ufffc", ObjectWidth: box.width, ObjectHeight: box.above + box.below, ObjectDescent: box.below, Style: style})
					text.WriteRune('\ufffc')
				})
			} else {
				add(run.Text, style)
			}
		}
	}
	return spans, text.String()
}

// Walk just the runs that contribute visible text. An explicit size on
// every run overrides the box default, including a larger inline size.
func textRuns(n *Node, base float64, visit func(string, float64)) {
	family := fontName(store.Str(n.Style["fontFamily"]))
	if !strings.Contains(n.Text, "<") || (n.Kind != "text" && n.Kind != "shape" && n.Kind != "edge") {
		visit(family, base)
		return
	}
	doc := ParseText(n.Text, float32(base))
	for _, r := range doc.Runs(0, doc.Len()) {
		if strings.TrimSpace(r.Text) == "" {
			continue
		}
		size := float64(r.Attributes.Size)
		if size <= 0 {
			size = base
		}
		name := fontName(r.Attributes.Font)
		if name == "" {
			name = family
		}
		visit(name, size)
	}
}

func smallestType(n *Node, base float64) float64 {
	smallest := 0.
	textRuns(n, base, func(_ string, size float64) {
		if size > 0 && (smallest == 0 || size < smallest) {
			smallest = size
		}
	})
	if smallest == 0 {
		return base
	}
	return smallest
}

// FontFamilies lists the requested system faces for this visible object.
// A registered document font has already been resolved within the deck.
func (r *Renderer) FontFamilies(n *Node) []string {
	var names []string
	textRuns(n, 26, func(name string, _ float64) {
		if name != "" && r.fonts[name] == "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	})
	return names
}
