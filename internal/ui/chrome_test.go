package ui

import (
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"testing"
)

func TestEditor(t *testing.T) {
	for _, material := range []string{"mica", "acrylic", "glass", "flat"} {
		for _, lang := range []string{"zh", "en"} {
			t.Run(material+lang, func(t *testing.T) {
				m := &Model{Prefs: Prefs{Material: material, Language: lang}, Scope: "from-step", Title: "路径与节点", Index: 1, Cards: []Card{{}, {Title: "探索邻接节点", Duration: 800, Note: "先观察选中的顶点，再沿亮起的边向前。"}, {Title: "扩展路径", Duration: 600}, {Title: "到达终点", Duration: 500}}, Objects: []Object{{"id": "vertex_A", "type": "shape", "shape": "ellipse", "x": 215, "y": 148, "w": 128, "h": 128, "style": Object{"color": "#FFFFFF", "bg": "#3057DF", "fontSize": 32}}}, Selected: []string{"vertex_A"}}
				var event string
				w := New(m, func(k, v string) { event = k })
				a := ui.NewTester(w.View, 1280, 780)
				defer a.Close()
				a.Frame()
				if dir := os.Getenv("SLIDES_SHOTS"); dir != "" {
					f, e := os.Create(dir + "/" + material + lang + ".png")
					if e != nil {
						t.Fatal(e)
					}
					if e = png.Encode(f, a.Image()); e != nil {
						t.Fatal(e)
					}
					f.Close()
				}
				if !a.HasText(m.T("geometry")) {
					t.Fatal(a.Texts())
				}
				if err := a.Click(m.T("motion")); err != nil {
					t.Fatal(err)
				}
				a.Frame()
				if !a.HasText(m.T("noMotion")) {
					t.Fatal(a.Texts())
				}
				if err := a.Click(m.T("add")); err != nil {
					t.Fatal(err)
				}
				if event != "add" {
					t.Error(event)
				}
				a.KeyPress(0, ui.KeyF5)
				if event != "play" {
					t.Error(event)
				}
				if err := a.Click(m.T("motionMenu")); err != nil {
					t.Fatal(err)
				}
				a.Frame()
				if err := a.Click(m.T("timeEditor")); err != nil || event != "author" {
					t.Fatal(err, event)
				}
			})
		}
	}
}
