package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestDrivenBinding(t *testing.T) {
	doc := branchDoc()
	sc := store.Find(doc, "scenes", "s1")
	sc["bindings"] = append(store.List(sc["bindings"]), O{"targetId": "headline", "property": "content", "expr": O{"literal": "Bound text"}}, O{"targetId": "camera", "property": "zoom", "expr": O{"literal": 1.25}})
	e, w := nativeEditorTest(t, doc, "zh", 1490, 976)
	if !e.seekMoment(6200) {
		t.Fatal("seek")
	}
	e.choose([]string{"headline"})
	w.Frame()
	h := e.h
	digest := store.Digest(h.doc.Read().Doc)
	if e.frame.ByID("headline").Text != "Bound text" || e.drivenField("prop.x", e.selection) == "" || e.drivenField("prop.y", e.selection) != "" || e.drivenField("camera.zoom", nil) == "" {
		t.Fatal("missing driver", e.clock.controls, e.frame.ByID("headline"))
	}
	if e.timeDragBlock(&editGesture{mode: "move", ids: e.selection}) != "timeBound" {
		t.Fatal("drag was not guarded")
	}
	for key, v := range map[string]string{"prop.x": "308", "camera.zoom": "3", "patch": jsonText(O{"revision": e.cv.Revision, "patches": O{"headline": O{"content": "not the source"}}})} {
		if err := h.act(key, v); err == nil || store.Digest(h.doc.Read().Doc) != digest {
			t.Fatal("silently wrote a bound value", key, err)
		}
	}
	e.editObject("headline")
	w.Frame()
	w.Advance(220 * time.Millisecond)
	w.Frame()
	d := e.dialog.Peek()
	if e.text != nil || d == nil || !d.active() || d.kind != "dataBindings" || !strings.Contains(strings.Join(w.Texts(), " "), "02   headline.content") {
		t.Fatal("wrong binding", w.Texts())
	}
	saveNativeUI(t, w, "driver-binding-zh")
	d.dismiss()
	w.Frame()
	w.Advance(220 * time.Millisecond)
	w.Frame()
	if err := h.act("prop.y", "229"); err != nil || e.stateAt().Elements["headline"]["y"] != 229. || e.frame.ByID("headline").Text != "Bound text" {
		t.Fatal("unrelated property was blocked", err, e.stateAt().Elements["headline"])
	}
	if err := h.act("undo", ""); err != nil || store.Digest(h.doc.Read().Doc) != digest {
		t.Fatal(err)
	}
}

func TestDrivenRelation(t *testing.T) {
	doc := timeDoc()
	sc := store.Find(doc, "scenes", "s1")
	base := store.Obj(sc["base"])
	base["elements"] = append(store.List(base["elements"]), O{"id": "parent", "type": "shape", "shape": "rect", "x": 197., "y": 475., "w": 200., "h": 100.})
	sc["relations"] = []any{O{"id": "alignX", "type": "follow", "sourceId": "parent", "targetId": "headline", "fromStep": "generate", "toStep": "generate", "params": O{"axis": "x", "dx": 20.}}, O{"id": "later", "type": "follow", "targetId": "headline", "sourceId": "parent", "fromStep": "next", "params": O{"axis": "y"}}}
	e, w := nativeEditorTest(t, doc, "en", 1450, 934)
	if !e.seekMoment(6200) {
		t.Fatal("seek")
	}
	e.choose([]string{"headline"})
	w.Frame()
	before := store.Digest(e.h.doc.Read().Doc)
	reason := e.drivenField("prop.x", e.selection)
	if !strings.Contains(reason, "alignX") || e.drivenField("prop.y", e.selection) != "" || e.stateAt().Elements["headline"]["x"] != 217. {
		t.Fatal(reason, e.stateAt().Elements["headline"], e.clock.controls, e.cv.Index, e.cv.Plan.FieldDrivers(e.cv.Index), e.cv.Plan.At(e.cv.Index).S.Camera["x-constraints"])
	}
	saveNativeUI(t, w, "driver-relation-en")
	drag := &editGesture{mode: "move", ids: e.selection}
	e.setWriteMode("timeFrom")
	if e.timeDragBlock(drag) != "timeOffsetSource" {
		t.Fatal("offset changed from current playhead")
	}
	e.setWriteMode("timeSource")
	if e.timeDragBlock(drag) != "" {
		t.Fatal("offset blocked")
	}
	draft := map[string]O{"headline": {"x": 263.}}
	e.sample(math.Inf(1), draft)
	if err := e.commitPatches(e.cv.Revision, draft); err != nil {
		t.Fatal(err)
	}
	stored := store.Find(e.h.doc.Read().Doc, "scenes", "s1")
	if store.Obj(store.Find(stored, "relations", "alignX")["params"])["dx"] != 66. || e.stateAt().Elements["headline"]["x"] != 263. || e.cv.Plan.Base.Elements["headline"]["x"] != 114. {
		t.Fatal("wrong offset", stored["relations"], e.stateAt().Elements["headline"])
	}
	if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal(err)
	}
	e.openTimeField("headline", "x")
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || !d.active() || d.kind != "relationEditor" || d.extra()["relation"] != "alignX" {
		t.Fatal("wrong relationship source", w.Texts())
	}
	d.dismiss()
	w.Frame()
	w.Advance(200 * time.Millisecond)
	w.Frame()
	if err := e.h.act("seek", "2"); err != nil {
		t.Fatal(err)
	}
	if e.drivenField("prop.x", []string{"headline"}) != "" || !strings.Contains(e.drivenField("prop.y", []string{"headline"}), "later") {
		t.Fatal("interval leaked", e.clock.controls)
	}
}

func TestDrivenQuickTools(t *testing.T) {
	d := timeDoc()
	sc := store.Find(d, "scenes", "s1")
	sc["bindings"] = []any{O{"targetId": "headline", "property": "style.fontSize", "expr": O{"literal": 41.}}, O{"targetId": "headline", "property": "style.color", "expr": O{"literal": "#427cef"}}}
	e, w := nativeEditorTest(t, d, "en", 1450, 858)
	if !e.seekMoment(6200) {
		t.Fatal("seek")
	}
	e.choose([]string{"headline"})
	w.Frame()
	bar := e.targetTools()
	if !bar.disable("fontSize") || !bar.disable("color") || !bar.disable("fontDown") || bar.disable("bold") || bar.disable("bg") {
		t.Fatal("quickbar guards")
	}
	rev := e.cv.Revision
	bar.changeSize("88")
	bar.setColor("color", "#abcdef")
	if e.cv.Revision != rev || store.Num(store.Obj(e.stateAt().Elements["headline"]["style"])["fontSize"], 0) != 41. {
		t.Fatal("binding overwritten")
	}
}

func TestDrivenCompiledRanges(t *testing.T) {
	p := &store.Plan{Base: store.State{Camera: O{"x-constraints": []any{
		O{"id": "fit", "first": 0, "last": 0, "type": "fit", "targetId": "camera"},
		O{"id": "vis", "first": 0, "last": 0, "type": "visible", "targetId": "title"},
		O{"id": "link", "first": 0, "last": 0, "type": "data", "targetId": "title", "params": O{"property": "style.color"}},
		O{"id": "wait", "first": 1, "last": 2, "type": "align", "targetId": "title"},
	}}}}
	drivers := p.FieldDrivers(0)
	if len(drivers[""]) != 1 || drivers[""][0].Relation != "fit" || len(drivers["title"]) != 2 || drivers["title"][1].Fields[0] != "style.color" {
		t.Fatal(drivers)
	}
}
