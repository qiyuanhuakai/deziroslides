package app

import (
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestGeneratorDialogPreviewAndCommit(t *testing.T) {
	for _, existing := range []bool{false, true} {
		doc := store.NewPresentation()
		if existing {
			var err error
			if doc, err = store.NewExample("gridRule", "zh", ""); err != nil {
				t.Fatal(err)
			}
		}
		e, w := nativeEditorTest(t, doc, "zh", 1450, 910)
		before := store.Digest(e.h.doc.Read().Doc)
		e.tool("ruleEditor")
		w.Frame()
		w.Frame()
		d := e.dialog.Peek()
		if d == nil || d.draft == nil {
			t.Fatal("rule dialog missing")
		}
		d.showDraft()
		waitForm(t, w, d)
		if store.Digest(e.h.doc.Read().Doc) != before {
			t.Fatal("preview mutated source")
		}
		if existing {
			saveNativeUI(t, w, "rule-editor")
			d.dismiss()
			continue
		}
		d.submit()
		w.Frame()
		w.Frame()
		if d.err.Peek() != "" || len(store.GeneratorSummaries(e.h.doc.Read().Doc)) != 1 {
			t.Fatal(d.err.Peek())
		}
		e.do("undo", "")
		if store.Digest(e.h.doc.Read().Doc) != before {
			t.Fatal("not a single undo")
		}
	}
}
