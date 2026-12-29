package ui

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/updates"
)

// Choose a skin directly, using the actual light/dark palette in each miniature.
func (p panel) themePicker() {
	current := p.ThemeKey()
	selected := ui.NewSignal(slices.Index(materials, current))
	strip := ui.SegmentedBase(selected)
	v := p.workbench()
	strip.Group.Label(p.T("material")).OnChange(func() {
		next := materials[selected.Peek()]
		if next != current {
			p.themeFocus = next
			p.Do("material", next)
		}
	}).Style(s.Width(s.Fill), s.Height(78), s.NoShrink(true), s.Gap(5), s.Align(s.Stretch)).Children(func() {
		for _, key := range materials {
			preview := appearances[variant{key, p.Dark}].tokens
			label := p.T(key)
			b := strip.Segment().Label(label).Tooltip(label).FocusRing(true)
			if key == p.themeFocus {
				p.themeFocus = ""
				b.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
			b.Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Center), s.Padding(5),
				s.Gap(5), s.Radius(9), s.Cursor(s.CursorPointer), s.BorderWidth(2), s.BorderColor(s.Transparent),
				s.Hover(s.Background(v.hover)), s.Checked(s.BorderColor(s.Palette.Accent), s.Background(v.selected))).Children(func() {
				// Miniature sidebar, title and active page. All surfaces are inert
				// so the entire swatch is one keyboard and pointer target.
				ui.Row().PassThrough(true).Style(s.Height(39), s.Radius(min(8, preview.Radius)), s.Background(s.Hex(preview.Background)),
					s.BorderWidth(1), s.BorderColor(s.Hex(preview.Border)), s.Padding(5), s.Gap(5), s.Align(s.Stretch)).Children(func() {
					ui.Column().Style(s.Width(10), s.Radius(min(4, preview.Radius)), s.Background(s.Hex(preview.Panel)), s.Padding(2), s.Gap(3)).Children(func() {
						for _, ink := range []string{preview.Accent, preview.Border, preview.Border} {
							ui.Box().Style(s.Height(5), s.Radius(1), s.Background(s.Hex(ink)))
						}
					})
					ui.Column().Style(flex, s.Align(s.Start), s.Gap(4), s.Justify(s.Center)).Children(func() {
						ui.Box().Style(s.Height(4), s.Width(s.Percent(85)), s.Background(s.Hex(preview.Text)), s.Radius(1))
						ui.Box().Style(s.Height(3), s.Width(s.Percent(54)), s.Background(s.Hex(preview.Muted)), s.Radius(1))
						ui.Box().Style(s.Height(8), s.Width(s.Percent(62)), s.Background(s.Hex(preview.Accent)), s.Radius(min(4, preview.Radius)))
					})
				})
				ui.Row().PassThrough(true).Style(s.Justify(s.Center)).Children(func() {
					ui.Text(label).Style(s.FontSize(12), s.SingleLine(true), s.MinWidth(0))
				})
			})
		}
	})
}

func (p panel) channelPicker() {
	keys := []string{updates.Stable, updates.Preview}
	selected := ui.NewSignal(max(0, slices.Index(keys, p.UpdateChannel)))
	strip := ui.SegmentedBase(selected)
	v := p.workbench()
	strip.Group.Label(p.T("updateChannel")).OnChange(func() {
		next := keys[selected.Peek()]
		if next != p.UpdateChannel && !p.UpdateLocked {
			p.channelFocus = next
			p.Do("updateChannel", next)
		}
	}).Style(s.Width(s.Fill), s.Padding(2), s.Height(p.Metrics().Control+4), s.Align(s.Stretch), s.Gap(2), s.Radius(9), s.Background(v.hover)).Children(func() {
		for _, key := range keys {
			b := strip.Segment().Disabled(p.UpdateLocked).DimDisabled(true)
			p.tabLabel(b, p.T("channel."+key), v)
			if key == p.channelFocus {
				p.channelFocus = ""
				b.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
		}
	})
	hint := "channel.stableHint"
	if p.UpdateChannel == updates.Preview {
		hint = "channel.previewHint"
	}
	ui.Text(p.T(hint)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}

func (p panel) updateOptions() {
	p.heading("updates")
	p.channelPicker()
	p.toggle("auto", p.Auto)
	if p.Auto {
		p.toggle("autoInstall", p.AutoInstall)
	}
	ui.Divider()
	if p.Update != "" {
		status := p.T(p.Update)
		if p.Available != "" && p.Update == p.Available {
			status = p.T("channel.newVersion") + "  " + p.Available
		} else if strings.HasSuffix(p.Update, "%") {
			status = p.T("channel.progress") + "  " + p.Update
		}
		ui.Text(status).Style(s.FontSize(13))
	}
	p.button("check", false, p.run("check")).Disabled(p.UpdateLocked || p.Update == "checking")
	if p.Available != "" {
		p.button("install", true, p.run("install"))
	}
}

func (p panel) options() {
	label := func(key string) {
		ui.Text(p.T(key)).Style(s.Width(92), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(6), s.MaxHeight(576)).OnKey(func(k ui.KeyEvent) bool {
		if k.Key != ui.KeyEscape {
			return false
		}
		p.settings.Set(false)
		return true
	}).Children(func() {
		ui.Row().Style(row).Children(func() { p.heading("settings"); ui.Spacer(); p.caption("DeziroSlides  " + p.Version) })
		ui.Divider()
		ui.ScrollView().TrackScroll(p.optionScroll).ScrollbarStyle(p.Scrollbars()).Style(s.MaxHeight(440), s.MinHeight(0), s.Padding(2, 14, 2, 2)).Children(func() {
			ui.Row().Style(s.Align(s.Stretch), s.Gap(18), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(454), s.Gap(6), s.Align(s.Stretch)).Children(func() {
					ui.Row().Style(row).Children(func() {
						p.heading("material")
						ui.Spacer()
						ui.Box().Style(s.Width(135)).Children(func() { p.toggle("dark", p.Dark) })
					})
					p.themePicker()
					ui.Row().Style(row).Children(func() { label("editorDensity"); p.densityPicker() })
					ui.Row().Style(row).Children(func() {
						label("language")
						p.choice("language", []string{"简体中文", "English"}, map[bool]string{true: "English", false: "简体中文"}[p.Language == "en"], func(v string) { p.Do("language", v) })
					})
					ui.Row().Style(row).Children(func() {
						label("fontUnit")
						p.choice("fontUnit", []string{"px", "pt"}, p.SizeUnit(), func(v string) { p.Do("fontUnit", v) })
					})
					ui.Divider()
					p.toggle("private", p.Strip)
					p.toggle("keep", p.Keep)
					p.toggle("wheelZoom", p.WheelZoom)
					if !p.WheelZoom {
						p.toggle("reverseWheel", p.ReverseWheel)
					}
				})
				ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
				ui.Column().Style(flex, s.Gap(10), s.Align(s.Stretch), s.Padding(5, 0)).Children(p.updateOptions)
			})
		})
		ui.Divider()
		ui.Row().Style(row).Children(func() {
			p.button("perfView", false, func() { p.settings.Set(false); p.Do("perfView", "") })
			ui.Spacer()
			p.button("close", false, func() { p.settings.Set(false) })
		})
	})
}
