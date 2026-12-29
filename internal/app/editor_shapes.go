package app

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var shapeShelves = []struct{ key, items string }{
	{"basicShapes", "rectangle roundRect ellipse circle triangle rightTriangle diamond parallelogram trapezoid pentagon hexagon star"},
	{"shapeLines", "line arrow doubleArrow blockArrow blockBoth elbow curved polyline freeform"},
	{"shapeFlow", "bubble callout brace terminator process decision document storage"},
}

func wireShape(k string) bool {
	switch k {
	case "line", "arrow", "doubleArrow", "elbow", "curved":
		return true
	}
	return false
}
func pathShape(k string) bool { return k == "polyline" || k == "freeform" }
func defaultShapeSize(k string) (float32, float32) {
	switch k {
	case "circle", "star", "pentagon", "rightTriangle":
		return 132, 132
	case "brace":
		return 56, 164
	case "storage":
		return 136, 164
	case "blockArrow", "blockBoth":
		return 216, 104
	case "triangle", "diamond", "decision", "hexagon":
		return 174, 132
	}
	return 208, 120
}
func shapeDefaults(k string) O {
	switch k {
	case "polyline":
		return O{"points": []any{O{"x": 0., "y": .85}, O{"x": .26, "y": .19}, O{"x": .65, "y": .78}, O{"x": 1., "y": .15}}}
	case "freeform":
		return O{"points": []any{O{"x": 0., "y": .85, "outX": .07, "outY": .15}, O{"x": .48, "y": .5, "inX": .32, "inY": 0., "outX": .65, "outY": 1.}, O{"x": 1., "y": .15, "inX": .9, "inY": .8}}}
	}
	return O{}
}
func shapeIcons(e *nativeEditor) (map[string]*stage.ShapeGeometry, error) {
	requests := []O{}
	icons := map[string]*stage.ShapeGeometry{}
	for _, group := range shapeShelves {
		for _, name := range strings.Fields(group.items) {
			if wireShape(name) {
				continue
			}
			w, h := defaultShapeSize(name)
			scale := min(32/w, 25/h)
			requests = append(requests, O{"shape": name, "w": w * scale, "h": h * scale})
		}
	}
	result, err := e.eval.Shapes(requests...)
	if err != nil {
		return nil, err
	}
	for i, g := range result {
		if g != nil {
			icons[store.Str(requests[i]["shape"])] = g
		}
	}
	return icons, nil
}
func drawShapeIcon(p *ui.Painter, b ui.Rect, g *stage.ShapeGeometry, name string, c s.Color) {
	w, h := defaultShapeSize(name)
	k := min(32/w, 25/h)
	if g != nil {
		p.Transform(ui.Matrix{A: 1, D: 1, X: b.X + (b.W-w*k)*.5, Y: b.Y + (b.H-h*k)*.5}, func() {
			path := g.Path()
			if !g.Open {
				t := c
				t.A = 46
				p.FillPath(path, t)
			}
			p.StrokePath(path, 1.6, c)
		})
		return
	}
	p.Transform(ui.Matrix{A: 1, D: 1, X: b.X + b.W/2 - 16, Y: b.Y + b.H/2 - 11}, func() {
		path := new(ui.Path).MoveTo(1, 20)
		switch name {
		case "elbow":
			path.LineTo(15, 20).LineTo(15, 3).LineTo(31, 3).MoveTo(25, -1).LineTo(31, 3).LineTo(25, 7)
		case "curved":
			path.CubeTo(1, 0, 31, 22, 31, 2).MoveTo(25, 8).LineTo(31, 2).LineTo(34, 9)
		default:
			path.LineTo(31, 2)
			if name != "line" {
				path.MoveTo(22, 1).LineTo(31, 2).LineTo(28, 10)
			}
			if name == "doubleArrow" {
				path.MoveTo(5, 12).LineTo(1, 20).LineTo(10, 21)
			}
		}
		p.StrokePath(path, 1.8, c)
	})
}
func (e *nativeEditor) shapePicker(change bool) error {
	if e.cv.ReadOnly || e.eval == nil || e.cv.Navigator.Indexing {
		return errors.New(e.h.prefs.T("readonly"))
	}
	if !change && e.cv.Scope == "step-only" && !e.seq.isNextPose() {
		return errors.New(e.h.prefs.T("tempCreate"))
	}
	t := e.targetTools()
	if change && (t == nil || t.blocked) {
		return errors.New(e.h.prefs.T("unlockFirst"))
	}
	icons, err := shapeIcons(e)
	if err != nil {
		return err
	}
	d := e.newDialog("shapeLibrary", 584)
	if change {
		d.title = d.T("shapeMenu")
	}
	d.build = func() {
		row := func(title, list string) {
			var visible []string
			for _, name := range strings.Fields(list) {
				if icons[name] != nil || !change && wireShape(name) {
					visible = append(visible, name)
				}
			}
			if len(visible) == 0 {
				return
			}
			ui.Text(d.T(title)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			for part := range slices.Chunk(visible, 6) {
				ui.Row().Style(s.Gap(5)).Children(func() {
					for _, name := range part {
						label := d.T("geo." + name)
						pick := func() {
							if d.rev != e.cv.Revision || d.scene != e.cv.Navigator.Scene {
								d.report(errors.New(d.T("CONFLICT")))
								return
							}
							if change {
								if err := t.replaceShape(name); err != nil {
									d.report(err)
									return
								}
								e.rememberShape(name)
							} else {
								e.placeShape(name)
							}
							d.dismiss()
							e.plane.Focus()
						}
						btn := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Width(82), s.Height(60), s.Padding(3), s.Radius(8), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Direction(s.Vertical), s.Gap(2), s.Align(s.Center), s.Hover(s.BorderColor(s.Palette.Accent))).OnClick(pick)
						if change && t.item["shape"] == name {
							btn.Style(s.BorderColor(s.Palette.Accent), s.BorderWidth(2))
						}
						btn.Children(func() {
							ui.Box().Style(s.Width(48), s.Height(31)).Draw(func(p *ui.Painter, b ui.Rect) { drawShapeIcon(p, b, icons[name], name, s.Hex(e.cv.Theme.Accent)) })
							ui.Text(label).Style(s.SingleLine(true), s.FontSize(11), s.MaxWidth(77))
						})
					}
				})
			}
		}
		row("recentShapes", d.RecentShapes)
		for _, group := range shapeShelves {
			row(group.key, group.items)
		}
		if change {
			d.hint(d.T("keepShape"))
		} else {
			d.hint(d.T("placeShapeHint"))
		}
	}
	d.show()
	return nil
}
func (e *nativeEditor) rememberShape(name string) {
	list := strings.Fields(e.h.prefs.RecentShapes)
	list = append([]string{name}, slices.DeleteFunc(list, func(k string) bool { return k == name })...)
	next := strings.Join(list[:min(len(list), 6)], " ")
	if e.h.prefs.RecentShapes != next {
		e.h.prefs.RecentShapes = next
		if e.ctx != nil {
			e.fail(e.h.writePrefs())
		}
	}
}
func (e *nativeEditor) placeShape(name string) {
	e.endBrush()
	e.starterHidden.Set(e.startKey())
	e.choose(nil)
	e.plane.Focus()
	e.placing = "placeShape"
	e.shapeKind = name
	e.cursor.Set(s.CursorCrosshair)
	e.notify(e.h.prefs.T("geo."+name) + " · " + e.h.prefs.T("placeShapeHint"))
}
func (d *editGesture) shapeBounds(k string) ui.Rect {
	a, b := d.tr.local(d.start.X, d.start.Y), d.tr.local(d.pt.X, d.pt.Y)
	w, h := defaultShapeSize(k)
	if !d.moved {
		return ui.Rect{X: a.X, Y: a.Y, W: w, H: h}
	}
	dx, dy := b.X-a.X, b.Y-a.Y
	if d.mods&ui.Shift != 0 || k == "circle" {
		scale := max(abs32(dx)/w, abs32(dy)/h)
		dx, dy = w*scale, h*scale
		if b.X < a.X {
			dx = -dx
		}
		if b.Y < a.Y {
			dy = -dy
		}
	}
	return ui.Rect{X: a.X + min(0, dx), Y: a.Y + min(0, dy), W: max(4, abs32(dx)), H: max(4, abs32(dy))}
}

// Convert a canvas point to the z=0 plane. The slide zoom is independent
// of the editor's own pan and zoom, which tr.local has already removed.
func (e *nativeEditor) onPaper(pt ui.Point) ui.Point {
	x, y, ok := e.stateAt().Unproject(float64(pt.X), float64(pt.Y), float64(e.frame.Width), float64(e.frame.Height), e.cv.Ortho)
	if !ok {
		return pt
	}
	return ui.Point{X: float32(x), Y: float32(y)}
}
func (e *nativeEditor) field(name string) string {
	if e.h.doc.Read().Book == nil {
		return "x-" + name
	}
	return name
}
func (e *nativeEditor) newShapeAt(d *editGesture, k string) error {
	e.hint.Set("")
	if d.rev != e.cv.Revision || e.frame == nil {
		return errors.New(e.h.prefs.T("editConflict"))
	}
	var o O
	if wireShape(k) {
		o = e.newWire(d, k)
	} else {
		b := d.shapeBounds(k)
		a := e.onPaper(ui.Point{X: b.X, Y: b.Y})
		if d.moved {
			z := e.onPaper(ui.Point{X: b.X + b.W, Y: b.Y + b.H})
			a.X, a.Y, b.W, b.H = min(a.X, z.X), min(a.Y, z.Y), max(4, abs32(a.X-z.X)), max(4, abs32(a.Y-z.Y))
			// Reapply the circle constraint in document space. Subtracting
			// independently unprojected float32 endpoints can round differently.
			if k == "circle" {
				diameter := max(b.W, b.H)
				b.W, b.H = diameter, diameter
			}
		}
		style := O{"fontSize": 22., "color": "#153959", "bg": "#d9ebff", "border": "#3982d3", "borderWidth": 2., "textAlign": "center", "verticalAlign": "middle", "padding": 3.}
		if pathShape(k) || k == "brace" {
			style["bg"] = "transparent"
			style["borderWidth"] = 3.
		}
		o = O{"type": "shape", "shape": k, "text": "", "x": a.X, "y": a.Y, "w": b.W, "h": b.H, "style": style, e.field("appearance"): O{"geometry": shapeDefaults(k)}}
		if k == "circle" {
			o[e.field("lockAspect")] = true
		}
	}
	id := store.Unique(store.Str(o["type"]))
	o["id"] = id
	if e.seq.isNextPose() {
		if err := e.seq.addPoseObject(o); err != nil {
			return err
		}
		e.rememberShape(k)
		e.choose([]string{id})
		e.plane.Focus()
		return nil
	}
	_, err := e.h.changeScene(d.rev, e.h.sceneID, func(doc O, p *store.Plan) error {
		ed := store.Edit{Doc: doc, Plan: p, Scope: e.h.scope, I: e.cv.Index}
		ed.Add(o)
		return nil
	})
	if err != nil {
		return err
	}
	e.rememberShape(k)
	e.h.selection = []string{id}
	e.h.refresh()
	e.plane.Focus()
	return nil
}

func (t *contextTarget) replaceShape(k string) error {
	patches := map[string]O{}
	remap := false
	for _, id := range t.ids {
		o := t.stateAt().Elements[id]
		if o["type"] != "shape" {
			return errors.New(t.T("invalid"))
		}
		if o["shape"] == k {
			continue
		}
		params := shapeDefaults(k)
		app := store.With(store.Obj(o["x-appearance"]), O{"geometry": params})
		patches[id] = O{"shape": k, t.field("appearance"): app}
		g, err := t.eval.Shapes(O{"shape": k, "w": o["w"], "h": o["h"], "params": params})
		if err != nil {
			return err
		}
		if len(g) == 0 || g[0] == nil {
			return errors.New(t.T("invalid"))
		}
		for key, p := range t.remapPorts(id, g[0]) {
			if patches[key] == nil {
				patches[key] = p
			} else {
				a := store.Obj(patches[key][t.field("anchor")])
				edge := t.stateAt().Elements[key]
				for _, end := range []string{"from", "to"} {
					if edge[end] == id {
						a[end] = store.Obj(p[t.field("anchor")])[end]
					}
				}
			}
			remap = true
		}
	}
	if err := t.patchAll(patches); err != nil {
		return err
	}
	if remap {
		t.notify(t.T("portsMoved"))
	}
	return nil
}
func (e *nativeEditor) remapPorts(id string, g *stage.ShapeGeometry) map[string]O {
	out := map[string]O{}
	for key, o := range e.stateAt().Elements {
		if o["type"] != "edge" {
			continue
		}
		a := maps.Clone(store.Obj(o["x-anchor"]))
		for _, end := range []string{"from", "to"} {
			if o[end] != id {
				continue
			}
			old := store.Obj(a[end])
			if old["port"] == nil {
				continue
			}
			u, v := store.Num(old["u"], .5), store.Num(old["v"], .5)
			least := math.Inf(1)
			pick := 0
			for j, pt := range g.Ports {
				if d := math.Hypot(float64(pt[0])-u, float64(pt[1])-v); d < least {
					least = d
					pick = j
				}
			}
			p := g.Ports[pick]
			if int(store.Num(old["port"], -1)) != pick || least > .0001 {
				a[end] = O{"port": pick, "u": p[0], "v": p[1]}
				out[key] = O{e.field("anchor"): a}
			}
		}
	}
	return out
}
