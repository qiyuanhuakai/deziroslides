package app

import (
	"cmp"
	"errors"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type chartSelection struct {
	source *stage.Node
	model  *stage.ChartScene
}

func (e *nativeEditor) chartScene(n *stage.Node) *stage.ChartScene {
	if n == nil || n.Kind != "chart" || e.eval == nil {
		return nil
	}
	if e.chartFocus.source != n {
		model, err := e.eval.ChartScene(n, false, true, "")
		e.chartFocus = chartSelection{n, model}
		if err != nil {
			e.fail(err)
		}
	}
	return e.chartFocus.model
}
func (e *nativeEditor) chartPart(n *stage.Node) *stage.ChartPart {
	if e.part == nil || n == nil || e.part.owner != n.ID {
		return nil
	}
	return e.chartScene(n).Part(e.part.key)
}
func (e *nativeEditor) chartPartName(n *stage.Node, p *stage.ChartPart) string {
	if p == nil {
		return e.h.prefs.T("chart")
	}
	name := e.h.prefs.T("plot." + p.Kind)
	if p.IsLabel() {
		return name + " · " + p.Text
	}
	if n.Data["chartType"] == "matrix" && p.Kind == "point" {
		return e.h.prefs.T("plot.cell") + " · " + p.Row + " / " + p.Series + "   " + p.Text
	}
	if p.Series != "" {
		title := p.Series
		_, i := store.GridIndex(n.Dataset, "", p.Series)
		if i >= 0 {
			title = cmp.Or(store.Str(store.GridColumn(n.Dataset, i)["title"]), p.Series)
		}
		name += " · " + title
		if p.Row != "" {
			id := cmp.Or(store.Str(n.Data["x"]), store.Str(store.GridColumn(n.Dataset, 0)["id"]))
			row, c := store.GridIndex(n.Dataset, p.Row, id)
			name += " / " + cmp.Or(store.GridString(store.GridValue(n.Dataset, row, c)), p.Row)
		}
	}
	return name
}
func (t *contextTarget) chartParts() []desktop.Choice {
	n := t.frame.ByID(t.id)
	model := t.chartScene(n)
	if model == nil {
		return nil
	}
	out := []desktop.Choice{}
	for i := range model.Parts {
		p := &model.Parts[i]
		out = append(out, desktop.Choice{ID: "chartCurrent=" + p.Key, Label: t.chartPartName(n, p), Selected: t.part != nil && t.part.key == p.Key})
	}
	return out
}
func (e *nativeEditor) selectChartPart(n *stage.Node, key string) bool {
	p := e.chartScene(n).Part(key)
	if p == nil {
		return false
	}
	id := n.ID
	kind := "chartShape"
	if p.IsLabel() {
		kind = "chartLabel"
	} else if p.Kind == "point" || p.Kind == "series" {
		kind = "chartMark"
	}
	child := &canvasPart{kind: kind, key: key, owner: id, label: e.chartPartName(n, p)}
	child.decorate = e.paintChartPart
	child.bounds = func(n *stage.Node) ui.Rect { return e.chartScene(n).Part(key).Bounds(n) }
	child.context = func(t *contextTarget) {
		n := t.frame.ByID(id)
		p := e.chartScene(n).Part(key)
		if p == nil {
			return
		}
		t.label = e.chartPartName(n, p)
		t.useTextStyle(store.With(n.Style, p.Style))
	}
	if p.IsLabel() {
		child.input = func(n *stage.Node) stage.LabelPart { return e.chartScene(n).Part(key).Label(n) }
		child.save = func(x *inlineEdit) error {
			n := e.frame.ByID(id)
			p := e.chartScene(n).Part(key)
			if p == nil || child.input(n).Raw != x.raw {
				return errors.New("CONFLICT")
			}
			text := strings.ReplaceAll(x.doc.Text().PlainText(), "\n", " ")
			data := n.Data
			if text != p.Text {
				data = chartLabelText(data, p, text)
			}
			delta := x.chartFormat()
			if len(delta) > 0 {
				data = chartPartStyle(data, key, delta)
			}
			return e.localData(id, O{"data": data})
		}
	}
	child.command = func(t *contextTarget, k, v string) bool {
		if strings.HasPrefix(k, "chart") {
			return t.chartTool(k, v)
		}
		if k == "editContent" && child.input != nil {
			e.showPartText(nil, false)
			return true
		}
		if k == "fontFamily" && v == "" || k == "fontSize" && v == "" {
			return false
		}
		vals := t.partStyle(k, v)
		if len(vals) == 0 {
			return false
		}
		n := t.frame.ByID(id)
		if n != nil {
			t.fail(e.localData(id, O{"data": chartPartStyle(n.Data, key, vals)}))
		}
		return true
	}
	e.selectPart(child)
	return true
}
func chartLabelText(cfg O, p *stage.ChartPart, text string) O {
	id := map[string]string{"chartTitle": "title", "xTitle": "xTitle", "yTitle": "yTitle", "note": "note", "source": "source"}[p.Kind]
	if id != "" {
		return store.With(cfg, O{id: text})
	}
	out, labels := nestedStyles(cfg, "labelOverrides")
	labels[p.Key] = text
	return out
}
func chartPartStyle(cfg O, key string, delta O) O { return store.ChartPartStyle(cfg, key, delta) }
func (e *nativeEditor) clickChart(n *stage.Node, pt ui.Point, ev ui.PointerEvent) bool {
	scene := e.chartScene(n)
	if scene == nil {
		return false
	}
	prev := e.chartPart(n)
	zoom := gridScale(n, e.tr())
	if prev.IsLabel() && insideRect(chartResetBox(prev, n, zoom), pt.X, pt.Y) {
		if ev.Clicks >= 2 {
			e.fail(e.localData(n.ID, O{"data": chartPartStyle(n.Data, prev.Key, O{"dx": nil, "dy": nil})}))
		}
		return true
	}
	part := scene.Hit(n, pt, 4/zoom)
	if part == nil {
		return false
	}
	if part.Kind == "point" && ev.Clicks < 2 && (prev == nil || prev.Series != part.Series || prev.Kind != "series" && prev.Kind != "point") {
		if series := scene.Series(part.Series); series != nil {
			part = series
		}
	}
	if !e.selectChartPart(n, part.Key) {
		return false
	}
	if !part.IsLabel() {
		return true
	}
	if ev.Clicks >= 2 {
		e.showPartText(&ui.Point{X: ev.X, Y: ev.Y}, false)
		return true
	}
	t := e.targetTools()
	dragging := false
	e.newPartDrag(func(v ui.PointerEvent) error {
		if !dragging && math.Hypot(float64(v.X-ev.X), float64(v.Y-ev.Y)) < 4 {
			return nil
		}
		dragging = true
		dest := partPoint(n, e.tr(), v.X, v.Y)
		b, _ := stage.ImageBounds(n)
		st := O{"dx": roundCoord(store.Num(part.Style["dx"], 0) + float64((dest.X-pt.X)*n.Width/max(1, b.W))), "dy": roundCoord(store.Num(part.Style["dy"], 0) + float64((dest.Y-pt.Y)*n.Height/max(1, b.H)))}
		cfg := chartPartStyle(n.Data, part.Key, st)
		if v.Kind == ui.PointerRelease {
			t.endPreview()
			return e.localData(n.ID, O{"data": cfg})
		}
		return t.previewChart(n, cfg, n.Dataset)
	}, t.endPreview, s.CursorGrab)
	return true
}
func (t *contextTarget) previewChart(n *stage.Node, cfg, source O) error {
	tmp := *n
	tmp.Data = cfg
	tmp.Dataset = source
	ghost, err := t.eval.ChartScene(&tmp, true, false, "")
	if err != nil {
		return err
	}
	t.previewNodes(func(n *stage.Node) { n.ChartEdit = ghost; n.Data = cfg; n.Dataset = source })
	return nil
}
func chartAddBox(n *stage.Node, scale float32) ui.Rect {
	size := 23 / scale
	return ui.Rect{X: n.Width + 10/scale, Y: 12 / scale, W: size, H: size}
}
func chartResetBox(p *stage.ChartPart, n *stage.Node, scale float32) ui.Rect {
	b := p.Bounds(n)
	size := 12 / scale
	return ui.Rect{X: b.X + b.W + 2/scale, Y: b.Y - size*.5, W: size, H: size}
}
func (e *nativeEditor) selectedChart() *stage.Node {
	if len(e.selection) != 1 || e.frame == nil || e.cv.ReadOnly {
		return nil
	}
	n := e.frame.ByID(e.selection[0])
	if n == nil || n.Kind != "chart" || e.stateAt().Elements[n.ID]["x-locked"] == true {
		return nil
	}
	return n
}
func (e *nativeEditor) hitChartAdd(x, y float32, press bool) bool {
	n := e.selectedChart()
	if n == nil {
		return false
	}
	tr := e.tr()
	pt := partPoint(n, tr, x, y)
	if !insideRect(chartAddBox(n, gridScale(n, tr)), pt.X, pt.Y) {
		return false
	}
	if press {
		e.targetTools().chartElements(n)
	}
	return true
}
func (e *nativeEditor) paintChartAdd(p *ui.Painter, tr canvasTransform, n *stage.Node, accent s.Color) {
	scale := gridScale(n, tr)
	b := chartAddBox(n, scale)
	p.Transform(partTransform(n, tr), func() {
		p.Fill(b, accent, 6/scale)
		white := s.RGB(255, 255, 255)
		p.Line(b.X+b.W*.25, b.Y+b.H*.5, b.X+b.W*.75, b.Y+b.H*.5, 1.8/scale, white)
		p.Line(b.X+b.W*.5, b.Y+b.H*.25, b.X+b.W*.5, b.Y+b.H*.75, 1.8/scale, white)
	})
}
func (e *nativeEditor) paintChartPart(p *ui.Painter, tr canvasTransform, n *stage.Node, accent s.Color) {
	e.paintChartAdd(p, tr, n, accent)
	scene := e.chartScene(n)
	part := e.chartPart(n)
	if part == nil {
		return
	}
	scale := gridScale(n, tr)
	paint := func(mark *stage.ChartPart) {
		box := mark.Bounds(n)
		if box.W <= 0 || box.H <= 0 {
			return
		}
		gr := mark.Path
		dest, _ := stage.ImageBounds(n)
		point := func(x, y float32) ui.Point {
			return tr.point(n.Point(dest.X+x*dest.W/n.Width, dest.Y+y*dest.H/n.Height))
		}
		line := func(a, b ui.Point) {
			drawSegment(p, a.X, a.Y, b.X, b.Y, 4, s.RGBA(255, 255, 255, .84))
			drawSegment(p, a.X, a.Y, b.X, b.Y, 2, accent)
		}
		switch mark.Shape {
		case "arc":
			if len(gr) < 5 {
				return
			}
			start := point(gr[0], gr[1])
			from := start
			for i := 0; i <= 64; i++ {
				si, co := math.Sincos(float64(gr[3] + (gr[4]-gr[3])*float32(i)/64))
				to := point(gr[0]+gr[2]*float32(co), gr[1]+gr[2]*float32(si))
				line(from, to)
				from = to
			}
			line(from, start)
		case "lines":
			for i := 0; i+3 < len(gr); i += 4 {
				line(point(gr[i], gr[i+1]), point(gr[i+2], gr[i+3]))
			}
		default:
			if mark.IsLabel() {
				if shown := e.liveFrame().ByID(n.ID); shown != nil && shown.ChartEdit != nil {
					st := store.Obj(store.Obj(shown.Data["partStyles"])[mark.Key])
					box.X += float32(store.Num(st["dx"], 0) - store.Num(mark.Style["dx"], 0))
					box.Y += float32(store.Num(st["dy"], 0) - store.Num(mark.Style["dy"], 0))
				}
				p.Transform(partTransform(n, tr), func() { p.Fill(chartResetBox(mark, n, scale), accent, 6/scale) })
			}
			partBorder(p, tr, n, box, accent, false)
		}
	}
	if part.Kind == "series" {
		for i := range scene.Parts {
			v := &scene.Parts[i]
			if v.Kind == "point" && v.Series == part.Series {
				paint(v)
			}
		}
		if part.Shape == "lines" {
			paint(part)
		}
	} else {
		paint(part)
	}
}

func (x *inlineEdit) fitChartLabel(node *stage.Node) {
	parent := x.e.frame.ByID(x.id)
	if parent == nil {
		return
	}
	measured := x.e.renderer.Metrics(node)
	b := x.chartLabel.Box
	w := max(18, measured.Width+4)
	h := max(7, measured.Height+2)
	if x.style["textAlign"] == "center" {
		b.X += (b.W - w) * .5
	} else if x.style["textAlign"] == "right" {
		b.X += b.W - w
	}
	b.Y += (b.H - h) * .5
	b.W = w
	b.H = h
	x.chartLabel.Box = b
	sub := partNode(parent, b)
	node.Width, node.Height = w, h
	node.Box, node.Transform, node.Quad = sub.Box, sub.Transform, sub.Quad
}
func (x *inlineEdit) chartFormat() O {
	delta := store.Obj(x.patch()["style"])
	if delta == nil {
		delta = O{}
	}
	for _, para := range x.doc.Text().Paragraphs() {
		for _, run := range para.Runs {
			a := run.Attributes
			if a.Font != "" {
				delta["fontFamily"] = a.Font
			}
			if a.Size > 0 {
				delta["fontSize"] = math.Round(float64(a.Size)*1e4) / 1e4
			}
			if a.Color.A > 0 {
				delta["color"] = hexColorTool(a.Color)
			}
			if a.Weight != 0 && a.Weight != stage.FontWeight(x.initialStyle) {
				delta["fontWeight"] = a.Weight
			}
			if a.Italic != (x.initialStyle["italic"] == true) {
				delta["italic"] = a.Italic
			}
			if a.Underline != (x.initialStyle["underline"] == true) {
				delta["underline"] = a.Underline
			}
			return delta
		}
	}
	return delta
}
