package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"math"
	"slices"
	"testing"
)

func seqFixture() O {
	d := shapeDoc(O{"id": "title", "type": "text", "content": "Timeline", "x": 120., "y": 120., "w": 380., "h": 80.}, O{"id": "panel", "type": "shape", "shape": "rect", "x": 300., "y": 340., "w": 140., "h": 100., "style": O{"bg": "#2f89dc"}})
	store.Find(d, "scenes", "s1")["steps"] = []any{
		O{"id": "start", "title": "Build", "ops": []any{}, "minDurationMs": 1600., "motion": []any{
			O{"id": "path", "kind": "path", "relativePath": true, "curve": "bezier", "version": 1., "targets": []any{"panel"}, "at": 100., "durationMs": 600., "path": []any{O{"x": 0., "y": 0.}, O{"x": 100., "y": -200.}, O{"x": 200., "y": 160.}, O{"x": 450., "y": 30.}}},
			O{"id": "title", "kind": "pulse", "version": 1., "targets": []any{"title"}, "at": "<+=100", "durationMs": 200.},
			O{"id": "keys", "kind": "keyframes", "version": 1., "property": "opacity", "targets": []any{"title"}, "at": 0., "durationMs": 1400., "keys": []any{O{"t": 0., "value": 0.}, O{"t": .5, "value": 1.}, O{"t": 1., "value": .25}}}}},
		O{"id": "last", "ops": []any{}, "title": "End"}}
	return d
}
func openSeq(t *testing.T, lang string, width float32) (*motionTimeline, *ui.Tester) {
	t.Helper()
	e, w := nativeEditorTest(t, seqFixture(), lang, width, 932)
	if err := e.h.act("seek", "1"); err != nil {
		t.Fatal(err)
	}
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	w.Frame()
	s := e.seq
	if s.lookup["mpath"] == nil || s.body.Bounds().W < 250 || s.body.Bounds().H < 55 {
		t.Fatalf("timeline %+v %d %v", s.body.Bounds(), len(s.lanes), w.Texts())
	}
	return s, w
}
func TestSequenceDragNative(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			s, w := openSeq(t, lang, 1580)
			before := store.Digest(s.h.doc.Read().Doc)
			b := s.body.Bounds()
			pt := func(ms int) ui.Point { return ui.Point{X: b.X + s.pos(ms), Y: b.Y + rulerH + seqRowH*1.5} }
			w.Drag(pt(300), pt(550))
			w.Frame()
			w.Frame()
			if math.Abs(float64(s.lookup["mpath"].start-350)) > 4 || s.lookup["mtitle"].start != s.lookup["mpath"].end+100 || s.lookup["mtitle"].raw["at"] != "<+=100" || !slices.Equal(s.selection, []string{"panel"}) {
				t.Fatal(s.lookup["mpath"], s.lookup["mtitle"], s.selection, s.notice.Peek())
			}
			saveNativeUI(t, w, "timeline-drag-"+lang)
			if err := s.h.act("undo", ""); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Frame()
			if before != store.Digest(s.h.doc.Read().Doc) {
				t.Fatal("drag should be one undo")
			}
			s.selectLane(s.lookup["mpath"], false, false)
			s.moveHead(290)
			f := s.frame.ByID("panel")
			if f == nil {
				t.Fatal(s.problem)
			}
			s.muted["mpath"] = true
			s.moveHead(290)
			g := s.frame.ByID("panel")
			if g == nil || g.Box == f.Box {
				t.Fatal("draft not applied", s.problem)
			}
			if before != store.Digest(s.h.doc.Read().Doc) {
				t.Fatal("preview modified saved document")
			}
			clear(s.muted)
			s.run("seqSplit")
			w.Frame()
			if len(s.cv.Plan.Steps) != 3 || s.cv.Plan.Steps[0].Duration != 290 {
				t.Fatal(s.cv.Plan.Steps, s.notice.Peek())
			}
			s.seek(2)
			if s.offset != 290 {
				t.Fatal(s.offset)
			}
			s.run("seqDuplicate")
			if len(s.cv.Plan.Steps) != 4 {
				t.Fatal(s.notice.Peek())
			}
		})
	}
}
func TestSequenceKeyAndRelative(t *testing.T) {
	s, w := openSeq(t, "zh", 1380)
	s.selectLane(s.lookup["mkeys"], false, false)
	s.moveHead(350)
	s.run("seqKey")
	l := s.lookup["mkeys"]
	keys := store.List(l.raw["keys"])
	if len(keys) != 4 || store.Num(recAt(keys, 1)["value"], -1) != .5 {
		t.Fatal(keys, s.notice.Peek())
	}
	if _, _, err := s.keyEdit(l, nil, false); err == nil {
		t.Fatal("silent overwrite")
	}
	s.run("seqKeyValue")
	w.Frame()
	w.Frame()
	if !s.dialogOpen.Peek() {
		t.Fatal(s.notice.Peek())
	}
	saveNativeUI(t, w, "timeline-key")
	s.dialog.Peek().dismiss()
	w.Frame()
	s.selectLane(s.lookup["mtitle"], false, true)
	if _, _, _, err := s.retime("shift", -500, false); err == nil {
		t.Fatal("lost relative timing")
	}
	s.run("seqAbsolute")
	if s.lookup["mtitle"].raw["at"] != 800. {
		t.Fatal(s.lookup["mtitle"].raw, s.notice.Peek())
	}
	s.selectLane(s.lookup["mpath"], true, false)
	_, cmds, _, err := s.retime("seqAlignStart", 0, false)
	if err != nil || !s.commit(cmds) || s.lookup["mtitle"].start != 100 {
		t.Fatal(err, s.notice.Peek())
	}
	s.run("seqRemove")
	if len(s.lanes) != 1 || s.stateAt().Elements["panel"] == nil {
		t.Fatal("animation removal", len(s.lanes))
	}
}
func TestSequenceBlankSlide(t *testing.T) {
	e, w := nativeEditorTest(t, shapeDoc(O{"id": "title", "type": "text", "content": "Animate", "x": 100., "y": 110., "w": 210., "h": 60.}), "zh", 1210, 812)
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	e.choose([]string{"title"})
	e.seq.run("add=path")
	w.Frame()
	w.Frame()
	if len(e.seq.lanes) != 1 || e.seq.current() == nil || e.seq.current().raw["relativePath"] != true {
		t.Fatal(len(e.seq.lanes), e.seq.notice.Peek(), e.problem)
	}
	saveNativeUI(t, w, "timeline-added")
}

func TestSequencePathAndCapture(t *testing.T) {
	s, w := openSeq(t, "zh", 1630)
	s.setPan(editorZoom{scale: 1.2})
	s.selectLane(s.lookup["mpath"], false, true)
	s.moveHead(328)
	w.Frame()
	w.Frame()
	saveNativeUI(t, w, "seq-path")
	before := store.Digest(s.h.doc.Read().Doc)
	abs := func(pt ui.Point) ui.Point { r := s.plane.Bounds(); return ui.Point{X: r.X + pt.X, Y: r.Y + pt.Y} }
	a, pts, _ := s.pathUI(s.current(), s.tr())
	if len(pts) != 4 {
		t.Fatal(pts)
	}
	end := abs(pts[3])
	w.Drag(end, ui.Point{X: end.X - 40, Y: end.Y + 10})
	w.Frame()
	w.Frame()
	got := store.Num(recAt(store.List(s.current().raw["path"]), 3)["x"], 0)
	if delta := 450. - 40/float64(s.tr().k); math.Abs(got-delta) > 1.3 {
		t.Fatal(got, delta, s.notice.Peek())
	}
	if err := s.h.act("undo", ""); err != nil {
		t.Fatal(err)
	}
	if store.Digest(s.h.doc.Read().Doc) != before {
		t.Fatal("path drag undo")
	}
	cut, _ := addPathAnchor(a, 0, .36)
	if len(store.List(cut["path"])) != 7 {
		t.Fatal(cut)
	}
	left := recAt(store.List(cut["path"]), 3)
	pos := pathMeasure(pts, .36)
	if q := s.space(s.lookup["mpath"], a).point(s.tr(), vertexPt(left, "")); math.Hypot(float64(q.X-pos.X), float64(q.Y-pos.Y)) > .01 {
		t.Fatal(q, pos)
	}
	s.leave()
	s.choose([]string{"title"})
	s.run("seqRecord")
	if s.pose == nil {
		t.Fatal(s.notice.Peek())
	}
	rev := s.cv.Revision
	if err := s.commitPatches(rev, map[string]O{"title": {"x": 306., "rotateZ": 35.}}); err != nil {
		t.Fatal(err)
	}
	if s.cv.Revision != rev || s.pose == nil || s.pose.finish["title"]["x"] != 306. {
		t.Fatal("draft changed source", s.cv.Revision, s.pose)
	}
	s.run("seqEnd")
	w.Frame()
	w.Frame()
	if len(s.lanes) != 5 || s.cv.Revision != rev+1 {
		t.Fatal(len(s.lanes), s.cv.Revision, s.notice.Peek(), s.problem)
	}
	if err := s.h.act("undo", ""); err != nil {
		t.Fatal(err)
	}
	if store.Digest(s.h.doc.Read().Doc) != before {
		t.Fatal("state capture undo")
	}
}
func TestSequenceAutoKeyAndDataOrder(t *testing.T) {
	s, w := openSeq(t, "en", 1500)
	s.selectLane(s.lookup["mkeys"], false, false)
	s.moveHead(350)
	s.run("seqAuto")
	if err := s.h.act("prop.opacity", "0.66"); err != nil {
		t.Fatal(err)
	}
	keys := store.List(s.lookup["mkeys"].raw["keys"])
	if len(keys) != 4 || recAt(keys, 1)["value"] != .66 {
		t.Fatal(keys, s.notice.Peek())
	}
	s.run("seqAuto")
	s.moveHead(450)
	if err := s.h.act("prop.opacity", "0.77"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if !s.dialogOpen.Peek() || len(store.List(s.lookup["mkeys"].raw["keys"])) != 4 {
		t.Fatal("automatic key not gated")
	}
	s.dialog.Peek().dismiss()
	w.Frame()
	e, w2 := nativeEditorTest(t, tableSample(true), "zh", 1450, 926)
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	e.choose([]string{"samples"})
	e.seq.run("seqData")
	w2.Frame()
	w2.Frame()
	if !e.dialogOpen.Peek() {
		t.Fatal(e.seq.notice.Peek(), e.seq.lanes)
	}
	if err := e.dialog.Peek().apply(); err != nil {
		t.Fatal(err)
	}
	if len(e.seq.lanes) != 1 || !slices.Equal(vals(store.List(e.seq.lanes[0].raw["dataOrder"])), []string{"a", "b", "c"}) {
		t.Fatal(e.seq.lanes, e.seq.notice.Peek())
	}
}

func TestSequenceInspectorKey(t *testing.T) {
	s, w := openSeq(t, "zh", 1460)
	s.selectLane(s.lookup["mkeys"], false, false)
	s.moveHead(350)
	rev := s.cv.Revision
	if _, _, invalid := s.fieldKey("style.bg"); invalid != nil {
		t.Fatal("offered invalid key on text")
	}
	if g, _, run := s.fieldKey("opacity"); g != "◈" || run == nil {
		t.Fatal(g)
	} else {
		run()
	}
	if g, _, run := s.fieldKey("opacity"); g != "◆" || s.cv.Revision != rev+1 {
		t.Fatal(g, s.notice.Peek())
	} else {
		run()
	}
	if s.cv.Revision != rev+1 || s.keyIndex != 1 {
		t.Fatal("click changed existing key", s.keyIndex)
	}
	s.choose([]string{"panel", "title"})
	s.moveHead(350)
	if g, _, run := s.fieldKey("opacity"); g != "◩" {
		t.Fatal(g, s.selection)
	} else {
		run()
	}
	if len(s.selected) != 2 || len(s.lanes) != 4 || s.cv.Revision != rev+2 {
		t.Fatal(s.selected, s.notice.Peek())
	}
	w.Frame()
	w.Frame()
	s.choose([]string{"title"})
	s.moveHead(350)
	if g, _, run := s.fieldKey("y"); g != "◇" {
		t.Fatal(g)
	} else {
		run()
	}
	if l := s.current(); l == nil || l.raw["property"] != "y" || s.keyIndex != 1 {
		t.Fatal(l, s.keyIndex, s.notice.Peek())
	}
	w.Frame()
	w.Frame()
	if err := w.Click("属性"); err != nil {
		t.Fatal(err)
	} else {
		w.Frame()
		w.Frame()
		saveNativeUI(t, w, "seq-fields")
	}
}

func TestSequencePendingPose(t *testing.T) {
	s, w := openSeq(t, "en", 1340)
	s.choose([]string{"title"})
	before := store.Digest(s.h.doc.Read().Doc)
	s.run("seqRecord")
	w.Frame()
	if err := s.h.act("prop.x", "200"); err != nil {
		t.Fatal(err)
	}
	if err := s.h.act("prop.y", "300"); err != nil {
		t.Fatal(err)
	}
	if store.Digest(s.h.doc.Read().Doc) != before {
		t.Fatal("draft leaked")
	}
	if !s.key(ui.KeyEvent{Key: ui.KeyEscape}) || s.pose != nil {
		t.Fatal("cancel")
	}
	if store.Digest(s.h.doc.Read().Doc) != before {
		t.Fatal("cancel changed document")
	}
	s.run("seqRecord")
	if err := s.h.act("prop.x", "350"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Frame()
	if !slices.Contains(w.Texts(), s.msg("seqPoseApply")) {
		t.Fatal("apply not visible")
	}
	if err := s.h.act("seek", "2"); err != nil {
		t.Fatal(err)
	}
	if s.pose != nil || s.idx != 2 {
		t.Fatal("cannot change stop", s.notice.Peek())
	}
	if store.Digest(s.h.doc.Read().Doc) == before {
		t.Fatal("draft lost")
	}
	if err := s.h.act("undo", ""); err != nil || store.Digest(s.h.doc.Read().Doc) != before {
		t.Fatal("not one undo", err)
	}
}

func TestSequenceRelativeOrphanAndKeyClock(t *testing.T) {
	s, w := openSeq(t, "en", 1400)
	s.selectLane(s.lookup["mpath"], false, true)
	rev := s.cv.Revision
	rm := s.current().cmd("remove")
	s.run("seqRemove")
	w.Frame()
	w.Frame()
	if d := s.dialog.Peek(); d == nil || d.kind != "seqReanchor" || d.apply() == nil || s.cv.Revision != rev {
		t.Fatal("silent relative conversion", s.notice.Peek())
	}
	s.dialog.Peek().dismiss()
	w.Frame()
	cmds, err := s.orderCommands([]any{rm}, true)
	if err != nil || !s.commit(cmds) {
		t.Fatal(err, s.notice.Peek())
	}
	if len(s.lanes) != 2 || s.lookup["mtitle"].raw["at"] != 800. {
		t.Fatal(s.lanes, s.lookup["mtitle"])
	}
	s.selectLane(s.lookup["mkeys"], false, false)
	if !s.commit([]any{s.current().patch(O{"ease": "in"})}) {
		t.Fatal(s.notice.Peek())
	}
	l := s.current()
	s.keyIndex = 1
	keys, err := s.adjustKeys(l, -140, false)
	if err != nil {
		t.Fatal(err)
	}
	expected := math.Pow(math.Cbrt(.5)-.1, 3)
	if got := store.Num(recAt(keys, 1)["t"], 0); math.Abs(got-expected) > .0001 {
		t.Fatalf("got %.7g, want %.7g", got, expected)
	}
	s.run("seqMoveStep")
	w.Frame()
	w.Frame()
	d := s.dialog.Peek()
	if d == nil || d.previewStop == nil {
		t.Fatal("step preview/focus")
	}
	if err := d.apply(); err != nil {
		t.Fatal(err)
	}
	if s.idx != 2 || s.lookup["mkeys"] == nil {
		t.Fatal(s.idx, s.notice.Peek(), s.lanes)
	}
	d.dismiss()
	w.Frame()
	if err := s.h.act("delStep", ""); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if dlg := s.dialog.Peek(); dlg == nil || dlg.kind != "delStep" || dlg.apply() == nil {
		t.Fatal("missing confirmation from compact timeline")
	}
}

func TestSequenceTransitionLink(t *testing.T) {
	a := O{"id": "first", "type": "shape", "shape": "rect", "x": 320., "y": 180., "w": 640., "h": 360., "style": O{"bg": "#2078ff"}}
	doc := shapeDoc(a)
	store.Obj(store.List(doc["sections"])[0])["slideIds"] = []any{"p1", "p2"}
	doc["scenes"] = append(store.List(doc["scenes"]), O{"id": "s2", "base": O{"elements": []any{store.With(a, O{"id": "second", "x": 255.})}}, "steps": []any{}})
	doc["slides"] = append(store.List(doc["slides"]), O{"id": "p2", "title": "Finish", "sceneId": "s2", "transition": O{"type": "morph", "duration": 600.}})
	e, w := nativeEditorTest(t, doc, "zh", 1578, 1030)
	if err := e.h.act("page.locate", jsonText(O{"scene": "s2"})); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	d := openTestForm(t, w, e, "motionTransition", nil)
	b, ok := w.Find(d.T("seqDragPair"))
	if !ok || b.W < 100 {
		t.Fatal("missing match canvas", b, d.err.Peek())
	}
	w.Drag(ui.Point{X: b.X + b.W/4, Y: b.Y + b.H/2}, ui.Point{X: b.X + 3*b.W/4, Y: b.Y + b.H/2})
	w.Frame()
	w.Frame()
	saveNativeUI(t, w, "seq-match")
	cmds, _, err := d.draft()
	if err != nil {
		t.Fatal(err)
	}
	pair := recAt(store.List(store.Obj(store.Obj(recAt(cmds, 0)["patch"])["transition"])["matches"]), 0)
	if pair["from"] != "first" || pair["to"] != "second" || pair["slideId"] != "p1" {
		t.Fatal(b, cmds, d.err.Peek())
	}
	d.showDraft()
	waitForm(t, w, d)
	if d.player.Peek() == nil || d.player.Peek().plan.At(1).Transition == nil {
		t.Fatal("no draft transition")
	}
	before := store.Digest(e.h.doc.Read().Doc)
	submitTestForm(t, w, d)
	if before == store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("pair not saved")
	}
	if err := e.h.act("undo", ""); err != nil || before != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("pair undo", err)
	}
}

func TestSequenceInteractivePreview(t *testing.T) {
	doc := shapeDoc(O{"id": "button", "type": "shape", "shape": "rect", "style": O{"bg": "#208df7"}, "x": 350., "y": 180., "w": 400., "h": 300.})
	doc["variables"] = []any{O{"id": "n", "type": "number", "initial": 0.}}
	sc := store.Find(doc, "scenes", "s1")
	sc["events"] = []any{
		O{"id": "activate", "on": O{"type": "activate", "elementId": "button"}, "actions": []any{O{"type": "setVariable", "variableId": "n", "value": 7.}}},
		O{"id": "move", "on": O{"type": "drag", "elementId": "button"}, "actions": []any{O{"type": "setVariable", "variableId": "n", "value": 22.}}},
		O{"id": "more", "on": O{"type": "key", "key": "a"}, "actions": []any{O{"type": "openScene", "sceneId": "child"}}}}
	doc["scenes"] = append(store.List(doc["scenes"]), O{"id": "child", "base": O{"elements": []any{O{"id": "caption", "type": "text", "content": "Detail", "x": 200., "y": 100., "w": 380., "h": 70.}}}, "steps": []any{}})
	e, w := nativeEditorTest(t, doc, "zh", 1420, 931)
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	e.choose([]string{"button"})
	w.Frame()
	w.Frame()
	s := e.seq
	before := store.Digest(e.h.doc.Read().Doc)
	rev := e.cv.Revision
	s.playPane("seqAcross")
	w.Frame()
	if !s.interactive() || !e.previewing.Peek() || s.playing || s.active() {
		t.Fatal("static preview unavailable", s.interactive(), s.notice.Peek(), s.playIndex)
	}
	r := e.plane.Bounds()
	a := s.tr().point(500, 305)
	a.X += r.X
	a.Y += r.Y
	check := func(n float64) {
		t.Helper()
		w.Frame()
		if v := store.Num(store.Obj(s.frame.Preview["variables"])["n"], -1); v != n {
			t.Fatal(v, n, s.trial.history, s.frame.Preview, s.frame.Events, s.notice.Peek())
		}
	}
	w.ClickAt(a)
	check(7)
	w.Drag(a, ui.Point{X: a.X + 56, Y: a.Y - 20})
	check(22)
	w.Key(ui.Ctrl, ui.KeyZ)
	check(7)
	w.Key(0, ui.KeyA)
	w.Frame()
	if s.frame.ByID("caption") == nil || len(store.List(s.frame.Preview["stack"])) != 1 {
		t.Fatal("no scene entry", s.frame.Preview, s.trial.history, s.notice.Peek())
	}
	w.Key(0, ui.KeyBackspace)
	check(7)
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if s.playIndex != 0 || len(s.trial.history) != 0 || s.previewing.Peek() || s.frame.ByID("button") == nil || !slices.Equal(e.selection, []string{"button"}) || rev != e.cv.Revision || before != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("preview changed document", e.selection, e.cv.Revision, s.trial, s.frame.Preview)
	}
}
func TestSequencePreviewOrigin(t *testing.T) {
	s, w := openSeq(t, "en", 1270)
	s.seek(0)
	w.Frame()
	s.toggle(1)
	w.Frame()
	if s.playIndex != 1 || s.cv.Index != 0 || !s.playing {
		t.Fatal(s.playIndex, s.cv.Index, s.playing, s.notice.Peek())
	}
	s.toggle(1)
	if !s.previewing.Peek() || s.active() {
		t.Fatal("pause entered editing")
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if s.cv.Index != 0 || s.previewing.Peek() || s.head != 0 {
		t.Fatal("did not restore start", s.head, s.cv.Index)
	}
	s.selectLane(s.lookup["mpath"], false, true)
	s.moveHead(277)
	w.Frame()
	pre := s.frame.ByID("panel").Box
	s.toggle(1)
	w.Frame()
	s.stopPlayback()
	w.Frame()
	if s.head != 277 || s.frame.ByID("panel").Box != pre || s.current() == nil || s.current().id != "path" {
		t.Fatal("playhead moved", s.head, s.frame.ByID("panel").Box, pre)
	}
}

func TestSequenceCameraFields(t *testing.T) {
	s, w := openSeq(t, "en", 1350)
	s.choose(nil)
	s.moveHead(513)
	initial := store.Digest(s.cv.Plan.At(1).S.Camera)
	for _, field := range []string{"camera.zoom", "camera.x"} {
		g, _, run := s.fieldKey(field)
		if run == nil || g != "◇" {
			t.Fatal(field, g)
		}
		run()
		w.Frame()
		l := s.current()
		if l == nil || l.raw["property"] != cameraProperty(field) || len(l.targets) != 0 || s.keyAt(l) < 0 {
			t.Fatal("new camera key", field, s.notice.Peek(), s.head, l)
		}
		val := 1.7
		v := "1.7"
		if field == "camera.x" {
			val = 520
			v = "520"
		}
		rev := s.cv.Revision
		if err := s.h.act(field, v); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		l = s.current()
		if l == nil || s.cv.Revision != rev+1 || s.keyAt(l) < 0 {
			t.Fatal(s.notice.Peek(), s.cv.Revision, l)
		}
		got := recAt(store.List(l.raw["keys"]), s.keyAt(l))["value"]
		if field == "camera.x" {
			got = store.Obj(got)["x"]
		}
		if val != store.Num(got, -1) || store.Digest(s.cv.Plan.At(1).S.Camera) != initial {
			t.Fatal("changed base or missed camera key", field, val, got, s.cv.Plan.At(1).S.Camera)
		}
	}
	s.auto = true
	s.moveHead(909)
	if err := s.h.act("camera.y", "270"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	focus := s.fieldTrack("", "camera.focus")
	if focus == nil || len(store.List(focus.raw["keys"])) != 4 || store.Num(s.frame.CameraState["y"], 0) != 270 {
		t.Fatal(focus, s.frame.CameraState, s.notice.Peek())
	}
	if err := s.h.act("camera.roll", "20"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if l := s.fieldTrack("", "camera.roll"); l == nil || len(l.targets) != 0 || store.Digest(s.cv.Plan.At(1).S.Camera) != initial {
		t.Fatal("auto camera track", l)
	}
}

func TestSequencePairToHiddenDestination(t *testing.T) {
	objects := []O{}
	for i, id := range []string{"from", "first", "hidden"} {
		objects = append(objects, O{"id": id, "type": "text", "x": float64(120 + 360*i), "y": 260., "w": 220., "h": 100., "content": id, "visible": id != "hidden"})
	}
	d := shapeDoc(objects...)
	sc := store.Find(d, "scenes", "s1")
	pairs := []any{O{"from": "0", "to": "1"}}
	sc["steps"] = []any{O{"id": "match", "ops": []any{}, "motion": []any{O{"id": "change", "version": 1., "kind": "match", "targets": []any{"from"}, "to": []any{"first"}, "match": "word", "pairs": pairs, "durationMs": 800.}}}}
	e, w := nativeEditorTest(t, d, "en", 1498, 946)
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	w.Frame()
	s := e.seq
	s.selectLane(s.lookup["mchange"], false, true)
	w.Frame()
	before := store.Digest(e.h.doc.Read().Doc)
	s.run("seqPair")
	w.Frame()
	if len(s.pairBoxes) != 3 || s.pending != "seqPair" {
		t.Fatal(s.pairBoxes, s.notice.Peek())
	}
	point := func(x float32) ui.Point {
		b := s.plane.Bounds()
		v := s.tr().point(x, 290)
		return ui.Point{X: v.X + b.X, Y: v.Y + b.Y}
	}
	saveNativeUI(t, w, "seq-pair")
	w.Drag(point(210), point(930))
	w.Frame()
	l := s.lookup["mchange"]
	if !slices.Equal(destinationIDs(l), []string{"hidden"}) || store.Digest(l.raw["pairs"]) != store.Digest(pairs) {
		t.Fatal(s.pairBoxes, l.raw, s.notice.Peek())
	}
	if err := e.h.act("undo", ""); err != nil || before != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal(err, "pair undo")
	}
}
