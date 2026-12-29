package app

import (
	"errors"
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// An editable point is a projection of one or two independent scalar inputs.
// Do not try to invert an arbitrary expression, intersection or folded curve.
type graphAxis struct {
	name, instance, control string
	definition              O
	initial, lo, hi, step   float64
}
type graphDrag struct {
	frame    *stage.Node
	axes     [2]*graphAxis
	spans    [2]float64
	inverse  [4]float64
	atX, atY float32
	pending  []any
	sample   *stage.Delta
	reject   bool
}

func scalarAxis(doc, scene O, id string) *graphAxis {
	v := store.Find(scene, "variables", id)
	if id == "" || v == nil || v["type"] != "number" {
		return nil
	}
	a := &graphAxis{name: id, definition: v, initial: store.Num(v["initial"], 0), lo: math.Inf(-1), hi: math.Inf(1)}
	for _, raw := range store.ComponentParameters(doc, recID(scene), "") {
		inst := store.Obj(raw)
		for _, value := range store.List(inst["parameters"]) {
			p := store.Obj(value)
			if p["variableId"] != id {
				continue
			}
			if a.instance != "" || p["type"] != "number" || p["writable"] != true {
				return nil
			}
			a.instance, a.definition, a.initial = store.Str(inst["instance_id"]), p, store.Num(p["value"], 0)
			a.lo = store.Num(p["min"], a.lo)
			a.hi = store.Num(p["max"], a.hi)
			a.step = store.Num(p["step"], 0)
			if p["presenter"] == true {
				a.control = id
			}
		}
	}
	for _, row := range store.List(scene["controls"]) {
		c := store.Obj(row)
		if c["variableId"] == id && c["kind"] == "slider" {
			a.control = recID(c)
			a.lo = max(a.lo, store.Num(c["min"], a.lo))
			a.hi = min(a.hi, store.Num(c["max"], a.hi))
			a.step = store.Num(c["step"], a.step)
		}
	}
	return a
}

func directAxis(expr any) string {
	if o := store.Obj(expr); len(o) == 1 {
		return store.Str(o["var"])
	}
	return ""
}

func (e *nativeEditor) diagramPointer(d *editGesture, id string) bool {
	if id == "" || d.extend || d.effectKey || e.cv.ReadOnly || d.state.Elements[id]["x-locked"] == true || e.seq.isNextPose() || e.h.doc == nil || e.cv.Navigator.Scene == "" || e.clock.branch != nil {
		return false
	}
	if driver, ok := e.controlFor(id, "x"); !ok || driver.Kind != "diagram" {
		return false
	}
	snap := e.h.doc.Read()
	if snap.Book == nil {
		return false
	}
	scene := snap.Book.Get("scenes", e.cv.Navigator.Scene)
	for _, raw := range store.List(scene["diagrams"]) {
		graph := store.Obj(raw)
		for _, rec := range store.List(graph["items"]) {
			item := store.Obj(rec)
			if item["targetId"] != id || item["kind"] != "point" && item["kind"] != "intersection" {
				continue
			}
			if !e.selectComponent(id, false) {
				e.choose([]string{id})
			}
			d.mode = "graphPoint"
			d.graph = &graphDrag{reject: true}
			e.drag = d
			if item["kind"] == "intersection" {
				return true
			}
			frame := d.frame.ByID(store.Str(graph["frameId"]))
			if frame == nil || frame.Width <= 0 || frame.Height <= 0 || frame.Alpha <= 0 {
				return true
			}
			g := d.graph
			g.frame = frame
			start := d.tr.local(d.start.X, d.start.Y)
			var ok bool
			g.atX, g.atY, ok = frame.Local(start.X, start.Y)
			if !ok {
				return true
			}
			xr, yr := store.List(graph["xRange"]), store.List(graph["yRange"])
			if len(xr) != 2 || len(yr) != 2 {
				return true
			}
			g.spans = [2]float64{store.Num(xr[1], 0) - store.Num(xr[0], 0), store.Num(yr[1], 0) - store.Num(yr[0], 0)}
			g.inverse = [4]float64{1, 0, 0, 1}
			if m := store.List(graph["matrix"]); len(m) == 4 && item["transform"] != false {
				var v [4]float64
				for i, q := range m {
					v[i] = store.Num(q, math.NaN())
					if math.IsNaN(v[i]) {
						return true
					}
				}
				det := v[0]*v[3] - v[1]*v[2]
				if math.Abs(det) < 1e-10 || math.IsInf(det, 0) || math.IsNaN(det) {
					return true
				}
				g.inverse = [4]float64{v[3] / det, -v[1] / det, -v[2] / det, v[0] / det}
			}
			fields := [2]string{directAxis(item["x"]), directAxis(item["y"])}
			if curve := store.Find(graph, "items", store.Str(item["curveId"])); curve != nil {
				if curve["kind"] != "curve" {
					return true
				}
				if store.Has(item, "t") {
					fields[0] = directAxis(item["t"])
				}
				fields[1] = ""
			}
			if fields[0] == fields[1] {
				return true
			}
			for i, name := range fields {
				if name == "" {
					continue
				}
				axis := scalarAxis(snap.Doc, scene, name)
				if axis == nil {
					return true
				}
				g.axes[i] = axis
			}
			g.reject = false
			return true
		}
	}
	return false
}

func (a *graphAxis) command(scene string, value float64) O {
	if a.instance != "" {
		return O{"type": "set_parameter", "scene_id": scene, "instance_id": a.instance, "parameter_id": recID(a.definition), "value": value}
	}
	return sceneRecord(scene, "variables", store.With(a.definition, O{"initial": value}))
}
func (a *graphAxis) snap(delta float64) float64 {
	v := a.initial + delta
	if a.step > 0 {
		origin := a.lo
		if math.IsInf(origin, 0) {
			origin = 0
		}
		v = origin + math.Round((v-origin)/a.step)*a.step
		if math.Abs(v) < 1e6 {
			v = math.Round(v*1e10) / 1e10
		}
	}
	return min(a.hi, max(a.lo, v))
}

func (e *nativeEditor) dragGraph(d *editGesture) {
	g := d.graph
	if g.reject {
		return
	}
	pt := d.tr.local(d.pt.X, d.pt.Y)
	x, y, ok := g.frame.Local(pt.X, pt.Y)
	if !ok {
		g.pending = nil
		g.sample = nil
		e.repaint()
		return
	}
	dx, dy := float64((x-g.atX)/g.frame.Width)*g.spans[0], -float64((y-g.atY)/g.frame.Height)*g.spans[1]
	var commands, inputs []any
	for i, a := range g.axes {
		if a == nil {
			continue
		}
		change := dx*g.inverse[2*i] + dy*g.inverse[2*i+1]
		if math.IsNaN(change) || math.IsInf(change, 0) {
			g.reject = true
			return
		}
		v := a.snap(change)
		if math.Abs(v-a.initial) < 1e-9 {
			continue
		}
		commands = append(commands, a.command(e.cv.Navigator.Scene, v))
		if a.control != "" {
			inputs = append(inputs, O{"type": "widget", "controlId": a.control, "value": v})
		}
	}
	if len(commands) == 0 {
		g.pending = nil
		g.sample = nil
		e.repaint()
		return
	}
	if slices.EqualFunc(commands, g.pending, func(a, b any) bool { return store.Digest(a) == store.Digest(b) }) {
		return
	}
	opts := O{"flat": e.cv.Ortho, "handles": true}
	runner := e.eval
	if len(inputs) == len(commands) {
		opts["interactions"] = inputs
	} else {
		p, err := store.PreviewCommands(e.h.doc.Read().Plan, e.cv.Navigator.Scene, commands)
		if err != nil {
			g.reject = true
			return
		}
		runner, err = stage.NewCanvasEvaluator(p)
		if err != nil {
			g.reject = true
			return
		}
	}
	f, err := runner.Sample(e.cv.Index, e.editPosition(), opts)
	if err != nil || len(f.Issues) > 0 && len(d.frame.Issues) == 0 {
		g.reject = true
		return
	}
	g.sample = &stage.Delta{Frame: *f}
	g.pending = commands
	e.repaint()
}
func (e *nativeEditor) finishGraphDrag(d *editGesture) error {
	if !d.moved {
		return nil
	}
	if d.rev != e.cv.Revision {
		return errors.New("CONFLICT")
	}
	if d.graph.reject {
		e.notify(e.h.prefs.T("diagramDirect"))
		return nil
	}
	if len(d.graph.pending) == 0 {
		return nil
	}
	return e.newDialog("diagramEditor", 440).commands(d.graph.pending, nil)
}
