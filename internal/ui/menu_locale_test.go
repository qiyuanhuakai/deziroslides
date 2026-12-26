package ui

import (
	"slices"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPopoverEditMenuInAppLanguage(t *testing.T) {
	for _, material := range []string{"flat", "glass", "mica", "acrylic"} {
		for _, dark := range []bool{false, true} {
			for _, multi := range []bool{false, true} {
				for _, lang := range []string{"zh", "en"} {
					p := Prefs{Material: material, Dark: dark, Language: lang}
					v := ui.NewSignal("Sample")
					a := ui.NewTester(func() {
						p.NativeRoot().Style(s.Padding(40)).Children(func() {
							if multi {
								p.Area("Input", v, false, false).Style(s.Height(144), s.Width(300))
							} else {
								p.Field("Input", v).Style(s.Width(300))
							}
						})
					}, 530, 410)
					a.SetLocale(p.Locale())
					a.SetSystemMenus(true)
					a.Frame()
					a.RightClickAt(ui.Point{X: 60, Y: 55})
					a.Frame()
					labels := a.Texts()
					a.Close()
					expected, forbidden := []string{"剪切", "复制", "粘贴", "全选"}, []string{"Cut", "Copy", "Paste", "Select All"}
					if lang == "en" {
						expected, forbidden = forbidden, expected
					}
					if a.SystemMenu() != nil {
						t.Fatalf("system menu leaked, locale %s", lang)
					}
					for i, name := range expected {
						if !slices.Contains(labels, name) || slices.Contains(labels, forbidden[i]) {
							t.Fatalf("wrong edit menu, lang=%s dark=%t multi=%t: %v", lang, dark, multi, labels)
						}
					}
				}
			}
		}
	}
}

func TestSelectableCopyMenuTracksCurrentLanguage(t *testing.T) {
	for _, material := range []string{"flat", "glass", "mica", "acrylic"} {
		for _, dark := range []bool{false, true} {
			p := Prefs{Material: material, Dark: dark, Language: "zh"}
			w := ui.NewTester(func() {
				p.NativeRoot().Style(s.Padding(24)).Children(func() { ui.Text("Note text and diagnostic message").Selectable().Style(s.Width(360), s.Height(45)) })
			}, 520, 320)
			w.SetSystemMenus(true)
			for _, lang := range []string{"zh", "en", "zh"} {
				p.Language = lang
				w.SetLocale(p.Locale())
				w.Frame()
				w.RightClickAt(ui.Point{X: 53, Y: 35})
				w.Frame()
				labels := w.Texts()
				name, other := "复制", "Copy"
				if lang == "en" {
					name, other = other, name
				}
				if w.SystemMenu() != nil || !slices.Contains(labels, name) || slices.Contains(labels, other) {
					t.Fatalf("copy %v in %s: %v", dark, lang, labels)
				}
				w.ClickAt(ui.Point{X: 495, Y: 302})
				w.Frame()
			}
			w.Close()
		}
	}
}

// Exercise a menu on a second popover inside a MyGo dialog. A raw native
// editor can silently switch back to system menus on a different surface.
func TestDialogSearchAndReadOnlyMenus(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, m := range []string{"glass", "flat", "mica", "acrylic"} {
			p := Prefs{Material: m, Language: lang, Dark: lang == "en"}
			text := ui.NewSignal("Read-only information")
			family := ui.NewSignal("System UI")
			dialog := ui.NewSignal(true)
			var bounds ui.Element
			w := ui.NewTester(func() {
				p.NativeRoot().Children(func() {
					p.Dialog(dialog, func(panel ui.Element) {
						panel.Style(s.Width(404), s.Height(391), s.Padding(18)).Children(func() {
							bounds = p.FontPicker(family, []string{"System UI", "Maple Mono NF CN", "Arial"})
							p.Area("Read-only", text, true, false).Style(s.Width(320), s.Height(131))
						})
					})
				})
			}, 710, 553)
			w.SetLocale(p.Locale())
			w.SetSystemMenus(true)
			w.Frame()
			copy, all, cut, other := "复制", "全选", "剪切", "Copy"
			if lang == "en" {
				copy, all, cut, other = "Copy", "Select All", "Cut", "复制"
			}
			if err := w.RightClick("Read-only"); err != nil {
				t.Fatal(err, w.Texts())
			}
			w.Frame()
			if w.SystemMenu() != nil || !w.HasText(copy) || !w.HasText(all) || w.HasText(cut) || w.HasText(other) {
				t.Fatal("read only", lang, m, w.Texts())
			}
			if err := w.Click(all); err != nil {
				t.Fatal(err)
			}
			w.Frame()
			w.Key(ui.Cmd, ui.KeyC)
			if w.Clipboard() != text.Peek() {
				t.Fatal("read only copy", w.Clipboard())
			}
			b := bounds.Bounds()
			w.ClickAt(ui.Point{X: b.X + 12, Y: b.Y + 14})
			w.Frame()
			w.RightClickAt(ui.Point{X: b.X + 12, Y: b.Y + 14})
			w.Frame()
			if w.SystemMenu() != nil || !w.HasText(copy) || !w.HasText(all) || w.HasText(other) {
				t.Fatal("font search", lang, m, w.Texts())
			}
			w.Close()
		}
	}
}
