package main

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func branchDoc() O {
	d := timeDoc()
	s := store.Find(d, "scenes", "s1")
	d["variables"] = []any{O{"id": "offset", "type": "number", "initial": 114.}}
	s["bindings"] = []any{O{"targetId": "headline", "property": "x", "expr": O{"var": "offset"}}}
	s["events"] = []any{O{"id": "place", "on": O{"type": "key", "key": "a"}, "actions": []any{O{"type": "setVariable", "variableId": "offset", "value": 351.}}}}
	return d
}
func TestBranchClock(t *testing.T) {
	e, w := nativeEditorTest(t, branchDoc(), "zh", 1490, 920)
	h := e.h
	act := func(k, v string) {
		t.Helper()
		if err := h.act(k, v); err != nil {
			t.Fatal(k, err)
		}
		w.Frame()
	}
	act("seek", "1")
	rev := e.cv.Revision
	base := store.Digest(h.doc.Read().Doc)
	opts := O{"simulate": true, "preview": true, "interactions": []O{{"type": "key", "key": "a"}}}
	f, err := e.eval.Sample(1, 6200, opts)
	if err != nil || canEditBranch(f) || store.Obj(f.Preview["variables"])["offset"] != 351. {
		t.Fatal(err, f.Preview)
	}
	opts["captureSimulation"] = true
	f, err = e.eval.Sample(1, 6200, opts)
	if err != nil || !canEditBranch(f) {
		t.Fatal(err, f.Preview)
	}
	if err = e.editBranchAt(f, rev); err != nil {
		t.Fatal(err, f.Preview)
	}
	check := func(ms int, want float64, content string) {
		t.Helper()
		w.Frame()
		o := e.stateAt().Elements["headline"]
		if e.clock.ms != ms || store.Num(o["x"], 0) != want || store.Str(o["content"]) != content || e.frame.ByID("headline").Text != content {
			t.Fatal(e.clock.ms, ms, o, content, e.clock.branch, e.problem)
		}
	}
	check(6200, 351, "Complete")
	e.choose([]string{"headline"})
	if !e.seekMoment(2260) {
		t.Fatal("seek")
	}
	check(2260, 351, "First")
	if !e.seekMoment(6200) {
		t.Fatal("seek")
	}
	check(6200, 351, "Complete")
	saveNativeUI(t, w, "branch-zh")
	act("seek", "2")
	if e.clock.branch != nil {
		t.Fatal("branch crossed step")
	}
	act("seek", "1")
	check(6200, 351, "Complete")
	if store.Digest(h.doc.Read().Doc) != base || rev != e.cv.Revision {
		t.Fatal("navigation changed document")
	}
	act("patch", jsonText(O{"revision": rev, "patches": O{"headline": O{"content": "Revised"}}}))
	check(6200, 351, "Revised")
	if store.Num(h.doc.Read().Book.Scenes["s1"].At(1).S.Elements["headline"]["x"], 0) != 114 {
		t.Fatal("simulation baked into document")
	}
	act("undo", "")
	check(6200, 351, "Complete")
	if err := w.Click(h.prefs.T("branchLeave")); err != nil {
		t.Fatal(err, w.Texts())
	}
	check(6200, 114, "Complete")
	act("redo", "")
	check(6200, 114, "Revised")
	if e.clock.branch != nil || e.editBranchAt(f, rev) == nil {
		t.Fatal("restored stale state")
	}
	if f, err = e.eval.Sample(1, math.Inf(1), O{"preview": true, "simulate": true}); err != nil || store.Obj(f.Preview["variables"])["offset"] != 114. {
		t.Fatal("trial inherited state", err)
	}
}
func TestBranchStaticTrialAndSubscene(t *testing.T) {
	doc := branchDoc()
	s := store.Find(doc, "scenes", "s1")
	s["steps"] = []any{}
	recAt(store.List(doc["variables"]), 0)["scope"] = "session"
	s["events"] = append(store.List(s["events"]), O{"id": "open", "on": O{"type": "key", "key": "b"}, "actions": []any{O{"type": "openScene", "sceneId": "child"}}})
	doc["scenes"] = append(store.List(doc["scenes"]), O{"id": "child", "base": O{"elements": []any{O{"id": "caption", "type": "text", "content": "Detail", "x": 200., "y": 100., "w": 380., "h": 70.}}}, "steps": []any{}})
	e, w := nativeEditorTest(t, doc, "en", 1480, 980)
	h := e.h
	h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	w.Frame()
	rev := e.cv.Revision
	trial := func(child bool) {
		t.Helper()
		e.seq.toggle(1)
		w.Frame()
		w.Key(0, ui.KeyA)
		w.Frame()
		if child {
			w.Key(0, ui.KeyB)
			w.Frame()
		}
		if err := w.Click(h.prefs.T("branchUse")); err != nil {
			t.Fatal(err, e.frame.Preview, w.Texts())
		}
		w.Frame()
		if !e.inTime() || e.cv.Index != 0 || e.clock.branch == nil || e.previewing.Peek() || !strings.Contains(e.clock.branch.label, "offset = 351") || e.cv.Revision != rev {
			t.Fatal(e.clock.branch, e.cv.Index, e.problem, e.hint.Peek(), e.seq.notice.Peek())
		}
	}
	trial(false)
	e.choose([]string{"headline"})
	w.Frame()
	if store.Num(e.stateAt().Elements["headline"]["x"], 0) != 351 {
		t.Fatal("lost static binding")
	}
	saveNativeUI(t, w, "branch-en")
	e.resetBranch()
	w.Frame()
	if e.inTime() || e.clock.branch != nil || e.stateAt().Elements["headline"]["x"] != 114. {
		t.Fatal("failed reset")
	}
	trial(true)
	if h.sceneID != "child" || e.frame.ByID("caption") == nil || len(store.List(e.clock.branch.state["stack"])) > 0 {
		t.Fatal("nested branch", h.sceneID, e.clock.branch)
	}
}
func TestBranchForm(t *testing.T) {
	e, w := nativeEditorTest(t, branchDoc(), "en", 1340, 886)
	d := openTestForm(t, w, e, "simulateEvents", nil)
	if err := w.Click(d.T("next")); err != nil {
		t.Fatal(err)
	}
	waitForm(t, w, d)
	if err := w.Click(d.T("branchUse")); err != nil {
		t.Fatal(err, w.Texts())
	}
	w.Frame()
	if e.cv.Index != 1 || e.clock.branch == nil || !e.inTime() {
		t.Fatal(e.cv.Index, e.clock.branch, e.problem, e.hint.Peek())
	}
}

func TestBranchIsolation(t *testing.T) {
	e, _ := nativeEditorTest(t, branchDoc(), "en", 1330, 816)
	v := *e.cv
	v.Index = 1
	at := timeKey(&v)
	c := editClock{editMoment: editMoment{address: at, enabled: true, ms: 250}, saved: map[timeAddress]editMoment{}}
	stale := &editBranch{stamp: branchStamp(&v), state: O{"index": 2., "local": O{"step": 2.}}}
	c.branches = map[timeAddress]*editBranch{at: stale}
	c.prepare(&v, nil)
	if c.branch == nil || store.Num(c.branch.state["index"], 0) != 1 || store.Num(store.Obj(c.branch.state["local"])["step"], 0) != 1 || store.Num(store.Obj(stale.state["local"])["step"], 0) != 2 {
		t.Fatal("failed to rebase", c.branch, stale)
	}
	other := branchDoc()
	store.Find(other, "scenes", "s1")["events"] = []any{}
	plan, err := store.Compile(other)
	if err != nil {
		t.Fatal(err)
	}
	v.Plan, err = plan.InspectScene("s1")
	if err != nil {
		t.Fatal(err)
	}
	c.prepare(&v, nil)
	if c.branch != nil || len(c.branches) != 0 || c.ms != 250 {
		t.Fatal("stale simulation after event definition changed")
	}
}
