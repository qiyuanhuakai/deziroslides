package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWorkspaceCustomProfiles(t *testing.T) {
	s := New(workbenchSlide("zh"), func(k, v string) { t.Fatal("unexpected action", k, v) })
	s.SwitchWorkspace(ReviewWorkspace)
	s.LeftWidth.Set(297)
	s.NavigatorRight.Set(true)
	base := s.LayoutSnapshot()
	for _, bad := range []string{"  ", "AI 审阅", "AI REVIEW", "a\nb", strings.Repeat("字", 25)} {
		if s.editWorkspace("saveWorkspace", bad) == "" || !s.LayoutSnapshot().Equal(base) {
			t.Fatal("bad name saved", bad)
		}
	}
	if err := s.editWorkspace("saveWorkspace", "  审稿   "); err != "" {
		t.Fatal(err)
	}
	first := s.LayoutSnapshot()
	if first.Active != "custom-1" || s.Workspace() != ReviewWorkspace || first.Custom[0].Layout != base.Review || first.Custom[0].Name != "审稿" {
		t.Fatal(first)
	}
	s.LeftWidth.Set(335)
	s.TimelineTop.Set(true)
	s.tab.Set("layers")
	if issue := s.editWorkspace("saveWorkspace", "查图层"); issue != "" {
		t.Fatal(issue)
	}
	if issue := s.editWorkspace("renameWorkspace", "审稿"); issue != "workspaceDuplicate" {
		t.Fatal(issue)
	}
	s.LeftWidth.Set(369)
	s.SwitchWorkspace("custom-1")
	if s.LeftWidth.Peek() != 335 || first.Custom[0].Layout.LeftWidth != 297 || s.Workspace() != ReviewWorkspace {
		t.Fatal("layouts not independent", s.LayoutSnapshot(), first)
	}
	s.ResetWorkspace()
	if s.LayoutSnapshot().Custom[0].Layout != defaultsFor(ReviewWorkspace) {
		t.Fatal("reset")
	}
	if s.editWorkspace("deleteWorkspace", "") != "" || s.Workspace() != ReviewWorkspace || s.LayoutSnapshot().Review != base.Review {
		t.Fatal("deleting changed template")
	}
	settings := s.LayoutSnapshot()
	settings.Active = "custom-2"
	settings.Custom = append(settings.Custom, NamedWorkspace{ID: "saveWorkspace", Name: "collision", Base: EditWorkspace}, NamedWorkspace{ID: "custom-3", Base: "missing", Name: "unknown"}, settings.Custom[0])
	s.RestoreWorkspaces(settings)
	if after := s.LayoutSnapshot(); len(after.Custom) != 1 || after.Custom[0].Layout.LeftWidth != 369 || after.Active != "custom-2" {
		t.Fatal("invalid settings", after)
	}
	s.SwitchWorkspace("custom-1")
	if s.LayoutSnapshot().Active != "custom-2" {
		t.Fatal("missing ID changed layout")
	}
}

func TestWorkspaceNameDialog(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			m := workbenchSlide(lang)
			if lang == "en" {
				m.Density = "touch"
			}
			s := New(m, func(k, v string) { t.Fatal("dialog issued document command", k, v) })
			w := ui.NewTester(s.View, 1100, 645)
			defer w.Close()
			w.Frame()
			click := func(key string) {
				t.Helper()
				if err := w.Click(m.T(key)); err != nil {
					t.Fatal(key, err)
				}
				w.Frame()
				w.Advance(240 * time.Millisecond)
				w.Frame()
			}
			menu := func(key string) { t.Helper(); click("workspaceMenu"); click(key) }
			menu("workspace.motion")
			menu("dockAbove")
			menu("saveWorkspace")
			if !w.Focused(m.T("workspaceName")) {
				t.Fatal("text entry lacks initial focus", w.Texts())
			}
			w.Key(0, ui.KeyEnter)
			w.Frame()
			if !w.HasText(m.T("workspaceNameError")) {
				t.Fatal("invalid name", w.Texts())
			}
			w.Type("Timing")
			click("yes")
			b := s.LayoutSnapshot()
			if len(b.Custom) != 1 || b.Custom[0].Name != "Timing" || b.Active != b.Custom[0].ID || !b.Custom[0].Layout.TimelineTop {
				t.Fatal("not saved", b, w.Texts())
			}
			menu("workspace.edit")
			menu("Timing")
			if s.Workspace() != MotionWorkspace || !s.TimelineTop.Peek() {
				t.Fatal("switch back", s.LayoutSnapshot())
			}
			menu("renameWorkspace")
			w.Key(ui.Ctrl, ui.KeyA)
			w.Type("Timing 2")
			w.Key(0, ui.KeyEnter)
			w.Advance(260 * time.Millisecond)
			w.Frame()
			if s.LayoutSnapshot().Custom[0].Name != "Timing 2" || s.workspaceDialog.Peek() {
				t.Fatal("rename", s.LayoutSnapshot(), w.Texts())
			}
			menu("deleteWorkspace")
			click("cancel")
			if len(s.LayoutSnapshot().Custom) != 1 {
				t.Fatal("cancel deleted profile")
			}
			menu("deleteWorkspace")
			click("delete")
			if after := s.LayoutSnapshot(); len(after.Custom) != 0 || after.Active != MotionWorkspace || !after.Motion.TimelineTop {
				t.Fatal("delete", after)
			}
		})
	}
}

func TestWorkspaceLongMenu(t *testing.T) {
	for _, density := range []string{"compact", "standard", "touch"} {
		t.Run(density, func(t *testing.T) {
			m := workbenchSlide("en")
			m.Density = density
			shell := New(m, func(k, v string) { t.Fatal("unexpected document command", k) })
			for i := 0; i < 25; i++ {
				if err := shell.editWorkspace("saveWorkspace", "Layout "+string(rune('A'+i))); err != "" {
					t.Fatal(err)
				}
			}
			w := ui.NewTester(shell.View, 1074, 630)
			defer w.Close()
			w.SetSystemMenus(true)
			w.Frame()
			if err := w.Click(m.T("workspaceMenu")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			r, ok := w.Find(m.T("workspace.edit"))
			if !ok || r.Y < 0 || w.SystemMenu() != nil {
				t.Fatal("menu position", r)
			}
			for range 11 {
				w.Scroll(r.Center(), 0, 183)
				w.Frame()
			}
			last, ok := w.Find(m.T("deleteWorkspace"))
			if !ok || last.Y+last.H > 630 || last.Y < 0 {
				t.Fatal("last row not visible", r, last)
			}
			if err := w.Click(m.T("deleteWorkspace")); err != nil || !shell.workspaceDialog.Peek() {
				t.Fatal("cannot open last row", err, last)
			}
			w.Key(0, ui.KeyEscape)
			w.Frame()
			if shell.workspaceDialog.Peek() || len(shell.LayoutSnapshot().Custom) != 25 {
				t.Fatal("cancel failed")
			}
		})
	}
}
