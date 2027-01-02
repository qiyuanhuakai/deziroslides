package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestLessonCanvas(t *testing.T) {
	for _, name := range []string{"sine", "sort", "sortCompare", "linear", "tangent", "rearrange", "contours", "gridRule", "spring", "vortex", "layers"} {
		for _, language := range []string{"zh", "en"} {
			t.Run(name+"/"+language, func(t *testing.T) {
				d, err := store.NewExample(name, language, "")
				if err != nil {
					t.Fatal(err)
				}
				e, w := nativeEditorTest(t, d, language, 1480, 915)
				if len(e.cv.Plan.Steps) == 0 {
					t.Fatal("teaching example must have a stop", name)
				}
				e.do("seek", "1")
				e.seekMoment(2100)
				e.choose(nil)
				w.Frame()
				if e.frame == nil || len(e.frame.Issues) > 0 {
					t.Fatal(e.frame.Issues)
				}
				if name == "sine" {
					n := e.frame.ByID("wave")
					if n == nil || n.Geometry == nil || len(n.Geometry.Ops) < 35 || e.frame.ByID("height").Text != "y = 0.81" {
						t.Fatal("canvas did not sample the plot", e.frame.ByID("height").Text, e.problem)
					}
				}
				saveNativeUI(t, w, name+"-"+language)
			})
		}
	}
}

func TestMathNotation(t *testing.T) {
	for _, formula := range []string{"amplitude * sinRad(omega * x)", "choose(x > 0, sqrt(x), 0)", "pointY(\"node\") + parameter(\"m-3\")", "norm(vec(3,4))", "(localMs + stepMs)/1000"} {
		tree, err := parseMathField(formula)
		if err != nil {
			t.Fatal(err)
		}
		tree2, err := parseMathField(mathExpression(tree))
		if err != nil || store.Digest(tree) != store.Digest(tree2) {
			t.Fatal(formula, tree, tree2, err)
		}
	}
	for _, formula := range []string{"obj.read()", "call(4)", "import test", "x[0]", "sin(x)", "x; x+1", "1e999"} {
		if _, err := parseMathField(formula); err == nil {
			t.Fatal(formula)
		}
	}
}
func TestDiagramDialogAndSave(t *testing.T) {
	e, w := nativeEditorTest(t, shapeDoc(O{"id": "value", "type": "text", "content": "A", "x": 40., "y": 40., "w": 300., "h": 80.}), "zh", 1440, 900)
	e.choose([]string{"value"})
	e.openDiagram("value")
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || d.draft == nil {
		t.Fatal("editor", w.Texts())
	}
	cs, _, err := d.draft()
	if err != nil || len(cs) != 2 {
		t.Fatal(err, cs)
	}
	before := store.Digest(e.h.doc.Read().Doc)
	d.showDraft()
	waitForm(t, w, d)
	w.Frame()
	if d.err.Peek() != "" || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal(d.err.Peek())
	}
	saveNativeUI(t, w, "readout-editor")
	d.submit()
	w.Frame()
	w.Frame()
	if d.err.Peek() != "" || !strings.Contains(e.frame.ByID("value").Text, "1.00") {
		t.Fatal(d.err.Peek(), e.frame.ByID("value").Text)
	}
	dest := filepath.Join(t.TempDir(), "bound.dzs")
	if err = e.h.doc.SaveProject(t.Context(), dest, store.SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	saved, err := store.OpenProject(dest, true)
	if err != nil {
		t.Fatal(err)
	}
	sc := store.Find(saved.Doc, "scenes", "s1")
	if len(store.List(sc["diagrams"])) != 1 || store.Definition(sc, "value")["content"] != "A" {
		t.Fatal(sc)
	}
	e.do("undo", "")
	w.Frame()
	if e.frame.ByID("value").Text != "A" {
		t.Fatal("undo")
	}
	e.tool("scienceExamples")
	w.Frame()
	w.Frame()
	d = e.dialog.Peek()
	if d == nil || d.draft == nil || d.kind != "scienceExamples" {
		t.Fatal("insert", w.Texts())
	}
	saveNativeUI(t, w, "insert-lesson")
	d.submit()
	w.Frame()
	w.Frame()
	if d.err.Peek() != "" || len(e.h.doc.Read().Book.Pages) != 2 {
		t.Fatal(d.err.Peek())
	}
	e.openDiagram("wave")
	w.Frame()
	w.Frame()
	d = e.dialog.Peek()
	if d == nil || d.draft == nil {
		t.Fatal("curve editor")
	}
	d.showDraft()
	waitForm(t, w, d)
	w.Frame()
	saveNativeUI(t, w, "formula-editor")
	if d.err.Peek() != "" {
		t.Fatal(d.err.Peek())
	}
}

func TestAlgorithmDialog(t *testing.T) {
	doc, err := store.NewExample("sort", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	sc := store.Find(doc, "scenes", "scene")
	store.Obj(store.Definition(sc, "item_C")["style"])["bg"] = "#FF9900"
	e, w := nativeEditorTest(t, doc, "zh", 1490, 920)
	w.Frame()
	if !w.HasText(e.h.prefs.T("algorithmEditor")) {
		t.Fatal("no entry", w.Texts())
	}
	start := store.Digest(e.h.doc.Read().Doc)
	e.openAlgorithm()
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || d.draft == nil {
		t.Fatal(w.Texts())
	}
	d.showDraft()
	waitForm(t, w, d)
	saveNativeUI(t, w, "sort-editor")
	cmd := O{"type": "rebuild_algorithm", "scene_id": "scene", "input": []any{4., 3., 2., 3.}}
	options := compose.Local()
	options.Runner = luahost.Run
	prepared, err := compose.Algorithm(t.Context(), d.deck(), cmd, options, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.reviewAlgorithm(prepared); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Frame()
	review := e.dialog.Peek()
	if review == nil || review.kind != "algorithmReview" {
		t.Fatal("ambiguous")
	}
	saveNativeUI(t, w, "sort-review")
	review.dismiss()
	w.Frame()
	w.Frame()
	if store.Digest(e.h.doc.Read().Doc) != start {
		t.Fatal("close modified source")
	}
	e.openAlgorithm()
	w.Frame()
	w.Frame()
	if err := e.dialog.Peek().reviewAlgorithm(prepared); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Frame()
	review = e.dialog.Peek()
	review.submit()
	w.Frame()
	w.Frame()
	if review.err.Peek() != "" || store.Digest(e.h.doc.Read().Doc) == start {
		t.Fatal(review.err.Peek())
	}
	e.do("undo", "")
	w.Frame()
	if store.Digest(e.h.doc.Read().Doc) != start {
		t.Fatal("undo failed")
	}
}

func TestDiagramPointGesture(t *testing.T) {
	doc, err := store.NewExample("tangent", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	e, w := nativeEditorTest(t, doc, "zh", 1450, 850)
	e.do("seek", "1")
	e.seekMoment(1800)
	w.Frame()
	before := e.h.doc.Read()
	original := store.Digest(before.Doc)
	drag := func(id string, cancel bool) {
		t.Helper()
		n := e.frame.ByID(id)
		x, y := n.Point(n.Width/2, n.Height/2)
		start := e.tr().point(x, y)
		end := e.tr().point(x+661/4.25*.3, y)
		e.pointer(ui.PointerEvent{Kind: ui.PointerPress, Clicks: 1, X: start.X, Y: start.Y})
		if e.drag == nil || e.drag.graph == nil {
			_, actual := e.hit(start.X, start.Y)
			t.Fatal("not point gesture", id, actual, e.controlled(id))
		}
		e.pointer(ui.PointerEvent{Kind: ui.PointerMove, X: end.X, Y: end.Y})
		if e.h.doc.Read().Revision != before.Revision {
			t.Fatal("premature commit")
		}
		if id == "P" && (e.liveFrame().ByID("P").Box == n.Box || !strings.Contains(e.liveFrame().ByID("contact").Text, "0.90")) {
			t.Fatal("drag preview", e.liveFrame().ByID("contact").Text, e.drag.graph.reject)
		}
		if cancel {
			e.pointer(ui.PointerEvent{Kind: ui.PointerCancel})
			return
		}
		e.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: end.X, Y: end.Y})
		w.Frame()
	}
	drag("Q", false)
	if e.h.doc.Read().Revision != before.Revision {
		t.Fatal("ambiguous function was inverted")
	}
	drag("P", true)
	if e.h.doc.Read().Revision != before.Revision || e.liveFrame() != e.frame {
		t.Fatal("cancel changed document")
	}
	drag("P", false)
	scene := store.Find(e.h.doc.Read().Doc, "scenes", "scene")
	if store.Obj(store.Find(scene, "instances", "model")["values"])["a"] != .9 {
		t.Fatal("no parameter write", scene["instances"])
	}
	if e.clock.ms != 1800 {
		t.Fatal("seek changed", e.clock.ms)
	}
	if err = e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != original {
		t.Fatal("undo", err)
	}
}

func TestEquationTermPairs(t *testing.T) {
	doc, err := store.NewExample("rearrange", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	e, w := nativeEditorTest(t, doc, "zh", 1480, 890)
	before := e.h.doc.Read()
	plan, err := thumbnailPlan(before, "page", before.Revision)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := stage.NewEvaluator(plan)
	if err != nil {
		t.Fatal(err)
	}
	base, err := ev.Sample(0, math.Inf(1), nil)
	if err != nil || base.ByID("xFirst") == nil || base.ByID("twice") != nil || base.ByID("second") != nil || base.ByID("answer") != nil {
		t.Fatal("incorrect entry thumbnail", err)
	}
	e.do("seek", "1")
	w.Frame()
	e.openTerms()
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || d.draft == nil {
		t.Fatal(w.Texts())
	}
	if _, _, err = d.draft(); err != nil {
		t.Fatal(err)
	}
	saveNativeUI(t, w, "term-pairs")
	f := d.termForm("subtract")
	if f.roles["xFirst"].target.Peek() != "first" || f.roles["xSecond"].target.Peek() != "second" {
		t.Fatal("key match")
	}
	f.roles["xFirst"].target.Set("second")
	f.roles["xSecond"].target.Set("first")
	f.roles["xFirst"].key.Set("leftX")
	cs, args, err := f.commands(d)
	if err != nil {
		t.Fatal(err)
	}
	d.dismiss()
	if err = d.commands(cs, args); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "equation.dzs")
	if err = e.h.doc.SaveProject(t.Context(), path, store.SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	round, err := store.OpenProject(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if a := round.Origin.Container.Archive; a != nil {
		defer a.Close()
	}
	sc := store.Find(round.Doc, "scenes", "scene")
	if store.Obj(store.Definition(sc, "xFirst")["data"])["termKey"] != "leftX" {
		t.Fatal("semantic key lost")
	}
	seen := 0
	for _, v := range store.List(store.Find(sc, "steps", "subtract")["motion"]) {
		a := store.Obj(v)
		if a["kind"] != "copyTransform" {
			continue
		}
		switch store.List(a["targets"])[0] {
		case "xFirst":
			if store.List(a["to"])[0] != "second" {
				t.Fatal(a)
			}
			seen++
		case "xSecond":
			if store.List(a["to"])[0] != "first" {
				t.Fatal(a)
			}
			seen++
		}
	}
	if seen != 2 {
		t.Fatal("lost pairs")
	}
	if err = e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != store.Digest(before.Doc) {
		t.Fatal("undo", err)
	}
}

func TestShapePathEditorAndKey(t *testing.T) {
	doc, err := store.NewExample("contours", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	e, w := nativeEditorTest(t, doc, "zh", 1480, 910)
	e.do("seek", "1")
	e.seekMoment(1800)
	e.choose([]string{"ring"})
	w.Frame()
	before := e.h.doc.Read()
	n := e.frame.ByID("ring")
	if pathData(n)["motionId"] != "cutout" || store.Num(pathData(n)["fraction"], -1) != .5 {
		t.Fatal(pathData(n))
	}
	e.openShapeTrack("ring")
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || d.draft == nil {
		t.Fatal("no draft")
	}
	cmds, _, err := d.draft()
	if err != nil || len(cmds) != 1 || store.Obj(cmds[0])["action_id"] != "cutout" {
		t.Fatal(cmds, err)
	}
	saveNativeUI(t, w, "contour-keys")
	d.dismiss()
	w.Frame()
	e.targetTools().beginPathEdit(0)
	w.Frame()
	if e.pathEntry() == nil {
		t.Fatal("no contour edit")
	}
	g := e.pathEntry().knobs(n, e.tr())[0]
	at := g.pt
	end := ui.Point{X: at.X + 18, Y: at.Y + 11}
	e.pointer(ui.PointerEvent{Kind: ui.PointerPress, Clicks: 1, X: at.X, Y: at.Y})
	if e.partDrag == nil {
		t.Fatal("no shape gesture", g)
	}
	e.pointer(ui.PointerEvent{Kind: ui.PointerMove, X: end.X, Y: end.Y})
	if e.h.doc.Read().Revision != before.Revision {
		t.Fatal("premature commit")
	}
	e.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: end.X, Y: end.Y})
	w.Frame()
	path := filepath.Join(t.TempDir(), "contour.dzs")
	if err = e.h.doc.SaveProject(t.Context(), path, store.SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	round, err := store.OpenProject(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if a := round.Origin.Container.Archive; a != nil {
		defer a.Close()
	}
	sc := store.Find(round.Doc, "scenes", "scene")
	keys := store.List(store.Find(store.Find(sc, "steps", "move"), "motion", "cutout")["shapeKeys"])
	if len(keys) != 3 || store.Obj(keys[1])["t"] != .5 || store.Obj(keys[1])["motionId"] != nil || store.Obj(keys[1])["fraction"] != nil {
		t.Fatal(keys, e.problem)
	}
	if store.Num(store.Obj(store.List(store.Obj(keys[1])["points"])[0])["x"], 0) <= store.Num(store.Obj(store.List(pathData(n)["points"])[0])["x"], 0) {
		t.Fatal("vertex not moved")
	}
	if store.Digest(store.Definition(sc, "ring")) != store.Digest(store.Definition(store.Find(before.Doc, "scenes", "scene"), "ring")) {
		t.Fatal("rewrote base")
	}
	if err = e.h.act("undo", ""); err != nil || store.Digest(before.Doc) != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("undo key", err)
	}
}
func TestSubpathInsertion(t *testing.T) {
	p := O{"closed": true, "points": []any{O{"x": .1, "y": .2}, O{"x": .95, "y": .1}, O{"x": .1, "y": .8, "close": true}, O{"move": true, "x": .3, "y": .3}, O{"x": .4, "y": .5}, O{"x": .5, "y": .3}}}
	if i := insertVertex(p, 2, .5); i != 3 {
		t.Fatal(i)
	}
	points := store.List(p["points"])
	q := store.Obj(points[3])
	if q["close"] != true || q["x"] != .1 || q["y"] != .5 || store.Obj(points[2])["close"] != nil {
		t.Fatal(points)
	}
}

func TestLessonExportScope(t *testing.T) {
	doc, err := store.NewExample("sine", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	options := exporter.Options{}
	d, err := exporter.PlanDelivery(p, "html", options)
	if err != nil {
		t.Fatal(err)
	}
	head, err := previewDeliveryPlan(t.Context(), d, "sine.html")
	if err != nil {
		t.Fatal(err)
	}
	result, err := deliverUsing(t.Context(), t.TempDir(), "sine.html", p, options, "en", false, false, renderExport)
	if err != nil {
		t.Fatal(err)
	}
	if store.Obj(head["scope"])["liveControls"] != 2 || store.Digest(result["scope"]) != store.Digest(head["scope"]) {
		t.Fatal("disclosure changed after export", head["scope"], result["scope"])
	}
}

// The comparison uses the same large captions as the full-page lesson.
// Check actual line metrics, including the fallback font on Linux.
func TestSortingCaptionLayout(t *testing.T) {
	for _, name := range []string{"sort", "sortCompare"} {
		for _, lang := range []string{"zh", "en"} {
			t.Run(name+"/"+lang, func(t *testing.T) {
				doc, err := store.NewExample(name, lang, "")
				if err != nil {
					t.Fatal(err)
				}
				plan, err := store.Compile(doc)
				if err != nil {
					t.Fatal(err)
				}
				out := O{}
				if err := checkLayout(t.Context(), plan, fileFlags{"layout": "true", "states": "final"}, out); err != nil {
					t.Fatal(err, store.Obj(out["layout"])["issues"])
				}
			})
		}
	}
}
