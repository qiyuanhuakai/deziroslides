package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func entryDoc() O {
	doc := store.NewPresentation()
	sc := store.Find(doc, "scenes", "s1")
	base := store.Obj(sc["base"])
	for i, id := range []string{"title", "detail", "keep"} {
		base["elements"] = append(store.List(base["elements"]), O{"type": "text", "id": id, "x": 94., "y": 92. + float64(i)*170, "w": 880., "h": 140., "style": O{"fontSize": 52., "color": "#1d3a68"}, "content": []string{"How light moves", "Measure the wave", "01"}[i]})
	}
	cue := func(id, kind string, ids ...any) O {
		return O{"id": id, "autoMotion": true, "ops": []any{}, "enter": id == "arrive", "motion": []any{O{"version": 1., "id": "fx" + id, "kind": kind, "targets": ids, "durationMs": 600., "staggerMs": 120.}}}
	}
	sc["steps"] = []any{cue("arrive", "fade", "title", "detail"), cue("exit", "fadeOut", "title"), cue("again", "float", "title")}
	return doc
}

func TestEntryLayerAndPreview(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		e, w := nativeEditorTest(t, entryDoc(), lang, 1390, 860)
		h := e.h
		w.Frame()
		w.Frame()
		tr := h.prefs.T
		click := func(text string) {
			t.Helper()
			if err := w.Click(text); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
		}
		stamp, rev, digest := h.doc.HistoryStamp(), e.cv.Revision, store.Digest(h.doc.Read().Doc)
		check := func(plan *store.Plan, shown bool) {
			t.Helper()
			ev, err := stage.NewEvaluator(plan)
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				i             int
				ms            float64
				title, detail bool
			}{{0, 0, shown, false}, {1, 0, shown, false}, {1, 600, true, true}, {2, 600, false, true}, {3, 600, true, true}, {0, 0, shown, false}} {
				f, err := ev.Sample(tc.i, tc.ms, nil)
				if err != nil {
					t.Fatal(err)
				}
				seen := map[string]bool{}
				for _, n := range f.Nodes {
					seen[n.ID] = n.Alpha > .9
				}
				if seen["title"] != tc.title || seen["detail"] != tc.detail || !seen["keep"] {
					t.Fatal(tc, seen)
				}
			}
		}
		if choices := pageEntrances(e.cv.Plan); len(choices) != 2 || choices[0].object != "title" || choices[1].object != "detail" {
			t.Fatal(choices)
		}
		check(e.cv.Plan, false)
		click(tr("layers"))
		click(tr("entryView"))
		d := e.dialog.Peek()
		if d == nil || !d.active() || d.entry == nil {
			t.Fatal("entry preview not opened")
		}
		click(tr("entryVisible"))
		check(d.player.Peek().plan, true)
		saveNativeUI(t, w, "entry-"+lang)
		click(tr("entryStep"))
		if d.entry.step != 1 || d.entry.ms != 240 {
			t.Fatal(d.entry.step, d.entry.ms)
		}
		click(tr("entryView"))
		if d.entry.step != 0 || e.inTime() || e.cv.Revision != rev {
			t.Fatal("preview changed edit state")
		}
		click(tr("cancel"))
		check(e.cv.Plan, false)
		if stamp != h.doc.HistoryStamp() || digest != store.Digest(h.doc.Read().Doc) {
			t.Fatal("cancel changed the document")
		}
		e.timeCommand("entryView")
		w.Frame()
		w.Frame()
		click(tr("entryVisible"))
		click(tr("apply"))
		if d = e.dialog.Peek(); d != nil && d.active() {
			t.Fatal(d.err.Peek())
		}
		check(e.cv.Plan, true)
		if !e.entryTargets()["title"] || e.entryTargets()["detail"] {
			t.Fatal(e.entryTargets())
		}
		if err := h.act("undo", ""); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		check(e.cv.Plan, false)
		if digest != store.Digest(h.doc.Read().Doc) {
			t.Fatal("undo did not restore original action")
		}
		if err := h.act("redo", ""); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		w.Frame()
		check(e.cv.Plan, true)
		path := filepath.Join(t.TempDir(), "entry.dzs")
		if err := h.doc.SaveProject(t.Context(), path, store.SaveOptions{}); err != nil {
			t.Fatal(err)
		}
		project, err := store.OpenProject(path, true)
		if err != nil {
			t.Fatal(err)
		}
		check(project.Book.Scenes["s1"], true)
		e.inspectEntry("detail")
		w.Frame()
		w.Frame()
		click(tr("entryLocate"))
		if !e.inTime() || e.cv.Index != 1 || e.clock.ms != 360 || !h.shell.MotionOpen() || !slices.Contains(e.selection, "detail") {
			t.Fatal("not focused", e.cv.Index, e.clock.ms, e.selection, h.shell.MotionOpen())
		}
	}
}

func TestEntryGroupCommandAndConflict(t *testing.T) {
	e, w := nativeEditorTest(t, entryDoc(), "en", 1200, 800)
	e.inspectEntry("title")
	w.Frame()
	a := e.dialog.Peek().entry
	a.set(1, true)
	a.set(0, true)
	preview, cmd := a.prepare()
	if len(cmd) != 1 || len(store.List(preview.Steps[0].Motion[0].Spec[store.EntryVisible])) != 2 || e.cv.Plan.Steps[0].Motion[0].Spec[store.EntryVisible] != nil {
		t.Fatal("not a single detached patch", cmd)
	}
	if err := a.commit(); err != nil {
		t.Fatal(err)
	}
	if err := a.commit(); err == nil {
		t.Fatal("accepted a stale preview")
	}
	a.d.dismiss()
	w.Frame()
	e.inspectEntry("title")
	w.Frame()
	a = e.dialog.Peek().entry
	a.set(0, false)
	a.set(1, false)
	if err := a.commit(); err != nil {
		t.Fatal(err)
	}
	if store.Has(e.cv.Plan.Steps[0].Motion[0].Spec, store.EntryVisible) {
		t.Fatal("reset did not remove entry override")
	}
}
