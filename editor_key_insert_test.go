package main

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"math"
	"slices"
	"testing"
)

func keyFixture(ease string, shared bool) O {
	d := seqFixture()
	step := store.Obj(store.List(store.Find(d, "scenes", "s1")["steps"])[0])
	a := lookup(store.List(step["motion"]), "keys")
	a["ease"] = "smooth"
	a["at"] = 100.
	a["keys"] = []any{O{"t": 0., "value": .05, "ease": ease}, O{"t": 1., "value": .85}}
	if shared {
		a["targets"] = []any{"title", "panel"}
		a["staggerMs"] = 300.
	}
	return d
}

func TestPlayheadKeyStagger(t *testing.T) {
	e, w := nativeEditorTest(t, keyFixture("smooth", true), "zh", 1460, 917)
	e.do("seek", "1")
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	s := e.seq
	e.seekMoment(675)
	e.choose([]string{"panel"})
	l := s.lookup["mkeys"]
	s.selectLane(l, false, false)
	s.moveHead(675)
	want := .25 * .25 * (3 - 2*.25)
	if math.Abs(s.keyFraction(l)-want) > 1e-7 {
		t.Fatal(s.keyFraction(l), s.selection, s.keyTarget)
	}
	before := store.Num(e.stateAt().Elements["panel"]["opacity"], -1)
	stamp := e.h.doc.HistoryStamp()
	s.run("seqKey")
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || !d.active() || d.kind != "seqReviewKey" || e.h.doc.HistoryStamp() != stamp {
		t.Fatal("shared key edited without review", s.notice.Peek())
	}
	saveNativeUI(t, w, "key-stagger")
	d.submit()
	w.Frame()
	if d.active() {
		t.Fatal("apply", d.err.Peek())
	}
	l = s.lookup["mkeys"]
	keys := store.List(l.raw["keys"])
	if len(keys) != 3 || math.Abs(store.Num(recAt(keys, 1)["t"], 0)-want) > 1e-8 || recAt(keys, 0)["ease"] != "bezier" || recAt(keys, 1)["ease"] != "bezier" || math.Abs(store.Num(recAt(keys, 1)["value"], 0)-before) > 1e-5 {
		t.Fatal(keys, before)
	}
	if s.keyTimes(l, seqTime{l.start, l.end})[1] != 675 || s.keyAt(l) != 1 || s.head != 675 {
		t.Fatal("clock changed", s.head, s.keyAt(l), s.keyTarget)
	}
	e.do("undo", "")
	if len(store.List(s.lookup["mkeys"].raw["keys"])) != 2 {
		t.Fatal("undo")
	}
}
func TestPlayheadKeyLossyPreview(t *testing.T) {
	e, w := nativeEditorTest(t, keyFixture("spring", false), "en", 1440, 900)
	e.do("seek", "1")
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	s := e.seq
	s.selectLane(s.lookup["mkeys"], false, false)
	s.moveHead(635)
	rev := e.cv.Revision
	s.run("seqKey")
	w.Frame()
	w.Frame()
	d := e.dialog.Peek()
	if d == nil || d.kind != "seqReviewKey" || !d.active() || e.cv.Revision != rev {
		t.Fatal("preview", s.notice.Peek())
	}
	saveNativeUI(t, w, "key-spring")
	d.dismiss()
	w.Frame()
	if e.cv.Revision != rev || s.head != 635 {
		t.Fatal("cancel edited pose")
	}
	s.run("seqKey")
	w.Frame()
	d = e.dialog.Peek()
	d.submit()
	w.Frame()
	if d.active() || e.cv.Revision != rev+1 || s.head != 635 {
		t.Fatal("apply", s.head, d.err.Peek())
	}
	s.run("seqKey")
	w.Frame()
	if e.cv.Revision != rev+1 || s.keyIndex != 1 || s.dialogOpen.Peek() {
		t.Fatal("duplicated an occupied key")
	}
}

func TestPlayheadKeyDirect(t *testing.T) {
	e, w := nativeEditorTest(t, keyFixture("smooth", false), "en", 1440, 918)
	e.do("seek", "1")
	e.seekMoment(800)
	e.choose([]string{"title"})
	w.Frame()
	rev := e.cv.Revision
	if err := e.h.act("prop.opacity", "0.67"); err == nil || e.cv.Revision != rev {
		t.Fatal("implicit key")
	}
	e.editChannelAt("title", "mkeys")
	w.Frame()
	if e.cv.Revision != rev+1 || e.clock.ms != 800 {
		t.Fatal("jump", e.hint.Peek(), e.seq.notice.Peek(), e.clock.ms)
	}
	e.h.shell.CollapseMotion()
	w.Frame()
	if err := e.h.act("prop.opacity", "0.63"); err != nil {
		t.Fatal(err)
	}
	keys := func() []any {
		return store.List(lookup(store.List(recAt(store.List(store.Find(e.h.doc.Read().Doc, "scenes", "s1")["steps"]), 0)["motion"]), "keys")["keys"])
	}
	if recAt(keys(), 1)["value"] != .63 || recAt(keys(), 0)["value"] != .05 || recAt(keys(), 2)["value"] != .85 {
		t.Fatal(keys())
	}
	e.seekMoment(510)
	e.setWriteMode("timeOrigin")
	if err := e.h.act("prop.opacity", "0.12"); err != nil {
		t.Fatal(err)
	}
	if recAt(keys(), 0)["value"] != .12 || recAt(keys(), 1)["value"] != .63 {
		t.Fatal("origin", keys())
	}
	e.setWriteMode("timeTarget")
	if err := e.h.act("prop.opacity", "0.58"); err != nil {
		t.Fatal(err)
	}
	if recAt(keys(), 1)["value"] != .58 || recAt(keys(), 2)["value"] != .85 {
		t.Fatal("target", keys())
	}
	e.seekMoment(800)
	e.setWriteMode("timeOffset")
	if err := e.h.act("prop.opacity", "0.63"); err != nil {
		t.Fatal(err)
	}
	for i, v := range []float64{.17, .63, .90} {
		if math.Abs(store.Num(recAt(keys(), i)["value"], 0)-v) > .00001 {
			t.Fatal("offset", keys())
		}
	}
	e.do("undo", "")
	w.Frame()
	if recAt(keys(), 1)["value"] != .58 || e.clock.ms != 800 {
		t.Fatal("undo", keys(), e.clock.ms)
	}
}

func TestPlayheadKeyVector(t *testing.T) {
	d := keyFixture("linear", false)
	st := recAt(store.List(store.Find(d, "scenes", "s1")["steps"]), 0)
	a := lookup(store.List(st["motion"]), "keys")
	a["property"] = "position"
	a["ease"] = "bezier"
	a["bezier"] = []any{.12, .78, .61, .96}
	a["keys"] = []any{O{"t": 0., "value": O{"x": 50., "y": 120.}, "ease": "smooth"}, O{"t": 1., "value": O{"x": 380., "y": 290.}}}
	e, w := nativeEditorTest(t, d, "zh", 1430, 908)
	e.do("seek", "1")
	e.seekMoment(541)
	e.choose([]string{"title"})
	before := e.stateAt().Elements["title"]
	x, y := store.Num(before["x"], 0), store.Num(before["y"], 0)
	e.editChannelAt("title", "mkeys")
	w.Frame()
	keys := func() []any {
		return store.List(lookup(store.List(recAt(store.List(store.Find(e.h.doc.Read().Doc, "scenes", "s1")["steps"]), 0)["motion"]), "keys")["keys"])
	}
	if len(keys()) != 3 {
		t.Fatal("insert", e.seq.notice.Peek(), e.hint.Peek())
	}
	e.h.shell.CollapseMotion()
	w.Frame()
	v := store.Obj(recAt(keys(), 1)["value"])
	if math.Abs(store.Num(v["x"], 0)-x) > .001 || math.Abs(store.Num(v["y"], 0)-y) > .001 {
		t.Fatal("wrong coordinates", v, x, y)
	}
	if err := e.h.act("prop.x", "238"); err != nil {
		t.Fatal(err)
	}
	v = store.Obj(recAt(keys(), 1)["value"])
	if store.Num(v["x"], 0) != 238 || math.Abs(store.Num(v["y"], 0)-y) > .001 {
		t.Fatal("changed independent channel", v)
	}
	if !slices.Contains(e.timePoints(), 541) {
		t.Fatal(e.timePoints())
	}
}
