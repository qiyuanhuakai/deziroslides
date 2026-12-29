package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestComponentParameterPanel(t *testing.T) {
	d, err := store.NewExample("waves", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	e, w := nativeEditorTest(t, d, "zh", 1450, 900)
	e.choose(nil)
	if !e.selectComponent("ribbon04", false) {
		t.Fatal("no component")
	}
	w.Frame()
	if len(e.selection) != 12 || !w.HasText(e.h.prefs.T("componentInside")) {
		t.Fatal(e.selection, w.Texts())
	}
	saveNativeUI(t, w, "parameters")
	e.plane.Focus()
	w.Key(0, ui.KeyEnter)
	w.Frame()
	if e.componentScope.Peek() != "model" || len(e.selection) != 1 || e.selection[0] != "ribbon04" {
		t.Fatal(e.selection, e.componentScope.Peek())
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if len(e.selection) != 12 || e.componentScope.Peek() != "" {
		t.Fatal("return", e.selection)
	}
	original := store.Digest(e.h.doc.Read().Doc)
	target := e.targetTools()
	width := store.Find(target.definition, "parameters", "width")
	if err = target.changeParameter(width, 3., false, true); err != nil {
		t.Fatal(err)
	}
	if n := e.liveFrame().ByID("ribbon02"); n == nil || store.Num(n.Style["borderWidth"], 0) != 3 || store.Digest(e.h.doc.Read().Doc) != original {
		t.Fatal("draft", n != nil)
	}
	target.endPreview()
	if err = target.changeParameter(width, 3., false, false); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	target = e.targetTools()
	if target == nil || target.instance == nil {
		t.Fatal("lost target", e.selection)
	}
	rate := store.Find(target.definition, "parameters", "rate")
	if err = target.changeParameter(rate, 2., false, false); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	target = e.targetTools()
	if err = target.changeParameter(width, nil, true, false); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	fields := store.Obj(store.ComponentParameters(e.h.doc.Read().Doc, "scene", "model")[0])
	if p := store.Find(fields, "parameters", "width"); p["overridden"] != false || p["value"] != 1.5 {
		t.Fatal(p)
	}
	if p := store.Find(fields, "parameters", "rate"); p["overridden"] != true || p["value"] != 2. || len(store.List(p["sources"])) != 12 {
		t.Fatal(p)
	}
	e.do("undo", "")
	w.Frame()
	if n := e.frame.ByID("ribbon03"); store.Num(n.Style["borderWidth"], 0) != 3 {
		t.Fatal("reset undo", n.Style)
	}
}

func TestComponentMotionFields(t *testing.T) {
	doc, err := store.NewExample("waves", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	sc := store.Find(doc, "scenes", "scene")
	delete(sc, "instances")
	delete(doc, "components")
	e, w := nativeEditorTest(t, doc, "en", 1400, 890)
	e.choose([]string{"ribbon03"})
	d := e.newDialog("paramBuild", 660)
	step := store.Find(sc, "steps", "flow")
	a := store.Find(step, "motion", "emit_ribbon03")
	fields := d.motionChoices(step, a, "ribbon03", "Emitter")
	var rate *paramChoice
	for _, v := range fields {
		if v.item["id"] == "motion_emit_ribbon03_rate" {
			rate = v
		}
		if v.item["id"] == "motion_emit_ribbon03_speed" && v.live != nil {
			t.Fatal("playback clock exposed")
		}
	}
	if rate == nil || rate.live == nil || rate.live.Peek() || rate.on.Peek() || rate.item["default"] != 1.4 {
		t.Fatal("not a real opt-in")
	}
	d.build = func() { d.transaction(d.componentBuild()) }
	d.show()
	w.Frame()
	w.Frame()
	if d.draft == nil {
		t.Fatal("missing draft")
	}
	commands, _, err := d.draft()
	if err != nil || len(commands) != 2 {
		t.Fatal("build", err)
	}
	def := store.Obj(store.Obj(commands[0])["record"])
	param := store.With(rate.item, O{"label": rate.name.Peek(), "min": -4., "max": 4., "presenter": true})
	def["parameters"] = []any{param}
	if err := d.commands(commands, nil); err != nil {
		t.Fatal("apply", err)
	}
	d.dismiss()
	w.Frame()
	raw := store.ComponentParameters(e.h.doc.Read().Doc, "scene", "")
	if len(raw) != 1 {
		t.Fatal(raw)
	}
	spec := store.Obj(store.List(store.Obj(raw[0])["parameters"])[0])
	if spec["presenter"] != true || store.Obj(store.List(spec["sources"])[0])["actionId"] != "emit_ribbon03" {
		t.Fatal(spec)
	}
}
