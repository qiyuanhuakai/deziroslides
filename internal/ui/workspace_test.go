package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorkspaceProfiles(t *testing.T) {
	m := workbenchSlide("en")
	shell := New(m, func(k, v string) { t.Fatal("workspace issued a document command", k, v) })
	test := ui.NewTester(shell.View, 1320, 810)
	defer test.Close()
	test.Frame()
	base := shell.LayoutSnapshot()
	if base.Active != EditWorkspace || !shell.compactTimeline.Peek() {
		t.Fatal(base)
	}
	shell.LeftWidth.Set(192)
	shell.FoldLeft.Set(true)
	shell.inspectorHidden.Set(true)
	shell.setTimeline(false)
	test.Frame()
	custom := shell.LayoutSnapshot().Edit
	shell.SwitchWorkspace(MotionWorkspace)
	test.Frame()
	if shell.tab.Peek() != "motion" || shell.Navigation.Peek() != "treeNav" || shell.inspectorHidden.Peek() || shell.compactTimeline.Peek() || !test.HasText(m.T("trackTools")) {
		t.Fatal("motion layout", shell.LayoutSnapshot())
	}
	shell.tab.Set("layers")
	shell.panelWidth.Set(425)
	shell.LeftWidth.Set(305)
	test.Frame()
	motion := shell.LayoutSnapshot().Motion
	shell.SwitchWorkspace(ReviewWorkspace)
	test.Frame()
	if shell.Navigation.Peek() != "reviewNav" || !test.HasText(m.T("proposalEditor")) {
		t.Fatal("review layout", shell.LayoutSnapshot())
	}
	shell.SwitchWorkspace(EditWorkspace)
	test.Frame()
	if shell.LayoutSnapshot().Edit != custom || shell.compactTimeline.Peek() {
		t.Fatal("failed restore", shell.LayoutSnapshot())
	}
	shell.ResetWorkspace()
	test.Frame()
	saved := shell.LayoutSnapshot()
	if saved.Edit != base.Edit || saved.Motion != motion || saved.Review != base.Review {
		t.Fatal("reset affected other layouts", saved)
	}
	shell.ToggleFocus()
	test.Frame()
	if !shell.LayoutSnapshot().Equal(saved) || !shell.FocusMode.Peek() {
		t.Fatal("focus persisted")
	}
	bad := WorkspaceProfiles{Active: "bad", Edit: PanelLayout{LeftWidth: 900, RightWidth: float32(math.NaN()), Left: "reviewNav", Right: "missing"}}
	shell.RestoreWorkspaces(bad)
	test.Frame()
	want := base
	want.Edit.LeftWidth = 380
	if !shell.LayoutSnapshot().Equal(want) || shell.FocusMode.Peek() {
		t.Fatal("invalid layout not normalized", shell.LayoutSnapshot())
	}
}

func TestWorkspaceMenuAndFocus(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, density := range []string{"compact", "standard", "touch"} {
			t.Run(lang+"/"+density, func(t *testing.T) {
				m := workbenchSlide(lang)
				m.Density = density
				shell := New(m, func(k, v string) { t.Fatal("unexpected command", k, v) })
				w := ui.NewTester(shell.View, 1074, 630)
				defer w.Close()
				w.Frame()
				click := func(key string) {
					t.Helper()
					if err := w.Click(m.T(key)); err != nil {
						t.Fatal(key, err)
					}
					w.Frame()
				}
				click("workspaceMenu")
				click("workspace.motion")
				if shell.Workspace() != MotionWorkspace {
					t.Fatal("switch failed")
				}
				before := shell.LayoutSnapshot()
				w.Key(0, ui.KeyF6)
				w.Frame()
				if !shell.FocusMode.Peek() {
					t.Fatal("focus hotkey")
				}
				for _, k := range []string{"resizeInspector", "timeline", "workspaceMenu"} {
					if _, ok := w.Find(m.T(k)); ok {
						t.Fatal("found hidden control", k)
					}
				}
				for _, k := range []string{"exitFocus", "play", "closeWindow"} {
					r, ok := w.Find(m.T(k))
					if !ok || r.W < 20 || r.X < 0 || r.X+r.W > 1074 {
						t.Fatal(k, r)
					}
				}
				if b, ok := w.Find(m.T("exitFocus")); !ok || b.W != m.Metrics().Control || b.H != m.Metrics().Control {
					t.Fatal("compact focus toggle must stay square", b)
				}
				click("exitFocus")
				if shell.FocusMode.Peek() || !shell.LayoutSnapshot().Equal(before) {
					t.Fatal("focus lost prior layout")
				}
				shell.panelWidth.Set(447)
				w.Frame()
				click("workspaceMenu")
				click("resetWorkspace")
				if !before.Equal(shell.LayoutSnapshot()) {
					t.Fatal("reset failed", shell.LayoutSnapshot())
				}
			})
		}
	}
}

func TestWorkspaceReadOnlyFocus(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		m := workbenchSlide(lang)
		m.Density = "touch"
		m.ReadOnly = true
		m.Available = "v1.2.3"
		m.SourceKind = "git"
		shell := New(m, func(k, v string) { t.Fatal(k, v) })
		w := ui.NewTester(shell.View, 1074, 630)
		w.Frame()
		shell.ToggleFocus()
		w.Frame()
		for _, k := range []string{"readOnlyBadge", "exitFocus", "play", "closeWindow"} {
			b, ok := w.Find(m.T(k))
			if !ok || b.W < 20 || b.X < 0 || b.X+b.W > 1074 {
				t.Fatal(lang, k, b)
			}
		}
		w.Close()
	}
}

func TestWorkspaceReviewAcrossLegacyFile(t *testing.T) {
	book := workbenchSlide("en")
	legacy := *book
	legacy.PageID = ""
	shell := New(&legacy, func(k, v string) { t.Fatal(k, v) })
	shell.RestoreWorkspaces(WorkspaceProfiles{Active: ReviewWorkspace})
	view := ui.NewTester(shell.View, 1300, 830)
	defer view.Close()
	view.Frame()
	prefs := shell.LayoutSnapshot()
	if prefs.Review.Right != "reviewPanel" || view.HasText(book.T("proposalEditor")) {
		t.Fatal("legacy inspector overwrote the review layout", prefs)
	}
	for i := 0; i < 2; i++ {
		shell.Model.Set(book)
		view.Frame()
		if !view.HasText(book.T("proposalEditor")) || !shell.LayoutSnapshot().Equal(prefs) {
			t.Fatal("lost review tools", shell.LayoutSnapshot())
		}
		shell.Model.Set(&legacy)
		view.Frame()
		if view.HasText(book.T("proposalEditor")) || !shell.LayoutSnapshot().Equal(prefs) {
			t.Fatal("legacy", shell.LayoutSnapshot())
		}
	}
	if err := view.Click(book.T("layers")); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	shell.Model.Set(book)
	view.Frame()
	if shell.LayoutSnapshot().Review.Right != "properties" || shell.LayoutSnapshot().Review.Left != "treeNav" {
		t.Fatal("ignored explicit tab change")
	}
}
