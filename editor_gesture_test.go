package main

import (
	"math"
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func gestureFixture(t *testing.T) O {
	t.Helper()
	d := store.NewPresentation()
	media, err := store.Resource("square.svg", "image/svg+xml", "square", []byte("<svg xmlns='http://www.w3.org/2000/svg'><rect width='10' height='10'/></svg>"))
	if err != nil {
		t.Fatal(err)
	}
	d["assets"] = []any{media}
	sc := store.Obj(store.List(d["scenes"])[0])
	store.Obj(sc["base"])["elements"] = []any{
		O{"id": "A", "type": "text", "content": `<span style="font-size:26px;color:#336699">甲</span><span style="font-size:20px;color:#559933">乙</span>`, "x": 200, "y": 200, "w": 215, "h": 110},
		O{"id": "B", "type": "image", "assetId": media["id"], "x": 560, "y": 265, "w": 215, "h": 120},
		O{"id": "C", "type": "text", "content": "C", "x": 910, "y": 397, "w": 170, "h": 95},
	}
	return d
}

func TestNativeKeyboardGroups(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1390, 874)
	e.choose([]string{"A", "B"})
	if err := e.h.act("group", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if len(e.selection) != 1 {
		t.Fatal("no group", e.selection)
	}
	id := e.selection[0]
	e.plane.Focus()
	w.Frame()
	w.Key(0, ui.KeyEnter)
	w.Frame()
	if e.group.Peek() != id || !w.HasText(e.h.prefs.T("wholePage")) || e.member("C", e.stateAt()) != "" {
		t.Fatal("group scope", e.group.Peek(), e.selection, w.Texts())
	}
	w.Key(ui.Ctrl, ui.KeyA)
	w.Frame()
	if len(e.selection) != 2 || !slices.Contains(e.selection, "A") || !slices.Contains(e.selection, "B") {
		t.Fatal("select all escaped the group", e.selection)
	}
	x := func(id string) float64 { return store.Num(e.stateAt().Elements[id]["x"], 0) }
	a, b := x("A"), x("B")
	revision := e.cv.Revision
	w.KeyPress(0, ui.KeyRight)
	w.KeyRepeat(0, ui.KeyRight)
	w.KeyRepeat(0, ui.KeyRight)
	w.Frame()
	if e.keyMove == nil || e.cv.Revision != revision {
		t.Fatal("held key wrote history", revision, e.cv.Revision)
	}
	w.KeyRelease(0, ui.KeyRight)
	w.Frame()
	if x("A") != a+3 || x("B") != b+3 || x("C") != 910 || e.cv.Revision != revision+1 {
		t.Fatal("wrong nudge", x("A"), x("B"), x("C"), revision, e.cv.Revision, e.hint.Peek())
	}
	w.Key(ui.Ctrl, ui.KeyZ)
	w.Frame()
	if x("A") != a || x("B") != b || e.group.Peek() != id {
		t.Fatal("undo split gesture or lost group", e.selection, e.group.Peek(), x("A"), x("B"))
	}
	e.choose([]string{"A"})
	w.KeyPress(ui.Shift, ui.KeyLeft)
	w.Key(0, ui.KeyEscape)
	w.KeyRelease(ui.Shift, ui.KeyLeft)
	w.Frame()
	if x("A") != a || e.group.Peek() != id || e.keyMove != nil {
		t.Fatal("cancel", x("A"), e.group.Peek())
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if e.group.Peek() != "" || !slices.Equal(e.selection, []string{id}) {
		t.Fatal("exit group", e.group.Peek(), e.selection)
	}
	e.choose([]string{"C"})
	w.KeyPress(ui.Shift, ui.KeyRight)
	if err := e.h.act("save", ""); err != nil {
		t.Fatal(err)
	}
	w.KeyRelease(ui.Shift, ui.KeyRight)
	w.Frame()
	if x("C") != 920 || e.keyMove != nil {
		t.Fatal("didn't flush pending move", x("C"))
	}
}

func TestNativeAllGrips(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "en", 1390, 874)
	e.snap.Set(false)
	dimensions := func(id string) (float64, float64, float64, float64) {
		o := e.stateAt().Elements[id]
		return store.Num(o["x"], 0), store.Num(o["y"], 0), store.Num(o["w"], 0), store.Num(o["h"], 0)
	}
	for _, id := range []string{"A", "B"} {
		for _, dir := range []string{"n", "s", "w", "e", "ne", "sw", "nw", "se"} {
			e.choose([]string{id})
			w.Frame()
			rev := e.cv.Revision
			x, y, b, h := dimensions(id)
			tr := e.tr()
			box := e.plane.Bounds()
			_, grips := e.handles(tr)
			var start ui.Point
			for _, g := range grips {
				if g.dir == dir {
					start = ui.Point{X: box.X + g.X, Y: box.Y + g.Y}
				}
			}
			if start.X == 0 {
				t.Fatalf("missing %s/%s", id, dir)
			}
			next := start
			ex, ey, ew, eh := x, y, b, h
			for _, side := range dir {
				switch side {
				case 'n':
					next.Y -= 40 * tr.k
					ey -= 40
					eh += 40
				case 's':
					next.Y += 40 * tr.k
					eh += 40
				case 'e':
					next.X += 42 * tr.k
					ew += 42
				case 'w':
					next.X -= 42 * tr.k
					ex -= 42
					ew += 42
				}
			}
			w.Drag(start, next)
			w.Frame()
			u, v, a, c := dimensions(id)
			if e.cv.Revision != rev+1 || math.Abs(u-ex) > 2 || math.Abs(v-ey) > 2 || math.Abs(a-ew) > 2 || math.Abs(c-eh) > 2 {
				t.Fatalf("resize %s/%s got %v %v %v %v want %v %v %v %v (%s)", id, dir, u, v, a, c, ex, ey, ew, eh, e.hint.Peek())
			}
			if err := e.h.act("undo", ""); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if u, v, a, c = dimensions(id); u != x || v != y || a != b || c != h {
				t.Fatal("resize undo", id, dir, u, v, a, c)
			}
		}
	}
}

func TestNativeEditingIME(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1390, 874)
	e.editObject("A")
	w.Frame()
	if e.text == nil {
		t.Fatal("open editor")
	}
	doc := e.text.doc
	doc.SetSelection(0, 1)
	w.Frame()
	original := doc.Text().AttributesAt(1)
	for _, v := range [][2]string{{"style.fontSize", "32"}, {"style.color", "#774455"}} {
		if err := e.h.act(v[0], v[1]); err != nil {
			t.Fatal(err)
		}
		w.Frame()
	}
	color, _ := s.ParseHex("#774455")
	got := doc.Text().AttributesAt(0)
	if got.Size != 32 || got.Color != color || original.Size != 20 || doc.Text().AttributesAt(1) != original {
		t.Fatal("wrong format range", got, original, doc.Text().AttributesAt(1))
	}
	doc.SetSelection(2, 2)
	w.Frame()
	rev := e.cv.Revision
	w.Compose("zhong", 5)
	w.Frame()
	if e.cv.Revision != rev || !w.TextInputState().Active || doc.Text().String() != "甲乙" {
		t.Fatal("composition changed persisted text", doc.Text().String(), w.TextInputState())
	}
	w.Compose("", 0)
	w.Type("中")
	w.Frame()
	if err := e.commitText(); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if e.cv.Revision != rev+1 || !strings.Contains(store.Str(e.stateAt().Elements["A"]["content"]), "中") {
		t.Fatal("commit composition", e.stateAt().Elements["A"])
	}
	e.editObject("A")
	w.Frame()
	doc = e.text.doc
	if doc.Text().String() != "甲乙中" || doc.Text().AttributesAt(0).Color != color || doc.Text().AttributesAt(1).Size != 20 {
		t.Fatal("reopen", doc.Text())
	}
}

func TestNativeTimingRoundTrip(t *testing.T) {
	for _, v := range []any{nil, 0, 42, "<", "<<", "+=0", "<<+=350", "<+=123"} {
		k, n := timeMode(v)
		out := O{"at": "old"}
		applyTiming(k, n, out)
		if out["at"] != v {
			t.Fatal("lost anchor", v, out)
		}
	}
	ops := []any{O{"id": "a", "at": 20}, O{"id": "b", "at": "<<+=45"}, O{"id": "c", "at": "<"}}
	out := moveEffect(ops, 1, 0)
	if recAt(out, 0)["at"] != 45 || recAt(out, 1)["id"] != "a" || recAt(out, 2)["id"] != "c" || recAt(ops, 1)["at"] != "<<+=45" || recAt(moveEffect(ops, 2, 0), 0)["at"] != 0 || recAt(moveEffect(ops, 2, 3), 0)["id"] != "a" {
		t.Fatal(out, ops)
	}
}

func TestNativeZoomGuides(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1390, 874)
	if err := w.Click(e.h.prefs.T("actualSize")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if math.Abs(float64(e.tr().k-1)) > .001 {
		t.Fatal("actual size", e.tr())
	}
	e.key(ui.KeyEvent{Key: ui.Key0, Mods: ui.Ctrl})
	if e.pan.scale != 1 || e.tr().k >= 1 {
		t.Fatal("fit", e.tr())
	}
	e.rulers.Set(true)
	w.Frame()
	rev := e.cv.Revision
	win := e.plane.Bounds()
	w.Drag(ui.Point{X: win.X + 10, Y: win.Y + 200}, ui.Point{X: win.X + 158, Y: win.Y + 220})
	w.Frame()
	scene := e.cv.Navigator.Scene
	if len(e.guides[scene].x) != 1 || e.cv.Revision != rev {
		t.Fatal("guide drag", e.guides, rev, e.cv.Revision)
	}
	w.ClickCount(ui.Point{X: win.X + 158, Y: win.Y + 220}, 2)
	w.Frame()
	if len(e.guides[scene].x) != 0 || e.cv.Revision != rev {
		t.Fatal("guide remove", e.guides)
	}
	first := e.h.slideID
	if err := e.h.act("page.add", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	second := e.h.slideID
	if first == second {
		t.Fatal("page add")
	}
	e.pickPage(first, false, 0)
	w.Frame()
	e.setPan(editorZoom{scale: 2.5})
	e.onScroll(ui.ScrollEvent{DY: 2300})
	w.Frame()
	if e.h.slideID != first || e.pan.y >= 0 {
		t.Fatal("pan before page turn", e.pan, e.h.slideID)
	}
	e.onScroll(ui.ScrollEvent{DY: 150, Momentum: true})
	if e.h.slideID != first {
		t.Fatal("momentum turned page")
	}
	e.onScroll(ui.ScrollEvent{DY: 100})
	w.Frame()
	if e.h.slideID != second || e.pan.y <= 0 || e.pan.scale != 2.5 {
		t.Fatal("turn at bottom", e.pan, e.h.slideID)
	}
	scale := e.pan.scale
	e.onScroll(ui.ScrollEvent{DY: -60, Mods: ui.Ctrl, X: 320, Y: 214})
	if e.pan.scale <= scale || e.h.slideID != second {
		t.Fatal("zoom in place", e.pan, e.h.slideID)
	}
}
func TestNativeReadOnlyCanvas(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "en", 1390, 874)
	e.choose([]string{"A"})
	w.Frame()
	rev := e.cv.Revision
	e.cv.ReadOnly = true
	for _, k := range []ui.Key{ui.KeyEnter, ui.KeyF2, ui.KeyRight, ui.KeyDelete} {
		e.key(ui.KeyEvent{Key: k})
	}
	for _, k := range []ui.Key{ui.KeyZ, ui.KeyV, ui.KeyX, ui.KeyD} {
		e.key(ui.KeyEvent{Key: k, Mods: ui.Ctrl})
	}
	_, grips := e.handles(e.tr())
	if len(grips) != 0 || e.text != nil || e.keyMove != nil || e.cv.Revision != rev {
		t.Fatal("read-only accepts edits", grips, e.text, e.keyMove)
	}
	for _, c := range e.canvasMenu() {
		if c.Label == e.h.prefs.T("cutPage") || c.Label == e.h.prefs.T("delete") {
			t.Fatal("read-only menu", c)
		}
	}
	e.key(ui.KeyEvent{Key: ui.KeyEqual, Mods: ui.Ctrl})
	if e.pan.scale <= 1 {
		t.Fatal("read-only zoom blocked")
	}
}

func TestInlineEditorPlacementAtSlideEdge(t *testing.T) {
	d := gestureFixture(t)
	node := store.Obj(store.List(store.Obj(store.Obj(store.List(d["scenes"])[0])["base"])["elements"])[0])
	node["x"], node["y"], node["w"], node["h"] = 68., 172., 620., 206.
	node["style"] = O{"fontSize": 67., "fontWeight": 700.}
	node["content"] = "A title<br>with two lines"
	e, w := nativeEditorTest(t, d, "zh", 1380, 874)
	e.editObject("A")
	w.Frame()
	w.Frame()
	if e.text == nil {
		t.Fatal("missing inline editor")
	}
	editing := e.canvasFrame().ByID("A")
	if editing.Text != "" || editing.SourceText != "" || e.frame.ByID("A").Text == "" || e.canvasFrame().ByID("B") != e.frame.ByID("B") {
		t.Fatal("inline editing should suppress only this label on the editor canvas")
	}
	for _, scale := range []float32{1, .7, 1.04} {
		e.setPan(editorZoom{scale: scale})
		w.Frame()
		w.Frame()
		expected := e.tr().rect(e.text.box)
		plane, shown := e.plane.Bounds(), e.text.element.Bounds()
		left, top := plane.X+max(4, expected.X-3), plane.Y+max(4, expected.Y-3)
		if math.Abs(float64(shown.X-left)) > 1.5 || math.Abs(float64(shown.Y-top)) > 1.5 {
			t.Errorf("zoom=%v, shown=%v expected left/top=%v %v", scale, shown, left, top)
		}
	}
	e.cancelText()
	w.Frame()
	if e.text != nil || e.frame.ByID("A").Text == "" {
		t.Fatal("cancel must restore original text")
	}
}

func TestInlineMenuInheritedWeightRoundTrip(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			d := gestureFixture(t)
			sc := store.Obj(store.List(d["scenes"])[0])
			node := store.Obj(store.List(store.Obj(sc["base"])["elements"])[0])
			node["content"] = "Bold test"
			node["style"] = O{"fontWeight": 700., "fontSize": 36., "color": "#123456"}
			e, w := nativeEditorTest(t, d, lang, 1380, 874)
			e.editObject("A")
			w.Frame()
			doc := e.text.doc
			if !doc.Text().AttributesAt(0).Bold() {
				t.Fatal("did not inherit object weight")
			}
			doc.SetSelection(0, 4)
			w.Frame()
			pt := e.text.element.Bounds()
			w.RightClickAt(ui.Point{X: pt.X + 12, Y: pt.Y + 13})
			action := e.h.prefs.T("bold")
			checkMenu(t, w, action)
			if err := w.Click(action); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if doc.Text().AttributesAt(0).Bold() || !doc.Text().AttributesAt(6).Bold() {
				t.Fatal("context menu changed wrong range", doc.Text())
			}
			if err := e.h.act("save", ""); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			saved, err := store.OpenProject(e.h.doc.Read().Path, true)
			if err != nil {
				t.Fatal(err)
			}
			e2, w2 := nativeEditorTest(t, saved.Doc, lang, 1380, 874)
			e2.editObject("A")
			w2.Frame()
			reopened := e2.text.doc.Text()
			if reopened.String() != "Bold test" || reopened.AttributesAt(0).Bold() || !reopened.AttributesAt(6).Bold() || e2.text.style["color"] != "#123456" {
				t.Fatal("lost text, weight or color", reopened, e2.text.style)
			}
		})
	}
}

func TestInlineDecorationsDoNotLeakOutsideSelection(t *testing.T) {
	for _, weight := range []any{700., "bold", "700"} {
		st := O{"fontWeight": weight, "italic": true, "underline": true}
		content := inlineContent("abc", st)
		first := content.AttributesAt(0)
		if !first.Bold() || !first.Italic || !first.Underline {
			t.Fatal("base style lost", weight, first)
		}
		doc := rt.NewDocument(content)
		x := inlineEdit{style: st, property: "text", doc: doc}
		if patch := x.patch(); patch["text"] != "abc" || patch["style"] != nil {
			t.Fatal("unneeded local overrides", patch)
		}
		doc.SetSelection(1, 2)
		doc.ToggleItalic()
		doc.ToggleUnderline()
		patch := x.patch()
		combined := store.With(O{"style": st}, patch)
		out := inlineContent(store.Str(patch["text"]), store.Obj(combined["style"]))
		for n := range 3 {
			a := out.AttributesAt(n)
			if !a.Bold() || a.Italic != (n != 1) || a.Underline != (n != 1) {
				t.Fatal("style outside selection changed", weight, n, a, patch)
			}
		}
	}
}
