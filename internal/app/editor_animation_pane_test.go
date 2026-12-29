package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func TestAnimationBrowserAcrossSteps(t *testing.T) {
	d := seqFixture()
	last := recAt(store.List(store.Find(d, "scenes", "s1")["steps"]), 1)
	for i := 0; i < 14; i++ {
		last["motion"] = append(store.List(last["motion"]), O{"id": fmt.Sprintf("pulse%d", i), "kind": "pulse", "version": 1., "targets": []any{"title"}, "durationMs": 120., "trigger": "after"})
	}
	e, w := nativeEditorTest(t, d, "zh", 1470, 910)
	s := e.seq
	before := store.Digest(e.h.doc.Read().Doc)
	e.h.shell.ShowAnimations()
	w.Frame()
	if e.h.shell.Workspace() != desktop.EditWorkspace || e.h.shell.Navigation.Peek() != "slidesNav" || e.h.shell.MotionOpen() {
		t.Fatal("opening the pane changed the workspace")
	}
	groups := s.visibleAnimations("", false)
	if len(groups) != 2 || len(groups[1].rows) != 14 {
		t.Fatal(groups)
	}
	if len(s.visibleAnimations("PULSE13", false)) != 1 {
		t.Fatal("search")
	}
	e.choose([]string{"panel"})
	w.Frame()
	if filtered := s.visibleAnimations("", false); len(filtered) != 1 || len(filtered[0].rows) != 1 {
		t.Fatal(filtered)
	}
	s.browser.all.Set(true)
	s.focusAnimation(2, "mpulse13", false)
	w.Frame()
	if s.idx != 2 || s.current() == nil || s.current().id != "pulse13" || !slices.Equal(e.selection, []string{"title"}) || !s.browser.all.Peek() {
		t.Fatal(s.idx, s.current(), e.selection, s.notice.Peek())
	}
	s.focusAnimation(1, "mpath", false)
	w.Frame()
	if s.head != 400 || e.clock.ms != 400 {
		t.Fatal(s.head, e.clock.ms)
	}
	saveNativeUI(t, w, "pane-actions")
	s.expandAnimation("")
	w.Frame()
	if s.current() == nil || s.current().id != "path" || s.head != 400 || !slices.Equal(e.selection, []string{"panel"}) {
		t.Fatal(s.current(), s.head, e.selection)
	}
	if before != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("navigation changed document")
	}
}

func TestEffectPickerPreviewAndFirstClick(t *testing.T) {
	e, w := nativeEditorTest(t, shapeDoc(O{"type": "text", "id": "title", "content": "Title", "x": 30., "y": 70., "w": 520., "h": 50.}), "zh", 1350, 820)
	e.choose([]string{"title"})
	e.tool("motionEditor")
	w.Frame()
	p := e.seq.browser.picker.Peek()
	if p == nil || !p.valid() {
		t.Fatal("no picker")
	}
	orig, frame := store.Digest(e.h.doc.Read().Doc), e.frame
	w.SetPreferences(ui.Preferences{ReduceMotion: true})
	p.watch("fade", true)
	if p.stop != nil {
		t.Fatal("reduced motion")
	}
	p.watch("fade", false)
	w.Advance(time.Millisecond)
	w.Frame()
	if p.frame == nil || e.frame != frame || e.liveFrame() != p.frame {
		t.Fatal("preview did not stay isolated", p.message.Peek())
	}
	p.restore()
	if e.liveFrame() != frame || orig != store.Digest(e.h.doc.Read().Doc) {
		t.Fatal("preview altered source")
	}
	saveNativeUI(t, w, "effect-picker")
	p.applyEffect("fade")
	w.Frame()
	if len(e.cv.Plan.Steps) != 1 || len(e.cv.Plan.At(1).Motion) != 1 || e.seq.current() == nil {
		t.Fatal(p.message.Peek(), e.seq.notice.Peek(), e.seq.current(), len(e.cv.Plan.Steps))
	}
	before := store.Digest(e.h.doc.Read().Doc)
	l := e.seq.current()
	e.seq.openEffectPicker(true)
	p = e.seq.browser.picker.Peek()
	p.applyEffect("float")
	w.Frame()
	next := e.seq.current()
	if next == nil || next.id != l.id || next.kind != "float" || next.start != l.start || next.end != l.end || !slices.Equal(next.targets, l.targets) {
		t.Fatal(next, l, p.message.Peek())
	}
	e.do("undo", "")
	if store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("replace is not one operation")
	}
	e.do("undo", "")
	if store.Digest(e.h.doc.Read().Doc) != orig {
		t.Fatal("first click undo")
	}
}

func TestAnimationReorderAnchors(t *testing.T) {
	s, w := openSeq(t, "en", 1420)
	before := store.Digest(s.h.doc.Read().Doc)
	s.focusAnimation(1, "mkeys", false)
	if !s.key(ui.KeyEvent{Key: ui.KeyUp, Mods: ui.Alt}) {
		t.Fatal("shortcut not handled")
	}
	w.Frame()
	w.Frame()
	if s.lookup["mkeys"].order != 1 || s.lookup["mkeys"].start != 0 || s.lookup["mtitle"].order != 2 || s.lookup["mtitle"].start != 1500 || s.lookup["mtitle"].raw["at"] != "<+=100" {
		t.Fatal("absolute and relative anchors", s.lookup["mtitle"], s.lookup["mkeys"], s.notice.Peek())
	}
	if err := s.h.act("undo", ""); err != nil || store.Digest(s.h.doc.Read().Doc) != before {
		t.Fatal("undo", err)
	}
}

func TestMotionVisibilityPeriods(t *testing.T) {
	step := store.Step{Motion: []store.MotionTrack{
		{Start: 100, End: 800, Spec: O{"kind": "fade", "targets": []any{"a", "b"}, "staggerMs": 100.}},
		{Start: 800, End: 1100, Spec: O{"kind": "fadeOut", "targets": []any{"b"}}},
		{Start: 1200, End: 1600, Spec: O{"kind": "float", "targets": []any{"b"}}},
		{Start: 200, End: 800, Spec: O{"kind": "keyframes", "targets": []any{"c"}, "property": "visible", "ease": "linear", "keys": []any{O{"t": 0., "value": true}, O{"t": .5, "value": false}, O{"t": 1., "value": true}}}},
	}}
	periods := objectVisibility(step, 150, 1300)
	if !slices.Equal(periods["a"], []objectPeriod{{0, 1300}}) || !slices.Equal(periods["b"], []objectPeriod{{50, 950}, {1050, 1300}}) || !slices.Equal(periods["c"], []objectPeriod{{50, 350}, {650, 1300}}) {
		t.Fatal(periods)
	}
}
