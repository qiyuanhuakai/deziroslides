package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"math"
	"slices"
	"testing"
)

func timeDoc() O {
	d := shapeDoc(O{"id": "headline", "type": "text", "x": 114., "y": 146., "w": 560., "h": 120., "content": "Base", "style": O{"fontSize": 30., "color": "#174486"}})
	step := O{"id": "generate", "title": "A title in motion", "minDurationMs": 10600.}
	key := func(id string, at, duration float64, set O) O {
		return O{"op_id": id, "action": "update", "targetId": "headline", "at": at, "set": set, "anim": O{"type": "morph", "duration": duration}}
	}
	step["ops"] = []any{
		key("first", 0, 0, O{"content": "Start"}),
		key("type", 2100, 0, O{"content": "First"}),
		key("color", 6600, 180, O{"style": O{"color": "#bf5015"}}),
		key("finish", 8900, 0, O{"content": "Last"}),
		key("complete", 2600, 0, O{"content": "Complete"}),
		key("size", 5440, 300, O{"style": O{"fontSize": 44.}}),
		O{"op_id": "enter", "at": 3000., "action": "create", "element": O{"id": "short", "type": "shape", "shape": "rect", "x": 118., "y": 350., "w": 470., "h": 30., "style": O{"bg": "#3697fc"}}, "anim": O{"type": "fade", "duration": 300.}},
		O{"op_id": "exit", "at": 6700., "targetId": "short", "action": "delete", "anim": O{"type": "fade", "duration": 300.}},
	}
	store.Find(d, "scenes", "s1")["steps"] = []any{step, O{"id": "next", "ops": []any{key("instant", 0, 0, O{"content": "Next"})}}}
	return d
}
func TestEditClockSampling(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		e, w := nativeEditorTest(t, timeDoc(), lang, 1510, 900)
		if err := e.h.act("seek", "1"); err != nil {
			t.Fatal(err)
		}
		w.Frame()
		stamp, rev := e.h.doc.HistoryStamp(), e.cv.Revision
		check := func(ms int, content string) {
			t.Helper()
			if !e.seekMoment(ms) || !e.inTime() || e.clock.ms != ms || e.seq.head != ms || e.stateAt().Elements["headline"]["content"] != content {
				t.Fatal(ms, content, e.stateAt().Elements["headline"], e.hint.Peek(), e.problem)
			}
			if n := e.frame.ByID("headline"); n == nil || n.Text != content {
				t.Fatal("frame", ms, n)
			}
		}
		check(0, "Start")
		check(2100, "First")
		check(6200, "Complete")
		e.choose([]string{"short"})
		w.Frame()
		if len(e.selection) != 1 || e.h.shell.Model.Peek().Selected[0] != "short" {
			t.Fatal("selection not bound to sampled frame")
		}
		saveNativeUI(t, w, "edit-clock-"+lang)
		check(7000, "Complete")
		if len(e.selection) != 0 || len(e.clock.focus) != 1 {
			t.Fatal("latent selection", e.selection, e.clock.focus)
		}
		check(6250, "Complete")
		if !slices.Equal(e.selection, []string{"short"}) {
			t.Fatal(e.selection)
		}
		e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
		w.Frame()
		if e.seq.head != 6250 {
			t.Fatal(e.seq.head)
		}
		e.h.shell.CollapseMotion()
		w.Frame()
		if e.clock.ms != 6250 || e.frame.ByID("short") == nil {
			t.Fatal("collapse reset clock")
		}
		if err := e.h.act("seek", "2"); err != nil {
			t.Fatal(err)
		}
		if e.inTime() {
			t.Fatal("leaked into other step")
		}
		check(0, "Next")
		if err := e.h.act("seek", "1"); err != nil {
			t.Fatal(err)
		}
		if !e.inTime() || e.clock.ms != 6250 || !slices.Equal(e.selection, []string{"short"}) {
			t.Fatal(e.clock.ms, e.selection)
		}
		check(10600, "Last")
		if ms, ok := e.visibleMoment("short", 7000); !ok || ms <= 3000 || ms >= 7000 {
			t.Fatal("not a visible time", ms, ok)
		}
		e.contentView()
		if e.inTime() || e.stateAt().Elements["headline"]["content"] != "Last" || e.h.doc.HistoryStamp() != stamp || e.cv.Revision != rev || e.h.doc.Read().Dirty {
			t.Fatal("navigation modified document")
		}
	}
}
func TestEditClockPointerAndKeys(t *testing.T) {
	e, w := nativeEditorTest(t, timeDoc(), "zh", 1280, 800)
	if err := e.h.act("seek", "1"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Frame()
	b := e.clock.rail.Bounds()
	if b.W <= 35 || b.H <= 10 {
		t.Fatal("ruler", b)
	}
	at := func(t float32) ui.Point { return ui.Point{X: b.X + 8 + (b.W-16)*t, Y: b.Y + b.H/2} }
	w.Drag(at(.15), at(.5))
	w.Frame()
	if !e.inTime() || math.Abs(float64(e.clock.ms-5300)) > 220 {
		t.Fatal(b, e.clock.ms)
	}
	w.KeyPress(0, ui.KeyHome)
	w.Frame()
	if e.clock.ms != 0 {
		t.Fatal(e.clock.ms)
	}
	w.KeyPress(ui.Shift, ui.KeyRight)
	w.Frame()
	if e.clock.ms != 2100 {
		t.Fatal(e.clock.ms, e.timePoints())
	}
	w.KeyPress(0, ui.KeyEnd)
	w.Frame()
	if e.clock.ms != 10600 {
		t.Fatal(e.clock.ms)
	}
	w.KeyPress(0, ui.KeyLeft)
	w.Frame()
	if e.clock.ms != 10583 {
		t.Fatal(e.clock.ms)
	}
	saveNativeUI(t, w, "edit-clock-1280")
}
func TestEditClockMath(t *testing.T) {
	for _, v := range []string{"6.2", "6.200 s", "6200ms"} {
		if ms, ok := readMilliseconds(v, 10600); !ok || ms != 6200 {
			t.Fatal(v, ms)
		}
	}
	for _, v := range []string{"", "-1", "NaN", "Inf", "10.601", "0.4.2"} {
		if _, ok := readMilliseconds(v, 10600); ok {
			t.Fatal(v)
		}
	}
	for _, fps := range []float64{24, 30, 60} {
		ms := 0
		for i := 0; i < int(fps); i++ {
			ms = frameTime(ms, 1, fps)
		}
		if ms != 1000 {
			t.Fatal("frame drift", fps, ms)
		}
	}
}

func TestEditClockFieldOrigins(t *testing.T) {
	e, w := nativeEditorTest(t, timeDoc(), "en", 1510, 900)
	h := e.h
	act := func(k, v string) {
		t.Helper()
		if err := h.act(k, v); err != nil {
			t.Fatal(k, err)
		}
		w.Frame()
	}
	act("seek", "1")
	e.seekMoment(6200)
	e.choose([]string{"headline"})
	before := store.Digest(h.doc.Read().Doc)
	sam := func(ms int, text string) {
		t.Helper()
		if !e.seekMoment(ms) || e.frame.ByID("headline").Text != text {
			t.Fatal(ms, text, e.stateAt().Elements["headline"], e.hint.Peek())
		}
	}
	act("patch", jsonText(O{"revision": e.cv.Revision, "patches": O{"headline": O{"content": "Revised"}}}))
	if e.clock.ms != 6200 || e.frame.ByID("headline").Text != "Revised" {
		t.Fatal("write did not remain at source")
	}
	sam(2130, "First")
	sam(2600, "Revised")
	sam(8900, "Last")
	act("undo", "")
	if e.clock.ms != 6200 || e.frame.ByID("headline").Text != "Complete" || store.Digest(h.doc.Read().Doc) != before {
		t.Fatal("undo", e.clock.ms, e.hint.Peek())
	}
	act("redo", "")
	if e.clock.ms != 8900 || !slices.Equal(e.selection, []string{"headline"}) {
		t.Fatal("redo", e.clock.ms, e.selection)
	}
	sam(6200, "Revised")
	act("style.fontSize", "55")
	if store.Obj(e.stateAt().Elements["headline"]["style"])["fontSize"] != 55. {
		t.Fatal("size source")
	}
	sam(5400, "Revised")
	if store.Obj(e.stateAt().Elements["headline"]["style"])["fontSize"] != 30. {
		t.Fatal("changed earlier value")
	}
	sam(5500, "Revised")
	before = store.Digest(h.doc.Read().Doc)
	if err := h.act("style.fontSize", "77"); err == nil || before != store.Digest(h.doc.Read().Doc) {
		t.Fatal("ambiguous interpolation wrote", err)
	}
	e.setWriteMode("timeTarget")
	act("style.fontSize", "66")
	sam(6200, "Revised")
	if store.Obj(e.stateAt().Elements["headline"]["style"])["fontSize"] != 66. {
		t.Fatal("wrong edited endpoint")
	}
	e.setWriteMode("timeSource")
	e.choose([]string{"short"})
	act("prop.x", "289")
	if e.stateAt().Elements["short"]["x"] != 289. {
		t.Fatal(e.stateAt().Elements["short"])
	}
	sam(3500, "Revised")
	if e.stateAt().Elements["short"]["x"] != 289. {
		t.Fatal("not written to the creation")
	}
}
func TestEditClockFromHere(t *testing.T) {
	d := timeDoc()
	step := store.Obj(store.List(store.Find(d, "scenes", "s1")["steps"])[0])
	step["ops"] = append(store.List(step["ops"]), O{"op_id": "relative", "action": "update", "targetId": "headline", "at": "<<+=150", "set": O{"y": 211.}, "anim": O{"type": "morph", "duration": 100.}})
	e, w := nativeEditorTest(t, d, "zh", 1350, 866)
	if err := e.h.act("seek", "1"); err != nil {
		t.Fatal(err)
	}
	e.seekMoment(6200)
	e.choose([]string{"headline"})
	e.setWriteMode("timeFrom")
	before := e.cv.Plan.At(1)
	if err := e.h.act("patch", jsonText(O{"revision": e.cv.Revision, "patches": O{"headline": O{"content": "Inserted"}}})); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	saveNativeUI(t, w, "clock-write")
	after := e.cv.Plan.At(1)
	if len(after.Tracks) != len(before.Tracks)+1 || before.Duration != after.Duration {
		t.Fatal("lost timing")
	}
	for i, a := range before.Tracks {
		b := after.Tracks[i]
		if a.OpID != b.OpID || a.Start != b.Start || a.End != b.End {
			t.Fatal(a, b)
		}
	}
	for _, tc := range []struct {
		ms   int
		text string
	}{{6199, "Complete"}, {6200, "Inserted"}, {8899, "Inserted"}, {8900, "Last"}} {
		if !e.seekMoment(tc.ms) || e.frame.ByID("headline").Text != tc.text {
			t.Fatal(tc, e.frame.ByID("headline").Text)
		}
	}
}

func TestEditClockOrdinaryFirstOpen(t *testing.T) {
	d := shapeDoc(O{"id": "label", "type": "text", "content": "Animate", "x": 50., "y": 90., "w": 120., "h": 70.})
	sc := store.Find(d, "scenes", "s1")
	cue := func(id, kind string) O {
		return O{"id": id, "ops": []any{}, "autoMotion": true, "enter": kind == "fade", "motion": []any{O{"kind": kind, "id": "motion" + id, "durationMs": 500., "version": 1., "targets": []any{"label"}}}}
	}
	sc["steps"] = []any{cue("one", "fade"), cue("two", "fadeOut")}
	e, w := nativeEditorTest(t, d, "en", 1280, 820)
	w.Frame()
	w.Frame()
	rev := e.cv.Revision
	if e.cv.Index != 0 || !e.cv.Plan.OrdinarySlide() || e.inTime() || clockIndex(e.cv) != 1 || !slices.Equal(e.timePoints(), []int{0, 500}) {
		t.Fatal(e.cv.Index, e.timePoints())
	}
	b := e.clock.rail.Bounds()
	if b.W < 60 || b.H <= 0 {
		t.Fatal("missing compact ruler", b)
	}
	e.preview()
	e.preview()
	w.Frame()
	if e.cv.Index != 0 || e.previewing.Peek() {
		t.Fatal("trial left the base view")
	}
	w.Drag(ui.Point{X: b.X + 10, Y: b.Y + b.H*.5}, ui.Point{X: b.X + b.W*.5, Y: b.Y + b.H*.5})
	w.Frame()
	if e.clock.field == nil || e.cv.Index != 1 || !e.inTime() || math.Abs(float64(e.clock.ms-250)) > 10 {
		t.Fatal("no effect chosen", e.cv.Index, e.clock.ms)
	}
	w.KeyPress(0, ui.KeyEnd)
	w.Frame()
	if e.clock.ms != 500 {
		t.Fatal(e.clock.ms)
	}
	e.timeCommand("timeStep/2")
	w.Frame()
	if e.cv.Index != 2 || !e.inTime() || e.clock.ms != 0 {
		t.Fatal(e.cv.Index, e.clock.ms)
	}
	e.timeCommand("timeStep/1")
	w.Frame()
	if e.clock.ms != 500 || e.cv.Index != 1 {
		t.Fatal("lost cue position", e.cv.Index, e.clock.ms)
	}
	e.contentView()
	if e.inTime() || e.cv.Revision != rev || e.h.doc.Read().Revision != rev {
		t.Fatal("navigation edited content")
	}
}
func TestEditClockCoincidentActions(t *testing.T) {
	d := timeDoc()
	step := recAt(store.List(store.Find(d, "scenes", "s1")["steps"]), 0)
	step["ops"] = append(store.List(step["ops"]), O{"action": "update", "targetId": "headline", "op_id": "same", "at": 2100., "set": O{"y": 89.}, "anim": O{"type": "morph", "duration": 0.}})
	e, w := nativeEditorTest(t, d, "zh", 1280, 820)
	if !e.seekMoment(2100) {
		t.Fatal("seek")
	}
	w.Frame()
	items := e.clockChoices(2100)
	if len(items) != 2 || items[0].ID != "timeOp/otype" || items[1].ID != "timeOp/osame" {
		t.Fatal(items)
	}
	e.timeCommand(items[1].ID)
	w.Frame()
	if e.seq.current() == nil || e.seq.current().id != "same" || e.clock.ms != 2100 {
		t.Fatal(e.seq.selected, e.clock.ms)
	}
}

func TestEditClockHiddenGuide(t *testing.T) {
	d := timeDoc()
	sc := store.Find(d, "scenes", "s1")
	step := store.Obj(store.List(sc["steps"])[0])
	step["ops"] = append(store.List(step["ops"]), O{"op_id": "hide", "action": "update", "targetId": "headline", "at": 0., "set": O{"visible": false}, "anim": O{"type": "morph", "duration": 0.}})
	e, w := nativeEditorTest(t, d, "zh", 1380, 826)
	e.do("seek", "1")
	if !e.seekMoment(4500) {
		t.Fatal(e.hint.Peek())
	}
	w.Frame()
	before := e.frame
	rev := e.cv.Revision
	e.locateInStep("headline", 4100)
	w.Frame()
	ghost := e.clock.ghost
	if ghost == nil || !ghost.hasBox || ghost.reason != "timeSelfHidden" || ghost.id != "headline" {
		t.Fatalf("%+v %s", ghost, e.hint.Peek())
	}
	if e.frame != before || e.cv.Revision != rev || e.clock.ms != 4500 || len(e.selection) != 0 || e.stateAt().Elements["headline"]["visible"] != false || e.h.doc.Read().Dirty {
		t.Fatal("helper changed the document, pose or hit test")
	}
	if uid, _ := e.closestSource("headline"); uid == "" {
		t.Fatal("no source action")
	}
	saveNativeUI(t, w, "hidden-helper")
	e.choose(nil)
	if e.clock.ghost != nil || len(e.clock.focus) != 0 {
		t.Fatal("clearing a latent selection failed")
	}
}
func TestEditClockFreezeAndScrub(t *testing.T) {
	e, w := nativeEditorTest(t, timeDoc(), "en", 1380, 826)
	e.do("seek", "1")
	w.Frame()
	if !e.seekMoment(4100) {
		t.Fatal("seek")
	}
	w.Frame()
	w.Frame()
	if e.clock.drawn.ms != 4100 {
		t.Fatal(e.clock.drawn.ms)
	}
	e.clock.playing = true
	if !e.drawMoment(7400) || e.frame.ByID("short") != nil {
		t.Fatal("newer sample")
	}
	p := e.tr().point(210, 365)
	e.pointer(ui.PointerEvent{Kind: ui.PointerPress, X: p.X, Y: p.Y})
	e.pointer(ui.PointerEvent{Kind: ui.PointerRelease, X: p.X, Y: p.Y})
	if e.clock.ms != 4100 || e.clock.playing || !slices.Equal(e.selection, []string{"short"}) {
		t.Fatal("hit not on last painted pose", e.clock.ms, e.selection)
	}
	b := e.clock.rail.Bounds()
	move := func(kind ui.PointerEventKind, frac float32) {
		e.rulerPointer(ui.PointerEvent{Kind: kind, X: 8 + frac*(b.W-16), Y: b.H / 2, Mods: ui.Alt})
	}
	move(ui.PointerPress, .1)
	for i := range 54 {
		move(ui.PointerMove, float32(i)/100)
	}
	if e.clock.pending == nil || e.clock.stats.Skipped < 50 {
		t.Fatal("uncoalesced", e.clock.stats)
	}
	move(ui.PointerRelease, .75)
	if e.clock.ms != 7950 || e.clock.pending != nil {
		t.Fatal("lost final coordinate", e.clock.ms)
	}
	move(ui.PointerPress, .3)
	move(ui.PointerCancel, .1)
	if e.clock.ms != 7950 || e.clock.pending != nil || e.clock.dragging {
		t.Fatal("cancel")
	}
	move(ui.PointerPress, .15)
	e.do("seek", "2")
	w.Frame()
	if e.inTime() || e.clock.pending != nil || e.clock.dragging || e.h.doc.Read().Dirty {
		t.Fatal("stale result")
	}
}

func TestEditClockInputGuards(t *testing.T) {
	e, w := nativeEditorTest(t, timeDoc(), "zh", 1380, 826)
	e.do("seek", "1")
	e.seekMoment(6200)
	e.editObject("headline")
	w.Frame()
	if e.text == nil || e.text.doc.Text().String() != "Complete" {
		t.Fatal("not editing sampled text")
	}
	e.text.doc.SetSelection(8, 8)
	w.Frame()
	rev := e.cv.Revision
	w.Compose("zhong", 5)
	w.Frame()
	if e.seekMoment(4000) || e.clock.ms != 6200 || e.cv.Revision != rev || e.text == nil || e.text.ime != "zhong" {
		t.Fatal("IME draft was lost", e.clock.ms, e.hint.Peek())
	}
	w.Compose("", 0)
	w.Type("中")
	w.Frame()
	if !e.seekMoment(4000) || e.cv.Revision != rev+1 || e.clock.ms != 4000 || e.frame.ByID("headline").Text != "Complete中" {
		t.Fatal("commit on seek", e.clock.ms, e.cv.Revision, e.hint.Peek(), e.frame.ByID("headline").Text)
	}
	e.editObject("headline")
	w.Frame()
	e.text.doc.SetSelection(0, 1)
	w.Frame()
	w.Type("X")
	w.Frame()
	expected := e.text.doc.Text().String()
	h := e.h
	_, err := h.changeScene(e.cv.Revision, h.sceneID, func(d O, _ *store.Plan) error {
		for _, v := range store.List(store.Find(d, "steps", "generate")["ops"]) {
			op := store.Obj(v)
			if op["op_id"] == "complete" {
				op["op_id"] = "substitute"
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	h.refresh()
	w.Frame()
	if e.seekMoment(5200) || e.clock.ms != 4000 || e.text == nil || e.text.doc.Text().String() != expected || e.hint.Peek() == "" {
		t.Fatal("overwrote new source", e.hint.Peek(), e.clock.ms)
	}
	e.cancelText()
	h.readonly = true
	h.refresh()
	if !e.seekMoment(4050) || h.act("prop.x", "373") == nil || e.clock.ms != 4050 {
		t.Fatal("read-only seek/edit")
	}
}
func TestEditClockStepIdentity(t *testing.T) {
	e, w := nativeEditorTest(t, timeDoc(), "en", 1360, 820)
	h := e.h
	e.do("seek", "1")
	e.seekMoment(6200)
	e.choose([]string{"short"})
	apply := func(change func([]any) []any) {
		t.Helper()
		_, err := h.changeScene(e.cv.Revision, h.sceneID, func(d O, _ *store.Plan) error { d["steps"] = change(store.List(d["steps"])); return nil })
		if err != nil {
			t.Fatal(err)
		}
		h.refresh()
		w.Frame()
	}
	pos := pagePosition{index: h.index, step: e.cv.Plan.ID(h.index)}
	apply(func(steps []any) []any { return append([]any{O{"id": "prep", "ops": []any{}}}, steps...) })
	if h.index != 2 || e.clock.ms != 6200 || e.clock.address.step != "generate" || h.positionIndex(pos, e.cv.Plan) != 2 || !slices.Equal(e.selection, []string{"short"}) {
		t.Fatal(h.index, e.clock.ms, e.clock.address, e.selection)
	}
	apply(func(steps []any) []any { return steps[:2] })
	apply(func(steps []any) []any { return steps[:1] })
	if h.index != 1 || e.inTime() || e.hint.Peek() != h.prefs.T("timeRemoved") {
		t.Fatal("dangling step", h.index, e.clock.ms, e.hint.Peek())
	}
}

func TestEditClockInheritance(t *testing.T) {
	e, w := nativeEditorTest(t, timeDoc(), "zh", 1410, 819)
	e.do("seek", "1")
	e.seekMoment(6200)
	e.choose([]string{"headline"})
	e.do("scope", "step-only")
	e.setWriteMode("timeFrom")
	h := e.h
	if err := h.act("prop.x", "321"); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if !e.seekMoment(6199) || store.Num(e.stateAt().Elements["headline"]["x"], 0) != 114 {
		t.Fatal("earlier pose changed")
	}
	if !e.seekMoment(6900) || store.Num(e.stateAt().Elements["headline"]["x"], 0) != 321 {
		t.Fatal("override not active")
	}
	stamp := h.doc.HistoryStamp()
	if err := h.act("style.fontSize", "52"); err == nil || h.doc.HistoryStamp() != stamp {
		t.Fatal("mixed scope override")
	}
	e.do("seek", "2")
	if !e.seekMoment(200) || store.Num(e.stateAt().Elements["headline"]["x"], 0) != 114 {
		t.Fatal("restore missing")
	}
	e.setWriteMode("timeFrom")
	if err := h.act("prop.x", "219"); err == nil || h.doc.HistoryStamp() != stamp {
		t.Fatal("silently discarded previous recovery")
	}
	e.do("seek", "1")
	e.choose([]string{"short"})
	if got := e.timeDragBlock(&editGesture{ids: []string{"short"}, mode: "move"}); got != "TEMP_ON_DELETE" {
		t.Fatal("late removal guard", got)
	}
}

func TestEditClockRejectsInvalidDraft(t *testing.T) {
	e, w := nativeEditorTest(t, timeDoc(), "en", 1350, 790)
	e.do("seek", "1")
	e.seekMoment(6150)
	w.Frame()
	field := e.clock.field
	field.Focus()
	w.Frame()
	e.clock.input.Set("19.900")
	w.Frame()
	e.clock.rail.Focus()
	w.Frame()
	if e.seekMoment(3200) || e.clock.ms != 6150 || e.clock.input.Peek() != "19.900" || !e.clock.typing {
		t.Fatal(e.clock.ms, e.clock.input.Peek(), e.hint.Peek())
	}
	if err := e.h.act("seek", "2"); err == nil || e.cv.Index != 1 {
		t.Fatal("navigation discarded invalid draft")
	}
	e.clock.input.Set("3197ms")
	field.Focus()
	w.Frame()
	w.KeyPress(0, ui.KeyEnter)
	w.Frame()
	if e.clock.ms != 3197 || e.clock.input.Peek() != "03.197" || e.clock.typing {
		t.Fatal(e.clock.ms, e.clock.input.Peek(), e.clock.typing)
	}
}
