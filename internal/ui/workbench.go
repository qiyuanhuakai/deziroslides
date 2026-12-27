package ui

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Derive tool and navigation colors from the active desktop recipe. Do
// not change the application-wide palette or the authored canvas.
type workbenchColors struct {
	hover, pressed, selected, selectedText, muted, thumb, active s.Color
}

func withAlpha(c s.Color, alpha uint8) s.Color { c.A = alpha; return c }

func (p Prefs) workbench() workbenchColors {
	c := ui.Current()
	t := p.appearance().kit.Theme(c)
	v := workbenchColors{
		hover: withAlpha(t.Text, 17), pressed: withAlpha(t.Text, 32),
		selected: withAlpha(t.Accent, 35), selectedText: t.Text,
		muted: t.TextMuted, thumb: withAlpha(t.Text, 71), active: t.Accent,
	}
	if p.Dark {
		v.hover = withAlpha(t.Text, 25)
		v.pressed = withAlpha(t.Text, 40)
		v.selected = withAlpha(t.Accent, 65)
	}
	if c.Preferences().HighContrast {
		v.hover, v.pressed = t.SurfaceHover, t.SurfacePressed
		v.selected, v.selectedText = t.Accent, t.AccentText
		v.muted, v.thumb = t.Text, t.Text
	}
	return v
}

// Keep the kit's button semantics, artwork, menu interaction and focus
// ring. Reserve the filled primary recipe for the main presentation action.
func (p Prefs) quiet(button ui.Element, active bool) ui.Element {
	v := p.workbench()
	rest, over, down := s.Transparent, v.hover, v.pressed
	if active {
		rest, over, down = v.selected, v.selected, v.pressed
	}
	surface := func(bg s.Color) s.Attr {
		return s.Of(s.Background(bg), ui.GradientFill(nil), s.Shadow([]s.BoxShadow{}), s.BorderWidth(0))
	}
	button.FocusRing(true).Style(s.NoShrink(true), s.Height(p.Metrics().Control), s.Radius(7), surface(rest),
		s.Hover(surface(over)), s.FocusVisible(surface(over)), s.Pressed(surface(down)),
		s.Disabled(surface(s.Transparent), s.Cursor(s.CursorDefault))).DimDisabled(true)
	if active {
		button.Style(s.TextColor(v.selectedText))
	}
	return button
}

func (p Prefs) ToolIcon(id, label string, active, disabled bool, run func()) ui.Element {
	b := p.Icon(id, label, active, disabled, run)
	return p.quiet(b, active).Style(s.Width(p.Metrics().Control), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
}
func (p Prefs) ToolAction(id, label string, disabled bool, run func()) ui.Element {
	b := p.appearance().form.Action(ui.Current(), label, icons[id], disabled).OnClick(run)
	return p.quiet(b, false).Style(s.Padding(0, p.Metrics().ToolInset), s.Gap(p.Metrics().Gap*.75))
}
func (p Prefs) ToolMenu(label string, items []Choice, run func(string)) ui.Element {
	open := ui.NewSignal(false)
	v := p.workbench()
	var button ui.Element
	if (p.Metrics().Touch || len(items) > 12) && !slices.ContainsFunc(items, func(x Choice) bool { return x.Children != nil }) {
		button = p.scrollMenu(open, label, items, run)
	} else {
		button = p.Menu(open, label, items, run)
	}
	return p.quiet(button, false).Style(s.Padding(0, min(8, p.Metrics().ToolInset)), s.MinWidth(p.Metrics().Target(0)), s.Dynamic(func() s.Attr {
		if open.Get() {
			return s.Background(v.pressed)
		}
		return s.Of()
	}))
}
func (p Prefs) ToolValue(label string, run func()) ui.Element {
	return p.quiet(p.Button(label, false, false, run), false)
}

func (p Prefs) Scrollbars() ui.ScrollbarStyle {
	v := p.workbench()
	thumb, track := float32(5), float32(10)
	if p.Metrics().Touch {
		thumb, track = 8, 18
	}
	return ui.ScrollbarStyle{ThumbWidth: thumb, TrackWidth: track, Thumb: v.thumb, Hover: v.muted, Active: v.active}
}

// Mount the tab strip independently of its body. A user can move through
// tabs with the arrow keys without focus disappearing on the first switch.
func (p Prefs) PanelTabs(label string, keys []string, current *ui.Signal[string], changed func()) {
	v := p.workbench()
	index := func(key string) int { return max(0, slices.Index(keys, key)) }
	selection := ui.NewSignal(index(current.Peek()))
	ui.Effect(func() { selection.Set(index(current.Get())) })
	tabs := ui.TabsBase(selection)
	tabs.List.Label(p.T(label)).OnChange(func() {
		id := keys[selection.Peek()]
		if id != current.Peek() {
			current.Set(id)
			if changed != nil {
				changed()
			}
		}
	}).Style(s.Gap(2), s.Width(s.Fill), s.Align(s.Stretch), s.Height(p.Metrics().Control)).Children(func() {
		for _, k := range keys {
			text := p.T(k)
			p.tabLabel(tabs.Tab(), text, v)
		}
	})
}

func (p Prefs) tabLabel(b ui.Element, text string, v workbenchColors) {
	b.Label(text).Tooltip(text).FocusRing(true).
		Style(s.Grow(1), s.MinWidth(0), s.Width(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(7),
			s.Cursor(s.CursorPointer), s.TextColor(v.muted), s.Hover(s.Background(v.hover), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(v.pressed)), s.Checked(s.Background(v.selected), s.TextColor(v.selectedText))).
		Children(func() {
			ui.Text(text).Style(s.FontSize(12), s.FontWeight(s.Bold), s.MinWidth(0), s.SingleLine(true)).PassThrough(true)
		})
}

func (p panel) scopeControl(state toolState) {
	keys := []string{"global", "from-step", "step-only"}
	selected := ui.NewSignal(max(0, slices.Index(keys, state.scope)))
	strip := ui.SegmentedBase(selected)
	v := p.workbench()
	strip.Group.Label(p.T("scope")).OnChange(func() {
		id := keys[selected.Peek()]
		if !state.readOnly && (!state.base || id == "global") {
			p.Do("scope", id)
		}
	}).Style(s.Padding(2), s.Gap(2), s.Height(p.Metrics().Control+4), s.Align(s.Stretch), s.Radius(9), s.Background(v.hover)).Children(func() {
		for _, key := range keys {
			b := strip.Segment().Disabled(state.readOnly || state.base && key != "global")
			p.tabLabel(b, p.T(key), v)
		}
	})
}

// Use an opaque recipe surface on top of the canvas grid. Grid points
// should not look like part of a zoom indicator or split menu.
func (p Prefs) FloatingBar() s.Attr {
	c := ui.Current()
	return s.Background(func() s.Color { return withAlpha(p.appearance().kit.Theme(c).Surface, 255) })
}

func (p Prefs) ToolGlyphMenu(id, label string, choices []Choice, run func(string)) ui.Element {
	b := p.ToolMenu("", choices, run)
	b.Label(label).Tooltip(label).Style(s.Width(p.Metrics().Control), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
	b.Children(func() { icon(id) })
	return b
}
func (p Prefs) ToolKey(label string, active bool, run func()) ui.Element {
	return p.quiet(p.Button(label, active, false, run), active).Style(s.Padding(0, 6), s.FontSize(13), s.SingleLine(true))
}
