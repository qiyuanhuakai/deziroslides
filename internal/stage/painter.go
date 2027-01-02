package stage

import (
	"image"
	"math"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/engine/vector"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Renderer is per show. Bitmap identity and shaped glyph layouts survive
// scrubbing and camera moves; no pixels persist in the editable document.
type Renderer struct {
	// Only set on a fresh renderer inside Preview.Render.
	textPainter *ui.Painter
	strokes     traceCache
	runs        vectorRuns
	stream      pathStream
	software    *softwareFrame
	filters     compositeCache
	discs       discBatch
	points      pointTiles
	// PrewarmTraces is set on the live audience renderer. Static exports and
	// editor previews should not start speculative work.
	PrewarmTraces bool
	Trace         *PaintTiming
	contours      map[string]vector.Artwork
	blends        map[vectorKey]vector.Program
	rasterized    resource.Table[svgKey, *svgRaster]
	formulas      resource.Table[formulaKey, formulaBox]
	scope         resource.Scope
	cache         *bitmapViews
	cleanup       runtime.Cleanup
	renderScale   float32
	full          bool
	frameID       uint64
	resources     store.O
	identities    map[string]string
	fonts         map[string]string
	vectors       map[string]*ui.SVG
	charts        resource.Table[string, *ui.SVG]
	failed        map[string]error
	NoStep        string
	splits        map[[3]string]float32
	Media         func(string) *ui.Bitmap
	// PrepareBitmap may upload one immutable image on the audience's
	// UI thread while the stage is at rest.
	PrepareBitmap func(*ui.Bitmap) bool
	// PrepareGlyphs updates the current atlas between frames.
	PrepareGlyphs func()
	// PreviewMedia belongs to the author clock. It distinguishes instances of the same clip.
	PreviewMedia func(string, string) *ui.Bitmap
	composites   resource.Table[string, *layerSurface]
	used         int
	layouts      resource.Table[layoutKey, *textLayout]
}

func NewRenderer() *Renderer {
	r := &Renderer{}
	r.initCaches()
	return r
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
	c, err := s.ParseHex(store.CSSColor(name))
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
func dashedOutline(w, h, r float32) *ui.Path {
	r = max(0, min(r, w/2, h/2))
	return new(ui.Path).MoveTo(r, 0).LineTo(w-r, 0).QuadTo(w, 0, w, r).LineTo(w, h-r).QuadTo(w, h, w-r, h).LineTo(r, h).QuadTo(0, h, 0, h-r).LineTo(0, r).QuadTo(0, 0, r, 0).Close()
}
func outline(w, h float32, kind string) *ui.Path {
	switch kind {
	case "diamond":
		return new(ui.Path).MoveTo(w/2, 0).LineTo(w, h/2).LineTo(w/2, h).LineTo(0, h/2).Close()
	case "hexagon":
		return new(ui.Path).MoveTo(w/4, 0).LineTo(3*w/4, 0).LineTo(w, h/2).LineTo(3*w/4, h).LineTo(w/4, h).LineTo(0, h/2).Close()
	case "ellipse", "circle":
		x, y := w/2, h/2
		a, b := x*.55228475, y*.55228475
		return new(ui.Path).MoveTo(x, 0).CubeTo(x+a, 0, w, y-b, w, y).CubeTo(w, y+b, x+a, h, x, h).CubeTo(x-a, h, 0, y+b, 0, y).CubeTo(0, y-b, x-a, 0, x, 0).Close()
	}
	return nil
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
	path := new(ui.Path).MoveTo(a[0], a[1])
	if len(n.Route) > 0 {
		for _, q := range n.Route {
			path.LineTo(q[0], q[1])
		}
		path.LineTo(a[4], a[5])
	} else {
		path.QuadTo(a[2], a[3], a[4], a[5])
	}
	if n.Draw < 1 {
		path.Trim(0, max(0, n.Draw))
	}
	if n.Draw > 0 {
		drawWire(p, n, path, width, color)
	}
	tip := func(x, y, theta, alpha float32) {
		angle := float64(theta)
		c, si := float32(math.Cos(angle)), float32(math.Sin(angle))
		p.Transform(ui.Matrix{A: c, D: c, B: si, C: -si, X: x, Y: y}, func() {
			p.FillPath(new(ui.Path).MoveTo(6, 0).LineTo(-8, -6).LineTo(-6, 0).LineTo(-8, 6).Close(), tint(color, alpha))
		})
	}
	if n.Arrow && n.Draw > .9 {
		tip(a[4], a[5], a[6], 10*n.Draw-9)
	}
	if n.ArrowStart != nil && n.Draw > 0 {
		tip(a[0], a[1], *n.ArrowStart, 10*n.Draw)
	}
	if n.Text != "" {
		x, y := n.EdgeLabel()
		y -= 12
		l := r.layout(n, ui.Rect{W: 4096, H: 100})
		for _, q := range [][2]float32{{0, 2}, {0, -2}, {2, 0}, {-2, 0}} {
			l.draw(p, x-2048+q[0], y-50+q[1], s.RGBA(255, 255, 255, n.Alpha))
		}
		l.draw(p, x-2048, y-50, color)
	}
}
func shapeFill(n *Node) (s.Color, float32) {
	st := n.Style
	fill := st["bg"]
	if fill == nil {
		fill = st["fill"]
	}
	def, radius := "transparent", float32(0)
	if n.Kind == "shape" || n.Type == "shape" {
		def, radius = "#e6edff", 14
	}
	radius = value(n.Appearance, "radius", value(st, "radius", radius))
	if n.Shape == "pill" {
		radius = min(n.Width, n.Height) / 2
	}
	return colorOf(fill, def, n.Alpha), radius
}

func (r *Renderer) draw(p *ui.Painter, n *Node) {
	st := n.Style
	box := ui.Rect{W: n.Width, H: n.Height}
	bg, radius := shapeFill(n)
	edge := colorOf(st["border"], "transparent", n.Alpha)
	sw := value(st, "borderWidth", 2)
	var path *ui.Path
	open := n.Geometry != nil && n.Geometry.Open
	if n.Geometry != nil {
		path = n.Geometry.Path()
	} else {
		path = outline(n.Width, n.Height, n.Shape)
	}
	dash := value(st, "borderDash", 0)
	if dash > 0 && path == nil {
		path = dashedOutline(box.W, box.H, radius)
	}
	if open {
		bg = s.Transparent
		if st["border"] == nil {
			edge = colorOf(st["color"], "#3870ba", n.Alpha)
			sw = value(st, "borderWidth", 3)
		}
	}
	if st["shadow"] != nil && st["shadow"] != false && st["shadow"] != "" && st["shadow"] != "none" {
		blur, dy := float32(12), float32(4)
		if st["shadow"] == "lg" {
			blur, dy = 30, 12
		}
		p.Shadow(box, radius, 0, dy, blur, 0, s.RGBA(0, 12, 40, .22*n.Alpha))
	}
	gradient := !open && n.Appearance["gradient"] != nil
	if gradient {
		start := bg
		if c := n.Appearance["color"]; c != nil {
			start = colorOf(c, "transparent", n.Alpha)
		}
		g := ui.LinearGradient{From: start, To: colorOf(n.Appearance["gradient"], "transparent", n.Alpha), Angle: value(n.Appearance, "angle", 110)}
		if path != nil {
			p.FillPathGradient(path, g)
		} else {
			p.FillGradient(box, g, radius)
		}
	}
	if path != nil {
		if !gradient && bg.A != 0 {
			p.FillPath(path, bg)
		}
		if n.Geometry != nil {
			for _, m := range n.Motion {
				if !engine.TraceOnContour(n.Shape, m) {
					continue
				}
				ink := engine.ResolveShapeTrace(n.Shape, m, st, store.Num(m["r"], 0))
				sw = float32(ink.Width)
				edge = colorOf(ink.Color, "transparent", n.Alpha)
				if ink.Progress <= 0 || sw <= 0 {
					edge = s.Transparent
				} else if ink.Progress < 1 {
					path = path.Trim(0, float32(ink.Progress))
				}
				break
			}
		}
		if edge.A != 0 {
			if dash > 0 {
				dash = max(.5, dash)
				path.Dash(0, dash, dash)
			}
			p.StrokePath(path, sw, edge)
		}
	} else {
		if !gradient && bg.A != 0 {
			p.Fill(box, bg, radius)
		}
		if edge.A != 0 {
			p.Border(box, edge, sw, radius)
		}
	}
	draw := func() { r.face(p, n, content(n)) }
	if st["clip"] == true || n.Appearance["radius"] != nil {
		p.Clip(box, radius, draw)
	} else {
		draw()
	}
}

// emptyShape identifies shapes with no other content in the face pass.
// The caller must still account for the primitive, motion and highlights.
func emptyShape(n *Node) bool {
	return n.Kind == "shape" && n.Text == "" && n.SourceText == "" && n.Plot == nil &&
		n.Caption == "" && n.Asset == "" && n.Comparison == nil &&
		n.Spawn == nil && n.Blur == 0 && n.EditText == nil &&
		!n.Back && n.Mask == "" && n.Style["shadow"] == nil
}

func bareShape(n *Node) bool {
	return emptyShape(n) && n.Geometry == nil && len(n.Appearance) == 0
}

// Only a compound face needs an isolated group to apply opacity. Applying
// alpha once to a single path is equivalent, including self-intersections.
// In particular, never create an object-sized canvas for a fading hairline.
func singlePath(n *Node) bool {
	if n.Geometry == nil || !emptyShape(n) || n.Appearance["gradient"] != nil {
		return false
	}
	if n.Geometry.Open || n.Style["border"] == nil || value(n.Style, "borderWidth", 2) <= 0 || colorOf(n.Style["border"], "transparent", 1).A == 0 {
		return true
	}
	full := *n
	full.Alpha = 1
	fill, _ := shapeFill(&full)
	return fill.A == 0
}

func plainShapeFace(n *Node) bool {
	return n.Style["border"] == nil && bareShape(n)
}

func singleOutline(n *Node) bool {
	if n.Style["border"] == nil || len(n.Motion) != 0 || !bareShape(n) {
		return false
	}
	// The fill must be absent even at full opacity. A nearly transparent
	// face can round to zero for just one frame of a fade.
	bg := n.Style["bg"]
	if bg == nil {
		bg = n.Style["fill"]
	}
	return bg == "transparent"
}

func (r *Renderer) layer(p *ui.Painter, n *Node) {
	st := n.Style
	// A solid bar has just one source of coverage. Draw it at the final
	// transform, including rounded ends, instead of allocating and sampling
	// a separate padded render target for every translucent line segment.
	if (n.Shape == "rect" || n.Shape == "pill") && plainShapeFace(n) && st["borderDash"] == nil && st["clip"] != true {
		ink, radius := shapeFill(n)
		if ink.A != 0 {
			p.Fill(ui.Rect{W: n.Width, H: n.Height}, ink, radius)
		}
		return
	}
	// A hollow shape has only one stroke. Preserve its vector edges at
	// the final scale without allocating an intermediate color surface.
	// Compound faces still fade as a unit so glyphs don't pick up the fill.
	if n.Alpha >= 1 || singlePath(n) || singleOutline(n) || n.Kind == "image" && n.Caption == "" || n.Kind == "text" && !strings.ContainsAny(n.Text, "<$") && st["bg"] == nil && st["fill"] == nil && st["border"] == nil {
		r.draw(p, n)
		return
	}
	pad := float32(4)
	if n.Text != "" {
		layout := r.Metrics(n)
		pad = max(pad, (layout.Width-n.Width)/2+2, (layout.Height-n.Height)/2+2)
	}
	if st["shadow"] != nil {
		pad = max(pad, 52)
	}
	w, h := int(math.Ceil(float64(n.Width+2*pad))), int(math.Ceil(float64(n.Height+2*pad)))
	if w > 4096 || h > 4096 || w*h > 4<<20 || w*h+r.used > 16<<20 {
		r.draw(p, n)
		return
	}
	// Small translucent dots share their local coverage, retaining the
	// original four-pixel margin and draw order.
	if w <= 72 && h <= 72 && r.paintSmallPoint(p, n, w, h, pad) {
		return
	}
	canvas, reused := r.canvas(n.Source+"#"+n.ID, w, h, n.faceID)
	if !reused {
		// Canvas.Draw can replay its callback after the glyph atlas
		// is repacked. The caller may already have reused the node.
		full := *n
		full.Alpha = 1
		canvas.Draw(p, func(cp *ui.Painter) {
			cp.Transform(ui.Matrix{A: 1, D: 1, X: pad, Y: pad}, func() { r.draw(cp, &full) })
		})
	}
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
	// Share the host window's repaint deadline. No clock goroutine or
	// subscriptions are retained by the editor, presenter or thumbnails.
	if f != nil {
		if interval := f.ClockInterval(); interval > 0 {
			p.RepaintAfter(time.Until(time.Now().Truncate(interval).Add(interval)) + 12*time.Millisecond)
		}
	}
}
func (r *Renderer) paint(p *ui.Painter, box ui.Rect, f *Delta, alpha bool) {
	if f == nil || f.Width <= 0 || f.Height <= 0 {
		if !alpha {
			p.Fill(box, s.RGB(0, 0, 0), 0)
		}
		return
	}
	r.used = 0
	r.strokes.stats = TraceStats{}
	r.runs.stats = BatchStats{}
	r.stream.stats = StreamStats{}
	r.filters.stats = FilterStats{}
	scale := min(box.W/f.Width, box.H/f.Height)
	r.frameID++
	r.strokes.nextFrame(r.frameID)
	r.points.sweep(r.frameID)
	r.preparePoints(p, &f.Frame)
	defer clear(r.points.active)
	for key, last := range r.strokes.seen {
		if last+1 < r.frameID {
			delete(r.strokes.seen, key)
		}
	}
	r.renderScale = scale * max(1, p.Scale()) * max(1, f.View.Zoom)
	if r.PrewarmTraces {
		// Append the transparent probes after the backdrop. A later
		// opaque fill can otherwise eliminate an entire warm-up draw.
		if r.stream.warm {
			defer r.stream.prime(p, box)
		}
		r.primeTraces(p, &f.Frame)
		// During full-screen entry the screen scale is known before
		// MyGo's animation heuristics settle. Skip intermediate raster
		// sizes only for text aligned to the slide itself.
		if viewport, ok := any(p).(interface{ SetViewportTextScale(float32) float32 }); ok && p.Accelerated() && !f.Camera && (f.View.Zoom == 0 || f.View.Zoom == 1) {
			previous := viewport.SetViewportTextScale(scale)
			defer viewport.SetViewportTextScale(previous)
			if moving, ok := any(p).(interface{ SetPageTextMotion(bool) bool }); ok && f.movingPage {
				prior := moving.SetPageTextMotion(true)
				defer moving.SetPageTextMotion(prior)
			}
		}
	}
	defer r.finishFrame()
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
	// The resting camera already covers exactly dest. Keep its backdrop
	// and clip in window coordinates. A transformed full-screen fill costs
	// one distance test and one blend per pixel on a software renderer.
	resting := origin.A == scale && origin.X == dest.X && origin.Y == dest.Y
	if !alpha {
		bg := colorOf(f.Background, "#fff", 1)
		if !resting || bg.A != 255 || dest != box {
			p.Fill(box, s.RGB(0, 0, 0), 0)
		}
		if resting {
			p.Fill(dest, bg, 0)
		}
	}
	p.Clip(dest, 0, func() {
		p.Transform(origin, func() {
			draw := func() { r.paintFrame(p, &f.Frame, 1, f.Highlights, origin) }
			if resting {
				draw()
				return
			}
			stage := ui.Rect{W: f.Width, H: f.Height}
			if !alpha {
				p.Fill(stage, colorOf(f.Background, "#fff", 1), 0)
			}
			p.Clip(stage, 0, draw)
		})
	})
}
func (r *Renderer) Render(f *Delta, width, height int) *image.RGBA {
	return ui.RenderDraw(width, height, 1, func(p *ui.Painter, box ui.Rect) { r.Paint(p, box, f) })
}

// Offscreen MyGo surfaces have an opaque clear color. Render on two
// identical mattes, deriving premultiplied color and coverage by subtraction.
// This keeps white glyphs, feathered edges and overlapping translucent fills.
func transparentStage(w, h int, draw func(*ui.Painter)) *image.RGBA {
	paint := func(value uint8) *image.RGBA {
		return ui.RenderDraw(w, h, 1, func(p *ui.Painter, box ui.Rect) {
			p.Fill(box, s.RGB(value, value, value), 0)
			draw(p)
		})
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
	return ui.RenderDraw(w, h, 1, paint)
}
func Overlay(w, h int, paint func(*ui.Painter, ui.Rect)) *image.RGBA {
	return transparentStage(w, h, func(p *ui.Painter) { paint(p, ui.Rect{W: float32(w), H: float32(h)}) })
}
