package stage

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"image/color"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (r *Renderer) face(p *ui.Painter, n *Node, b ui.Rect) {
	size := value(n.Style, "fontSize", 26)
	ink := colorOf(n.Style["color"], "#17223b", n.Alpha)
	if n.Caption != "" {
		labelH := min(b.H*.36, size*1.85)
		b.H -= labelH
		r.Label(p, ui.Rect{X: b.X, Y: b.Y + b.H, W: b.W, H: labelH}, n.Caption, size*.89, 400, ink, "center")
	}
	if n.Plot != nil {
		r.morphChart(p, n, b)
		return
	}
	switch n.Kind {
	case "image", "svg":
		r.picture(p, n, b)
	case "chart":
		chart := r.charts[n.Chart]
		if chart == nil && n.Chart != "" {
			if len(r.charts) >= 128 {
				clear(r.charts)
			}
			var err error
			chart, err = ui.ParseSVG([]byte(n.Chart))
			if err == nil {
				r.charts[n.Chart] = chart
			}
		}
		if chart != nil {
			r.svg(p, chart, b, ink, n.Alpha)
		} else if n.Dataset != nil {
			r.table(p, n, b, nil)
		}
	case "figure":
		r.figure(p, n, b)
	case "table":
		r.table(p, n, b, nil)
	case "equation":
		r.formula(p, n, b)
	default:
		for _, m := range n.Motion {
			if other := store.Obj(m["destination"]); other != nil {
				r.matchText(p, n, b, r.layout(n, b), m, other)
				return
			}
		}
		if n.Text == "" && n.SourceText == "" {
			return
		}
		l := r.layout(n, b)
		draw := func() { l.draw(p, b.X, b.Y, ink) }
		r.textEffects(p, n, b, l, draw)
	}
}

func (r *Renderer) picture(p *ui.Painter, n *Node, box ui.Rect) {
	var img *ui.Bitmap
	var vector *ui.SVG
	if id := store.Str(n.Data["videoAssetId"]); id != "" && r.Media != nil {
		img = r.Media(id)
	}
	if img == nil {
		if err := r.ensure(n.Asset); err != nil {
			p.Border(box, s.RGBA(158, 166, 181, n.Alpha*.62), 1, 4)
			r.Label(p, box, "▧  "+cmp.Or(n.Alt, n.Name, n.Asset), 16, 400, s.RGBA(140, 151, 171, n.Alpha), "center")
			return
		}
		img, vector = r.assets[n.Asset], r.vectors[n.Asset]
	}
	var w, h float32
	if img != nil {
		iw, ih := img.Size()
		w, h = float32(iw), float32(ih)
	} else if vector != nil {
		w, h = vector.Size()
	}
	if w < .001 || h < .001 {
		return
	}
	x := max(0, min(.99, value(n.CropRect, "x", 0)))
	y := max(0, min(.99, value(n.CropRect, "y", 0)))
	cw := min(1-x, max(.01, value(n.CropRect, "width", 1)))
	ch := min(1-y, max(.01, value(n.CropRect, "height", 1)))
	viewport := ui.Rect{X: box.X - box.W*x/cw, Y: box.Y - box.H*y/ch, W: box.W / cw, H: box.H / ch}
	dst := viewport
	if n.Fit != "stretch" {
		k := min(viewport.W/w, viewport.H/h)
		if n.Fit == "cover" {
			k = max(viewport.W/w, viewport.H/h)
		}
		dst.W = w * k
		dst.H = h * k
		dst.X += (viewport.W - dst.W) * .5
		dst.Y += (viewport.H - dst.H) * .5
	}
	for _, m := range n.Motion {
		if m["kind"] != "magnify" || m["active"] != true {
			continue
		}
		a := store.Obj(m["rect"])
		rw, rh := max(1, value(a, "w", box.W/2)), max(1, value(a, "h", box.H/2))
		cx, cy := box.X+value(a, "x", box.W/4)+rw/2, box.Y+value(a, "y", box.H/4)+rh/2
		t := float32(math.Sin(math.Pi * store.Num(m["raw"], 0)))
		z := 1 + (max(1, min(box.W/rw, box.H/rh, value(m, "amount", 4)))-1)*t*t
		dst.X = cx + (dst.X-cx)*z
		dst.Y = cy + (dst.Y-cy)*z
		dst.W *= z
		dst.H *= z
	}
	paint := func() {
		if img != nil {
			p.ImageRegion(img, ui.Rect{W: w, H: h}, dst, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, n.Alpha)})
		} else if dst.W > 0 && dst.H > 0 {
			ink := colorOf(n.Style["color"], "#17223b", 1)
			if !r.vectorMotion(p, n, dst, vector, ink) {
				r.svg(p, vector, dst, ink, n.Alpha)
			}
		}
	}
	switch n.Mask {
	case "circle", "diamond":
		kind := "ellipse"
		if n.Mask == "diamond" {
			kind = "diamond"
		}
		p.Transform(ui.Matrix{A: 1, D: 1, X: box.X, Y: box.Y}, func() {
			dst.X -= box.X
			dst.Y -= box.Y
			p.ClipPath(outline(box.W, box.H, kind), paint)
		})
	case "rounded":
		p.Clip(box, value(n.Style, "radius", 18), paint)
	default:
		p.Clip(box, 0, paint)
	}
}

func (r *Renderer) figure(p *ui.Painter, n *Node, b ui.Rect) {
	items := store.List(n.Data["items"])
	if len(items) == 0 {
		return
	}
	cols := max(1, min(12, int(value(n.Data, "columns", 2))))
	rows := (len(items) + cols - 1) / cols
	gap := max(0, value(n.Data, "gap", 14))
	size := value(n.Style, "fontSize", 26)
	w, h := (b.W-float32(cols-1)*gap)/float32(cols), (b.H-float32(rows-1)*gap)/float32(rows)
	if w <= 0 || h <= 0 {
		return
	}
	for i, item := range items {
		o := store.Obj(item)
		cell := ui.Rect{X: b.X + float32(i%cols)*(w+gap), Y: b.Y + float32(i/cols)*(h+gap), W: w, H: h}
		a := n.Alpha * itemAlpha(n, i, len(items), store.Str(o["id"]))
		if a <= 0 {
			continue
		}
		if caption := store.Str(o["caption"]); caption != "" {
			l := min(size*1.55, h*.35)
			cell.H -= l
			r.Label(p, ui.Rect{X: cell.X, Y: cell.Y + cell.H, W: w, H: l}, caption, size*.9, 400, colorOf(n.Style["color"], "#17223b", a), "center")
		}
		r.picture(p, &Node{Asset: store.Str(o["assetId"]), Alt: store.Str(o["alt"]), Fit: store.Str(o["fit"]), CropRect: store.Obj(o["crop"]), Alpha: a}, cell)
		letter := ui.Rect{X: cell.X, Y: cell.Y, W: min(w*.26, size*1.45), H: min(h*.3, size*1.35)}
		p.Fill(letter, s.RGBA(255, 255, 255, a*.94), 3)
		r.Label(p, letter, string(rune('A'+i%26)), size, 700, s.RGBA(28, 39, 58, a), "center")
	}
}

func cellKey(row any, col string) string {
	raw, _ := json.Marshal([]any{row, col})
	return string(raw)
}
func (r *Renderer) table(p *ui.Painter, n *Node, b ui.Rect, cells map[string]*plotCells) {
	cols, rows := store.List(n.Dataset["columns"]), store.List(n.Dataset["rows"])
	cfg := n.Data
	first := 0
	if cfg["header"] == false {
		first = 1
	}
	if len(cols) == 0 || len(rows)+1 <= first {
		return
	}
	widths := store.List(cfg["widths"])
	xs := make([]float32, len(cols)+1)
	var assigned float32
	var free int
	for i := range cols {
		if i < len(widths) {
			xs[i+1] = max(0, float32(store.Num(widths[i], 0)))
		}
		if xs[i+1] <= 0 {
			free++
		} else {
			assigned += xs[i+1]
		}
	}
	item := max(.01, (100-assigned)/float32(max(1, free)))
	k := b.W / (assigned + item*float32(free))
	xs[0] = b.X
	for i := range cols {
		w := xs[i+1]
		if w == 0 {
			w = item
		}
		xs[i+1] = xs[i] + k*w
	}
	hidden := map[[2]int]bool{}
	merges := map[[2]int]store.O{}
	for _, v := range store.List(cfg["merges"]) {
		m := store.Obj(v)
		merges[[2]int{int(value(m, "row", 0)), int(value(m, "column", 0))}] = m
	}
	ink := colorOf(n.Style["color"], "#17223b", n.Alpha)
	grid := tint(ink, .42)
	if cfg["gridColor"] != nil {
		grid = colorOf(cfg["gridColor"], "#c4ccda", n.Alpha)
	}
	three := cfg["threeLine"] == true
	height := b.H / float32(len(rows)+1-first)
	for i := first; i <= len(rows); i++ {
		var id any
		var values store.O
		rowAlpha := n.Alpha
		if i > 0 {
			row := store.Obj(rows[i-1])
			id = row["id"]
			values = store.Obj(row["values"])
			rowAlpha *= itemAlpha(n, i-1, len(rows), store.Str(id))
		}
		for j, v := range cols {
			key := [2]int{i, j}
			if hidden[key] {
				continue
			}
			col := store.Obj(v)
			cid := store.Str(col["id"])
			a := rowAlpha
			var hi s.Color
			for _, motion := range n.Motion {
				switch motion["kind"] {
				case "columns":
					if matchPart(motion, j, cid) {
						a *= stagger(motion, j, len(cols))
					}
				case "rowHighlight":
					if i == 0 || !matchPart(motion, i-1, store.Str(id)) || motion["index"] == nil && motion["rowId"] == nil && i != 1 {
						continue
					}
					strength := value(motion, "r", 0)
					if motion["hold"] != true {
						strength = float32(math.Sin(math.Pi * float64(strength)))
					}
					hi = colorOf(motion["color"], "#ffd265", .46*strength)
				}
			}
			text := store.Str(col["title"])
			if i > 0 {
				text = ""
				if value := values[cid]; value != nil {
					text = fmt.Sprint(value)
				}
			}
			st := store.Obj(store.Obj(cfg["cellStyles"])[cellKey(id, cid)])
			m := merges[key]
			end := min(len(rows)+1, i+max(1, int(value(m, "rows", 1))))
			right := min(len(cols), j+max(1, int(value(m, "cols", 1))))
			if m != nil {
				for u := i; u < end; u++ {
					for v := j; v < right; v++ {
						hidden[[2]int{u, v}] = true
					}
				}
			}
			cell := ui.Rect{X: xs[j], Y: b.Y + float32(i-first)*height, W: xs[right] - xs[j], H: height * float32(end-i)}
			if cells != nil {
				if pair := cells[store.Str(id)]; pair != nil {
					if cid == n.Plot.KeyID {
						pair.key = cell
					}
					if cid == n.Plot.ValueID {
						pair.value = cell
					}
				}
			}
			if a <= 0 {
				continue
			}
			bg := colorOf(st["bg"], "transparent", a)
			if i == 0 && !three && st["bg"] == nil {
				bg = tint(ink, .07)
			}
			if i > 0 && slices.Contains(store.List(cfg["emphasis"]), id) {
				bg = s.RGBA(255, 199, 63, a*.28)
			}
			if bg.A > 0 {
				p.Fill(cell, bg, 0)
			}
			if hi.A > 0 {
				p.Fill(cell, tint(hi, a), 0)
			}
			if !three {
				p.Border(cell, tint(grid, a/max(n.Alpha, .0001)), .9, 0)
			}
			if cells[store.Str(id)] != nil && (cid == n.Plot.KeyID || cid == n.Plot.ValueID) {
				continue
			}
			size := value(st, "fontSize", value(n.Style, "fontSize", 24))
			weight := value(n.Style, "fontWeight", 400)
			if i == 0 || st["bold"] == true {
				weight = 650
			}
			if st["bold"] == false {
				weight = 400
			}
			px := max(0, value(cfg, "paddingX", size*.52))
			py := max(0, value(cfg, "paddingY", size*.22))
			cell.X += px
			cell.W -= 2 * px
			cell.Y += py
			cell.H -= 2 * py
			clr := tint(ink, a/max(n.Alpha, .0001))
			if st["color"] != nil {
				clr = colorOf(st["color"], "#17223b", a)
			}
			align := cmp.Or(store.Str(st["align"]), store.Str(n.Style["textAlign"]), "center")
			if first, more, ok := strings.Cut(text, "\n"); ok && st["secondarySize"] != nil {
				cap := cell
				cap.H *= .54
				r.Label(p, cap, html.EscapeString(first), size, weight, clr, align)
				cap.Y += cap.H
				cap.H = cell.H - cap.H
				if st["secondaryColor"] != nil {
					clr = colorOf(st["secondaryColor"], "#8493a5", a)
				}
				r.Label(p, cap, html.EscapeString(more), value(st, "secondarySize", size*.84), 400, clr, align)
			} else {
				r.Label(p, cell, html.EscapeString(text), size, weight, clr, align)
			}
		}
	}
	if three {
		p.Line(b.X, b.Y, b.X+b.W, b.Y, 2, ink)
		if first == 0 {
			p.Line(b.X, b.Y+height, b.X+b.W, b.Y+height, 1.4, ink)
		}
		p.Line(b.X, b.Y+b.H, b.X+b.W, b.Y+b.H, 2, ink)
	}
}

type svgKey struct {
	source *ui.SVG
	w, h   int
	ink    color.NRGBA
}

// Icon creates a monochrome atlas mask. Resolve multicolor artwork on
// its own MyGo surface and reuse it at fractional display scales. MyGo
// >= beta.14 also supports text inside icon masks (upstream #3716).
func (r *Renderer) svg(p *ui.Painter, svg *ui.SVG, box ui.Rect, ink s.Color, alpha float32) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	k := min(2, 4096/max(box.W, box.H), float32(math.Sqrt((4<<20)/float64(box.W*box.H))))
	w, h := max(1, int(box.W*k+.5)), max(1, int(box.H*k+.5))
	key := svgKey{svg, w, h, color.NRGBA{R: ink.R, G: ink.G, B: ink.B, A: 255}}
	img := r.rasterized[key]
	if img == nil {
		if r.rasterized == nil || len(r.rasterized) > 128 || r.rasterPixels+w*h > 16<<20 {
			r.rasterized = map[svgKey]*ui.Bitmap{}
			r.rasterPixels = 0
		}
		img = ui.NewBitmap(svg.Image(w, h, key.ink))
		r.rasterized[key] = img
		r.rasterPixels += w * h
	}
	p.ImageRegion(img, ui.Rect{W: float32(w), H: float32(h)}, box, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, alpha)})
}
