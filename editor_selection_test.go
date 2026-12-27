package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestWorkspaceMixedSelection(t *testing.T) {
	d := store.NewPresentation()
	sc := store.Find(d, "scenes", "s1")
	store.Obj(sc["base"])["elements"] = []any{
		O{"id": "left", "type": "shape", "x": 40., "y": 74., "w": 120., "h": 100., "shape": "rect", "text": "One", "style": O{"bg": "#1166AA", "fontFamily": "Arial", "fontWeight": 700., "fontSize": 16.}},
		O{"id": "right", "type": "shape", "x": 340., "y": 74., "w": 155., "h": 100., "shape": "pill", "text": "Two", "opacity": 0.5, "style": O{"bg": "#229988", "fontFamily": "Cambria", "fontSize": 22.}},
	}
	e, w := nativeEditorTest(t, d, "en", 1450, 1050)
	ids := []string{"left", "right"}
	e.choose(ids)
	w.Frame()
	w.Frame()
	p := e.h.prefs
	label := func(key string) string { return p.T(key) + " · " + p.T("mixed") }
	for _, key := range []string{"x", "w", "bg", "bold", "fontSize", "opacity"} {
		if _, ok := w.Find(label(key)); !ok {
			t.Fatal("missing mixed field", key, w.Texts())
		}
	}
	for _, key := range []string{"y", "h", "border", "color", "visible", "lockedLayout"} {
		if _, ok := w.Find(label(key)); ok {
			t.Fatal("false mixed field", key)
		}
	}
	saveNativeUI(t, w, "workspace-mixed")
	before := store.Digest(e.h.doc.Read().Doc)
	// The value is intentionally blank. Traversing a field must not apply
	// another object's first value to the entire selection.
	if err := w.Click(label("x")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if err := w.Click(label("w")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("focus wrote a value")
	}
	w.Type("230")
	w.Key(0, ui.KeyEnter)
	w.Frame()
	w.Frame()
	for i, id := range ids {
		obj := e.stateAt().Elements[id]
		if obj["w"] != 230. || obj["x"] != []float64{40., 340.}[i] || obj["h"] != 100. {
			t.Fatal(id, obj, w.Texts())
		}
	}
	if _, ok := w.Find(label("w")); ok || !slices.Equal(e.selection, ids) {
		t.Fatal("stale mixed state or lost selection", e.selection)
	}
	if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("expected a single undo", err)
	}
}

func TestWorkspaceMixedMedia(t *testing.T) {
	e, w := nativeEditorTest(t, gestureFixture(t), "zh", 1390, 880)
	p := e.h.prefs
	e.choose([]string{"A", "B"})
	w.Frame()
	w.Frame()
	before := store.Digest(e.h.doc.Read().Doc)
	for _, key := range []string{"fontFamily", "fontSize", "editImage", "editContent"} {
		if w.HasText(p.T(key)) {
			t.Fatal("non-shared property", key, w.Texts())
		}
	}
	expected := map[string]string{}
	for _, id := range []string{"A", "B"} {
		o := store.Copy(e.stateAt().Elements[id])
		o["h"] = 145.
		expected[id] = store.Digest(o)
	}
	if err := w.Click(p.T("h") + " · " + p.T("mixed")); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Type("145")
	w.Key(0, ui.KeyEnter)
	w.Frame()
	w.Frame()
	st := e.stateAt()
	for id, want := range expected {
		if store.Digest(st.Elements[id]) != want {
			t.Fatal("unexpected resize result", id, st.Elements[id])
		}
	}
	if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("batch resize undo", err)
	}
}
