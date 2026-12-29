package ui

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
)

// A root popup flips above a low trigger. A submenu opens sideways and
// can use the whole window height. Each level owns its own viewport.
func (p Prefs) fitDropdown(panel, trigger ui.Element, width float32, branch bool) {
	c := ui.Current()
	p.appearance().kit.PaintDialog(c, panel)
	p.GlassRim(panel)
	panel.Scrollbars(true).ScrollbarStyle(p.Scrollbars()).Style(
		s.Padding(5), s.Gap(0), s.Radius(p.appearance().tokens.Radius), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Stretch),
		s.Overflow(s.Scroll), s.Dynamic(func() s.Attr {
			win := c.Size().Get()
			b := trigger.Bounds()
			room := win.Height - 16
			if !branch {
				room = max(b.Y, win.Height-b.Y-b.H) - 12
			}
			want := width
			if want == 0 {
				want = max(178, b.W)
			}
			return s.Of(s.Width(min(want, max(1, win.Width-16))), s.MaxHeight(max(1, min(win.Height-16, room))))
		}))
}

func (p Prefs) dropdownItem(row ui.Element, label string, disabled, sub bool, selected func() bool) {
	v := p.workbench()
	pad := p.Scrollbars().TrackWidth
	row.Label(label).Tooltip(label).Disabled(disabled).FocusRing(true).
		Style(s.Width(s.Percent(100)), s.Padding(0, 6+pad, 0, 10), s.Height(p.Metrics().Control), s.NoShrink(true),
			s.Radius(6), s.Gap(6), s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(v.hover)), s.Focused(s.Background(v.selected), s.TextColor(v.selectedText)), s.Pressed(s.Background(v.pressed)), s.Disabled(s.Cursor(s.CursorDefault))).
		Children(func() {
			ui.Text(label).Style(flex, s.FontSize(14), s.SingleLine(true)).PassThrough(true)
			if sub {
				ui.Icon(icons["next"]).Style(s.Width(14), s.Height(14), s.NoShrink(true)).PassThrough(true)
			} else if selected != nil {
				ui.Show(selected, func() {
					ui.Icon(controls.Glyph("Check")).Style(s.Width(14), s.Height(14), s.NoShrink(true)).PassThrough(true)
				})
			}
		})
}

func choiceDisabled(q Choice) bool { return q.Disabled || q.Children != nil && len(q.Children) == 0 }

func (p Prefs) scrollMenu(open *ui.Signal[bool], label string, items []Choice, run func(string)) ui.Element {
	disabled := !slices.ContainsFunc(items, func(q Choice) bool { return !choiceDisabled(q) })
	menu := ui.MenuBase(open)
	p.appearance().kit.PaintCommand(ui.Current(), menu.Trigger, controls.CommandOptions{Label: label, Disabled: disabled})
	p.menuLevel(menu, items, run, false)
	return menu.Trigger
}

func (p Prefs) menuLevel(menu *ui.MenuParts, items []Choice, run func(string), branch bool) {
	placement := ui.Placement{Offset: 4, EdgeMargin: 8}
	if branch {
		placement.Side = ui.SideRight
		placement.Offset = 2
	}
	menu.Popup(func(panel ui.Element) {
		width := float32(190)
		for _, q := range items {
			w := float32(60)
			for _, r := range q.Label {
				if r > 255 {
					w += 14
				} else {
					w += 8
				}
			}
			width = max(width, min(320, w))
		}
		p.fitDropdown(panel, menu.Trigger, width, branch)
		for _, q := range items {
			if q.Children != nil {
				sub := menu.Submenu()
				p.dropdownItem(sub.Trigger, q.Label, choiceDisabled(q), true, nil)
				if !choiceDisabled(q) {
					p.menuLevel(sub, q.Children, run, true)
				}
				continue
			}
			row := menu.Item()
			if run != nil {
				row.OnClick(func() { run(q.ID) })
			}
			p.dropdownItem(row, q.Label, q.Disabled, false, func() bool { return q.Selected })
		}
	}, placement)
}

// Keep SelectBase's value binding, keyboard navigation and option roles.
// The scroll owner must contain the options themselves on short displays.
func (p Prefs) scrollSelect(label string, v *ui.Signal[string], choices []patterns.SelectOption, disabled bool) ui.Element {
	parts := ui.SelectBase(v)
	button := p.appearance().kit.PaintCommand(ui.Current(), parts.Trigger, controls.CommandOptions{Disabled: disabled})
	button.Label(label).Style(s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Padding(0, 10), s.Gap(6), s.Align(s.Center), s.Justify(s.Start)).Children(func() {
		ui.Text(func() string {
			cur := v.Get()
			for _, q := range choices {
				if q.Value == cur {
					return q.Label
				}
			}
			return label
		}).Style(flex, s.SingleLine(true)).PassThrough(true)
		ui.Icon(controls.Glyph("ChevronDown")).Style(s.Width(16), s.Height(16), s.NoShrink(true)).PassThrough(true)
	})
	parts.Popup(func(panel ui.Element) {
		p.fitDropdown(panel, button, 0, false)
		for _, q := range choices {
			p.dropdownItem(parts.Item(q.Value).Key(q.Value), q.Label, q.Disabled, false, func() bool { return v.Get() == q.Value })
		}
	}, ui.Placement{Offset: 4, EdgeMargin: 8})
	return button
}
