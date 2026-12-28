package main

import (
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func layerAction(id, prop, blend string, at float64, v any) O {
	m := O{"id": id, "version": 1., "kind": "keyframes", "at": at, "durationMs": 1000., "ease": "linear", "property": prop, "targets": []any{"panel"}, "keys": []any{O{"t": 0., "value": v}, O{"t": 1., "value": v}}}
	if blend != "" {
		m["blend"] = blend
	}
	return m
}

func layeredDoc(actions ...any) O {
	d := seqFixture()
	st := recAt(store.List(store.Find(d, "scenes", "s1")["steps"]), 0)
	st["motion"] = actions
	return d
}

func TestTimeLayerSources(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			pos := layerAction("position", "position", "", 0, O{"x": 200., "y": 320.})
			dx := layerAction("adjust", "x", "add", 100, 20.)
			dx["keys"] = slices.Insert(store.List(dx["keys"]), 1, any(O{"t": .5, "value": 20.}))
			override := layerAction("snap", "x", "replace", 900, 500.)
			e, w := nativeEditorTest(t, layeredDoc(pos, dx, override), lang, 1380, 936)
			e.seekMoment(50)
			e.choose([]string{"panel"})
			w.Frame()
			if s := e.motionSources("panel", "x"); s.mixed() || s.last() == nil || recID(s.top.Spec) != "position" {
				t.Fatal("future offset", s)
			}
			e.seekMoment(600)
			w.Frame()
			hash := store.Digest(e.h.doc.Read().Doc)
			sc := e.motionSources("panel", "x")
			if !sc.mixed() || sc.count() != 2 || sc.base || sc.top.Spec["id"] != "adjust" || sc.lower[0].Spec["id"] != "position" || e.motionSources("panel", "y").mixed() || e.stateAt().Elements["panel"]["x"] != 220. {
				t.Fatal(sc, e.stateAt().Elements["panel"])
			}
			if v := e.layerKeySample(sc.top, "panel", "x"); v != "+20" || e.layerKeySample(sc.lower[0], "panel", "x") != "200" {
				t.Fatal("source numbers", v)
			}
			if e.drivenField("prop.x", e.selection) == "" {
				t.Fatal("missing reason")
			}
			if err := e.h.act("prop.x", "305"); err == nil || store.Digest(e.h.doc.Read().Doc) != hash {
				t.Fatal("edited a composed value", err)
			}
			e.openTimeField("panel", "x")
			w.Frame()
			w.Frame()
			if !w.HasText(e.h.prefs.T("timeContributors")) || !w.HasText(e.h.prefs.T("timeKeyValue")) {
				t.Fatal(w.Texts())
			}
			saveNativeUI(t, w, "sources-"+lang)
			if err := w.Click(e.h.prefs.T("timeKeyValue")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
			if d := e.dialog.Peek(); d == nil || !d.active() || d.kind != "seqKeyValue" || e.seq.current().id != "adjust" || e.clock.ms != 600 || store.Digest(e.h.doc.Read().Doc) != hash {
				t.Fatal("wrong source", e.seq.selected, e.clock.ms, e.hint.Peek())
			}
			e.dialog.Peek().dismiss()
			w.Frame()
			if _, _, err := e.seq.recordChanges(map[string]O{"panel": {"x": 305.}}, "seqInsert"); err == nil {
				t.Fatal("automatic keys must not choose a layer")
			}
			cmds, _, err := e.seq.recordChanges(map[string]O{"panel": {"y": 345.}}, "seqInsert")
			if err != nil || len(cmds) != 1 {
				t.Fatal("sibling channel", err, cmds)
			}
			keys := store.List(store.Obj(store.Obj(cmds[0])["patch"])["keys"])
			if k := store.Obj(recAt(keys, 1)["value"]); k["x"] != 200. || k["y"] != 345. {
				t.Fatal("copied the composited x into a position key", keys)
			}
			e.seq.muted["madjust"] = true
			e.seekMoment(600)
			if e.motionSources("panel", "x").mixed() || e.stateAt().Elements["panel"]["x"] != 200. {
				t.Fatal("muted layer is still driving the field", e.stateAt().Elements["panel"])
			}
			delete(e.seq.muted, "madjust")
			e.seekMoment(950)
			w.Frame()
			if s := e.motionSources("panel", "x"); s.mixed() || s.top == nil || s.top.Spec["id"] != "snap" || e.stateAt().Elements["panel"]["x"] != 500. {
				t.Fatal("replaced track", s)
			}
			if l := e.seq.fieldTrack("panel", "x"); l == nil || l.id != "snap" {
				t.Fatal("first rather than winning lane", l)
			}
			if s := e.motionSources("panel", "y"); s.top == nil || s.top.Spec["id"] != "position" {
				t.Fatal("unrelated channel", s)
			}
		})
	}
}

func TestTimeLayerTieAndBase(t *testing.T) {
	a := layerAction("plus", "x", "add", 0, 6.)
	b := layerAction("reset", "x", "replace", 500, 117.)
	c := layerAction("plusAgain", "x", "add", 500, -7.)
	e, _ := nativeEditorTest(t, layeredDoc(b, c, a), "en", 1220, 844)
	e.seekMoment(300)
	if s := e.motionSources("panel", "x"); !s.mixed() || !s.base || s.count() != 2 || e.stateAt().Elements["panel"]["x"] != 306. {
		t.Fatal(s, e.stateAt().Elements["panel"])
	}
	e.seekMoment(500)
	if s := e.motionSources("panel", "x"); !s.mixed() || s.base || s.count() != 2 || s.lower[0].Spec["id"] != "reset" || s.top.Spec["id"] != "plusAgain" || e.stateAt().Elements["panel"]["x"] != 110. {
		t.Fatal(s, e.stateAt().Elements["panel"])
	}
}

func TestTimeLayerPresets(t *testing.T) {
	d := seqFixture()
	e, _ := nativeEditorTest(t, d, "en", 1220, 850)
	e.seekMoment(340)
	if v := e.motionSources("panel", "x"); !v.mixed() || !v.base || v.top.Spec["kind"] != "path" {
		t.Fatal("relative path", v)
	}
	if v := e.motionSources("panel", "z"); v.top != nil {
		t.Fatal("2D path should not capture Z", v)
	}
	if v := e.motionSources("panel", "w"); v.top != nil {
		t.Fatal("unspecified width", v)
	}
}
func TestTimeLayerCamera(t *testing.T) {
	a := layerAction("first", "camera.focus", "", 0, O{"x": 20., "y": 170.})
	b := layerAction("pan", "camera.focus", "add", 120, O{"x": 18., "y": 7.})
	a["targets"] = []any{}
	b["targets"] = []any{}
	e, _ := nativeEditorTest(t, layeredDoc(a, b), "en", 1220, 850)
	e.seekMoment(447)
	if s := e.motionSources("", "x"); !s.mixed() || s.count() != 2 || s.base || e.stateAt().Camera["x"] != 38. || e.stateAt().Camera["y"] != 177. {
		t.Fatal("camera mix", s, e.stateAt().Camera)
	}
	if e.drivenField("camera.x", nil) == "" || e.drivenField("camera.zoom", nil) != "" {
		t.Fatal("camera guard")
	}
}
