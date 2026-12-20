package ui

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
)

var symbols = map[string]string{
	"brand":    "M3 5L12 1L21 5L12 9Z M3 11L12 15L21 11 M3 17L12 21L21 17",
	"undo":     "M9 5L3 11L9 17 M3 11H14C18 11 21 13 21 19",
	"redo":     "M15 5L21 11L15 17 M21 11H10C6 11 3 13 3 19",
	"save":     "M4 3H16L21 8V21H3V3Z M8 3V9H15V3 M7 21V14H17V21",
	"text":     "M4 8V4H20V8 M12 4V20 M8 20H16",
	"shape":    "M3 3H15V15H3Z M10 17A6 6 0 1 0 17 10",
	"edge":     "M4 19L19 4 M8 4H19V15 M3 17V21H7",
	"group":    "M3 3H7V7H3Z M17 3H21V7H17Z M3 17H7V21H3Z M17 17H21V21H17Z M7 5H17 M19 7V17 M17 19H7 M5 17V7",
	"ortho":    "M3 3H21V21H3Z M3 12H21 M12 3V21",
	"preview":  "M6 3L20 12L6 21Z",
	"export":   "M4 14V20H20V14 M12 15V3 M6 9L12 3L18 9",
	"settings": "M3 6H7 M12 6H21 M3 17H12 M17 17H21 M7 4H12V9H7Z M12 15H17V20H12Z",
	"add":      "M4 12H20 M12 4V20",
	"prev":     "M15 5L8 12L15 19",
	"next":     "M9 5L16 12L9 19",
	"delStep":  "M3 6H21 M9 6V3H15V6 M5 6L6 21H18L19 6 M10 10V17 M14 10V17",
	"notes":    "M4 3H20V16L15 21H4Z M14 21V15H20 M8 8H16 M8 12H13",
	"timeline": "M3 6H21 M3 12H13 M3 18H18 M7 3V21",
}
var icons = map[string]*ui.SVG{}

func init() {
	for k, d := range symbols {
		v, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><path d="` + d + `" stroke="#111111" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round" fill="none"/></svg>`))
		if err != nil {
			panic(err)
		}
		icons[k] = v
	}
}
func icon(id string) { ui.Icon(icons[id]).Style(s.Width(17), s.Height(17), s.NoShrink(true)) }
func (p panel) tool(id string, label, active bool, fn func()) ui.Element {
	b := ui.ButtonBase().Style(row, s.Justify(s.Center), s.Padding(0, 8), s.Height(32), s.Radius(p.palette.Radius), s.Hover(s.Background(s.Hex(p.palette.Selected))), s.Pressed(s.Opacity(.65)), s.Disabled(s.Opacity(.38))).Label(p.T(id)).Tooltip(p.T(id)).OnClick(fn)
	if p.appearance().recipe != "" {
		b.Style(p.Kit.ActionButtonPaint(ui.Current(), func() bool { return active }))
	} else if active {
		b.Style(s.Background(s.Hex(p.palette.Selected)), s.TextColor(s.Palette.Accent))
	}
	b.Children(func() {
		icon(id)
		if label {
			ui.Text(p.T(id)).Style(s.SingleLine(true), s.FontSize(13))
		}
	})
	return b
}
func (w *Shell) panel() panel {
	m := w.Model.Get()
	a := m.appearance()
	return panel{w, m, a.kit, a.tokens}
}
func (w *Shell) View() {
	c := ui.Current()
	for key, name := range map[ui.Key]string{ui.KeyS: "save", ui.KeyO: "open", ui.KeyN: "new", ui.KeyZ: "undo", ui.KeyY: "redo", ui.KeyD: "duplicate", ui.KeyG: "group"} {
		ui.Shortcut(ui.Cmd, key, func() { w.Do(name, "") })
	}
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, func() { w.Do("saveAs", "") })
	ui.Shortcut(0, ui.KeyF5, func() { w.Do("play", "") })
	ui.Shortcut(ui.Shift, ui.KeyF5, func() { w.Do("current", "") })
	look := ui.NewMemo(func() *appearance { return w.Model.Get().appearance() })
	ui.Dynamic(func() {
		look.Get().window(c).Style(fill).Children(w.content)
	})
}
func (w *Shell) content() {
	ui.Dynamic(func() { w.panel().header() })
	ui.Row().Style(flex, s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(flex).Children(func() {
			ui.Dynamic(func() {
				if v := w.Web.Get(); v != nil {
					w.Surface = ui.WebView(v).Style(flex)
				} else {
					ui.Spacer()
				}
			})
			ui.Divider()
			ui.Dynamic(func() { w.panel().bottom() })
		})
		ui.Divider()
		ui.Column().Style(s.Width(284), s.NoShrink(true), s.Background(s.Palette.Surface)).Children(func() {
			ui.Dynamic(func() { w.panel().inspector() })
		})
	})
	ui.Dialog(w.settings, func(dialog ui.Element) {
		p := w.Model.Peek().appearance()
		if p.recipe != "" {
			p.kit.PaintDialog(ui.Current(), dialog)
		}
		ui.Dynamic(func() { w.panel().options() })
	})
}
func (p panel) header() {
	bar := ui.Row().Style(row, s.Height(54), s.Padding(0, 16), s.Gap(10))
	bar.Children(func() {
		ui.Box().Style(s.Width(30), s.Height(30), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Hex("#ffffff")), s.Background(s.Hex("#3d5be0"))).Children(func() { icon("brand") })
		ui.Text("DeziroSlides").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.PopoverMenuButton(p.T("file"), func(m *ui.Menu) {
			for _, k := range []string{"new", "open", "example", "", "save", "saveAs", "export", "", "current", "reopen"} {
				if k == "" {
					m.Separator()
				} else {
					m.Item(p.T(k)).OnClick(p.run(k))
				}
			}
		}).Style(s.Height(30))
		p.tool("save", false, false, p.run("save")).Disabled(p.ReadOnly)
		p.tool("undo", false, false, p.run("undo")).Disabled(!p.Undo)
		p.tool("redo", false, false, p.run("redo")).Disabled(!p.Redo)
		ui.Spacer()
		title := p.Title
		if title == "" {
			title = p.T("newTitle")
		}
		if p.Dirty {
			title += "  •"
		}
		ui.Text(title).Style(s.FontSize(13), s.SingleLine(true), s.MaxWidth(290), s.TextColor(s.Palette.TextMuted))
		ui.Spacer()
		if p.ReadOnly {
			p.caption("readOnlyBadge")
		}
		if p.Available != "" {
			p.button(p.Available, false, func() { p.settings.Set(true) }).Tooltip(p.T("available"))
		}
		p.tool("settings", false, p.Available != "", func() { p.settings.Set(true) })
		p.tool("export", false, false, p.run("export"))
		p.button("play", true, p.run("play")).Tooltip("F5")
	})
	ui.Divider()
	ui.Row().Style(row, s.Height(48), s.Padding(0, 14), s.Gap(4), s.Background(s.Palette.Surface)).Children(func() {
		for _, k := range []string{"text", "shape", "edge", "group"} {
			p.tool(k, true, false, p.run(k))
		}
		ui.Spacer()
		ui.Row().Style(s.Gap(2), s.Radius(p.palette.Radius), s.Padding(3), s.Background(s.Hex(p.palette.Background))).Children(func() {
			for _, k := range []string{"global", "from-step", "step-only"} {
				b := ui.ButtonBase().Label(p.T(k)).Style(s.Align(s.Center), s.Justify(s.Center), s.Height(26), s.Radius(6), s.Padding(0, 11), s.Hover(s.Background(s.Hex(p.palette.Selected)))).OnClick(func() { p.Do("scope", k) })
				if k == p.Model.Scope {
					b.Style(s.Background(s.Palette.Surface), s.TextColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(12, 28, 60, 30)}))
				}
				b.Children(func() { ui.Text(p.T(k)).Style(s.FontSize(12), s.SingleLine(true)) })
			}
		})
		ui.Spacer()
		p.tool("ortho", true, p.Ortho, p.run("ortho"))
		p.tool("preview", true, false, p.run("preview")).Disabled(p.Index == 0)
		p.button("current", false, p.run("current")).Tooltip("Shift + F5")
	})
	ui.Divider()
}
func (p panel) bottom() {
	ui.Row().Style(s.Height(151), s.NoShrink(true), s.Align(s.Stretch), s.Background(s.Palette.Surface)).Children(func() {
		ui.Column().Style(flex, s.Padding(10, 14), s.Gap(6)).Children(func() {
			ui.Row().Style(row).Children(func() {
				icon("timeline")
				p.heading("timeline")
				p.caption(fmt.Sprintf("%d / %d", p.Index, len(p.Cards)-1))
				ui.Spacer()
				p.tool("prev", false, false, func() { p.Do("seek", str(p.Index-1)) }).Disabled(p.Index == 0)
				p.tool("next", false, false, func() { p.Do("seek", str(p.Index+1)) }).Disabled(p.Index >= len(p.Cards)-1)
				p.tool("delStep", false, false, p.run("delStep")).Disabled(p.Index == 0)
				p.tool("add", true, true, p.run("add"))
			})
			ui.Row().TrackScroll(p.timeline).Style(flex, s.Overflow(s.ScrollX), s.Gap(9), s.Align(s.Start)).Children(func() {
				for i, card := range p.Cards {
					cur := i == p.Index
					b := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Center), s.Width(135), s.Height(76), s.NoShrink(true), s.Gap(10), s.Padding(10, 11), s.BorderWidth(1), s.Radius(p.palette.Radius), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Hex(p.palette.Selected)))).Label(card.Title).OnClick(func() { p.Do("seek", strconv.Itoa(i)) })
					if p.appearance().recipe != "" {
						p.Kit.PaintCard(ui.Current(), b, func() bool { return cur }, true)
					}
					if cur {
						if p.appearance().recipe == "" {
							b.Style(s.Background(s.Hex(p.palette.Selected)), s.BorderColor(s.Palette.Accent))
						}
						b.Style(s.TextColor(s.Palette.Accent))
						if p.lastIndex != i {
							p.lastIndex = i
							b.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
						}
					}
					if i > 0 {
						b.Drag(i).OnDrop(func(from int, _ ui.Point) { p.Do("reorder", fmt.Sprintf("%d,%d", from, i)) })
					}
					b.Children(func() {
						ui.Row().Style(row).Children(func() {
							ui.Text(fmt.Sprintf("%02d", i)).Style(s.FontSize(12), s.FontWeight(s.Bold))
							ui.Spacer()
							if i > 0 {
								p.caption(fmt.Sprintf("%.2g s", float64(card.Duration)/1000))
							}
						})
						t := card.Title
						if i == 0 {
							t = p.T("base")
						} else if t == "" {
							t = p.T("step") + " " + str(i)
						}
						ui.Text(t).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
					})
				}
			})
		})
		ui.Divider()
		ui.Column().Style(s.Width(296), s.NoShrink(true), s.Gap(8), s.Padding(12, 14)).Children(func() {
			ui.Row().Style(row, s.Height(24)).Children(func() { icon("notes"); p.heading("notes"); ui.Spacer(); p.caption("Markdown") })
			card := p.Cards[p.Index]
			if p.note == nil || p.noteID != card.ID || p.noteBase != card.Note {
				p.note, p.noteID, p.noteBase = ui.NewSignal(card.Note), card.ID, card.Note
			}
			note := p.note
			hint := p.T("addNote")
			if p.Index == 0 {
				hint = p.T("base") + " · " + p.T("needStep")
			}
			p.Kit.TextArea(ui.Current(), note, controls.FieldOptions{Label: p.T("notes"), Placeholder: hint, ReadOnly: p.Index == 0 || p.ReadOnly}).Style(flex, s.Padding(9), s.FontSize(13)).OnFocus(func(on bool) {
				if !on && p.note == note && note.Peek() != card.Note {
					p.Do("note."+card.ID, note.Peek())
				}
			})
		})
	})
}
func (p panel) options() {
	ui.Column().Style(s.Width(370), s.Gap(14), s.Padding(8)).Children(func() {
		ui.Row().Style(row).Children(func() { p.heading("settings"); ui.Spacer(); p.caption("DeziroSlides  " + p.Version) })
		ui.Row().Style(row).Children(func() {
			p.caption("material")
			p.choice("material", []string{"flat", "glass", "mica", "acrylic"}, p.Material, func(v string) { p.Do("material", v) })
		})
		ui.Row().Style(row).Children(func() {
			p.caption("language")
			p.choice("language", []string{"简体中文", "English"}, map[bool]string{true: "English", false: "简体中文"}[p.Language == "en"], func(v string) { p.Do("language", v) })
		})
		p.toggle("dark", p.Dark)
		ui.Divider()
		p.toggle("private", p.Strip)
		p.toggle("keep", p.Keep)
		p.toggle("auto", p.Auto)
		if p.Auto {
			p.toggle("autoInstall", p.AutoInstall)
		}
		ui.Row().Style(row).Children(func() {
			p.button("check", false, p.run("check"))
			ui.Spacer()
			if p.Update != "" {
				ui.Text(p.T(p.Update)).Style(s.FontSize(12), s.MaxWidth(205))
			}
		})
		ui.Row().Style(row).Children(func() {
			if p.Available != "" {
				p.button("install", true, p.run("install"))
			}
			ui.Spacer()
			p.button("close", false, func() { p.settings.Set(false) })
		})
	})
}
