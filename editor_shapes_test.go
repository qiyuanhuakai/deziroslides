package main

import (
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func shapeDoc(objects ...O) O {
	doc := store.NewPresentation()
	b := store.Obj(store.Find(doc, "scenes", "s1")["base"])
	for _, o := range objects {
		b["elements"] = append(store.List(b["elements"]), o)
	}
	return doc
}
func TestShapePlacementAndPoints(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	e, w := nativeEditorTest(t, shapeDoc(), "zh", 1596, 970)
	err := e.h.act("shapeLibrary", "")
	if err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Frame()
	saveNativeUI(t, w, "shape-picker")
	if err = w.Click("五角星"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Frame()
	if e.placing != "placeShape" {
		t.Fatal(e.placing)
	}
	abs := func(pt ui.Point) ui.Point {
		r := e.plane.Bounds()
		return ui.Point{X: r.X + pt.X, Y: r.Y + pt.Y}
	}
	start := e.tr().point(120, 170)
	end := e.tr().point(420, 490)
	w.Drag(abs(start), abs(end))
	w.Frame()
	w.Frame()
	if len(e.selection) != 1 {
		t.Fatal(e.selection, e.hint.Peek())
	}
	id := e.selection[0]
	n := e.frame.ByID(id)
	if n == nil || n.Shape != "star" || n.Geometry == nil || n.Width < 298 || len(n.Geometry.Grips) != 1 || !n.On(270, 330, 0) || n.On(129, 184, 0) {
		t.Fatal("star", n)
	}
	knob := shapeKnobs(n, e.tr())[0]
	w.Drag(abs(knob.pt), abs(e.tr().point(n.Point(n.Width*.5, n.Height*.96))))
	w.Frame()
	n = e.frame.ByID(id)
	if store.Num(store.Obj(n.Appearance["geometry"])["adjust"], 0) < .65 {
		t.Fatal("no adjustment", n.Appearance, e.hint.Peek())
	}
	old := e.cv.Revision
	target := e.targetTools()
	if err = target.replaceShape("freeform"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	n = e.frame.ByID(id)
	if n.Shape != "freeform" || e.cv.Revision == old || len(n.Geometry.Ports) != 3 {
		t.Fatal("change", n)
	}
	e.targetTools().runTool("pathEdit")
	w.Frame()
	e.targetTools().runTool("pathAdd")
	w.Frame()
	n = e.frame.ByID(id)
	if len(n.Geometry.Ports) != 4 || e.pathEntry() == nil {
		t.Fatal("missing subdivision", n.Appearance, e.hint.Peek())
	}
	saveNativeUI(t, w, "path-edit")
	w.Key(0, ui.KeyDelete)
	w.Frame()
	if len(e.frame.ByID(id).Geometry.Ports) != 3 {
		t.Fatal("delete should only drop a point", e.hint.Peek())
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	e.placeShape("circle")
	w.Drag(abs(e.tr().point(504, 98)), abs(e.tr().point(740, 200)))
	w.Frame()
	node := e.frame.ByID(e.selection[0])
	if node.Width != node.Height || node.Shape != "circle" {
		t.Fatal(node)
	}
	e.placeShape("elbow")
	w.Drag(abs(e.tr().point(node.Point(node.Width, node.Height/2))), abs(e.tr().point(1040, 452)))
	w.Frame()
	w.Frame()
	edge := e.figureNode()
	if edge == nil || edge.From != node.ID || edge.To != "" || len(edge.Route) != 2 {
		t.Fatal(edge, e.hint.Peek())
	}
	t1 := e.targetTools()
	if err = t1.wireAction("lineReverse", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	edge = e.figureNode()
	if edge.To != node.ID {
		t.Fatal("reverse", edge)
	}
	if err = e.targetTools().wireAction("lineToFree", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	edge = e.figureNode()
	if edge.To != "" || edge.From != "" {
		t.Fatal("not detached")
	}
	saveNativeUI(t, w, "shapes")
	if err = e.h.act("undo", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if e.frame.ByID(edge.ID).To != node.ID {
		t.Fatal("undo did not restore endpoint")
	}
}
func TestShapePortUsesWorldTransformOnce(t *testing.T) {
	d := shapeDoc(
		O{"type": "group", "id": "g", "x": 40., "y": 70., "scale": 1.2, "rotateZ": 17.},
		O{"type": "shape", "shape": "star", "id": "a", "x": 150., "y": 144., "w": 212., "h": 226., "parentId": "g", "text": "Shape", "appearance": O{"geometry": O{}}},
		O{"type": "edge", "id": "b", "from": "a", "to": "", "anchor": O{"from": O{"port": 1, "u": 1., "v": .5}, "to": O{"x": 950., "y": 390.}, "arrowStart": true, "router": "elbow", "bend": 25.}},
	)
	e, w := nativeEditorTest(t, d, "en", 1440, 880)
	check := func() float32 {
		n, b := e.frame.ByID("a"), e.frame.ByID("b")
		if n == nil || b == nil || b.ArrowStart == nil {
			t.Fatal("missing nodes", n, b)
		}
		pt := n.Ports()[1]
		x, y := n.Point(n.Width*pt[0], n.Height*pt[1])
		if abs32(b.Path[0]-x)+abs32(b.Path[1]-y) > .01 || abs32(b.Path[4]-950) > .01 || len(b.Route) != 2 || !b.On(b.Route[0][0], b.Route[0][1], 3) {
			t.Fatal(b.Path, pt, b.Route, x, y)
		}
		return x
	}
	x := check()
	if err := e.localData("g", O{"x": 170.}); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if abs32(check()-x-130) > .01 {
		t.Fatal("double movement")
	}
	e.choose([]string{"a"})
	w.Frame()
	if err := e.targetTools().replaceShape("roundRect"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if e.frame.ByID("a").Text != "Shape" || e.frame.ByID("b").From != "a" {
		t.Fatal("replace lost identity")
	}
}
func TestShapePathSplitAndHollow(t *testing.T) {
	p := shapeDefaults("freeform")
	before := store.List(store.Copy(p)["points"])
	insertVertex(p, 0, .3)
	pts := store.List(p["points"])
	for i := 0; i <= 100; i++ {
		u := float64(i) / 100
		_, _, a, _, _ := splitCurve(store.Obj(before[0]), store.Obj(before[1]), u)
		j, v := 0, u/.3
		if u > .3 {
			j = 1
			v = (u - .3) / .7
		}
		_, _, b, _, _ := splitCurve(store.Obj(pts[j]), store.Obj(pts[j+1]), v)
		if math.Hypot(a.x-b.x, a.y-b.y) > 1e-6 {
			t.Fatal("curve shifted", a, b)
		}
	}
	rect := &stage.Node{ID: "rect", Kind: "shape", Width: 200, Height: 100, Box: [4]float32{0, 0, 200, 100}, Transform: [8]float32{1, 0, 0, 1}, Alpha: 1}
	hollow := *rect
	hollow.ID = "empty"
	hollow.Style = O{"bg": "transparent", "border": "red"}
	f := stage.Frame{Nodes: []*stage.Node{rect, &hollow}}
	if f.Hit(100, 50, 4, nil).Node != rect || f.Hit(1, 50, 4, nil).Node != &hollow {
		t.Fatal("hollow steals hits")
	}
	f.Nodes = slices.Delete(f.Nodes, 0, 1)
	if f.Hit(100, 50, 4, nil).Node != &hollow {
		t.Fatal("no fallback")
	}
}

func TestShapeMirrorStyleAndPort(t *testing.T) {
	d := shapeDoc(O{"id": "a", "type": "shape", "shape": "blockArrow", "appearance": O{"geometry": O{}}, "text": "abc", "x": 90., "y": 120., "w": 313., "h": 166.}, O{"id": "link", "type": "edge", "from": "a", "to": "", "anchor": O{"from": O{"port": 1, "u": 1., "v": .5}, "to": O{"x": 870., "y": 276.}}})
	e, w := nativeEditorTest(t, d, "zh", 1510, 870)
	e.choose([]string{"a"})
	w.Frame()
	w.Frame()
	old := e.frame.ByID("a")
	for _, k := range []string{"mirrorObject=x", "shapeStyle=filled", "linePattern=dash", "opacityMenu=75"} {
		e.targetTools().runTool(k)
		w.Frame()
		w.Frame()
		if e.hint.Peek() != "" {
			t.Fatal(k, e.hint.Peek())
		}
	}
	n := e.frame.ByID("a")
	if n.Text != "abc" || n.Alpha != .75 || n.Style["bg"] != "#145ec1" || store.Num(n.Style["borderDash"], 0) < 5 {
		t.Fatal(n.Style, n.Text, n.Alpha, e.hint.Peek())
	}
	if n.Geometry == nil || n.Ports()[1][0] != 1-old.Ports()[1][0] || e.frame.ByID("link").Path[0] != 90 {
		t.Fatal("port on wrong side", n.Ports(), e.frame.ByID("link").Path, n.Appearance, e.stateAt().Elements["a"]["x-appearance"], e.hint.Peek())
	}
	e.choose([]string{"link"})
	w.Frame()
	e.targetTools().runTool("linePattern=dot")
	w.Frame()
	w.Frame()
	if store.Num(e.frame.ByID("link").Appearance["dash"], 0) == 0 {
		t.Fatal("dash not saved", e.hint.Peek())
	}
}
