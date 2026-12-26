package stage

import (
	"cmp"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/segmenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The indices in a pair refer to logical clusters, never UTF-8 bytes or
// individual font glyphs. Explicit pairs take precedence over text equality.
type textPart struct {
	start, end int
	text       string
	areas      []ui.Rect
}

func splitText(text, mode string) []textPart {
	if text == "" || len(text) > 128<<10 {
		return nil
	}
	runes := []rune(text)
	var parts []textPart
	add := func(start, end int) {
		if start >= end || len(parts) > 1024 {
			return
		}
		parts = append(parts, textPart{start: start, end: end, text: string(runes[start:end])})
	}
	if mode == "paragraph" || mode == "group" {
		start := 0
		for i, ch := range runes {
			if ch == '\n' {
				add(start, i)
				start = i + 1
			}
		}
		add(start, len(runes))
		return parts
	}
	var seg segmenter.Segmenter
	seg.Init(runes)
	words := map[int]int{}
	if mode == "word" {
		for it := seg.WordIterator(); it.Next(); {
			w := it.Word()
			words[w.Offset] = w.Offset + len(w.Text)
			if len(words) > 1024 {
				return nil
			}
		}
	}
	// Include punctuation and whitespace, as in the browser word segmenter.
	// Unicode clusters keep combining marks and joined emoji together.
	for it := seg.GraphemeIterator(); it.Next(); {
		g := it.Grapheme()
		if l := len(parts); l > 0 {
			prev := &parts[l-1]
			if g.Offset < prev.end {
				continue
			}
			if mode == "word" && unicode.IsSpace(g.Text[0]) && unicode.IsSpace(runes[prev.start]) && g.Text[0] != '\n' && runes[prev.start] != '\n' {
				prev.end = g.Offset + len(g.Text)
				// Whitespace has no ink but reserves a matching index.
				continue
			}
		}
		add(g.Offset, max(words[g.Offset], g.Offset+len(g.Text)))
		if len(parts) > 1024 {
			return nil
		}
	}
	return parts
}
func explicitPairs(m store.O) map[int]int {
	out := map[int]int{}
	for _, v := range store.List(m["pairs"]) {
		pair := store.Obj(v)
		i, err := strconv.Atoi(store.Str(pair["from"]))
		if err != nil || i < 0 {
			continue
		}
		if _, ok := out[i]; ok {
			continue
		}
		j, err := strconv.Atoi(store.Str(pair["to"]))
		if err == nil {
			out[i] = j
		}
	}
	return out
}
func matchParts(a, b []textPart, m store.O) ([]int, []bool) {
	requested := explicitPairs(m)
	ids := map[string][]int{}
	for j, v := range b {
		ids[v.text] = append(ids[v.text], j)
	}
	used := make([]bool, len(b))
	into := make([]int, len(a))
	for i, v := range a {
		j, found := requested[i]
		if !found {
			j = -1
			q := ids[v.text]
			for len(q) > 0 && used[q[0]] {
				q = q[1:]
			}
			if len(q) > 0 {
				j = q[0]
				ids[v.text] = q[1:]
			}
		}
		if j < 0 || j >= len(b) || used[j] {
			j = -1
		} else {
			used[j] = true
		}
		into[i] = j
	}
	return into, used
}

// Route reordered words above and below the line. A prefix maximum and
// suffix minimum detect crossings in linear time, excluding invisible gaps.
func crossingParts(before []textPart, into []int) []bool {
	cross := make([]bool, len(into))
	high, low := -1, math.MaxInt
	for i := range into {
		j := len(into) - 1 - i
		if v := into[i]; v >= 0 && strings.TrimSpace(before[i].text) != "" {
			cross[i] = cross[i] || v < high
			high = max(high, v)
		}
		if v := into[j]; v >= 0 && strings.TrimSpace(before[j].text) != "" {
			cross[j] = cross[j] || v > low
			low = min(low, v)
		}
	}
	return cross
}

func (r *Renderer) matchText(p *ui.Painter, n *Node, b ui.Rect, source *textLayout, m, other store.O) {
	t := clamp(value(m, "r", 0))
	target := *n
	target.Text = cmp.Or(store.Str(other["content"]), store.Str(other["text"]))
	target.SourceText = ""
	dest := r.layout(&target, b)
	mode := store.Str(m["match"])
	before, after := splitText(source.text, mode), splitText(dest.text, mode)
	// Shape the full line first. Sampling its actual painted runs preserves
	// kerning, bidirectional order, explicit span colors and font fallback.
	ink := colorOf(n.Style["color"], "#17223b", 1)
	pad := float32(8)
	w, h := int(math.Ceil(float64(b.W+2*pad))), int(math.Ceil(float64(b.H+2*pad)))
	if w < 1 || h < 1 || w > 4096 || h > 4096 || w*h > 2<<20 || r.used+2*w*h > 16<<20 {
		source.draw(p, b.X, b.Y, tint(ink, n.Alpha*(1-t)))
		dest.draw(p, b.X, b.Y, tint(ink, n.Alpha*t))
		return
	}
	k := 1
	if w <= 2048 && h <= 2048 && w*h <= 512<<10 && r.used+8*w*h <= 16<<20 {
		k = 2
	}
	scale := float32(k)
	raster := func(l *textLayout, key string) *ui.Bitmap {
		cv := r.canvas(key+n.Source+"#"+n.ID, w*k, h*k)
		cv.Draw(p, func(q *ui.Painter) {
			q.Transform(ui.Matrix{A: scale, D: scale, X: scale * pad, Y: scale * pad}, func() { l.draw(q, 0, 0, ink) })
		})
		return cv.Bitmap()
	}
	first, last := raster(source, "\x00old/"), raster(dest, "\x00new/")
	show := func(img *ui.Bitmap, areas []ui.Rect, x, y, alpha float32) {
		if alpha <= 0 {
			return
		}
		for _, area := range areas {
			if area.W <= 0 || area.H <= 0 {
				continue
			}
			src := ui.Rect{X: (area.X + pad) * scale, Y: (area.Y + pad) * scale, W: area.W * scale, H: area.H * scale}
			area.X += b.X + x
			area.Y += b.Y + y
			p.ImageRegion(img, src, area, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, n.Alpha*alpha)})
		}
	}
	if len(before) == 0 || len(after) == 0 || len(before)+len(after) > 1024 || utf8.RuneCountInString(source.text)+utf8.RuneCountInString(dest.text) > 8192 {
		all := []ui.Rect{{X: -pad, Y: -pad, W: float32(w), H: float32(h)}}
		show(first, all, 0, 0, 1-t)
		show(last, all, 0, 0, t)
		return
	}
	into, used := matchParts(before, after, m)
	crossing := crossingParts(before, into)
	for j, token := range after {
		if strings.TrimSpace(token.text) == "" {
			continue
		}
		after[j].areas = dest.bounds(token.start, token.end)
		if !used[j] {
			show(last, after[j].areas, 0, 0, t)
		}
	}
	for i, token := range before {
		if strings.TrimSpace(token.text) == "" {
			continue
		}
		boxes := source.bounds(token.start, token.end)
		j := into[i]
		if j < 0 || len(after[j].areas) == 0 || len(boxes) == 0 {
			show(first, boxes, 0, 0, 1-t)
			if j >= 0 {
				show(last, after[j].areas, 0, 0, t)
			}
			continue
		}
		start, end := boxes[0], after[j].areas[0]
		dx, dy := end.X-start.X, end.Y-start.Y
		arc := float32(0)
		if crossing[i] && math.Abs(float64(dy)) < float64(start.H)*.5 {
			height := min(math.Abs(float64(dx))*.36, float64(start.H)*1.05)
			arc = float32(math.Copysign(height, float64(-dx)) * math.Sin(math.Pi*float64(t)))
		}
		if token.text == after[j].text {
			show(first, boxes, dx*t, dy*t+arc, 1)
		} else {
			show(first, boxes, dx*t, dy*t+arc, 1-t)
			show(last, after[j].areas, dx*(t-1), dy*(t-1)+arc, t)
		}
	}
}
