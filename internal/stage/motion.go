package stage

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func clamp(t float32) float32 { return min(1, max(t, 0)) }
func amount(m store.O) float32 {
	t := float32(math.Sin(math.Pi * store.Num(m["raw"], 0)))
	if m["hold"] == true {
		t = value(m, "r", 0)
	}
	return max(0, t*value(m, "intensity", 1))
}

func stagger(m store.O, i, n int) float32 {
	if m["index"] != nil || m["partKey"] != nil || m["rowId"] != nil || m["columnId"] != nil || n < 2 {
		return clamp(value(m, "r", 1))
	}
	d := max(1, value(m, "duration", 1))
	gap := min(d/float32(n), value(m, "staggerMs", d*.68/float32(n)))
	t := clamp((value(m, "raw", 0)*d - gap*float32(i)) / max(1, d-gap*float32(n-1)))
	return t * t * (3 - 2*t)
}
func paragraphKey(text string) string {
	var n uint32 = 2166136261
	for _, ch := range strings.TrimSpace(text) {
		n = (n ^ uint32(ch)) * 16777619
	}
	return strconv.FormatUint(uint64(n), 36)
}
func matchPart(m store.O, i int, id string) bool {
	if m["index"] != nil && int(value(m, "index", -1)) != i {
		return false
	}
	for _, k := range []string{"rowId", "columnId", "partKey"} {
		if m[k] != nil && store.Str(m[k]) != id {
			return false
		}
	}
	return true
}
func orderedAlpha(m store.O, i, n int, key string) float32 {
	order := store.List(m["dataOrder"])
	if len(order) == 0 {
		return stagger(m, i, n)
	}
	idx := -1
	for j, v := range order {
		if v == key {
			idx = j
			break
		}
	}
	if idx < 0 {
		return 1
	}
	d := max(1, value(m, "duration", 1))
	gap := min(.88*d/float32(max(1, len(order)-1)), value(m, "staggerMs", 0))
	q := clamp((value(m, "raw", 0)*d - gap*float32(idx)) / (d - gap*float32(len(order)-1)))
	return q * q * (3 - 2*q)
}
func itemAlpha(n *Node, i, total int, id string) float32 {
	t := float32(1)
	for _, m := range n.Motion {
		if m["kind"] == "rows" && matchPart(m, i, id) {
			t *= orderedAlpha(m, i, total, id)
		}
	}
	return t
}
func (r *Renderer) anchor(f *Frame, n *Node) {
	origin := f.ByID(store.Str(n.Spawn["elementId"]))
	interval := store.List(n.Spawn["range"])
	if origin == nil || len(interval) != 2 {
		return
	}
	b := content(origin)
	l := r.layout(origin, b)
	boxes := l.bounds(max(0, int(store.Num(interval[0], 0))), min(utf8.RuneCountInString(l.text), int(store.Num(interval[1], 0))))
	if len(boxes) == 0 {
		return
	}
	x, y, x1, y1 := boxes[0].X, boxes[0].Y, boxes[0].X, boxes[0].Y
	for _, q := range boxes {
		x = min(x, q.X)
		y = min(y, q.Y)
		x1 = max(x1, q.X+q.W)
		y1 = max(y1, q.Y+q.H)
	}
	sx, sy := origin.Point(b.X+(x+x1)/2, b.Y+(y+y1)/2)
	mx, my := origin.Point(origin.Width/2, origin.Height/2)
	t := 1 - clamp(value(n.Spawn, "progress", 1))
	n.Transform[4] += (sx - mx) * t
	n.Transform[5] += (sy - my) * t
}

func (r *Renderer) textEffects(p *ui.Painter, n *Node, b ui.Rect, l *textLayout, draw func()) {
	var parts []store.O
	for _, m := range n.Motion {
		switch m["kind"] {
		case "paragraphs", "levels", "dim":
			parts = append(parts, m)
		case "codeLine", "codeHighlight":
			row := int(value(m, "index", value(m, "line", 1)-1))
			if row >= 0 && row < len(l.metrics.Lines) {
				line := l.metrics.Lines[row]
				p.Fill(ui.Rect{X: b.X, Y: b.Y + line.Y, W: b.W, H: line.Height}, colorOf(m["color"], "#ffd265", .45*amount(m)), 3)
			}
		}
	}
	if len(parts) == 0 {
		draw()
		return
	}
	lines := strings.Split(l.text, "\n")
	if l.parts == nil {
		raw := n.SourceText
		if raw == "" {
			raw = n.Text
		}
		l.parts = paragraphParts(raw, n.Kind)
	}
	start, i, remain := 0, 0, 0
	for row, part := range lines {
		end := start + utf8.RuneCountInString(part)
		alpha := float32(1)
		if remain == 0 && row > 0 && i < len(l.parts)-1 {
			i++
		}
		item := paragraphPart{id: paragraphKey(part) + ".0", level: "level0", lines: 1}
		if i < len(l.parts) {
			item = l.parts[i]
		}
		if remain == 0 {
			remain = item.lines
		}
		remain--
		for _, m := range parts {
			code := item.id
			if m["kind"] == "levels" {
				code = item.level
			}
			if !matchPart(m, i, code) {
				continue
			}
			v := stagger(m, i, len(l.parts))
			if m["kind"] == "dim" {
				v = 1 - v*(1-value(m, "intensity", .4))
			}
			alpha *= v
		}
		boxes := l.bounds(start, end)
		if len(boxes) > 0 && alpha > 0 {
			top, bottom := boxes[0].Y, boxes[0].Y
			for _, q := range boxes {
				top = min(top, q.Y)
				bottom = max(bottom, q.Y+q.H)
			}
			p.Clip(ui.Rect{X: b.X - 8, Y: b.Y + top, W: b.W + 16, H: bottom - top}, 0, func() {
				if alpha >= 1 {
					draw()
					return
				}
				l.draw(p, b.X, b.Y, colorOf(n.Style["color"], "#17223b", alpha*n.Alpha))
			})
		}
		start = end + 1
	}
}

func maskRect(m store.O, w, h float32) ui.Rect {
	o := store.Obj(m["rect"])
	return ui.Rect{X: value(o, "x", 0), Y: value(o, "y", 0), W: value(o, "w", w), H: value(o, "h", h)}
}
func reveal(rect ui.Rect, m store.O) ui.Rect {
	t := clamp(value(m, "r", 1))
	if m["reverse"] == true {
		t = 1 - t
	}
	dir := store.Str(m["direction"])
	if m["invert"] == true {
		t = 1 - t
		switch dir {
		case "up":
			dir = "down"
		case "down":
			dir = "up"
		case "right":
			dir = "left"
		default:
			dir = "right"
		}
	}
	switch dir {
	case "right":
		rect.X += rect.W * (1 - t)
		rect.W *= t
	case "up":
		rect.H *= t
	case "down":
		rect.Y += rect.H * (1 - t)
		rect.H *= t
	default:
		rect.W *= t
	}
	return rect
}

func (r *Renderer) decorate(p *ui.Painter, n *Node) {
	if len(n.Motion) == 0 && len(n.Appearance) == 0 && n.Blur == 0 {
		r.layer(p, n)
		return
	}
	b := ui.Rect{W: n.Width, H: n.Height}
	look := n.Appearance
	radius := value(look, "radius", value(n.Style, "radius", 6))
	if g := value(look, "glow", 0); g > 0 {
		p.Shadow(b, radius, 0, 0, min(g, 60), 1, colorOf(look["color"], "#5cbeff", n.Alpha*.7))
	}
	if g := value(look, "shadow", 0); g > 0 {
		p.Shadow(b, radius, 0, g*.4, min(g, 60), 0, s.RGBA(9, 24, 45, .22*n.Alpha))
	}
	var feather store.O
	draw := func() {
		if (n.Blur >= .35 || feather != nil || value(look, "feather", 0) > 0) && r.filtered(p, n, false, feather) {
			return
		}
		r.layer(p, n)
	}
	if path := appearanceClip(look, n); path != nil && value(look, "feather", 0) <= 0 {
		prior := draw
		draw = func() { p.ClipPath(path, prior) }
	}
	for _, m := range n.Motion {
		if m["kind"] == "mask" && value(m, "feather", 0) > 0 {
			feather = m
		}
	}
	for _, m := range n.Motion {
		a := amount(m) * n.Alpha
		c := colorOf(m["color"], "#ffc465", a)
		switch m["kind"] {
		case "glow", "shadow":
			dy := float32(0)
			if m["kind"] == "shadow" {
				dy = 5
				c = colorOf(m["color"], "#000000", a*.36)
			}
			if a > 0 {
				p.Shadow(b, value(n.Style, "radius", 6), 0, dy, max(1, a*15), 2, c)
			}
		case "blur":
			if n.Kind != "text" && n.Kind != "equation" {
				n.Blur = max(n.Blur, min(24, amount(m)*4))
			}
		case "mask", "wipe", "reveal", "trace", "write":
			if m["kind"] == "trace" || m["kind"] == "write" {
				if n.Kind == "svg" && len(r.artwork(n.Asset)) > 0 {
					continue
				}
				if path := tracePath(n, m); path != nil {
					prior := draw
					draw = func() { prior(); traceLine(p, n, m, path) }
					continue
				}
			}
			if m["kind"] == "mask" && value(m, "feather", 0) > 0 {
				continue
			}
			prior := draw
			if m["kind"] == "mask" && (m["effect"] == "ellipse" || m["effect"] == "circle") {
				q := maskRect(m, b.W, b.H)
				t := clamp(value(m, "r", 0))
				if m["reverse"] == true {
					t = 1 - t
				}
				radius := float32(math.Hypot(float64(q.W), float64(q.H))) * .5 * t
				cx, cy := q.X+q.W/2, q.Y+q.H/2
				draw = func() {
					if m["invert"] != true {
						if radius > 0 {
							p.Clip(ui.Rect{X: cx - radius, Y: cy - radius, W: radius * 2, H: radius * 2}, radius, prior)
						}
					} else {
						path := new(ui.Path).MoveTo(0, 0).LineTo(b.W, 0).LineTo(b.W, b.H).LineTo(0, b.H).Close()
						for i := 0; i <= 64; i++ {
							a := -float64(i) * math.Pi / 32
							x, y := cx+radius*float32(math.Cos(a)), cy+radius*float32(math.Sin(a))
							if i == 0 {
								path.MoveTo(x, y)
							} else {
								path.LineTo(x, y)
							}
						}
						p.ClipPath(path.Close(), prior)
					}
				}
			} else {
				q := reveal(b, m)
				draw = func() {
					if q.W > 0 && q.H > 0 {
						p.Clip(q, 0, prior)
					}
				}
			}
		}
	}
	if n.Back {
		p.Transform(ui.Matrix{A: -1, D: 1, X: n.Width}, draw)
	} else {
		draw()
	}
	if width := value(look, "stroke", 0); width > 0 {
		p.Border(b, colorOf(look["strokeColor"], "#519fcf", n.Alpha), width, radius)
	}
	if strength := value(look, "spotlight", 0); strength > 0 {
		q := maskRect(store.O{"rect": look["focus"]}, n.Width, n.Height)
		shade(p, b, q, clamp(strength)*n.Alpha)
	}
	for _, m := range n.Motion {
		a := amount(m) * n.Alpha
		c := colorOf(m["color"], "#ffc465", a)
		switch m["kind"] {
		case "underline":
			p.Line(0, b.H-2, b.W, b.H-2, max(.1, a*3), c)
		case "surround", "indicate":
			pad := value(m, "padding", 8)
			if a > .001 {
				q := ui.Rect{X: -pad, Y: -pad, W: b.W + 2*pad, H: b.H + 2*pad}
				sw := value(m, "amount", 3) * clamp(amount(m))
				if m["effect"] == "rect" {
					p.Border(q, c, sw, 6)
				} else {
					if m["effect"] == "glow" {
						p.Shadow(q, min(q.W, q.H)/2, 0, 0, 18, 1, c)
					}
					p.Transform(ui.Matrix{A: 1, D: 1, X: -pad, Y: -pad}, func() { p.StrokePath(outline(q.W, q.H, "ellipse"), sw, c) })
				}
			}
		case "spotlight":
			if m["rect"] != nil {
				shade(p, b, maskRect(m, b.W, b.H), .68*a)
			}
		}
	}
}
func shade(p *ui.Painter, b, q ui.Rect, strength float32) {
	c := s.RGBA(0, 0, 0, clamp(strength))
	x, y, r, d := max(b.X, q.X), max(b.Y, q.Y), min(b.X+b.W, q.X+q.W), min(b.Y+b.H, q.Y+q.H)
	if r <= x || d <= y {
		p.Fill(b, c, 0)
		return
	}
	p.Fill(ui.Rect{X: b.X, Y: b.Y, W: b.W, H: y - b.Y}, c, 0)
	p.Fill(ui.Rect{X: b.X, Y: d, W: b.W, H: b.Y + b.H - d}, c, 0)
	p.Fill(ui.Rect{X: b.X, Y: y, W: x - b.X, H: d - y}, c, 0)
	p.Fill(ui.Rect{X: r, Y: y, W: b.X + b.W - r, H: d - y}, c, 0)
}

type discPainter interface {
	FillDiscs([]ui.Rect, []s.Color)
}

// A run ends before any intervening spotlight or trail. Never reorder
// translucent heads, and never batch pick probes or export rasterization.
type discBatch struct {
	rects  []ui.Rect
	colors []s.Color
}

func (b *discBatch) flush(p *ui.Painter) {
	if b != nil && len(b.rects) > 0 {
		any(p).(discPainter).FillDiscs(b.rects, b.colors)
		b.rects = b.rects[:0]
		b.colors = b.colors[:0]
	}
}

func (r *Renderer) effects(p *ui.Painter, f *Frame, alpha float32) {
	var batch *discBatch
	if _, ok := any(p).(discPainter); ok && p.Accelerated() {
		batch = &r.discs
	}
	paintEffects(p, f, alpha, batch)
}

func paintEffects(p *ui.Painter, f *Frame, alpha float32, batch *discBatch) {
	budget := particleBudget
	for _, n := range f.Nodes {
		for _, m := range n.Motion {
			switch m["kind"] {
			case "spotlight":
				batch.flush(p)
				if m["rect"] == nil {
					b := rect(n.Box)
					b.X -= 10
					b.Y -= 10
					b.W += 20
					b.H += 20
					shade(p, ui.Rect{W: f.Width, H: f.Height}, b, .55*amount(m)*alpha)
				}
			case "particles":
				if m["active"] == true && budget > 0 {
					budget -= particles(p, n, m, alpha, budget, nil, batch)
				}
			}
		}
	}
	batch.flush(p)
}

func seedAt(seed, index uint32) float32 {
	x := seed ^ (index+1)*0x9e3779b1
	x = (x ^ (x >> 16)) * 0x7feb352d
	x = (x ^ (x >> 15)) * 0x846ca68b
	x ^= x >> 16
	return float32(x) / 4294967296
}

const particleBudget = 80000

// Hit testing reuses the exact seeded positions and the global trail
// budget. Normal playback stores no particle positions for the editor.
func particles(p *ui.Painter, n *Node, m store.O, alpha float32, budget int, pick *effectProbe, batch *discBatch) int {
	points, _ := m["path"].(*motionPoints)
	var path []any
	if points == nil {
		path = store.List(m["path"])
	}
	pos := func(t float32) (float32, float32) {
		if points != nil && len(points.coords) > 1 {
			v := clamp(t) * float32(len(points.coords)-1)
			i := min(len(points.coords)-2, int(v))
			a, b := points.coords[i], points.coords[i+1]
			f := v - float32(i)
			return a.X + (b.X-a.X)*f, a.Y + (b.Y-a.Y)*f
		}
		if len(path) > 1 {
			v := clamp(t) * float32(len(path)-1)
			i := min(len(path)-2, int(v))
			a, b := store.Obj(path[i]), store.Obj(path[i+1])
			x, y := value(a, "x", 0), value(a, "y", 0)
			f := v - float32(i)
			return x + (value(b, "x", 0)-x)*f, y + (value(b, "y", 0)-y)*f
		}
		if n.Kind == "edge" {
			return n.EdgePoint(t)
		}
		theta := float64(t) * 2 * math.Pi
		return n.Box[0] + n.Box[2]*(.5+.5*float32(math.Cos(theta))), n.Box[1] + n.Box[3]*(.5+.5*float32(math.Sin(theta)))
	}
	seed := uint32(store.Num(m["seed"], 1))
	raw := value(m, "raw", 0)
	gain := alpha * clamp(value(m, "intensity", 1)*min(1, raw*18, (1-raw)*18))
	if gain <= 0 {
		return 0
	}
	first := colorOf(m["color"], "#5acbef", 1)
	last := first
	if m["endColor"] != nil {
		last = colorOf(m["endColor"], "#5acbef", 1)
	}
	rate := value(m, "rate", 1)
	if m["reverse"] == true {
		rate = -rate
	}
	trail := value(m, "trail", .038)
	ticks := min(10, int(math.Ceil(float64(trail*60))))
	used := 0
	if ticks > 0 {
		batch.flush(p)
		batch = nil
	}
	baseSize := value(m, "amount", 5)
	for i := range min(budget, int(value(m, "count", 42))) {
		a, q := seedAt(seed, uint32(i)*2), seedAt(seed, uint32(i)*2+1)
		t := a + raw*rate
		t -= float32(math.Floor(float64(t)))
		blend := func(c, d uint8) uint8 { return uint8(float32(c)*(1-t) + float32(d)*t + .5) }
		color := tint(s.Color{R: blend(first.R, last.R), G: blend(first.G, last.G), B: blend(first.B, last.B), A: blend(first.A, last.A)}, gain*(.5+.5*q))
		size := min(80, max(.5, baseSize*(.5+q*.7)))
		x, y := pos(t)
		if pick == nil {
			dot := ui.Rect{X: x - size*.5, Y: y - size*.5, W: size, H: size}
			if batch != nil {
				if len(batch.rects) == 8192 {
					batch.flush(p)
				}
				batch.rects = append(batch.rects, dot)
				batch.colors = append(batch.colors, color)
			} else {
				p.Fill(dot, color, size/2)
			}
		} else if color.A != 0 && pick.near(x, y, x, y, size/2) {
			pick.found = true
		}
		used++
		for j := 1; j <= ticks && used < budget; j++ {
			tail := t - float32(math.Copysign(float64(trail), float64(rate)))*float32(j)/float32(ticks)
			u, v := pos(clamp(tail))
			ink := tint(color, 1-(float32(j)-.5)/float32(ticks))
			if pick == nil {
				p.StrokePath(new(ui.Path).MoveTo(x, y).LineTo(u, v), .6*size, ink)
			} else if ink.A != 0 && pick.near(x, y, u, v, .3*size) {
				pick.found = true
			}
			used++
			x, y = u, v
			if tail <= 0 || tail >= 1 {
				break
			}
		}
		if used >= budget {
			break
		}
	}
	return used
}
