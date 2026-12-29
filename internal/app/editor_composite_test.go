package app

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"testing"
)

func TestCompositeEditor(t *testing.T) {
	for _, existing := range []bool{false, true} {
		doc, err := store.NewExample("layers", "zh", "")
		if err != nil {
			t.Fatal(err)
		}
		e, w := nativeEditorTest(t, doc, "zh", 1450, 910)
		before := store.Digest(e.h.doc.Read().Doc)
		if existing {
			e.choose([]string{"wave"})
		} else {
			e.choose([]string{"body0", "body1"})
		}
		w.Frame()
		e.tool("compositeEditor")
		w.Frame()
		w.Frame()
		d := e.dialog.Peek()
		if d == nil || d.draft == nil {
			t.Fatal("missing layer inspector")
		}
		read := func() O {
			t.Helper()
			cmds, _, err := d.draft()
			if err != nil || len(cmds) != 1 {
				t.Fatal(cmds, err)
			}
			return store.Obj(store.Obj(cmds[0])["record"])
		}
		rec := read()
		if existing {
			if recID(rec) != "neon" || len(store.List(rec["targets"])) != 3 {
				t.Fatal(rec)
			}
			if err = w.Click(d.T("moveDownOne") + "  ·  01    " + d.T("comp.glow")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
			if recAt(store.List(read()["effects"]), 0)["kind"] != "mask" {
				t.Fatal("could not reorder", read())
			}
			if err = w.Click(d.T("moveUpOne") + "  ·  02    " + d.T("comp.glow")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
			if recAt(store.List(read()["effects"]), 0)["kind"] != "glow" {
				t.Fatal("could not restore order")
			}
		} else if len(store.List(rec["targets"])) != 2 || len(store.List(rec["effects"])) != 1 {
			t.Fatal("initial selection", rec)
		}
		d.showDraft()
		waitForm(t, w, d)
		if store.Digest(e.h.doc.Read().Doc) != before {
			t.Fatal("preview mutated source")
		}
		if existing {
			saveNativeUI(t, w, "layers-editor")
			d.dismiss()
			continue
		}
		d.submit()
		w.Frame()
		w.Frame()
		if d.err.Peek() != "" || len(store.List(e.h.doc.Read().Book.Get("scenes", e.h.sceneID)["composites"])) != 4 {
			t.Fatal("commit", d.err.Peek())
		}
		e.do("undo", "")
		if store.Digest(e.h.doc.Read().Doc) != before {
			t.Fatal("not a single undo")
		}
	}
}
