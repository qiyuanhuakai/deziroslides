package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestContextBrushStaysIndependent(t *testing.T) {
	d := store.NewPresentation()
	sc := store.Find(d, "scenes", "s1")
	base := store.Obj(sc["base"])
	for i, id := range []string{"one", "two", "three"} {
		style := O{"fontSize": 25., "color": "#223344"}
		if i == 0 {
			style = O{"color": "#ffcc66", "fontWeight": 700., "x-data": "private", "boxMode": "wrap"}
		}
		base["elements"] = append(store.List(base["elements"]), O{"id": id, "type": "text", "style": style, "content": id, "x": 80. + float64(i)*220, "y": 90., "w": 175., "h": 78.})
	}
	sc["steps"] = []any{O{"id": "step", "ops": []any{}, "autoMotion": true, "motion": []any{O{"id": "show1", "kind": "fade", "version": 1., "targets": []any{"one"}, "durationMs": 450.}}}}
	e, w := nativeEditorTest(t, d, "zh", 1430, 930)
	e.choose([]string{"one"})
	w.Frame()
	e.targetTools().runTool("styleBrush=many")
	w.Frame()
	for i, id := range []string{"two", "three"} {
		if e.brush == nil {
			t.Fatal("brush ended early", e.hint.Peek())
		}
		if err := e.paintOnto(id); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		el := e.stateAt().Elements[id]
		st := store.Obj(el["style"])
		if st["color"] != "#ffcc66" || st["x-data"] != nil || st["boxMode"] != nil || el["content"] != id || el["x"] != 300.+220*float64(i) {
			t.Fatal(el)
		}
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if e.brush != nil {
		t.Fatal("Esc")
	}
	e.choose([]string{"one"})
	w.Frame()
	if err := e.startBrush("motionBrush", false); err != nil {
		t.Fatal(err)
	}
	if err := e.paintOnto("two"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if e.brush != nil {
		t.Fatal("one shot")
	}
	found := false
	for _, row := range store.List(store.Find(e.h.doc.Read().Doc, "scenes", "s1")["steps"]) {
		for _, action := range store.List(store.Obj(row)["motion"]) {
			a := store.Obj(action)
			if store.List(a["targets"])[0] == "two" && a["id"] != "show1" && a["durationMs"] == 450. {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("motion not copied")
	}
}
