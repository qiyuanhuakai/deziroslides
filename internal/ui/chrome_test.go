package ui

import (
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"testing"
)

func TestMediaInspector(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, kind := range []string{"image", "svg", "figure", "chart", "table", "code", "equation", "markdown", "citation", "reference"} {
			t.Run(lang+"/"+kind, func(t *testing.T) {
				item := Object{"id": "item", "type": "text", "x-kind": kind, "x": 32, "y": 26, "w": 285, "h": 170}
				m := &Model{Prefs: Prefs{Language: lang, Material: "flat"}, Scope: "global", PageID: "first", PageNumber: 1, PageCount: 1, Cards: []Card{{}}, Objects: []Object{item}, Selected: []string{"item"}}
				var event, value string
				w := New(m, func(k, v string) { event, value = k, v })
				a := ui.NewTester(w.View, 1090, 670)
				defer a.Close()
				a.Frame()
				name, action := kind, "editContent"
				if kind == "image" || kind == "svg" {
					name = "picture"
				}
				if name == "picture" || kind == "figure" {
					action = "editImage"
					if a.HasText(m.T("fontFamily")) || a.HasText(m.T("fontSize")) {
						t.Fatal("font controls on a selected picture")
					}
				}
				if !a.HasText(m.T(name)) || !a.HasText(m.T("geometry")) || icons[name] == nil {
					t.Fatal(name, a.Texts())
				}
				if err := a.Click(m.T(action)); err != nil || event != "author" || value != "editContent" {
					t.Fatal("edit selected", err, event, value)
				}
			})
		}
	}
}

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

func TestStaticSlideUsesAuthoringTools(t *testing.T) {
	for _, material := range []string{"flat", "glass", "mica", "acrylic"} {
		for _, lang := range []string{"zh", "en"} {
			for _, dark := range []bool{false, true} {
				m := &Model{Prefs: Prefs{Material: material, Language: lang, Dark: dark}, PageID: "first", PageNumber: 1, PageCount: 1, Cards: []Card{{ID: "first"}}, Scope: "global", Title: "A static page"}
				t.Run(material+"-"+lang+"-"+m.T("notes"), func(t *testing.T) {
					var action, value string
					shell := New(m, func(k, v string) { action, value = k, v })
					tester := ui.NewTester(shell.View, 1090, 670)
					defer tester.Close()
					tester.Frame()
					if _, ok := tester.Find(m.T("scope")); ok || tester.HasText(m.T("timeline")) {
						t.Fatal("static page exposed animation scope")
					}
					for _, pair := range [][2]string{{"staticImage", "image"}, {"table", "table"}, {"staticChart", "chart"}, {"equation", "equation"}, {"preview", "pagePreview"}, {"fromPage", "current"}} {
						r, ok := tester.Find(m.T(pair[0]))
						if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > 1090 || r.Y < 0 || r.Y+r.H > 670 {
							t.Fatal(pair[0], r)
						}
						if err := tester.Click(m.T(pair[0])); err != nil {
							t.Fatal(err)
						}
						if pair[1] == "current" && action != "current" || pair[1] != "current" && (action != "author" || value != pair[1]) {
							t.Fatal(pair[1], action, value)
						}
					}
					if err := tester.Click(m.T("addPageNote")); err != nil {
						t.Fatal(err)
					}
					tester.Frame()
					if shell.compactTimeline.Peek() || tester.HasText(m.T("base")) {
						t.Fatal("empty timeline in notes view")
					}
					if err := tester.Click(m.T("add")); err != nil {
						t.Fatal(err)
					}
					tester.Frame()
					if !tester.HasText(m.T("inheritPose")) {
						t.Fatal("missing next pose")
					}
					if err := tester.Click(m.T("blankStop")); err != nil || action != "add" {
						t.Fatal(err, action)
					}
					next := *m
					next.Cards = []Card{m.Cards[0], {ID: "after", Title: "Step 1"}}
					next.Index = 1
					next.Scope = "from-step"
					shell.Model.Set(&next)
					tester.Frame()
					if _, ok := tester.Find(m.T("scope")); !ok || !tester.HasText(m.T("timeline")) {
						t.Fatal("missing animation controls")
					}
				})
			}
		}
	}
}

func TestStepSlideInsertTools(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, density := range []string{"compact", "standard", "touch"} {
			t.Run(lang+"/"+density, func(t *testing.T) {
				m := workbenchSlide(lang)
				m.Density = density
				m.Cards = append(m.Cards, Card{ID: "cue"})
				m.Index, m.Scope = 1, "from-step"
				var action, value string
				shell := New(m, func(k, v string) { action, value = k, v })
				w := ui.NewTester(shell.View, 1500, 720)
				defer w.Close()
				w.Frame()
				if err := shell.editWorkspace("saveWorkspace", "WWWWWWWWWWWWWWWW"); err != "" {
					t.Fatal(err)
				}
				check := func(width float32, disabled bool) {
					t.Helper()
					w.Resize(width, 720)
					w.Frame()
					scope, ok := w.Find(m.T("scope"))
					if !ok || scope.W < 220 {
						t.Fatal("missing or compressed scope", scope)
					}
					right, ok := w.Find(m.T("hideInspector"))
					if !ok || right.X+right.W > width+.5 {
						t.Fatal("clipped inspector toggle", right, width)
					}
					if w.HasText("WWWWWWWWWWWWWWWW") {
						t.Fatal("workspace name should be shortened in the toolbar")
					}
					prev, _ := w.Find(m.T("shape"))
					for _, item := range [][2]string{{"staticImage", "image"}, {"table", "table"}, {"staticChart", "chart"}, {"equation", "equation"}} {
						name := m.T(item[0])
						button, ok := w.AccessNamed(name)
						r := button.Bounds
						if !ok || button.Disabled != disabled || r.W < m.Metrics().Control-.5 || r.X < prev.X+prev.W-.5 || r.X+r.W > scope.X || r.Center().Y != prev.Center().Y {
							t.Fatalf("%s at width %g: %v disabled=%v, previous=%v scope=%v", name, width, r, button.Disabled, prev, scope)
						}
						action, value = "", ""
						w.ClickAt(r.Center())
						w.Frame()
						if disabled && action != "" || !disabled && (action != "author" || value != item[1]) {
							t.Fatal(name, width, action, value)
						}
						prev = r
					}
				}
				for _, width := range []float32{1500, 1280, 1210, 1074} {
					check(width, false)
				}
				// Legacy canvases can share all other tool state with a
				// presentation. Switching back must restore the insert actions.
				legacy := *m
				legacy.PageID = ""
				shell.Model.Set(&legacy)
				w.Frame()
				if _, ok := w.Find(m.T("staticChart")); ok {
					t.Fatal("legacy canvas has no presentation data model")
				}
				shell.Model.Set(m)
				check(1074, false)
				next := *m
				next.Scope = "step-only"
				shell.Model.Set(&next)
				check(1074, true)
				locked := *m
				locked.ReadOnly = true
				shell.Model.Set(&locked)
				check(1500, true)
				base := *m
				base.Index, base.Scope = 0, "global"
				shell.Model.Set(&base)
				check(1500, false)
			})
		}
	}
}

func TestSwitchUpdatesNotesTitleAndTools(t *testing.T) {
	first := Model{Prefs: Prefs{Material: "flat", Language: "en"}, PageID: "p1", PageTitle: "North", PageNumber: 1, PageCount: 3, Title: "Travel", Layout: "blank", Scope: "global", Cards: []Card{{ID: "page", Note: "One"}}, Width: 1280, Height: 720}
	var got string
	shell := New(&first, func(k, v string) { got = k })
	test := ui.NewTester(shell.View, 1074, 630)
	defer test.Close()
	test.Frame()
	if err := test.Click("One"); err != nil {
		t.Fatal(err)
	}
	test.Frame()
	value := func(title string) bool {
		for _, entry := range test.AccessAll() {
			if entry.Name == first.T("pageTitle") && entry.Value == title {
				return true
			}
		}
		return false
	}
	second := first
	second.PageID, second.PageNumber, second.PageTitle = "p2", 2, "South"
	shell.Model.Set(&second)
	test.Frame()
	if shell.compactTimeline.Peek() || !test.HasText("2 / 3") || !value("South") || value("North") {
		t.Fatal(test.Texts())
	}
	third := second
	third.PageID, third.PageNumber, third.PageTitle = "p3", 3, "East"
	third.Undo = true
	third.Cards = []Card{{ID: "page", Note: "New notes"}}
	shell.Model.Set(&third)
	test.Frame()
	if shell.compactTimeline.Peek() || !test.HasText("3 / 3") || !value("East") || shell.note.Peek() != "New notes" {
		t.Fatal("stale notes", test.Texts())
	}
	if err := test.Click(first.T("undo")); err != nil || got != "undo" {
		t.Fatal(err, got)
	}
	fourth := third
	fourth.Objects = []Object{{"id": "u", "type": "shape", "x": 10., "y": 20., "w": 24., "h": 32.}, {"id": "v", "type": "shape", "x": 36., "y": 20., "w": 24., "h": 32.}}
	fourth.Selected = []string{"u", "v"}
	shell.Model.Set(&fourth)
	test.Frame()
	if err := test.Click(first.T("edge")); err != nil || got != "edge" {
		t.Fatal(err, got)
	}
	shell.Model.Set(&first)
	test.Frame()
	if !value("North") || !test.HasText("1 / 3") || shell.note.Peek() != "One" {
		t.Fatal(test.Texts())
	}
}

func TestInspectorPointSize(t *testing.T) {
	item := Object{"id": "title", "type": "text", "x": 24, "y": 16, "w": 380, "h": 145, "content": "<p>Title <span style=\"font-size:36px\">2</span></p>"}
	m := &Model{Prefs: Prefs{Language: "en", Material: "flat", FontUnit: "pt"}, Scope: "global", Cards: []Card{{}}, Objects: []Object{item}, Selected: []string{"title"}}
	var action, value string
	w := New(m, func(k, v string) { action, value = k, v })
	a := ui.NewTester(w.View, 1280, 800)
	defer a.Close()
	a.Frame()
	if err := a.Click(m.T("fontSize") + " · " + m.T("mixed")); err != nil {
		t.Fatal(err)
	}
	a.Frame()
	a.Type("21.375")
	a.KeyPress(0, ui.KeyEnter)
	if action != "style.fontSize" || value != "28.5" {
		t.Fatal(action, value)
	}
	a.Frame()
	if err := a.Click("pt"); err != nil || action != "fontUnit" || value != "px" {
		t.Fatal(err, action, value)
	}
}

func TestMixedTypographyInspector(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		item := Object{"id": "title", "type": "text", "x": 24, "y": 16, "w": 380, "h": 145, "content": "<p>Title <span style=\"color:#f01;font-size:36px\">2</span></p>"}
		m := &Model{Prefs: Prefs{Language: lang, Material: "flat"}, Scope: "global", Cards: []Card{{}}, Objects: []Object{item}, Selected: []string{"title"}}
		var action, value string
		w := New(m, func(k, v string) { action, value = k, v })
		a := ui.NewTester(w.View, 1280, 800)
		defer a.Close()
		a.Frame()
		label := func(key string) string { return m.T(key) + " · " + m.T("mixed") }
		if !a.HasText(label("fontSize")) || !a.HasText(label("color")) {
			t.Fatal("missing mixed labels", a.Texts())
		}
		if dir := os.Getenv("SLIDES_SHOTS"); dir != "" {
			f, e := os.Create(dir + "/mixed-" + lang + ".png")
			if e != nil {
				t.Fatal(e)
			}
			if e = png.Encode(f, a.Image()); e != nil {
				t.Fatal(e)
			}
			f.Close()
		}
		if err := a.Click(label("fontSize")); err != nil {
			t.Fatal(err)
		}
		a.Frame()
		a.Type("28.5")
		a.KeyPress(0, ui.KeyEnter)
		if action != "style.fontSize" || value != "28.5" {
			t.Fatal("size", action, value)
		}
		if err := a.Click(label("color")); err != nil {
			t.Fatal(err)
		}
		a.Frame()
		a.Type("#09876a")
		a.KeyPress(0, ui.KeyEnter)
		if action != "style.color" || value != "#09876a" {
			t.Fatal("color", action, value)
		}
	}
}
