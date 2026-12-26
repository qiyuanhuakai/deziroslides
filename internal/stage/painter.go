package stage

import (
	"bytes"
	"errors"
	"image"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Renderer is per show. Bitmap identity and shaped glyph layouts survive
// scrubbing and camera moves; no pixels persist in the editable document.
type Renderer struct {
	composites map[string]*ui.Canvas
	used       int
	assets     map[string]*ui.Bitmap
	layouts    map[layoutKey]*textLayout
	pixels     int64
}

func NewRenderer() *Renderer {
	return &Renderer{assets: map[string]*ui.Bitmap{}, layouts: map[layoutKey]*textLayout{}}
}
func (r *Renderer) Load(id string, a store.O) error {
	if r.assets[id] != nil {
		return nil
	}
	raw, done, err := store.RenderBytes(a)
	if err != nil {
		return err
	}
	defer done()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	n := int64(cfg.Width) * int64(cfg.Height)
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 16384 || cfg.Height > 16384 || n > 32<<20 || n+r.pixels > 64<<20 {
		return errors.New("IMAGE_LIMIT")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	r.assets[id] = ui.NewBitmap(img)
	r.pixels += n
	return nil
}
func paintColor(name string) (s.Color, bool) {
	switch strings.ToLower(name) {
	case "transparent", "none", "":
		return s.Transparent, true
	case "black":
		return s.RGB(0, 0, 0), true
	case "white":
		return s.RGB(255, 255, 255), true
	case "red":
		return s.RGB(255, 0, 0), true
	case "green":
		return s.RGB(0, 128, 0), true
	case "blue":
		return s.RGB(0, 0, 255), true
	}
	c, err := s.ParseHex(name)
	return c, err == nil
}
func colorOf(v any, def string, a float32) s.Color {
	name := store.Str(v)
	if name == "" {
		name = def
	}
	c, ok := paintColor(name)
	if !ok {
		c, _ = paintColor(def)
	}
	c.A = uint8(min(1, max(0, a))*float32(c.A) + .5)
	return c
}
func tint(c s.Color, a float32) s.Color { c.A = uint8(float32(c.A)*max(0, min(1, a)) + .5); return c }
func outline(w, h float32, kind string) *ui.Path {
	switch kind {
	case "diamond":
		return new(ui.Path).MoveTo(w/2, 0).LineTo(w, h/2).LineTo(w/2, h).LineTo(0, h/2).Close()
	case "ellipse":
		x, y := w/2, h/2
		a, b := x*.55228475, y*.55228475
		return new(ui.Path).MoveTo(x, 0).CubeTo(x+a, 0, w, y-b, w, y).CubeTo(w, y+b, x+a, h, x, h).CubeTo(x-a, h, 0, y+b, 0, y).CubeTo(0, y-b, x-a, 0, x, 0).Close()
	}
	return nil
}
func (r *Renderer) picture(p *ui.Painter, n *Node, box ui.Rect) {
	img := r.assets[n.Asset]
	if img == nil {
		return
	}
	w, h := img.Size()
	src := ui.Rect{W: float32(w), H: float32(h)}
	dst := box
	if n.Fit != "stretch" {
		zoom := min(dst.W/src.W, dst.H/src.H)
		if n.Fit == "cover" {
			zoom = max(dst.W/src.W, dst.H/src.H)
		}
		dst.W = src.W * zoom
		dst.H = src.H * zoom
		dst.X += (box.W - dst.W) / 2
		dst.Y += (box.H - dst.H) / 2
	}
	p.Clip(box, 0, func() { p.ImageRegion(img, src, dst, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, n.Alpha)}) })
}
func (r *Renderer) wire(p *ui.Painter, n *Node) {
	a := n.Path
	style := n.Style
	col := style["color"]
	if col == nil {
		col = style["stroke"]
	}
	color := colorOf(col, "#6981ab", n.Alpha)
	width := value(style, "strokeWidth", 3)
	path := new(ui.Path).MoveTo(a[0], a[1]).QuadTo(a[2], a[3], a[4], a[5])
	if n.Draw < 1 {
		path.Trim(0, max(0, n.Draw))
	}
	if n.Draw > 0 {
		p.StrokePath(path, width, color)
	}
	if n.Arrow && n.Draw > .9 {
		angle := float64(a[6])
		c, si := float32(math.Cos(angle)), float32(math.Sin(angle))
		p.Transform(ui.Matrix{A: c, D: c, B: si, C: -si, X: a[4], Y: a[5]}, func() {
			p.FillPath(new(ui.Path).MoveTo(6, 0).LineTo(-8, -6).LineTo(-6, 0).LineTo(-8, 6).Close(), tint(color, 10*n.Draw-9))
		})
	}
	if n.Text != "" {
		x, y := (a[0]+2*a[2]+a[4])/4, (a[1]+2*a[3]+a[5])/4-12
		l := r.layout(n, ui.Rect{W: 4096, H: 100})
		for _, q := range [][2]float32{{0, 2}, {0, -2}, {2, 0}, {-2, 0}} {
			l.draw(p, x-2048+q[0], y-50+q[1], s.RGBA(255, 255, 255, n.Alpha))
		}
		l.draw(p, x-2048, y-50, color)
	}
}
func (r *Renderer) draw(p *ui.Painter, n *Node) {
	st := n.Style
	box := ui.Rect{W: n.Width, H: n.Height}
	fill := st["bg"]
	if fill == nil {
		fill = st["fill"]
	}
	def, radius := "transparent", float32(0)
	if n.Kind == "shape" {
		def, radius = "#e6edff", 14
	}
	radius = value(st, "radius", radius)
	if n.Shape == "pill" {
		radius = min(n.Width, n.Height) / 2
	}
	bg := colorOf(fill, def, n.Alpha)
	edge := colorOf(st["border"], "transparent", n.Alpha)
	sw := value(st, "borderWidth", 2)
	path := outline(n.Width, n.Height, n.Shape)
	if path != nil {
		if bg.A != 0 {
			p.FillPath(path, bg)
		}
		if edge.A != 0 {
			p.StrokePath(path, sw, edge)
		}
	} else {
		if bg.A != 0 {
			p.Fill(box, bg, radius)
		}
		if edge.A != 0 {
			p.Border(box, edge, sw, radius)
		}
	}
	rect := content(n)
	if n.Kind == "image" {
		r.picture(p, n, rect)
		return
	}
	if n.Text != "" {
		l := r.layout(n, rect)
		draw := func() { l.draw(p, rect.X, rect.Y, colorOf(st["color"], "#17223b", n.Alpha)) }
		if st["clip"] == true {
			p.Clip(box, radius, draw)
		} else {
			draw()
		}
	}
}

// Opacity applies to the entire face. Multiplying glyph and background
// alpha separately would tint white lettering during a fade.
func (r *Renderer) layer(p *ui.Painter, n *Node) {
	st := n.Style
	if n.Alpha >= 1 || n.Text == "" || n.Kind != "shape" && st["bg"] == nil && st["fill"] == nil && st["border"] == nil {
		r.draw(p, n)
		return
	}
	pad := float32(4)
	layout := r.Metrics(n)
	pad = max(pad, (layout.Width-n.Width)/2+2, (layout.Height-n.Height)/2+2)
	w, h := int(math.Ceil(float64(n.Width+2*pad))), int(math.Ceil(float64(n.Height+2*pad)))
	if w > 4096 || h > 4096 || w*h > 4<<20 || w*h+r.used > 16<<20 {
		r.draw(p, n)
		return
	}
	if r.composites == nil {
		r.composites = map[string]*ui.Canvas{}
	}
	canvas := r.composites[n.ID]
	if canvas != nil {
		if cw, ch := canvas.Size(); cw != w || ch != h {
			canvas = nil
		}
	}
	if canvas == nil {
		canvas = ui.NewCanvas(w, h)
		r.composites[n.ID] = canvas
	}
	r.used += w * h
	canvas.Draw(p, func(cp *ui.Painter) {
		full := *n
		full.Alpha = 1
		cp.Transform(ui.Matrix{A: 1, D: 1, X: pad, Y: pad}, func() { r.draw(cp, &full) })
	})
	src := ui.Rect{W: float32(w), H: float32(h)}
	dest := src
	dest.X = -pad
	dest.Y = -pad
	p.ImageRegion(canvas.Bitmap(), src, dest, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, n.Alpha)})
}

// Paint draws an audience frame above the control surface. Neither
// the laser nor the pen changes the slide viewport or hit-region mapping.
func (r *Renderer) Paint(p *ui.Painter, box ui.Rect, f *Delta) {
	r.paint(p, box, f, false)
}
func (r *Renderer) paint(p *ui.Painter, box ui.Rect, f *Delta, alpha bool) {
	if !alpha {
		p.Fill(box, s.RGB(0, 0, 0), 0)
	}
	if f == nil || f.Width <= 0 || f.Height <= 0 {
		return
	}
	if len(r.composites) > 256 || r.used > 12<<20 {
		clear(r.composites)
	}
	r.used = 0
	scale := min(box.W/f.Width, box.H/f.Height)
	w, h := f.Width*scale, f.Height*scale
	dest := ui.Rect{X: box.X + (box.W-w)/2, Y: box.Y + (box.H-h)/2, W: w, H: h}
	origin := ui.Matrix{A: scale, D: scale, X: dest.X, Y: dest.Y}
	z := f.View.Zoom
	if z > 0 {
		origin.A *= z
		origin.D *= z
		origin.X += (.5 - f.View.Center[0]*z) * w
		origin.Y += (.5 - f.View.Center[1]*z) * h
	}
	p.Clip(dest, 0, func() {
		p.Transform(origin, func() {
			stage := ui.Rect{W: f.Width, H: f.Height}
			if !alpha {
				p.Fill(stage, colorOf(f.Background, "#fff", 1), 0)
			}
			p.Clip(stage, 0, func() {
				for _, n := range f.Nodes {
					if n.Alpha <= 0 {
						continue
					}
					if n.Kind == "edge" {
						r.wire(p, n)
						continue
					}
					x := n.Transform
					m := ui.Matrix{A: x[0], B: x[1], C: x[2], D: x[3], X: x[4], Y: x[5], G: x[6], H: x[7]}
					p.Transform(m, func() { r.layer(p, n) })
				}
			})
		})
	})
}
func (r *Renderer) Render(f *Delta, width, height int) *image.RGBA {
	return ui.Render(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, box ui.Rect) { r.Paint(p, box, f) })
	}, width, height, 1)
}

// Offscreen MyGo surfaces have an opaque clear color. Render on two
// identical mattes, deriving premultiplied color and coverage by subtraction.
// This keeps white glyphs, feathered edges and overlapping translucent fills.
func transparentStage(w, h int, draw func(*ui.Painter)) *image.RGBA {
	paint := func(value uint8) *image.RGBA {
		return ui.Render(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, box ui.Rect) {
				p.Fill(box, s.RGB(value, value, value), 0)
				draw(p)
			})
		}, w, h, 1)
	}
	dark, light := paint(0), paint(255)
	for i := 0; i+3 < len(dark.Pix) && i+3 < len(light.Pix); i += 4 {
		a, b := dark.Pix[i:i+4], light.Pix[i:i+4]
		gap := (int(b[0]) - int(a[0]) + int(b[1]) - int(a[1]) + int(b[2]) - int(a[2]) + 1) / 3
		a[3] = uint8(max(int(a[0]), int(a[1]), int(a[2]), min(255, 255-gap)))
	}
	return dark
}

func (r *Renderer) RenderLayer(n *Node, w, h int, scale, x, y float32) *image.RGBA {
	return transparentStage(w, h, func(p *ui.Painter) {
		r.used = 0
		p.Transform(ui.Matrix{A: scale, D: scale, X: x, Y: y}, func() {
			if n.Kind == "edge" {
				r.wire(p, n)
				return
			}
			m := n.Transform
			p.Transform(ui.Matrix{A: m[0], B: m[1], C: m[2], D: m[3], X: m[4], Y: m[5], G: m[6], H: m[7]}, func() { r.layer(p, n) })
		})
	})
}

func (r *Renderer) RenderMovie(f *Delta, w, h int, transparent bool, overlay func(*ui.Painter, ui.Rect)) *image.RGBA {
	paint := func(p *ui.Painter, box ui.Rect) {
		r.paint(p, box, f, transparent)
		if overlay != nil {
			overlay(p, box)
		}
	}
	if transparent {
		return transparentStage(w, h, func(p *ui.Painter) { paint(p, ui.Rect{W: float32(w), H: float32(h)}) })
	}
	return ui.Render(func() { ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(paint) }, w, h, 1)
}
func Overlay(w, h int, paint func(*ui.Painter, ui.Rect)) *image.RGBA {
	return transparentStage(w, h, func(p *ui.Painter) { paint(p, ui.Rect{W: float32(w), H: float32(h)}) })
}
