package stage

import (
	"errors"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"html"
	"image/color"
	"math"
	"strings"
)

// ChartScene is produced only for a user selection, never all presentation
// frames. Parts follow the plot in chart.ts, including filtered row keys.
type ChartScene struct {
	Parts    []ChartPart `json:"parts"`
	Warnings []string    `json:"warnings"`
	SVG      string      `json:"svg"`
	raster   *ui.Bitmap
	src      ui.Rect
}
type ChartPart struct {
	Key, Kind, Series, Row, Column, Auto, Text, Shape string
	Box                                               [4]float32
	Path                                              []float32
	Style                                             store.O
	Angle                                             float32
}

func (e *Evaluator) ChartScene(n *Node, image, parts bool, hide string) (*ChartScene, error) {
	if n == nil || n.Kind != "chart" || n.Dataset == nil {
		return nil, errors.New("INVALID_CHART_DATA")
	}
	v, err := e.Sample(0, 0, store.O{"chartDraft": store.O{
		"w": n.Width, "h": n.Height, "style": n.Style, "dataset": n.Dataset, "config": n.Data, "x-chartColors": n.ChartColors, "hide": hide, "hits": parts, "image": image,
	}})
	if err != nil {
		return nil, err
	}
	if v.ChartDraft == nil {
		return nil, errors.New("INVALID_CHART_DATA")
	}
	return v.ChartDraft, nil
}

// A drag or live value preview only holds its current texture. Never fill
// the shared SVG cache with a stream of one-use draft geometries.
func (d *ChartScene) paint(r *Renderer, p *ui.Painter, b ui.Rect, ink s.Color, alpha float32) bool {
	if d.raster == nil {
		v, err := ui.ParseSVG([]byte(d.SVG))
		if err != nil {
			return false
		}
		k := min(2, max(.25, r.renderScale), 4096/max(b.W, b.H), float32(math.Sqrt((2<<20)/float64(b.W*b.H))))
		w, h := max(1, int(b.W*k+.5)), max(1, int(b.H*k+.5))
		d.src = ui.Rect{W: float32(w), H: float32(h)}
		d.raster = ui.NewBitmap(v.Image(w, h, color.NRGBA{R: ink.R, G: ink.G, B: ink.B, A: 255}))
	}
	p.ImageRegion(d.raster, d.src, b, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, alpha)})
	return true
}
func (d *ChartScene) Part(key string) *ChartPart {
	if d != nil {
		for i := range d.Parts {
			if d.Parts[i].Key == key {
				return &d.Parts[i]
			}
		}
	}
	return nil
}
func (d *ChartScene) Series(col string) *ChartPart {
	if d != nil {
		for i := range d.Parts {
			p := &d.Parts[i]
			if p.Kind == "series" && p.Series == col {
				return p
			}
		}
	}
	return nil
}
func (p *ChartPart) IsLabel() bool { return p != nil && p.Shape == "text" }
func (p *ChartPart) rotate(x, y, sign float32) (float32, float32) {
	if p.Angle == 0 || len(p.Path) < 2 {
		return x, y
	}
	a := math.Pi / 180 * float64(p.Angle*sign)
	sin, cos := math.Sincos(a)
	dx, dy := x-p.Path[0], y-p.Path[1]
	return p.Path[0] + float32(cos)*dx - float32(sin)*dy, p.Path[1] + float32(sin)*dx + float32(cos)*dy
}
func (p *ChartPart) Bounds(n *Node) ui.Rect {
	if p == nil {
		return ui.Rect{}
	}
	x, y, w, h := p.Box[0], p.Box[1], p.Box[2], p.Box[3]
	if p.Angle != 0 {
		l, t := p.rotate(x, y, 1)
		r, b := l, t
		for _, v := range [][2]float32{{x + w, y}, {x + w, y + h}, {x, y + h}} {
			u, z := p.rotate(v[0], v[1], 1)
			l, t = min(l, u), min(t, z)
			r, b = max(r, u), max(b, z)
		}
		x, y, w, h = l, t, r-l, b-t
	}
	box, _ := ImageBounds(n)
	sx, sy := box.W/max(.01, n.Width), box.H/max(.01, n.Height)
	return ui.Rect{X: box.X + x*sx, Y: box.Y + y*sy, W: w * sx, H: h * sy}
}
func (p *ChartPart) Label(n *Node) LabelPart {
	if !p.IsLabel() {
		return LabelPart{}
	}
	b := p.Bounds(n)
	st := store.With(p.Style, store.O{"noWrap": true})
	size := value(st, "fontSize", 20)
	if p.Angle != 0 {
		b.X += b.W*.5 - p.Box[2]*.5
		b.Y += b.H*.5 - p.Box[3]*.5
		b.W = p.Box[2]
		b.H = p.Box[3]
	}
	extra := max(0, size*2.25-b.W)
	if st["textAlign"] == "center" {
		b.X -= extra * .5
	} else if st["textAlign"] == "right" {
		b.X -= extra
	}
	b.W += extra
	return LabelPart{p.Key, html.EscapeString(p.Text), b, st, false}
}
func (p *ChartPart) BoundCell(n *Node) (string, string, bool) {
	if p == nil || p.Column == "" || p.Kind == "share" || p.Kind == "xTitle" && n.Data["xTitle"] != nil {
		return "", "", false
	}
	row, col := p.Row, p.Column
	if n.Data["transpose"] == true {
		key := store.Str(n.Data["x"])
		if key == "" {
			key = store.Str(store.GridColumn(n.Dataset, 0)["id"])
		}
		switch p.Kind {
		case "legend":
			if row != "" {
				row, col = "", row
			} else {
				row, col = p.Series, key
			}
		case "xTick":
			row, col = "", row
		case "point", "value", "errorBar":
			row, col = p.Series, row
		}
	}
	r, c := store.GridIndex(n.Dataset, row, col)
	return row, col, r >= 0 && c >= 0
}
func (p *ChartPart) Hit(x, y, pad float32) bool {
	if p == nil || p.Shape == "area" || p.Shape == "none" {
		return false
	}
	if p.Angle != 0 {
		x, y = p.rotate(x, y, -1)
	}
	l, t, w, h := p.Box[0], p.Box[1], p.Box[2], p.Box[3]
	if x < l-pad || x > l+w+pad || y < t-pad || y > t+h+pad {
		return false
	}
	switch p.Shape {
	case "arc":
		if len(p.Path) < 5 {
			return false
		}
		dx, dy := float64(x-p.Path[0]), float64(y-p.Path[1])
		if math.Hypot(dx, dy) > float64(p.Path[2]+pad) {
			return false
		}
		a := math.Mod(math.Atan2(dy, dx)-float64(p.Path[3]), math.Pi*2)
		if a < 0 {
			a += 2 * math.Pi
		}
		return a <= float64(p.Path[4]-p.Path[3])+.00001
	case "lines":
		for i := 0; i+3 < len(p.Path); i += 4 {
			a, b := p.Path[i], p.Path[i+1]
			dx, dy := p.Path[i+2]-a, p.Path[i+3]-b
			f := max(0, min(1, ((x-a)*dx+(y-b)*dy)/max(.0001, dx*dx+dy*dy)))
			if math.Hypot(float64(x-a-dx*f), float64(y-b-dy*f)) <= float64(pad) {
				return true
			}
		}
		return false
	case "circle":
		return math.Hypot(float64(x-l-w*.5), float64(y-t-h*.5)) <= float64(w*.5+pad)
	case "diamond":
		return math.Abs(float64(x-l-w*.5))+math.Abs(float64(y-t-h*.5)) <= float64(w*.5+pad)
	case "triangle":
		return math.Abs(float64(x-l-w*.5)) <= float64((y-t)*.5+pad)
	}
	return true
}
func (d *ChartScene) Hit(n *Node, at ui.Point, pad float32) *ChartPart {
	if d == nil {
		return nil
	}
	b, _ := ImageBounds(n)
	if b.W <= 0 || b.H <= 0 {
		return nil
	}
	x, y := (at.X-b.X)*n.Width/b.W, (at.Y-b.Y)*n.Height/b.H
	var best *ChartPart
	priority := -1
	for i := range d.Parts {
		p := &d.Parts[i]
		q := 2
		switch {
		case p.IsLabel():
			q = 6
		case p.Kind == "point":
			q = 5
		case p.Kind == "series":
			q = 4
		case strings.HasSuffix(p.Kind, "Axis") || p.Kind == "errorBar":
			q = 3
		case p.Kind == "plotArea":
			q = 1
		case p.Kind == "chartArea":
			q = 0
		}
		if q >= priority && p.Hit(x, y, pad) {
			best = p
			priority = q
		}
	}
	return best
}
