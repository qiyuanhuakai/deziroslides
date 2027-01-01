package stage

import (
	"cmp"
	"context"
	"image"
	"image/color"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (r *Renderer) face(p *ui.Painter, n *Node, b ui.Rect) {
	ink := colorOf(n.Style["color"], "#17223b", n.Alpha)
	if n.Caption != "" {
		var label ui.Rect
		b, label = SplitCaption(b, n.Caption, n.Style, false)
		r.partLabel(p, n, CaptionPart("caption", label, n.Caption, n.Style, false), n.Alpha)
	}
	if n.Plot != nil {
		r.morphChart(p, n, b)
		return
	}
	switch n.Kind {
	case "image", "svg":
		r.picture(p, n, b)
	case "chart":
		if n.ChartEdit != nil && n.ChartEdit.paint(r, p, b, ink, n.Alpha) {
			if n.EditText != nil && n.EditLabel != nil {
				r.partLabel(p, n, *n.EditLabel, n.Alpha)
			}
			return
		}
		chart := r.chartSVG(n.Chart)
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
	if id := store.Str(n.Data["videoAssetId"]); id != "" {
		if r.Media != nil {
			img = r.Media(id)
		} else if r.PreviewMedia != nil {
			img = r.PreviewMedia(n.ID, id)
		}
	}
	if img == nil {
		if err := r.ensureSize(n.Asset, r.pictureLimit(n, box)); err != nil {
			p.Border(box, s.RGBA(158, 166, 181, n.Alpha*.62), 1, 4)
			r.Label(p, box, "▧  "+cmp.Or(n.Alt, n.Name, n.Asset), 16, 400, s.RGBA(140, 151, 171, n.Alpha), "center")
			return
		}
		img, vector = r.corrected(n.Asset, n.Style), r.vectors[n.Asset]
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
	ow, oh := r.PictureSize(n.Asset)
	if ow <= 0 || oh <= 0 || store.Str(n.Data["videoAssetId"]) != "" {
		ow, oh = w, h
	}
	dst, visible := PictureGeometry(box, ow, oh, n.Fit, n.CropRect)
	dst, visible = MirrorRect(dst, box, n.Style), MirrorRect(visible, box, n.Style)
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
	if n.Style["flipX"] == true || n.Style["flipY"] == true {
		draw := paint
		paint = func() {
			m := ui.Matrix{A: 1, D: 1}
			if n.Style["flipX"] == true {
				m.A = -1
				m.X = 2*dst.X + dst.W
			}
			if n.Style["flipY"] == true {
				m.D = -1
				m.Y = 2*dst.Y + dst.H
			}
			p.Transform(m, draw)
		}
	}
	if n.CropRect["space"] == "source" && n.Fit != "cover" {
		orig := paint
		paint = func() { p.Clip(visible, 0, orig) }
	}
	switch n.Mask {
	case "circle", "diamond", "hexagon":
		kind := "ellipse"
		if n.Mask != "circle" {
			kind = n.Mask
		}
		p.Transform(ui.Matrix{A: 1, D: 1, X: box.X, Y: box.Y}, func() {
			dst.X -= box.X
			dst.Y -= box.Y
			visible.X -= box.X
			visible.Y -= box.Y
			p.ClipPath(outline(box.W, box.H, kind), paint)
		})
	case "rounded":
		p.Clip(box, value(n.Style, "radius", 18), paint)
	default:
		p.Clip(box, 0, paint)
	}
}

type svgKey struct {
	source *ui.SVG
	w, h   int
	ink    color.NRGBA
}

func (r *Renderer) chartSVG(source string) *ui.SVG {
	if source == "" {
		return nil
	}
	svg, _ := r.charts.Get(source)
	if svg == nil {
		var err error
		svg, err = ui.ParseSVG([]byte(source))
		if err != nil {
			return nil
		}
		r.charts.Put(source, svg, int64(len(source))*4+512)
	}
	return svg
}

func svgRasterKey(svg *ui.SVG, box ui.Rect, ink s.Color) svgKey {
	k := min(2, 4096/max(box.W, box.H), float32(math.Sqrt((4<<20)/float64(box.W*box.H))))
	w, h := max(1, int(box.W*k+.5)), max(1, int(box.H*k+.5))
	return svgKey{svg, w, h, color.NRGBA{R: ink.R, G: ink.G, B: ink.B, A: 255}}
}

// The worker produces pixels only. Creation of the bitmap and its mutable
// mip levels stays on the renderer thread, under the same byte budget.
type svgRaster struct {
	pixels *image.RGBA
	view   *ui.Bitmap
}

func (v *svgRaster) bitmap() *ui.Bitmap {
	if v.view == nil {
		v.view = ui.NewBitmap(v.pixels)
		v.pixels = nil
	}
	return v.view
}

// Share a miss between idle preparation and a paint that arrives early.
// The cancellation check must follow flight registration. Forget removes
// registered work, and a later canceled job cannot recreate the scope.
func loadSVG(scope resource.Scope, key svgKey, w *warmBatch) *svgRaster {
	id := resource.Key{Owner: scope, Kind: resource.SVG, ID: key}
	size := int64(key.w*key.h) * 4
	draw := func() *svgRaster {
		return &svgRaster{pixels: key.source.Image(key.w, key.h, key.ink)}
	}
	pin, _ := resource.Shared.Acquire(id, size, func() (any, int64, error) {
		if w != nil && w.canceled() {
			return nil, 0, context.Canceled
		}
		return draw(), size + 256, nil
	})
	if pin == nil {
		if w != nil {
			return nil
		}
		// A visible request may have joined a canceled speculative load.
		return draw()
	}
	defer pin.Release()
	return pin.Value().(*svgRaster)
}

// Icon creates a monochrome atlas mask. Resolve multicolor artwork on
// its own MyGo surface and reuse it at fractional display scales.
func (r *Renderer) svg(p *ui.Painter, svg *ui.SVG, box ui.Rect, ink s.Color, alpha float32) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	key := svgRasterKey(svg, box, ink)
	v, _ := r.rasterized.Get(key)
	if v == nil {
		v = loadSVG(r.scope, key, nil)
	}
	p.ImageRegion(v.bitmap(), ui.Rect{W: float32(key.w), H: float32(key.h)}, box, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, alpha)})
}

// PaintSource draws a draft through the regular vector renderer. This view
// owns neither a bitmap of the slide nor its resource lifetime.
func (r *Renderer) PaintSource(p *ui.Painter, n *Node, rect ui.Rect, zoom float32) {
	if n.Kind == "equation" {
		r.PaintEquation(p, n, rect, zoom)
		return
	}
	scale := min(zoom, rect.W/max(1, n.Width))
	p.Clip(rect, 0, func() {
		p.Transform(ui.Matrix{A: scale, D: scale, X: rect.X, Y: rect.Y}, func() { r.face(p, n, ui.Rect{W: n.Width, H: n.Height}) })
	})
}
