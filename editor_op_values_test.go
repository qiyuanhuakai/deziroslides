package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestOpValuesAtTie(t *testing.T) {
	for _, locale := range []string{"zh", "en"} {
		doc := timeDoc()
		s := recAt(store.List(store.Find(doc, "scenes", "s1")["steps"]), 0)
		s["ops"] = append(store.List(s["ops"]),
			O{"op_id": "later", "action": "update", "targetId": "headline", "at": 2100., "set": O{"content": "Second"}, "anim": O{"type": "morph", "duration": 0.}},
			O{"op_id": "closing", "action": "update", "targetId": "headline", "at": 1600., "set": O{"y": 209.}, "anim": O{"type": "morph", "duration": 500.}},
		)
		e, w := nativeEditorTest(t, doc, locale, 1470, 934)
		if !e.seekMoment(2100) {
			t.Fatal("seek")
		}
		w.Frame()
		opts := e.clockChoices(2100)
		if len(opts) != 3 || opts[0].ID != "timeOp/oclosing" || opts[1].ID != "timeOp/otype" || opts[2].ID != "timeOp/olater" || e.frame.ByID("headline").Text != "Second" {
			t.Fatal(opts, e.frame.ByID("headline").Text)
		}
		h := e.h
		original := store.Digest(h.doc.Read().Doc)
		e.timeCommand(opts[1].ID)
		w.Frame()
		w.Advance(240 * time.Millisecond)
		w.Frame()
		d := e.dialog.Peek()
		if d == nil || !d.active() || d.kind != "seqValues" || !strings.Contains(strings.Join(w.Texts(), " "), fmt.Sprintf(d.T("seqSuperseded"), "later")) {
			t.Fatal("missing source and override", w.Texts())
		}
		saveNativeUI(t, w, "op-values-"+locale)
		b, ok := w.Find(d.T("seqTextValue"))
		if !ok {
			t.Fatal(w.Texts())
		}
		w.ClickAt(ui.Point{X: b.X + 16, Y: b.Y + 49})
		w.Key(ui.Ctrl, ui.KeyA)
		w.Type("Earlier")
		w.Frame()
		draft, _, err := d.draft()
		if err != nil || len(draft) != 1 || store.Obj(store.Obj(draft[0])["patch"])["content"] != "Earlier" {
			t.Fatal(draft, err, w.Texts())
		}
		d.showDraft()
		waitForm(t, w, d)
		if d.player.Peek() == nil || d.player.Peek().plan.At(1).Tracks[1].Patch["content"] != "Earlier" || store.Digest(h.doc.Read().Doc) != original {
			t.Fatal("preview changed document or wrong target")
		}
		submitTestForm(t, w, d)
		if e.clock.ms != 2100 || e.frame.ByID("headline").Text != "Second" || e.cv.Plan.At(1).Tracks[1].Patch["content"] != "Earlier" {
			t.Fatal("did not preserve later value or playhead", e.clock.ms, e.frame.ByID("headline").Text, e.cv.Plan.At(1).Tracks[1])
		}
		if err := h.act("undo", ""); err != nil || store.Digest(h.doc.Read().Doc) != original || e.clock.ms != 2100 {
			t.Fatal("undo", err)
		}
	}
}
