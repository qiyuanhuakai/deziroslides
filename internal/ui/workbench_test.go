package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func workbenchSlide(lang string) *Model {
	return &Model{Prefs: Prefs{Material: "flat", Language: lang, Dark: lang == "en"}, PageID: "page1", PageTitle: "North", PageNumber: 1, PageCount: 3, Title: "Travel", Background: "#f3f5f7", Layout: "blank", Scope: "global", Cards: []Card{{ID: "page"}}, Width: 1280, Height: 720}
}

func fieldBox(t *testing.T, w *ui.Tester, label string) ui.Rect {
	t.Helper()
	for _, v := range w.AccessAll() {
		if v.Name == label && v.Value != "" {
			return v.Bounds
		}
	}
	t.Fatal("missing field", label)
	return ui.Rect{}
}
func TestWorkbenchTitles(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			m := workbenchSlide(lang)
			var writes [][2]string
			shell := New(m, func(k, v string) { writes = append(writes, [2]string{k, v}) })
			w := ui.NewTester(shell.View, 1074, 630)
			defer w.Close()
			w.Frame()
			label := m.T("pageTitle")
			box := func() ui.Rect {
				return fieldBox(t, w, label)
			}
			original := box()
			focus := func(label string) {
				t.Helper()
				w.ClickAt(fieldBox(t, w, label).Center())
				w.Frame()
				if !w.Focused(label) {
					t.Fatal(label, "lost focus")
				}
			}
			focus(label)
			if r := box(); r.H <= original.H {
				t.Fatal("title editor did not expand", original, r)
			}
			w.Key(ui.Cmd, ui.KeyA)
			w.Type("Line 1")
			w.Key(0, ui.KeyEnter)
			w.Type("第二行")
			w.Frame()
			if len(writes) != 0 {
				t.Fatal("newline committed", writes)
			}
			w.Key(ui.Cmd, ui.KeyEnter)
			w.Frame()
			if len(writes) != 1 || writes[0] != [2]string{"pageTitle", "Line 1\n第二行"} || box().H != original.H {
				t.Fatal("multiline edit", writes, box())
			}
			focus(m.T("deckTitle"))
			w.Key(ui.Cmd, ui.KeyA)
			w.Type("Canceled")
			w.Key(0, ui.KeyEscape)
			w.Frame()
			if len(writes) != 1 {
				t.Fatal("cancel", writes)
			}
			focus(m.T("deckTitle"))
			w.Key(ui.Cmd, ui.KeyA)
			w.Type("World tour")
			w.Key(0, ui.KeyTab)
			w.Frame()
			if len(writes) != 2 || writes[1] != [2]string{"title", "World tour"} {
				t.Fatal("draft went to wrong field", writes)
			}
			focus(label)
			w.Type("old page")
			next := *m
			next.PageID = "page2"
			next.PageTitle = strings.Repeat("South ", 20)
			shell.Model.Set(&next)
			w.Frame()
			w.Key(0, ui.KeyTab)
			w.Frame()
			if len(writes) != 2 || box().H != original.H {
				t.Fatal("stale edit", writes, box())
			}
			for _, a := range w.AccessAll() {
				if a.Name == label && a.Value != "" && a.Value != next.PageTitle {
					t.Fatal("stale draft", a.Value)
				}
			}
		})
	}
}

func TestWorkbenchTabsAndColorChip(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			m := workbenchSlide(lang)
			var action, value string
			shell := New(m, func(k, v string) { action, value = k, v })
			w := ui.NewTester(shell.View, 1090, 670)
			defer w.Close()
			w.Frame()
			if err := w.Click(m.T("motion")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			for _, key := range []string{"properties", "motion"} {
				if key == "properties" {
					w.Key(0, ui.KeyLeft)
				} else {
					w.Key(0, ui.KeyRight)
				}
				w.Frame()
				if shell.tab.Peek() != key {
					t.Fatal("arrow navigation", shell.tab.Peek(), key)
				}
			}
			if err := w.Click(m.T("properties")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			label := m.T("background")
			w.ClickAt(fieldBox(t, w, label).Center())
			w.Key(ui.Cmd, ui.KeyA)
			w.Type("#123abc")
			w.Key(0, ui.KeyEnter)
			w.Frame()
			if action != "background" || value != "#123abc" {
				t.Fatal(action, value)
			}
			next := *m
			next.Background = value
			shell.Model.Set(&next)
			w.Frame()
			chip := m.T("editColors") + " · " + label
			if err := w.Click(chip); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if err := w.Click(m.T("cancel")); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			if value != "#123abc" {
				t.Fatal("cancel", value)
			}
		})
	}
}
