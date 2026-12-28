package main

import (
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func timedGridSample() O {
	d := chartSample()
	next := store.Copy(store.Find(d, "datasets", "sheet"))
	next["id"] = "forecast"
	next["title"] = "Forecast"
	rows := store.List(next["rows"])
	rows[0], rows[1] = rows[1], rows[0]
	store.Obj(store.Obj(rows[1])["values"])["last"] = 72.
	d["datasets"] = append(store.List(d["datasets"]), next)
	sc := store.Find(d, "scenes", "s1")
	sc["steps"] = []any{O{"id": "animate", "minDurationMs": 3000., "ops": []any{
		O{"op_id": "data1", "action": "update", "targetId": "plot", "at": 320., "set": O{"datasetId": "forecast"}, "anim": O{"type": "morph", "duration": 0.}},
		O{"op_id": "data2", "action": "update", "targetId": "plot", "at": 2150., "set": O{"datasetId": "sheet"}, "anim": O{"type": "morph", "duration": 0.}},
	}}}
	return d
}

func TestChartTimedValue(t *testing.T) {
	e, w := nativeEditorTest(t, timedGridSample(), "en", 1430, 920)
	if !e.seekMoment(710) {
		t.Fatal("could not enter playhead", e.cv.Index, e.clock.ms)
	}
	stamp := store.Digest(e.h.doc.Read().Doc)
	e.choose([]string{"plot"})
	w.Frame()
	n := e.frame.ByID("plot")
	if n == nil {
		t.Fatal("missing chart")
	}
	if n.Dataset["id"] != "forecast" {
		t.Fatalf("missing dataset at playhead %v %v", n.Dataset["id"], e.stateAt().Elements["plot"]["x-datasetId"])
	}
	if owner := e.clockSource("plot", "datasetId"); !e.inTime() || owner.OpID != "data1" {
		t.Fatal("wrong source", e.cv.Index, e.inTime(), e.clock.ms, owner, e.stateAt().Elements["plot"]["x-datasetId"])
	}
	pos := gridAnchor{"a", "last"}
	r, c := store.GridIndex(n.Dataset, pos.row, pos.col)
	if r != 2 || store.GridValue(n.Dataset, r, c) != 72. {
		t.Fatal("wrong row", r, c, store.GridValue(n.Dataset, r, c))
	}
	if err := e.gridEdit(n, gridBatch{edits: []any{pos.set(n.Dataset, "75")}}); err != nil {
		t.Fatal(err, e.h.sceneID, e.cv.Index, e.clock.ms, e.clockSource("plot", "datasetId"))
	}
	w.Frame()
	n = e.frame.ByID("plot")
	if store.GridValue(n.Dataset, r, c) != "75" || e.clock.ms != 710 {
		t.Fatal("wrong phase", store.GridValue(n.Dataset, r, c), e.clock.ms)
	}
	if v := store.GridValue(n.Dataset, 1, c); v != 63. {
		t.Fatal("edited by row index instead of identity", v)
	}
	for _, at := range []int{319, 2150} {
		e.seekMoment(at)
		n = e.frame.ByID("plot")
		if n.Dataset["id"] != "sheet" || store.GridValue(n.Dataset, 1, c) != 52. {
			t.Fatal("edited another assignment", at)
		}
	}
	e.seekMoment(710)
	e.do("undo", "")
	if store.Digest(e.h.doc.Read().Doc) != stamp {
		t.Fatal("not one undo")
	}
}

func TestChartTimedLocalCopy(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			doc := timedGridSample()
			e, w := nativeEditorTest(t, doc, lang, 1360, 910)
			e.seekMoment(2400)
			e.choose([]string{"plot"})
			w.Frame()
			stamp := store.Digest(e.h.doc.Read().Doc)
			n := e.frame.ByID("plot")
			pos := gridAnchor{"a", "last"}
			if err := e.gridEdit(n, gridBatch{edits: []any{pos.set(n.Dataset, "83")}}); err != errDataDialog {
				t.Fatal("must choose assignment", err)
			}
			w.Frame()
			w.Frame()
			d := e.dialog.Peek()
			if d == nil || !d.active() || d.kind != "gridReview" {
				t.Fatal("no choice")
			}
			saveNativeUI(t, w, "assignment-"+lang)
			submitTestForm(t, w, d)
			n = e.frame.ByID("plot")
			if n.Dataset["id"] == "sheet" || n.Dataset["id"] == "forecast" || store.GridValue(n.Dataset, 1, 1) != "83" || e.clock.ms != 2400 {
				t.Fatal("not a copy attached to the current operation", n.Dataset["id"], store.GridValue(n.Dataset, 1, 1), e.clock.ms)
			}
			e.seekMoment(270)
			n = e.frame.ByID("plot")
			if n.Dataset["id"] != "sheet" || store.GridValue(n.Dataset, 1, 1) != 52. {
				t.Fatal("first binding changed")
			}
			e.seekMoment(710)
			n = e.frame.ByID("plot")
			if n.Dataset["id"] != "forecast" || store.GridValue(n.Dataset, 2, 1) != 72. {
				t.Fatal("second binding changed")
			}
			e.do("undo", "")
			if store.Digest(e.h.doc.Read().Doc) != stamp {
				t.Fatal("left a duplicate dataset")
			}
		})
	}
}

func TestChartTimedLabelAndValue(t *testing.T) {
	doc := timedGridSample()
	sc := store.Find(doc, "scenes", "s1")
	step := store.Find(sc, "steps", "animate")
	key := "last"
	base := store.Obj(store.Definition(sc, "plot")["data"])
	cfg := store.With(base, O{"labelOverrides": O{key: "temporary"}, "title": "Forecast values"})
	store.Obj(store.Obj(store.List(step["ops"])[0])["set"])["data"] = cfg
	e, w := nativeEditorTest(t, doc, "zh", 1430, 900)
	e.seekMoment(710)
	e.choose([]string{"plot"})
	w.Frame()
	stamp := store.Digest(e.h.doc.Read().Doc)
	n := e.frame.ByID("plot")
	if n.Data["title"] != "Forecast values" || store.Obj(n.Data["labelOverrides"])[key] != "temporary" {
		t.Fatal(n.Data)
	}
	pos := gridAnchor{"a", "last"}
	updated := store.Copy(n.Data)
	delete(updated, "labelOverrides")
	if err := e.gridEdit(n, gridBatch{edits: []any{pos.set(n.Dataset, "79")}, patch: updated}); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	n = e.frame.ByID("plot")
	if store.GridValue(n.Dataset, 2, 1) != "79" || n.Data["labelOverrides"] != nil {
		t.Fatal(n.Data)
	}
	e.seekMoment(310)
	if e.frame.ByID("plot").Data["title"] != "Station scores" {
		t.Fatal("overwrote base")
	}
	e.do("undo", "")
	if store.Digest(e.h.doc.Read().Doc) != stamp {
		t.Fatal("expected one undo")
	}
}

func TestChartTimedPanelFollowsRow(t *testing.T) {
	e, w := nativeEditorTest(t, timedGridSample(), "zh", 1450, 956)
	e.seekMoment(230)
	e.choose([]string{"plot"})
	w.Frame()
	e.showData(e.frame.ByID("plot"), gridAnchor{"a", "last"})
	w.Frame()
	d := e.sheet.Peek()
	if d == nil || d.r != 1 || d.input.Peek() != "52" {
		t.Fatal("initial data")
	}
	stamp := e.h.doc.HistoryStamp()
	e.seekMoment(710)
	w.Frame()
	if e.sheet.Peek() != d || d.r != 2 || d.input.Peek() != "72" || d.dataset != "forecast" {
		t.Fatal("stale data dock", d.r, d.input.Peek(), d.dataset)
	}
	d.input.Set("not-a-number")
	if e.seekMoment(2200) || e.clock.ms != 710 || d.input.Peek() != "not-a-number" || !d.bad.Peek() {
		t.Fatal("invalid draft changed time")
	}
	d.input.Set("72")
	e.seekMoment(2200)
	w.Frame()
	if e.sheet.Peek() != d || d.r != 1 || d.input.Peek() != "52" || d.dataset != "sheet" || e.h.doc.HistoryStamp() != stamp {
		t.Fatal("return to first source")
	}
}

func TestChartTimedMissingCell(t *testing.T) {
	doc := timedGridSample()
	after := store.Find(doc, "datasets", "forecast")
	store.Obj(store.List(after["rows"])[1])["id"] = "d"
	e, w := nativeEditorTest(t, doc, "zh", 1430, 915)
	e.seekMoment(175)
	e.choose([]string{"plot"})
	w.Frame()
	e.showData(e.frame.ByID("plot"), gridAnchor{"a", "last"})
	w.Frame()
	if e.sheet.Peek() == nil {
		t.Fatal("sheet was not opened")
	}
	stamp := e.h.doc.HistoryStamp()
	if !e.seekMoment(710) || e.sheet.Peek() != nil || e.h.doc.HistoryStamp() != stamp || e.hint.Peek() != e.h.prefs.T("gridMissingKey") {
		t.Fatal("silently selected a different record", e.hint.Peek())
	}
}
