package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
)

// Sidebar controls use the same kit, typography and focus ring as the editor.
// Search stays mounted while the filtered rows change, including during IME.
func (p Prefs) PanelSearch(label, placeholder string, query *ui.Signal[string]) {
	m := p.Metrics()
	ui.Row().Style(s.Align(s.Center), s.Gap(3), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Align(s.Stretch)).Children(func() {
			input := p.appearance().kit.SearchField(ui.Current(), query, controls.SearchFieldOptions{Label: p.T(label), Placeholder: p.T(placeholder)})
			input.Style(s.FontSize(13), s.MinWidth(0), s.PaddingRight(5))
			input.OnKey(func(k ui.KeyEvent) bool {
				if k.Key == ui.KeyEscape && query.Peek() != "" && !input.Composing() {
					query.Set("")
					return true
				}
				return false
			})
		})
		ui.Dynamic(func() {
			if query.Get() != "" {
				p.ToolIcon("closeWindow", p.T("reviewClear"), false, false, func() { query.Set("") }).Style(s.Width(m.Target(24)))
			}
		})
	})
}

func (p Prefs) PanelScope(label, first, second string, alternate, disabled bool, set func(bool)) {
	selected := ui.NewSignal(0)
	if alternate {
		selected.Set(1)
	}
	strip := ui.SegmentedBase(selected)
	v := p.workbench()
	m := p.Metrics()
	strip.Group.Label(p.T(label)).OnChange(func() { set(selected.Peek() == 1) }).Style(
		s.Width(s.Fill), s.Height(m.Target(m.Control+2)), s.Padding(2), s.Gap(2), s.Align(s.Stretch),
		s.NoShrink(true), s.Radius(9), s.Background(v.hover),
	).Children(func() {
		for i, key := range []string{first, second} {
			option := strip.Segment().Disabled(i == 1 && disabled).DimDisabled(true)
			p.tabLabel(option, p.T(key), v)
		}
	})
}
func (p Prefs) PanelAction(iconID, label string, disabled bool, run func()) ui.Element {
	m := p.Metrics()
	return p.appearance().form.Action(ui.Current(), label, icons[iconID], disabled).
		OnClick(run).Label(label).Tooltip(label).Style(s.Height(m.Control), s.MinWidth(0), s.Grow(1), s.Width(0), s.Padding(0, 5), s.Gap(5), s.Justify(s.Center), s.SingleLine(true), s.FontSize(12))
}
func (p Prefs) PanelIcon(id, label string, active, disabled bool, run func()) ui.Element {
	m := p.Metrics()
	return p.Icon(id, label, active, disabled, run).Style(s.NoShrink(true), s.Height(m.Control), s.Width(m.Control), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
}
func (p Prefs) PaneRow(selected func() bool) s.Attr {
	v := p.workbench()
	return s.Of(s.MinWidth(0), s.NoShrink(true), s.Align(s.Center), s.Gap(1), s.Radius(7),
		s.Hover(s.Background(v.hover)), s.Dynamic(func() s.Attr {
			if selected() {
				return s.Of(s.Background(v.selected), s.TextColor(v.selectedText))
			}
			return s.Of()
		}))
}
func (p Prefs) PaneGlyph(id string, active bool) {
	if icons[id] == nil {
		id = "shape"
	}
	v := p.workbench()
	ink := v.muted
	if active {
		ink = v.selectedText
	}
	ui.Icon(icons[id]).PassThrough(true).Style(s.NoShrink(true), s.Width(16), s.Height(16), s.TextColor(ink))
}

func (p Prefs) PaneCount(n int) {
	v := p.workbench()
	ui.Text(fmt.Sprint(n)).Style(s.NoShrink(true), s.SingleLine(true), s.FontSize(11), s.FontWeight(550), s.Padding(1, 5), s.Radius(5), s.TextColor(v.muted), s.Background(v.hover))
}

// AnimationOrdinal and the interval use the same ink. Only the selected row
// gets the strong accent; neutral entries remain readable on glass and flat.
func (p Prefs) AnimationOrdinal(n int, selected bool) {
	v := p.workbench()
	bg, ink := v.hover, v.muted
	if selected {
		bg = v.selected
		ink = v.selectedText
	}
	ui.Box().PassThrough(true).Style(s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.MinWidth(26), s.Height(24), s.Padding(0, 4), s.Background(bg), s.NoShrink(true)).Children(func() {
		ui.Text(fmt.Sprintf("%02d", n)).PassThrough(true).Style(s.TextColor(ink), s.FontSize(11), s.FontWeight(600))
	})
}
func (p Prefs) PanelInterval(lo, hi float32, selected bool) {
	v := p.workbench()
	ink := v.thumb
	if selected {
		ink = v.active
	}
	lo = max(0, min(lo, 1))
	hi = max(lo, min(hi, 1))
	ui.Box().PassThrough(true).Style(s.Height(3), s.NoShrink(true), s.Radius(2), s.Background(v.hover), s.Overflow(s.Clip)).Children(func() {
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(s.Percent(lo*100)), s.Width(s.Percent((hi-lo)*100)), s.MinWidth(3), s.Height(3), s.Radius(2), s.Background(ink))
	})
}
