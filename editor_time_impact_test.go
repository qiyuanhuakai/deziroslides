package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestImpactReferences(t *testing.T) {
	doc := O{"slides": []any{O{"sceneId": "direct"}, O{"sceneId": "parent"}, O{"sceneId": "other"}, O{"sceneId": "root"}}, "scenes": []any{O{"id": "parent", "views": []any{O{"sceneId": "direct"}, O{"sceneId": "direct"}}}, O{"id": "root", "views": []any{O{"sceneId": "parent"}}}}}
	refs := sceneReferences(doc, "direct")
	if !slices.Equal(refs, []int{1, 2, 4}) || pageReferences(refs) != "1–2, 4" {
		t.Fatal(refs)
	}
}
func TestTimeImpactPreview(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			doc := timeDoc()
			recAt(store.List(doc["sections"]), 0)["slideIds"] = []any{"p1", "p2"}
			doc["slides"] = append(store.List(doc["slides"]), O{"id": "p2", "sceneId": "host"})
			doc["scenes"] = append(store.List(doc["scenes"]), O{"id": "host", "base": O{"elements": []any{}}, "steps": []any{O{"id": "compare", "ops": []any{}}}, "views": []any{O{"id": "v", "sceneId": "s1", "stages": O{"a": 0, "b": 1}}}, "stages": []any{O{"id": "a", "stepId": ""}, O{"id": "b", "stepId": "compare"}}})
			e, w := nativeEditorTest(t, doc, lang, 1430, 930)
			e.seekMoment(6200)
			e.choose([]string{"headline"})
			w.Frame()
			hash := store.Digest(e.h.doc.Read().Doc)
			e.openTimeField("headline", "content")
			w.Frame()
			w.Frame()
			d := e.dialog.Peek()
			if d == nil || !d.active() || d.fieldDraft == nil || d.kind != "timeImpact" || d.previewMS == nil || *d.previewMS != 6200 {
				t.Fatal("no immediate preview")
			}
			if !slices.Equal(e.scenePageList(), []int{1, 2}) {
				t.Fatal(e.scenePageList())
			}
			saveNativeUI(t, w, "impact-"+lang)
			tr := e.h.prefs.T
			box, ok := w.Find(tr("timeSourceValue"))
			if !ok {
				t.Fatal("missing value")
			}
			w.ClickAt(ui.Point{X: box.X + 33, Y: box.Y + box.H + 21})
			w.Key(ui.Ctrl, ui.KeyA)
			w.Type("Improved")
			w.Frame()
			w.Frame()
			request, err := d.fieldDraft()
			if err != nil || request.Value != "Improved" || request.Mode != "timeSource" {
				t.Fatal(request, err)
			}
			if err := w.Click(tr("draftPreview")); err != nil {
				t.Fatal(err)
			}
			until := time.Now().Add(6 * time.Second)
			for d.player.Peek() == nil && time.Now().Before(until) && d.err.Peek() == "" {
				w.Advance(10 * time.Millisecond)
				w.Frame()
				time.Sleep(time.Millisecond)
			}
			preview := d.player.Peek()
			if d.err.Peek() != "" || preview == nil || store.Digest(e.h.doc.Read().Doc) != hash || e.frame.ByID("headline").Text != "Complete" {
				t.Fatal("preview affected source", d.err.Peek())
			}
			if f := preview.plan.SourceAt(preview.index, 6200, "headline", "content"); f.OpID != "complete" || f.Next != 8900 {
				t.Fatal(f)
			}
			src := preview.plan.ObjectSources(preview.index, "headline")
			if v, ok := src.SourceValue(src.At(6200, "content"), "content"); !ok || v != "Improved" {
				t.Fatal("stale preview", v)
			}
			w.Frame()
			submitTestForm(t, w, d)
			if e.frame.ByID("headline").Text != "Improved" || e.clock.ms != 6200 {
				t.Fatal("wrong source", e.clock.ms, e.frame.ByID("headline").Text)
			}
			e.seekMoment(8900)
			if e.frame.ByID("headline").Text != "Last" {
				t.Fatal("lost next update")
			}
			if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != hash {
				t.Fatal(err)
			}
		})
	}
}
func TestTimeImpactRawEndpoints(t *testing.T) {
	e, _ := nativeEditorTest(t, timeDoc(), "en", 1250, 845)
	e.seekMoment(5550)
	e.choose([]string{"headline"})
	f := e.clockSource("headline", "style.fontSize")
	opts := e.fieldOptions("headline", "style.fontSize", f)
	if len(opts) != 2 || opts[0].value != 30. || opts[1].value != 44. || opts[0].mode != "timeOrigin" || opts[1].mode != "timeTarget" {
		t.Fatal("expected separate endpoints", opts)
	}
}

func TestTimeImpactScope(t *testing.T) {
	for _, scope := range []string{"step-only", "from-step"} {
		t.Run(scope, func(t *testing.T) {
			e, w := nativeEditorTest(t, timeDoc(), "en", 1430, 900)
			e.seekMoment(6200)
			e.choose([]string{"headline"})
			e.do("scope", scope)
			e.setWriteMode("timeFrom")
			w.Frame()
			hash := store.Digest(e.h.doc.Read().Doc)
			e.openTimeField("headline", "x")
			w.Frame()
			w.Frame()
			d := e.dialog.Peek()
			if d == nil || d.fieldDraft == nil {
				t.Fatal("missing override preview")
			}
			box, ok := w.Find(e.h.prefs.T("timeSourceValue"))
			if !ok {
				t.Fatal("missing value")
			}
			w.ClickAt(ui.Point{X: box.X + 26, Y: box.Y + box.H + 21})
			w.Key(ui.Ctrl, ui.KeyA)
			w.Type("301")
			w.Frame()
			request, err := d.fieldDraft()
			if err != nil || request.Value != 301. || request.Mode != "timeFrom" || request.Scope != scope {
				t.Fatal("scope", request, err)
			}
			p, err := request.Preview(e.h.doc.Read().Plan, "s1")
			if err != nil {
				t.Fatal(err)
			}
			before := p.SourceAt(1, 6199, "headline", "x")
			after := p.SourceAt(1, 6200, "headline", "x")
			if before.Kind != "base" || after.Scope != scope || store.Digest(e.h.doc.Read().Doc) != hash {
				t.Fatal("wrong interval", before, after)
			}
			submitTestForm(t, w, d)
			if e.clock.ms != 6200 || e.stateAt().Elements["headline"]["x"] != 301. {
				t.Fatal("commit mismatch")
			}
			e.seekMoment(6199)
			if e.stateAt().Elements["headline"]["x"] != 114. {
				t.Fatal("modified earlier frame")
			}
			e.do("seek", "2")
			e.seekMoment(0)
			if e.stateAt().Elements["headline"]["x"] != 301. {
				t.Fatal("unexpected jump at entry")
			}
			if scope == "step-only" {
				e.seekMoment(100)
				x := store.Num(e.stateAt().Elements["headline"]["x"], 0)
				if x <= 114 || x >= 301 {
					t.Fatal("missing restoration animation", x)
				}
				e.seekMoment(200)
			}
			want := 301.
			if scope == "step-only" {
				want = 114
			}
			if e.stateAt().Elements["headline"]["x"] != want {
				t.Fatal("did not honor scope", e.stateAt().Elements["headline"]["x"])
			}
			if err := e.h.act("undo", ""); err != nil || store.Digest(e.h.doc.Read().Doc) != hash {
				t.Fatal("not atomic", err)
			}
		})
	}
}

func TestTimeImpactRejectsStaleDraft(t *testing.T) {
	e, w := nativeEditorTest(t, timeDoc(), "en", 1430, 900)
	e.seekMoment(6200)
	e.choose([]string{"headline"})
	w.Frame()
	e.openTimeField("headline", "content")
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	box, ok := w.Find(e.h.prefs.T("timeSourceValue"))
	if !ok || d == nil {
		t.Fatal("no draft")
	}
	w.ClickAt(ui.Point{X: box.X + 20, Y: box.Y + box.H + 18})
	w.Key(ui.Ctrl, ui.KeyA)
	w.Type("Local")
	w.Frame()
	local, err := d.fieldDraft()
	if err != nil || local.Value != "Local" {
		t.Fatal("missing local draft", local, err)
	}
	external := local
	external.Value = "External"
	if _, err = e.h.changeScene(d.rev, d.scene, external.Apply); err != nil {
		t.Fatal(err)
	}
	stamp := e.h.doc.HistoryStamp()
	if err = d.apply(); err == nil || !d.active() || e.h.doc.HistoryStamp() != stamp {
		t.Fatal("stale draft was allowed", err)
	}
	if rev := e.h.doc.Read().Revision; rev == d.rev {
		t.Fatal("lost external change")
	}
	if v, err := d.fieldDraft(); err == nil && v.Value != "Local" {
		t.Fatal("overwrote local text", v)
	}
	d.timedPreview()
	if d.err.Peek() == "" || d.player.Peek() != nil {
		t.Fatal("preview silently rebased onto newer revision")
	}
}
