package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestEditReferenceLabelOnCanvas(t *testing.T) {
	doc := shapeDoc(
		O{"id": "math", "type": "equation", "source": "a+b", "x": 50, "y": 40, "w": 195, "h": 91},
		O{"id": "link", "type": "reference", "referenceKey": O{"elementId": "math", "sceneId": "s1"}, "data": O{"prefix": "式 "}, "x": 90, "y": 200, "w": 365, "h": 45},
		O{"id": "cite", "type": "citation", "citationIds": []any{"ref"}, "x": 90, "y": 280, "w": 300, "h": 70})
	doc["references"] = []any{O{"id": "ref", "title": "Sample reference"}}
	e, w := nativeEditorTest(t, doc, "zh", 1280, 840)
	for _, key := range []string{"link", "cite"} {
		e.choose([]string{key})
		w.Frame()
		before := e.stateAt().Elements[key]["content"]
		e.plane.Focus()
		w.Key(0, ui.KeyF2)
		w.Frame()
		if e.text == nil {
			t.Fatal("no inline editor", key)
		}
		w.Key(ui.Ctrl, ui.KeyA)
		w.Type("见附录")
		w.Key(ui.Ctrl, ui.KeyEnter)
		w.Frame()
		now := e.stateAt().Elements[key]
		if !strings.Contains(store.Str(now["content"]), "见附录") || now["x-referenceKey"] == nil && now["x-citationIds"] == nil {
			t.Fatal("lost link or custom display", now)
		}
		e.targetTools().runTool("labelAuto")
		w.Frame()
		if e.stateAt().Elements[key]["content"] != before {
			t.Fatal("reset did not restore numbering", e.stateAt().Elements[key])
		}
	}
}

func TestBoundObjectTools(t *testing.T) {
	doc := shapeDoc(
		O{"id": "A", "type": "text", "x": 60, "y": 80, "w": 320, "h": 86, "content": "Base"},
		O{"id": "B", "type": "text", "x": 60, "y": 200, "w": 300, "h": 120, "content": "Secondary"})
	sc := store.Find(doc, "scenes", "s1")
	doc["components"] = []any{O{"id": "item", "name": "Note", "version": 1, "slots": []any{"body", "description"}, "parameters": []any{O{"id": "span", "label": "Width", "type": "number", "min": 60, "max": 960, "default": 268, "bindings": []any{O{"slot": "body", "property": "w"}}}}}}
	sc["instances"] = []any{O{"id": "inst", "componentId": "item", "slots": O{"body": "A", "description": "B"}}}
	sc["overrides"] = []any{O{"id": "local", "scope": "global", "targetId": "A", "property": "w", "value": 513}}
	sc["events"] = []any{O{"id": "ev", "on": O{"type": "activate", "elementId": "B"}, "actions": []any{O{"type": "home"}}}}
	e, w := nativeEditorTest(t, doc, "en", 1380, 820)
	e.choose([]string{"A"})
	w.Frame()
	t1 := e.targetTools()
	if t1.instance == nil || len(t1.instanceMenu("instanceFields")) != 1 || len(t1.instanceMenu("instanceParams")) != 1 {
		t.Fatal("no local binding")
	}
	if !strings.Contains(t1.label, "Base") || !strings.HasPrefix(t1.labelTip(), "Note › ") {
		t.Fatal("component label hid its selected member", t1.label, t1.labelTip())
	}
	t1.runTool("instanceParams=span")
	w.Frame()
	w.Advance(200 * time.Millisecond)
	w.Frame()
	if !w.HasText(t1.T("instanceUseParam")) {
		t.Fatal("does not explain local override", w.Texts())
	}
	e.dialog.Peek().dismiss()
	w.Frame()
	w.Advance(200 * time.Millisecond)
	w.Frame()
	e.targetTools().runTool("instanceFields=local")
	w.Frame()
	w.Advance(200 * time.Millisecond)
	w.Frame()
	submitTestForm(t, w, e.dialog.Peek())
	if got := store.Num(e.stateAt().Elements["A"]["w"], 0); got != 268 {
		t.Fatal("reset", got)
	}
	e.targetTools().runTool("instanceItems=")
	w.Frame()
	t2 := e.targetTools()
	if t2.kind != "instance" || len(e.selection) != 2 {
		t.Fatal("return to instance", e.selection, t2.kind)
	}
	t2.runTool("instanceItems=B")
	w.Frame()
	if !slices.Equal(e.selection, []string{"B"}) || e.dialogOpen.Peek() {
		t.Fatal("slot selection ran event")
	}
	t3 := e.targetTools()
	keys, _ := t3.layout()
	if !slices.Contains(keys, "tryControl") || !slices.Contains(keys, "instanceItems") {
		t.Fatal(keys)
	}
	rev := e.cv.Revision
	t3.runTool("tryControl")
	w.Frame()
	if !e.dialogOpen.Peek() || e.dialog.Peek().kind != "simulateEvents" || e.cv.Revision != rev || e.h.show != nil {
		t.Fatal("unsafe try")
	}
}
