package app

import (
	"github.com/egoist/mygo/ui"
	"math"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func TestInheritFrameAcrossObjects(t *testing.T) {
	e, w := nativeEditorTest(t, shapeDoc(
		O{"type": "shape", "shape": "ellipse", "id": "dot", "x": 80., "y": 90., "w": 100., "h": 100.},
		O{"type": "shape", "shape": "rect", "id": "box", "x": 640., "y": 90., "w": 100., "h": 100.}), "zh", 1510, 890)
	e.choose([]string{"dot"})
	s := e.seq
	before := store.Digest(e.h.doc.Read().Doc)
	e.do("inheritPose", "")
	w.Frame()
	if !s.isNextPose() || !s.active() {
		t.Fatal("no pose", s.notice.Peek(), e.problem)
	}
	s.pose.next.duration.Set("1200")
	apply := func(k, v string) {
		t.Helper()
		if err := e.h.act(k, v); err != nil {
			t.Fatal(err)
		}
	}
	apply("prop.x", "640")
	apply("prop.scale", "1.5")
	e.choose([]string{"box"})
	apply("prop.x", "80")
	w.Frame()
	if s.pose == nil || len(s.pose.finish) != 2 || before != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("leaked draft", s.pose, s.notice.Peek())
	}
	saveNativeUI(t, w, "pose-draft")
	s.previewNextPose()
	if s.pose.next.preview == nil {
		t.Fatal(s.notice.Peek())
	}
	s.commitNextPose()
	w.Frame()
	if s.pose != nil || len(s.cv.Plan.Steps) != 1 || len(s.lanes) != 3 || s.duration != 1200 {
		t.Fatal("bad transition", s.pose, s.lanes, s.duration, s.notice.Peek())
	}
	start, err := e.eval.Sample(1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	mid, err := e.eval.Sample(1, 600, nil)
	if err != nil {
		t.Fatal(err)
	}
	end, err := e.eval.Sample(1, 1200, nil)
	if err != nil {
		t.Fatal(err)
	}
	if start.ByID("dot").Box[0] != 80 || math.Abs(float64(mid.ByID("box").Box[0])-360) > .1 || end.ByID("box").Box[0] != 80 || end.ByID("dot").Box[2] <= start.ByID("dot").Box[2] {
		t.Fatal(start.ByID("dot").Box, mid.ByID("box").Box, end.ByID("box").Box, end.ByID("dot").Box)
	}
	saveNativeUI(t, w, "pose-finished")
	apply("undo", "")
	if before != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("not one undo")
	}
}
func TestPosePreservesRemainderAndCancel(t *testing.T) {
	s, w := openSeq(t, "en", 1460)
	s.choose([]string{"title"})
	s.moveHead(370)
	before := store.Digest(s.h.doc.Read().Doc)
	for trial := 0; trial < 2; trial++ {
		s.startNextPose(true)
		w.Frame()
		if !s.isNextPose() {
			t.Fatal("no draft", s.idx, s.head, s.notice.Peek())
		}
		if err := s.h.act("prop.x", "210"); err != nil {
			t.Fatal(err)
		}
		if trial == 0 {
			s.choose([]string{"panel"})
			s.cancelNextPose()
			if s.head != 370 || s.idx != 1 || !slices.Equal(s.selection, []string{"title"}) || store.Digest(s.h.doc.Read().Doc) != before {
				t.Fatal(s.head, s.idx, s.selection)
			}
		}
	}
	s.commitNextPose()
	w.Frame()
	if s.pose != nil || len(s.cv.Plan.Steps) != 3 || s.cv.Plan.At(1).Duration != 370 || s.cv.Plan.At(2).Duration != 1230 || s.lookup["mpath"].start != 100 {
		t.Fatal(s.idx, s.duration, s.notice.Peek(), s.pose)
	}
}
func TestRecordFromCurrentClock(t *testing.T) {
	s, _ := openSeq(t, "en", 1460)
	s.choose([]string{"title"})
	s.moveHead(520)
	s.run("seqAuto")
	s.moveHead(940)
	if err := s.h.act("prop.x", "360"); err != nil {
		t.Fatal(err)
	}
	l := s.fieldTrack("title", "x")
	if l == nil {
		t.Fatal(s.notice.Peek())
	}
	keys := store.List(l.raw["keys"])
	if len(keys) != 4 || store.Num(recAt(keys, 1)["t"], 0) != 520./1600 || store.Num(recAt(keys, 2)["t"], 0) != 940./1600 {
		t.Fatal(keys)
	}
	s.seek(2)
	if s.auto {
		t.Fatal("recording crossed into another step")
	}
	s.h.shell.SwitchWorkspace(desktop.EditWorkspace)
}

func TestInheritAddExitAndText(t *testing.T) {
	e, w := nativeEditorTest(t, shapeDoc(
		O{"type": "shape", "shape": "ellipse", "id": "outgoing", "x": 80., "y": 80., "w": 150., "h": 150., "style": O{"bg": "#EB5544"}},
		O{"type": "text", "content": "原始标题", "id": "label", "x": 370., "y": 180., "w": 350., "h": 90., "style": O{"fontSize": 36.}}), "zh", 1540, 1020)
	before := e.h.doc.Read()
	s := e.seq
	e.do("inheritPose", "")
	w.Frame()
	apply := func(k, v string) {
		t.Helper()
		if err := e.h.act(k, v); err != nil {
			t.Fatal(k, v, err)
		}
	}
	e.choose([]string{"outgoing"})
	apply("delete", "")
	w.Frame()
	if s.pose.finish["outgoing"]["visible"] != false || e.frame.ByID("outgoing") != nil {
		t.Fatal("hide failed", s.pose.finish)
	}
	e.choose([]string{"label"})
	apply("patch", jsonText(O{"revision": before.Revision, "patches": O{"label": O{"content": "下一步标题", "x": 210.}}}))
	if e.frame.ByID("label").Text != "下一步标题" {
		t.Fatal("draft text")
	}
	start := e.tr().point(870, 310)
	end := e.tr().point(1050, 490)
	if err := e.newShapeAt(&editGesture{start: start, pt: end, rev: e.cv.Revision, tr: e.tr(), moved: true}, "rect"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if len(e.selection) != 1 || len(s.pose.next.added) != 1 || e.selection[0] != s.pose.next.added[0] {
		t.Fatal(e.selection, s.pose.next.added)
	}
	id := e.selection[0]
	if e.stateAt().Elements[id] == nil || e.frame.ByID(id) == nil {
		t.Fatal("new object not on draft canvas", e.problem)
	}
	apply("style.bg", "#31CEAA")
	apply("prop.x", "700")
	s.pose.next.duration.Set("1000")
	s.pose.next.switchAt = 75
	s.pose.next.entrance = "slide"
	s.pose.next.exit = "fade"
	s.touch()
	w.Frame()
	if !slices.ContainsFunc(e.treeEntries(), func(o navEntry) bool { return o.id == id && o.name == e.h.prefs.T("geo.rectangle") }) || !slices.ContainsFunc(e.treeEntries(), func(o navEntry) bool { return o.id == "label" && o.name == "下一步标题" }) {
		t.Fatal(e.treeEntries())
	}
	tracks, err := s.draftTracks()
	if err != nil || len(tracks) != 4 || !w.HasText("750 ms  ·  75%") {
		t.Fatal("draft tracks", err, tracks, w.Texts())
	}
	toolbar, plane := e.context.row.Bounds(), e.plane.Bounds()
	toolbar.X -= plane.X
	toolbar.Y -= plane.Y
	if overlaps(toolbar, e.tr().rect(e.frame.ByID("label").Box)) {
		t.Fatal("toolbar covers the updated title")
	}
	saveNativeUI(t, w, "pose-text")
	if e.h.doc.Read().Revision != before.Revision {
		t.Fatal("early commit")
	}
	s.previewNextPose()
	if s.pose.next.preview == nil {
		t.Fatal(s.notice.Peek())
	}
	s.commitNextPose()
	w.Frame()
	if s.isNextPose() || s.duration != 1000 {
		t.Fatal(s.notice.Peek(), s.duration)
	}
	for _, ms := range []float64{0, 500, 749, 750, 1000, 500} {
		f, err := e.eval.Sample(1, ms, nil)
		if err != nil {
			t.Fatal(err)
		}
		title := "原始标题"
		if ms >= 750 {
			title = "下一步标题"
		}
		if got := f.ByID("label").Text; got != title {
			t.Fatal(ms, got, title)
		}
		outgoing, newObject := f.ByID("outgoing"), f.ByID(id)
		if ms == 1000 && (outgoing != nil || newObject == nil || newObject.Box[0] != 700 || newObject.Style["bg"] != "#31CEAA") {
			t.Fatal(ms, outgoing, newObject)
		}
		if ms == 500 && (outgoing == nil || outgoing.Alpha <= .05 || outgoing.Alpha >= .95 || newObject == nil || newObject.Box[0] == 700) {
			t.Fatal("no simultaneous effect", outgoing, newObject)
		}
	}
	apply("undo", "")
	if store.Digest(e.h.doc.Read().Doc) != store.Digest(before.Doc) {
		t.Fatal("transaction undo")
	}
	apply("inheritPose", "")
	w.Frame()
	if err := e.h.act("placeText", ""); err != nil {
		t.Fatal(err)
	}
	e.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: start.X, Y: start.Y, Clicks: 1})
	e.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: start.X, Y: start.Y})
	w.Frame()
	if e.text == nil || e.text.pending == nil {
		t.Fatal("missing inline editor", e.placing)
	}
	w.Type("Draft")
	w.Frame()
	if err := e.commitText(); err != nil {
		t.Fatal(err)
	}
	if len(s.pose.next.added) != 1 {
		t.Fatal("missing new text")
	}
	apply("delete", "")
	if len(s.pose.next.added) != 0 {
		t.Fatal("deleted draft text still exists")
	}
	s.cancelNextPose()
	if store.Digest(e.h.doc.Read().Doc) != store.Digest(before.Doc) {
		t.Fatal("cancel")
	}
}
