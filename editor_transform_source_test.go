package main

import (
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"slices"
	"testing"
)

func pairFixture(kind string, ids []any, to any) O {
	panel := func(id string, x, y float64) O {
		return O{"id": id, "type": "shape", "shape": "rect", "x": x, "y": y, "w": 130., "h": 70., "style": O{"bg": "#3366cc"}}
	}
	d := shapeDoc(panel("begin", 140, 165), panel("other", 140, 360), panel("left", 750, 160), panel("right", 750, 365))
	s := store.Find(d, "scenes", "s1")
	s["steps"] = []any{O{"id": "tween", "ops": []any{}, "minDurationMs": 1600., "motion": []any{O{"id": "branch", "version": 1., "kind": kind, "targets": ids, "to": to, "at": 200., "durationMs": 1000., "ease": "linear"}}}}
	return d
}

func TestTransformEndpoints(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			e, w := nativeEditorTest(t, pairFixture("split", []any{"begin"}, []any{"left", "right"}), lang, 1450, 930)
			if !e.seekMoment(700) {
				t.Fatal("seek")
			}
			e.choose([]string{"right"})
			w.Frame()
			w.Frame()
			hash := store.Digest(e.h.doc.Read().Doc)
			tr := e.h.prefs.T
			pairs := e.transformPairs("right")
			if len(pairs) != 1 || pairs[0].to != "right" || pairs[0].from != "begin" || len(e.transformPairs("begin")) != 2 || !w.HasText(tr("timePair")) {
				t.Fatal("selection", e.selection, pairs, w.Texts())
			}
			if x := e.stateAt().Elements["right"]["x"]; x != 445. {
				t.Fatal(x)
			}
			if err := e.h.act("prop.x", "315"); err == nil || hash != store.Digest(e.h.doc.Read().Doc) {
				t.Fatal("derived coordinate was written", err)
			}
			if e.timeDragBlock(&editGesture{mode: "move", ids: e.selection}) != "timePairGuard" {
				t.Fatal("drag not guarded")
			}
			e.editAt("right", nil)
			w.Frame()
			w.Frame()
			saveNativeUI(t, w, "pair-"+lang)
			if err := w.Click(tr("timePairEnd")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
			if e.clock.ms != 1200 || !slices.Equal(e.selection, []string{"right"}) || !e.transformVisitValid(e.clock.transformBack) || e.midTransform("right") {
				t.Fatal("end", e.clock.ms, e.selection, e.clock.transformBack)
			}
			if err := e.h.act("prop.x", "850"); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
			if err := w.Click(fmt.Sprintf(tr("timePairReturn"), clockText(700))); err != nil {
				t.Fatal(err, w.Texts())
			}
			w.Frame()
			w.Frame()
			if e.clock.ms != 700 || e.clock.transformBack != nil || e.stateAt().Elements["right"]["x"] != 495. || e.stateAt().Elements["left"]["x"] != 445. {
				t.Fatal("return", e.clock.ms, e.stateAt().Elements["right"])
			}
			if err := e.h.act("undo", ""); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if hash != store.Digest(e.h.doc.Read().Doc) {
				t.Fatal("navigation affected undo")
			}
		})
	}
}
func TestTransformPairs(t *testing.T) {
	for _, kind := range []string{"merge", "match", "copyTransform", "transform"} {
		t.Run(kind, func(t *testing.T) {
			ids := []any{"begin"}
			if kind == "merge" {
				ids = append(ids, "other")
			}
			e, _ := nativeEditorTest(t, pairFixture(kind, ids, "left"), "zh", 1330, 864)
			if !e.seekMoment(650) {
				t.Fatal("seek")
			}
			pairs := e.transformPairs("left")
			if len(pairs) != len(ids) || pairs[0].from != "begin" || kind == "copyTransform" && e.midTransform("begin") {
				t.Fatal(pairs)
			}
			pair := pairs[len(pairs)-1]
			if !e.goToTransformEnd("left", pair, false) || e.clock.ms != 200 || !slices.Equal(e.selection, []string{pair.from}) {
				t.Fatal("source", e.selection, e.clock.ms)
			}
			v := *e.clock.transformBack
			v.pair.to = "right"
			if e.transformVisitValid(&v) {
				t.Fatal("retargeted")
			}
			e.backToTransform()
			if e.clock.ms != 650 {
				t.Fatal("return")
			}
		})
	}
}

func TestTransformStopWindows(t *testing.T) {
	d := pairFixture("transform", []any{"begin"}, "left")
	sc := store.Find(d, "scenes", "s1")
	sc["steps"] = slices.Insert(store.List(sc["steps"]), 0, any(O{"id": "opening", "ops": []any{}, "stopBefore": O{"stepId": "tween", "atMs": 840.}}))
	e, _ := nativeEditorTest(t, d, "en", 1270, 865)
	if !e.seekMoment(618) || e.cv.Index != 1 {
		t.Fatal("first window")
	}
	pairs := e.transformPairs("begin")
	if len(pairs) != 1 {
		t.Fatal("no active transform", pairs)
	}
	if !e.goToTransformEnd("begin", pairs[0], true) || e.cv.Index != 2 || e.clock.ms != 360 || !slices.Equal(e.selection, []string{"left"}) {
		t.Fatal(e.cv.Index, e.clock.ms, e.selection)
	}
	e.backToTransform()
	if e.cv.Index != 1 || e.clock.ms != 618 || !slices.Equal(e.selection, []string{"begin"}) {
		t.Fatal("lost return across stop", e.cv.Index, e.clock.ms, e.selection)
	}
}
