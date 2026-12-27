package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func keyStudioFixture(t *testing.T, a O) (O, O) {
	t.Helper()
	doc := gestureFixture(t)
	sc := store.Find(doc, "scenes", "s1")
	sc["steps"] = []any{O{"id": "demo", "ops": []any{}, "motion": []any{a}, "minDurationMs": 1200.}}
	return doc, sc
}
func TestKeyframeCurrentValues(t *testing.T) {
	if currentKeyValue("style.bg", O{"style": O{"fill": "#234"}}, nil) != "#234" {
		t.Fatal("shape fill lost")
	}
	if currentKeyValue("style.bg", O{"style": O{"fill": "#234", "bg": "#ff4422"}}, nil) != "#ff4422" {
		t.Fatal("authored fill lost")
	}
	focus := store.Obj(currentKeyValue("camera.focus", nil, O{"x": 480., "y": 270.}))
	if focus["x"] != 480. || focus["y"] != 270. {
		t.Fatal(focus)
	}
}

func TestNativePropertyTrack(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			doc := gestureFixture(t)
			e, w := nativeEditorTest(t, doc, lang, 1360, 970)
			before := store.Digest(e.h.doc.Read().Doc)
			e.choose([]string{"A"})
			d := openTestForm(t, w, e, "motionAdvanced", nil)
			click := func(k string) {
				t.Helper()
				if err := w.Click(d.T(k)); err != nil {
					t.Fatal(k, err, w.Texts())
				}
				w.Frame()
				w.Frame()
			}
			click("kf.addTrack")
			waitForm(t, w, d)
			if d.player.Peek() == nil || !w.HasText("0 ms") {
				t.Fatal("new keys should preview the first pose", w.Texts())
			}
			saveNativeUI(t, w, "keys-"+lang)
			click("kf.insert")
			if c := d.keyCursor.Peek(); c.id == "" || c.t != .25 {
				t.Fatal("insert", c, d.err.Peek())
			}
			d.showDraft()
			waitForm(t, w, d)
			if d.player.Peek() == nil || !w.HasText("200 ms") {
				t.Fatal("preview sync", d.err.Peek(), w.Texts())
			}
			click("kf.remove")
			if d.keyCursor.Peek().t != .5 {
				t.Fatal("remove", d.err.Peek())
			}
			b, ok := w.Find(d.T("kf.rail"))
			if !ok {
				t.Fatal("no strip")
			}
			w.Drag(ui.Point{X: b.X + b.W/2, Y: b.Y + 15}, ui.Point{X: b.X + 12 + (b.W-24)*.75, Y: b.Y + 15})
			w.Frame()
			w.Frame()
			if d.keyCursor.Peek().t != .75 {
				t.Fatal("retime", b, d.keyCursor.Peek(), d.err.Peek())
			}
			if err := w.Focus(d.T("kf.rail")); err != nil {
				t.Fatal(err)
			}
			w.Key(0, ui.KeyLeft)
			w.Frame()
			if d.keyCursor.Peek().t != 0 {
				t.Fatal("key navigation", d.keyCursor.Peek())
			}
			w.Key(0, ui.KeyRight)
			w.Frame()
			if d.keyCursor.Peek().t != .75 {
				t.Fatal("repeated key navigation", d.keyCursor.Peek())
			}
			submitTestForm(t, w, d)
			row := recAt(store.List(d.local()["steps"]), 0)
			motion := recAt(store.List(row["motion"]), 0)
			if motion["property"] != "opacity" || store.Num(recAt(store.List(motion["keys"]), 1)["t"], 0) != .75 {
				t.Fatal(motion)
			}
			e.h.doc.History(false)
			if store.Digest(e.h.doc.Read().Doc) != before {
				t.Fatal("not a single undo")
			}
		})
	}
}
func TestNativeExpandKeys(t *testing.T) {
	move := O{"id": "p", "kind": "path", "targets": []any{"A"}, "version": 1., "durationMs": 400., "curve": "linear", "path": []any{O{"x": 40., "y": 100.}, O{"x": 230., "y": 100.}, O{"x": 230., "y": 290.}}}
	doc, _ := keyStudioFixture(t, move)
	e, w := nativeEditorTest(t, doc, "en", 1350, 940)
	e.choose([]string{"A"})
	d := openTestForm(t, w, e, "motionAdvanced", nil)
	click := func(k string) {
		t.Helper()
		if err := w.Click(d.T(k)); err != nil {
			t.Fatal(k, err, w.Texts())
		}
		w.Frame()
		w.Frame()
	}
	click("kf.expand")
	if _, ok := w.Find(d.T("kf.rail")); !ok {
		t.Fatal("no keys", d.err.Peek(), w.Texts())
	}
	click("kf.restore")
	click("kf.expand")
	click("fx.time")
	click("kf.fit")
	submitTestForm(t, w, d)
	spec := recAt(store.List(recAt(store.List(d.local()["steps"]), 0)["motion"]), 0)
	if spec["id"] != "p" || spec["kind"] != "keyframes" || store.Num(spec["durationMs"], 0) != 1200 || len(store.List(spec["keys"])) != 3 || store.Digest(store.Obj(spec["preset"])["path"]) != store.Digest(move["path"]) {
		t.Fatal("source or fit", spec)
	}
}
func TestNativeKeyTangents(t *testing.T) {
	a := O{"id": "p", "kind": "keyframes", "property": "x", "targets": []any{"A", "B"}, "version": 1., "ease": "in", "durationMs": 800., "delayMs": 100., "staggerMs": 100.,
		"keys": []any{O{"t": 0., "value": 50., "ease": "bezier", "bezier": []any{.3, .2, .7, .8}}, O{"t": 1., "value": 500.}}}
	doc, _ := keyStudioFixture(t, a)
	e, w := nativeEditorTest(t, doc, "zh", 1400, 1120)
	e.choose([]string{"A"})
	d := openTestForm(t, w, e, "motionAdvanced", nil)
	plan, err := e.h.doc.Read().InspectScene("s1")
	if err != nil {
		t.Fatal(err)
	}
	i, fraction, ok := (keyframeCursor{"p", .125}).locate(plan)
	if !ok || i != 1 || math.Abs(fraction-.375) > 1e-6 {
		t.Fatal("staggered eased seek", i, fraction)
	}
	saveNativeUI(t, w, "keys-curve")
	b, ok := w.Find(d.T("kf.curve"))
	if !ok || b.H < 80 {
		t.Fatal("graph", b)
	}
	w.Drag(ui.Point{X: b.X + 12 + (b.W-24)*.3, Y: b.Y + 12 + (b.H-24)*.8}, ui.Point{X: b.X + 12 + (b.W-24)*.25, Y: b.Y + 12 + (b.H-24)*.25})
	w.Frame()
	submitTestForm(t, w, d)
	m := recAt(store.List(recAt(store.List(d.local()["steps"]), 0)["motion"]), 0)
	bez := store.List(recAt(store.List(m["keys"]), 0)["bezier"])
	if len(bez) != 4 || math.Abs(store.Num(bez[1], 0)-.75) > .03 {
		t.Fatal("tangent drag", bez)
	}
}
