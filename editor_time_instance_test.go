package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"testing"
)

func timeInstances(create bool) O {
	txt := func(id string, y float64) O {
		return O{"id": id, "type": "text", "x": 90., "y": y, "w": 320., "h": 70., "content": id}
	}
	d := shapeDoc(txt("B", 200), txt("C", 320))
	sc := store.Find(d, "scenes", "s1")
	ops := []any{}
	if create {
		ops = append(ops, O{"op_id": "make", "action": "create", "at": 220., "element": txt("A", 90)})
	} else {
		base := store.Obj(sc["base"])
		base["elements"] = append(store.List(base["elements"]), txt("A", 90))
	}
	sc["steps"] = []any{O{"id": "change", "ops": ops, "minDurationMs": 1800.}, O{"id": "later", "ops": []any{}, "minDurationMs": 1000.}}
	sc["instances"] = []any{O{"id": "one", "componentId": "box", "slots": O{"caption": "A"}}, O{"id": "two", "componentId": "box", "slots": O{"caption": "B"}}}
	d["components"] = []any{O{"id": "box", "version": 1., "name": "Card", "slots": []any{"caption"}, "parameters": []any{O{"id": "size", "label": "Span", "type": "number", "min": 50., "max": 800., "default": 248., "bindings": []any{O{"slot": "caption", "property": "w"}}}}}}
	return d
}
func TestTimedInstanceCreated(t *testing.T) {
	d := timeInstances(true)
	e, _ := nativeEditorTest(t, d, "zh", 1475, 915)
	e.seekMoment(700)
	e.choose([]string{"A"})
	if e.stateAt().Elements["A"]["w"] != 248. {
		t.Fatal("fixture", e.stateAt().Elements["A"])
	}
	if err := e.h.act("prop.w", "435"); err != nil {
		t.Fatal(err)
	}
	if o := e.stateAt().Elements["A"]; o["w"] != 435. || e.stateAt().Elements["B"]["w"] != 248. || e.clock.ms != 700 {
		t.Fatal("lost timed instance width", o["w"], e.clock.ms)
	}
	s := store.Find(e.h.doc.Read().Doc, "scenes", "s1")
	if len(store.List(s["overrides"])) != 1 || store.Obj(recAt(store.List(store.Find(s, "steps", "change")["ops"]), 0)["element"])["w"] != 320. {
		t.Fatal("did not keep original")
	}
	e.seekMoment(105)
	if e.stateAt().Elements["A"] != nil {
		t.Fatal("early creation")
	}
}
func TestTimedInstanceScoped(t *testing.T) {
	d := timeInstances(false)
	store.Find(d, "scenes", "s1")["overrides"] = []any{O{"id": "width", "scope": "step-only", "stepId": "change", "targetId": "A", "property": "w", "value": 412.}}
	e, _ := nativeEditorTest(t, d, "zh", 1475, 915)
	e.seekMoment(657)
	e.choose([]string{"A"})
	if e.stateAt().Elements["A"]["w"] != 412. {
		t.Fatal(e.stateAt().Elements["A"])
	}
	if err := e.h.act("prop.w", "438"); err != nil {
		t.Fatal(err)
	}
	s := store.Find(e.h.doc.Read().Doc, "scenes", "s1")
	if store.Find(s, "overrides", "width")["value"] != 438. || e.stateAt().Elements["A"]["w"] != 438. || len(store.List(store.Find(s, "steps", "change")["ops"])) != 0 || e.clock.ms != 657 {
		t.Fatal("wrong target", s["overrides"])
	}
	if err := e.h.act("seek", "2"); err != nil {
		t.Fatal(err)
	}
	e.seekMoment(794)
	if e.stateAt().Elements["A"]["w"] != 248. {
		t.Fatal("leaked step override")
	}
}

func TestTimedInstanceForm(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			e, w := nativeEditorTest(t, timeInstances(false), lang, 1450, 930)
			e.seekMoment(600)
			e.choose([]string{"A"})
			w.Frame()
			start := store.Digest(e.h.doc.Read().Doc)
			open := func() {
				e.openTimeField("A", "w")
				w.Frame()
				w.Frame()
				if d := e.dialog.Peek(); d == nil || !d.active() || d.kind != "timeInstanceField" || d.previewMS == nil || *d.previewMS != 600 || d.draft == nil {
					t.Fatal("source form")
				}
			}
			open()
			tr := e.h.prefs.T
			saveNativeUI(t, w, "field-"+lang)
			edit := func(label, value string) {
				box, ok := w.Find(tr(label))
				if !ok {
					t.Fatal(label, w.Texts())
				}
				w.ClickAt(ui.Point{X: box.X + 26, Y: box.Y + box.H + 22})
				w.Key(ui.Ctrl, ui.KeyA)
				w.Type(value)
				w.Frame()
				w.Frame()
			}
			edit("timeSourceValue", "378")
			d := e.dialog.Peek()
			cmds, _, err := d.draft()
			if err != nil || len(cmds) != 1 || store.Digest(e.h.doc.Read().Doc) != start {
				t.Fatal("draft must be isolated", cmds, err)
			}
			candidate, err := store.PreviewBook(e.h.doc.Read().Plan, normalizeData[[]any](cmds))
			if err != nil {
				t.Fatal(err)
			}
			local, err := candidate.Local("", "s1")
			if err != nil || local.At(1).S.Elements["A"]["w"] != 378. || store.Digest(e.h.doc.Read().Doc) != start {
				t.Fatal("preview", err)
			}
			submitTestForm(t, w, d)
			if e.stateAt().Elements["A"]["w"] != 378. || e.stateAt().Elements["B"]["w"] != 248. || e.clock.ms != 600 {
				t.Fatal(e.stateAt().Elements["A"], e.clock.ms)
			}
			open()
			if err := w.Click(tr("timeLocalField")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if err := w.Click(tr("timeChangeParamDrop")); err != nil {
				t.Fatal(err, w.Texts())
			}
			w.Frame()
			w.Frame()
			edit("timeInstanceParam", "489")
			submitTestForm(t, w, e.dialog.Peek())
			doc := e.h.doc.Read().Doc
			sc := store.Find(doc, "scenes", "s1")
			if e.stateAt().Elements["A"]["w"] != 489. || e.stateAt().Elements["B"]["w"] != 248. || e.clock.ms != 600 || len(store.List(sc["overrides"])) != 0 || store.Obj(store.Find(sc, "instances", "one")["values"])["size"] != 489. {
				t.Fatal("parameter", e.stateAt().Elements["A"], sc["instances"], sc["overrides"])
			}
			for range 2 {
				if err := e.h.act("undo", ""); err != nil {
					t.Fatal(err)
				}
			}
			if store.Digest(e.h.doc.Read().Doc) != start {
				t.Fatal("undo")
			}
		})
	}
}

func TestTimedInstanceScopedForm(t *testing.T) {
	d := timeInstances(false)
	store.Find(d, "scenes", "s1")["overrides"] = []any{O{"id": "globalGap", "scope": "global", "targetId": "A", "property": "w", "value": 333.}, O{"id": "localGap", "scope": "step-only", "stepId": "change", "targetId": "A", "property": "w", "value": 411.}}
	e, w := nativeEditorTest(t, d, "zh", 1460, 920)
	e.seekMoment(612)
	e.choose([]string{"A"})
	w.Frame()
	e.openTimeField("A", "w")
	w.Frame()
	w.Frame()
	tr := e.h.prefs.T
	if err := w.Click(tr("timeLocalField")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if err := w.Click(tr("semInherited")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	submitTestForm(t, w, e.dialog.Peek())
	if e.stateAt().Elements["A"]["w"] != 333. || e.stateAt().Elements["B"]["w"] != 248. || e.clock.ms != 612 {
		t.Fatal(e.stateAt().Elements["A"], e.clock.ms)
	}
	sc := store.Find(e.h.doc.Read().Doc, "scenes", "s1")
	if store.Find(sc, "overrides", "globalGap") == nil || len(store.List(sc["overrides"])) != 1 {
		t.Fatal("removed wrong override", sc["overrides"])
	}
}

func TestTimedInstanceOccurrence(t *testing.T) {
	d := timeInstances(false)
	d["entities"] = []any{O{"id": "entity", "role": "subject", "name": "Label", "defaults": O{"style": O{"fontSize": 30.}}}}
	s := store.Find(d, "scenes", "s1")
	s["occurrences"] = []any{O{"id": "instanceC", "elementId": "C", "entityId": "entity", "overrides": O{"style": O{"fontSize": 45., "color": "#123456"}}}}
	e, w := nativeEditorTest(t, d, "en", 1420, 900)
	e.seekMoment(634)
	e.choose([]string{"C"})
	w.Frame()
	e.openTimeField("C", "style.fontSize")
	w.Frame()
	w.Frame()
	tr := e.h.prefs.T
	if err := w.Click(tr("timeLocalField")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if err := w.Click(tr("semInherited")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	submitTestForm(t, w, e.dialog.Peek())
	if o := store.Obj(e.stateAt().Elements["C"]["style"]); o["fontSize"] != 30. || o["color"] != "#123456" || e.clock.ms != 634 {
		t.Fatal(o)
	}
}
