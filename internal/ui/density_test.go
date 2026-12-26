package ui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorkbenchDensity(t *testing.T) {
	if (Prefs{}).EditorDensity() != "standard" || (Prefs{Density: "legacy"}).Metrics() != (Prefs{}).Metrics() {
		t.Fatal("default density")
	}
	for _, lang := range []string{"zh", "en"} {
		for i, d := range []string{"compact", "standard", "touch"} {
			t.Run(lang+"/"+d, func(t *testing.T) {
				m := workbenchSlide(lang)
				m.Available = "v1.2.3"
				m.SourceKind = "git"
				m.Title = strings.Repeat("Long title ", 25)
				m.Density = d
				base := m.Prefs
				base.Density = ""
				if !reflect.DeepEqual(m.CanvasTheme(), base.CanvasTheme()) {
					t.Fatal("density changed canvas colors")
				}
				var action, value string
				shell := New(m, func(k, v string) { action, value = k, v })
				w := ui.NewTester(shell.View, 1074, 630)
				defer w.Close()
				w.SetScale([]float32{1, 1.25, 1.5}[i])
				if lang == "en" {
					w.SetPreferences(ui.Preferences{HighContrast: true})
				}
				w.Frame()
				check := func(key string, h float32) ui.Rect {
					t.Helper()
					r, ok := w.Find(m.T(key))
					if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 1075 || r.Y+r.H > 631 || r.W < 18 || r.H < h-.8 {
						t.Fatalf("%s out of bounds or small: %v want height %g", key, r, h)
					}
					return r
				}
				height := m.Metrics().Control
				for _, k := range []string{"play", "closeWindow", "fromPage", "preview", "hideInspector", "text", "shape", "settings", "expandNotes"} {
					check(k, height)
				}
				if r := check("closeWindow", height); r.W < height-.5 {
					t.Fatal("window close target", r)
				}
				if r := fieldBox(t, w, m.T("pageTitle")); r.H < m.Metrics().Field-1 {
					t.Fatal("title control", r)
				}
				next := *m
				for i := 1; i <= 16; i++ {
					next.Cards = append(next.Cards, Card{ID: fmt.Sprint(i), Title: fmt.Sprintf("Cue %d", i)})
				}
				next.Index = 4
				next.Scope = "from-step"
				shell.Model.Set(&next)
				w.Frame()
				shell.panelWidth.Set(480)
				w.Frame()
				for _, k := range []string{"closeWindow", "preview", "current", "prev", "next", "add", "timelineTools", "hideInspector"} {
					check(k, height)
				}
				if err := w.Click(m.T("timelineTools")); err != nil {
					t.Fatal(err)
				}
				w.Frame()
				if err := w.Click(m.T("timeEditor")); err != nil || action != "author" || value != "timeEditor" {
					t.Fatal("time editor unreachable", err, action, value)
				}
			})
		}
	}
}

func TestDensityKeepsInspectorAndStepScroll(t *testing.T) {
	m := workbenchSlide("en")
	m.Index = 3
	for i := range 40 {
		id := fmt.Sprintf("item%d", i)
		m.Objects = append(m.Objects, Object{"id": id, "type": "shape", "name": id})
		m.Cards = append(m.Cards, Card{ID: id, Title: id})
	}
	shell := New(m, func(k, v string) {})
	shell.tab.Set("layers")
	w := ui.NewTester(shell.View, 1280, 790)
	defer w.Close()
	w.Frame()
	shell.inspectorScroll.ScrollTo(0, 306)
	shell.timeline.ScrollTo(217, 0)
	w.Frame()
	for _, d := range []string{"touch", "compact", "standard"} {
		next := *m
		next.Density = d
		next.Dark = !m.Dark
		shell.Model.Set(&next)
		w.Frame()
		w.Frame()
		if shell.tab.Peek() != "layers" || shell.inspectorScroll.Y() != 306 || shell.timeline.X() != 217 {
			t.Fatal(d, shell.tab.Peek(), shell.inspectorScroll.Y(), shell.timeline.X())
		}
		m = &next
	}
}

func TestDensityKeyboardAndReadOnly(t *testing.T) {
	m := workbenchSlide("en")
	m.ReadOnly = true
	m.Material = "glass"
	var shell *Shell
	shell = New(m, func(k, v string) {
		if k == "density" {
			next := *shell.Model.Peek()
			next.Density = v
			shell.Model.Set(&next)
		} else {
			t.Fatal("unexpected action", k)
		}
	})
	w := ui.NewTester(shell.View, 1090, 670)
	defer w.Close()
	w.Frame()
	if err := w.Click(m.T("settings")); err != nil {
		t.Fatal(err)
	}
	w.Frame()
	if err := w.Focus(m.T("density.standard")); err != nil {
		t.Fatal(err)
	}
	for i, d := range []string{"touch", "standard", "compact"} {
		key := ui.KeyLeft
		if i == 0 {
			key = ui.KeyRight
		}
		w.Key(0, key)
		w.Frame()
		w.Frame()
		if !w.Focused(m.T("density."+d)) || shell.Model.Peek().EditorDensity() != d {
			t.Fatal("density keyboard navigation", d, shell.Model.Peek().EditorDensity(), w.Focused(m.T("density."+d)))
		}
	}
	w.Key(0, ui.KeyEscape)
	w.Frame()
	if shell.settings.Peek() {
		t.Fatal("settings did not close")
	}
}

func TestDensityLongMenu(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			m := workbenchSlide(lang)
			m.Density = "touch"
			m.Material = "glass"
			var action string
			shell := New(m, func(k, v string) { action = k })
			w := ui.NewTester(shell.View, 1074, 630)
			defer w.Close()
			w.SetSystemMenus(true)
			w.Frame()
			if err := w.Click(m.T("motionMenu")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			r, ok := w.Find(m.T("motionEditor"))
			if !ok || r.H < 43 || w.SystemMenu() != nil {
				t.Fatal("touch menu", r)
			}
			for range 6 {
				w.Scroll(r.Center(), 0, 125)
				w.Frame()
			}
			if err := w.Click(m.T("current")); err != nil || action != "current" {
				t.Fatal("last action", err, action)
			}
		})
	}
}
