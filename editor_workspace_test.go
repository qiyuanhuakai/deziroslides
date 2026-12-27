package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func TestWorkspacePersistence(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prefs", "workspaces.json")
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1320, 805)
	shell := e.h.shell
	flush := bindWorkspaceFile(shell, file)
	w.Advance(500 * time.Millisecond)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("saved before change")
	}
	shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	e.thumbWidth.Set(296)
	e.thumbWidth.Set(284)
	shell.Navigation.Set("linksNav")
	w.Frame()
	w.Advance(450 * time.Millisecond)
	w.Frame()
	data, err := os.ReadFile(file)
	var saved desktop.WorkspaceProfiles
	if err != nil || json.Unmarshal(data, &saved) != nil || !saved.Equal(shell.LayoutSnapshot()) || saved.Motion.LeftWidth != 284 || saved.Motion.Left != "linksNav" {
		t.Fatal(err, string(data), shell.LayoutSnapshot())
	}
	if strings.Contains(string(data), "document") || strings.Contains(string(data), e.h.doc.Read().DocumentID()) && e.h.doc.Read().DocumentID() != "" {
		t.Fatal("private data in layout")
	}
	// A custom profile and its dock positions survive a cold start. Do
	// not store focus, a search query or the current document state.
	if err := w.Click(e.h.prefs.T("workspaceMenu")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if err := w.Click(e.h.prefs.T("saveWorkspace")); err != nil {
		t.Fatal(err)
	}
	w.Advance(250 * time.Millisecond)
	w.Frame()
	w.Type("My layout")
	w.Key(0, ui.KeyEnter)
	w.Advance(240 * time.Millisecond)
	w.Frame()
	if len(shell.LayoutSnapshot().Custom) != 1 {
		t.Fatal(w.Texts())
	}
	e.navFilter.Set("DoNotPersistThisQuery")
	shell.NavigatorRight.Set(true)
	shell.TimelineTop.Set(true)
	e.collapsed.Set(true)
	shell.ToggleFocus()
	w.Frame()
	flush()
	next := desktop.New(e.h.model(), func(string, string) {})
	bindWorkspaceFile(next, file)
	if !next.LayoutSnapshot().Equal(shell.LayoutSnapshot()) || next.FocusMode.Peek() || !next.FoldLeft.Peek() {
		t.Fatal("saved layout", next.LayoutSnapshot())
	}
	data, err = os.ReadFile(file)
	if err != nil || strings.Contains(string(data), "DoNotPersistThisQuery") || !next.TimelineTop.Peek() || !next.NavigatorRight.Peek() {
		t.Fatal(err, string(data))
	}
	if err := os.WriteFile(file, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	fresh := desktop.New(e.h.model(), func(string, string) {})
	bindWorkspaceFile(fresh, file)
	if fresh.Workspace() != desktop.EditWorkspace || fresh.FoldLeft.Peek() {
		t.Fatal("invalid settings did not fall back")
	}
}

func TestWorkspaceEditing(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			d, _ := store.NewExample("flow", lang, "")
			e, w := nativeEditorTest(t, d, lang, 1410, 884)
			h := e.h
			shell := h.shell
			if err := h.act("seek", "1"); err != nil {
				t.Fatal(err)
			}
			e.choose([]string{"title"})
			w.Frame()
			before, rev := store.Digest(h.doc.Read().Doc), h.doc.Read().Revision
			e.setPan(editorZoom{scale: 1.12})
			zoom := e.pan
			click := func(key string) {
				t.Helper()
				if err := w.Click(h.prefs.T(key)); err != nil {
					t.Fatal(err)
				}
				w.Frame()
				w.Frame()
			}
			saveNativeUI(t, w, "workspace-edit-"+lang)
			initial := e.plane.Bounds()
			click("workspaceMenu")
			click("workspace.motion")
			if shell.Workspace() != desktop.MotionWorkspace || !w.HasText(h.prefs.T("navCurrent")) || !w.HasText(h.prefs.T("keyframeTools")) {
				t.Fatal("motion panels", w.Texts())
			}
			saveNativeUI(t, w, "workspace-motion-"+lang)
			click("collapsePages")
			if !e.collapsed.Peek() || w.HasText(h.prefs.T("navCurrent")) {
				t.Fatal("rail did not collapse")
			}
			click("expandPages")
			if !w.HasText(h.prefs.T("navCurrent")) {
				t.Fatal("tree lost after restoring sidebar")
			}
			click("trackTools")
			if d := e.dialog.Peek(); d == nil || d.kind != "timeEditor" {
				t.Fatal("tracks action")
			} else {
				d.dismiss()
			}
			w.Advance(270 * time.Millisecond)
			w.Frame()
			w.Key(0, ui.KeyF6)
			w.Frame()
			w.Frame()
			area := e.plane.Bounds()
			if !shell.FocusMode.Peek() || area.W <= initial.W || area.H <= initial.H {
				t.Fatal("focus did not reclaim space", area, initial)
			}
			saveNativeUI(t, w, "workspace-focus-"+lang)
			w.Key(0, ui.KeyEscape)
			w.Frame()
			if shell.FocusMode.Peek() {
				t.Fatal("focus did not exit")
			}
			click("workspaceMenu")
			if err := w.Click(h.prefs.T("enterFocus") + "    F6"); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Advance(240 * time.Millisecond)
			w.Frame()
			if !shell.FocusMode.Peek() {
				t.Fatal("focus menu")
			}
			w.Key(0, ui.KeyEscape)
			w.Frame()
			if shell.FocusMode.Peek() {
				t.Fatal("menu focus did not return to canvas")
			}
			click("workspaceMenu")
			click("workspace.edit")
			if e.pan != zoom || h.index != 1 || !slices.Equal(e.selection, []string{"title"}) || rev != h.doc.Read().Revision || store.Digest(h.doc.Read().Doc) != before {
				t.Fatal("editing changed", h.index, e.selection, e.pan)
			}
		})
	}
}

// Keep the public editor screenshots reproducible using only built-in data.
func TestWorkspaceAuthoringView(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			d, err := store.NewExample("flow", lang, "")
			if err != nil {
				t.Fatal(err)
			}
			e, w := nativeEditorTest(t, d, lang, 1480, 943)
			if err = e.h.act("seek", "2"); err != nil {
				t.Fatal(err)
			}
			e.choose([]string{"part2"})
			w.Frame()
			w.Advance(350 * time.Millisecond)
			w.Frame()
			if !slices.Equal(e.selection, []string{"part2"}) || e.h.index != 2 {
				t.Fatal("target", e.selection, e.h.index)
			}
			saveNativeUI(t, w, "authoring-"+lang)
		})
	}
}

func TestWorkspaceSplitters(t *testing.T) {
	e, w := nativeEditorTest(t, store.NewPresentation(), "zh", 1400, 860)
	p := e.h.prefs
	shell := e.h.shell
	for _, key := range []string{desktop.MotionWorkspace, desktop.ReviewWorkspace, desktop.EditWorkspace} {
		shell.SwitchWorkspace(key)
		w.Frame()
		before := shell.LayoutSnapshot()
		for _, name := range []string{"resizePages", "resizeInspector"} {
			grip := func() ui.Point {
				b, ok := w.Find(p.T(name))
				if !ok {
					t.Fatal(name)
				}
				return b.Center()
			}
			start := grip()
			end := start
			if name == "resizePages" {
				end.X += 42
			} else {
				end.X -= 42
			}
			w.Drag(start, end)
			w.Frame()
			if shell.LayoutSnapshot().Equal(before) {
				t.Fatalf("%s %s did not resize", key, name)
			}
			at := grip()
			w.PressButton(at, 0, 2)
			w.ReleaseButton(at, 0)
			w.Frame()
			if after := shell.LayoutSnapshot(); !after.Equal(before) {
				t.Fatal("splitter did not restore its workspace width", key, name, before, after)
			}
		}
	}
}

func TestWorkspaceDocking(t *testing.T) {
	d, _ := store.NewExample("flow", "zh", "")
	e, w := nativeEditorTest(t, d, "zh", 1390, 850)
	p := e.h.prefs
	shell := e.h.shell
	if err := e.h.act("seek", "2"); err != nil {
		t.Fatal(err)
	}
	e.choose([]string{"part2"})
	w.Frame()
	old := shell.LayoutSnapshot()
	before := store.Digest(e.h.doc.Read().Doc)
	click := func(key string) {
		t.Helper()
		if err := w.Click(p.T(key)); err != nil {
			t.Fatal(key, err)
		}
		w.Frame()
		w.Frame()
	}
	for _, key := range []string{"dockRight", "dockAbove"} {
		click("workspaceMenu")
		click(key)
	}
	at := func(key string) ui.Point {
		t.Helper()
		b, ok := w.Find(p.T(key))
		if !ok {
			t.Fatal(key, w.Texts())
		}
		return b.Center()
	}
	stage := e.plane.Bounds()
	if at("resizeInspector").X > stage.X || at("resizePages").X < stage.X+stage.W || at("collapseTimeline").Y > stage.Y {
		t.Fatal("dock", at("resizeInspector"), at("resizePages"), at("collapseTimeline"), stage)
	}
	saveNativeUI(t, w, "workspace-dock")
	for _, key := range []string{"resizeInspector", "resizePages"} {
		a := at(key)
		b := a
		b.X += 34
		w.Drag(a, b)
		w.Frame()
		if c := at(key); c.X < a.X+28 || c.X > a.X+38 {
			t.Fatal("dragged in the wrong direction", key, a, c)
		}
	}
	custom := shell.LayoutSnapshot()
	shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	if shell.NavigatorRight.Peek() || shell.TimelineTop.Peek() {
		t.Fatal("docking leaked")
	}
	shell.SwitchWorkspace(desktop.EditWorkspace)
	w.Frame()
	if !shell.LayoutSnapshot().Equal(custom) || !slices.Equal(e.selection, []string{"part2"}) || e.h.index != 2 {
		t.Fatal("dock changed state", shell.LayoutSnapshot(), e.selection, e.h.index)
	}
	shell.ResetWorkspace()
	w.Frame()
	if !shell.LayoutSnapshot().Equal(old) || store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("reset or document", shell.LayoutSnapshot(), old)
	}
}

func TestWorkspacePathEditor(t *testing.T) {
	d := gestureFixture(t)
	sc := store.Find(d, "scenes", "s1")
	move := O{"kind": "path", "id": "move", "version": 1., "targets": []any{"A"}, "path": []any{O{"x": 200., "y": 200., "t": 0.}, O{"x": 380., "y": 235., "t": 1.}}}
	earlier := O{"kind": "indicate", "id": "highlight", "version": 1., "targets": []any{"A"}}
	sc["steps"] = []any{O{"id": "one", "ops": []any{}, "motion": []any{earlier}}, O{"id": "two", "ops": []any{}, "motion": []any{move}}}
	rows := []any{O{"step": "one", "action": earlier}, O{"step": "two", "action": move}}
	if initialMotionRow(rows, []string{"A"}, "", "one", true) != 1 || initialMotionRow(rows, []string{"A"}, "highlight", "two", true) != 0 || initialMotionRow(rows, []string{"B"}, "", "one", true) != -1 {
		t.Fatal("wrong target")
	}
	e, w := nativeEditorTest(t, d, "zh", 1340, 920)
	e.choose([]string{"A"})
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	w.Frame()
	before := store.Digest(e.h.doc.Read().Doc)
	if err := w.Click(e.h.prefs.T("keyframeTools")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Advance(260 * time.Millisecond)
	w.Frame()
	dialog := e.dialog.Peek()
	if dialog == nil || dialog.kind != "motionAdvanced" || !w.HasText(e.h.prefs.T("fx.path")) {
		t.Fatal("path controls unavailable", w.Texts())
	}
	if dialog.previewStop == nil || dialog.previewStop.Peek() != "two" || !w.HasText("02   two") {
		t.Fatal("preview step", w.Texts())
	}
	first := dialog.effectName("indicate") + " · 甲乙 · A"
	if _, ok := w.Find(first); !ok {
		t.Fatal("rich-text track label", first, w.Texts())
	}
	saveNativeUI(t, w, "workspace-path")
	if err := w.Click(first); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	w.Frame()
	if !w.HasText("01   one") || dialog.previewStop.Peek() != "one" {
		t.Fatal("preview did not follow the track", w.Texts())
	}
	dialog.dismiss()
	w.Frame()
	if store.Digest(e.h.doc.Read().Doc) != before {
		t.Fatal("inspecting a path changed the document")
	}
}
