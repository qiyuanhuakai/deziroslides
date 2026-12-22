package ui

import (
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"testing"
)

func TestWorkspaceLayout(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, width := range []float32{1090, 1380} {
			m := &Model{Prefs: Prefs{Language: lang, Material: "flat"}, PageID: "page", PageTitle: "Long slide title for testing the inspector", Title: "An unusually long document title to test horizontal space", Routes: []string{"test"}, Cards: []Card{{ID: "page"}}, Width: 1280, Height: 720, Scope: "global", Transition: "fade", Layout: "blank", Background: "#ffffff", Objects: []Object{{"type": "text"}}}
			w := New(m, func(k, v string) {})
			a := ui.NewTester(w.View, width, 720)
			defer a.Close()
			a.Frame()
			if dir := os.Getenv("SLIDES_SHOTS"); dir != "" {
				f, err := os.Create(dir + "/layout-" + lang + map[bool]string{true: "-narrow"}[width == 1090] + ".png")
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, a.Image()); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
			for _, key := range []string{"closeWindow", "fromPage", "play", "preview", "hideInspector"} {
				r, ok := a.Find(m.T(key))
				if !ok || r.W < 20 || r.X+r.W > float32(width) || (key != "hideInspector" && r.Y > 48) {
					t.Fatal(lang, width, key, r)
				}
			}
			r, ok := a.Find(m.T("resizeInspector"))
			if !ok {
				t.Fatal("missing grip")
			}
			a.Drag(ui.Point{X: r.X + 3, Y: r.Y + 180}, ui.Point{X: r.X - 47, Y: r.Y + 180})
			a.Frame()
			resized := w.panelWidth.Peek()
			if resized <= defaultInspector {
				t.Fatal("did not resize", resized)
			}
			if err := a.Click(m.T("hideInspector")); err != nil {
				t.Fatal(err)
			}
			a.Frame()
			if a.HasText(m.T("pageTitle")) {
				t.Fatal("not hidden")
			}
			if err := a.Click(m.T("showInspector")); err != nil {
				t.Fatal(err)
			}
			a.Frame()
			if !a.HasText(m.T("pageTitle")) || w.panelWidth.Peek() != resized {
				t.Fatal("inspector lost state")
			}
		}
	}
}
