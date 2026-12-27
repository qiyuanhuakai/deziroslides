package ui

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Workbench sizes are device-independent pixels. Document coordinates,
// typography and the user's canvas zoom never depend on these dimensions.
type EditorMetrics struct {
	Control, Field, Splitter, Padding, Gap      float32
	ToolInset, PanelInset, Layer, Chip, Section float32
	Card, CardWidth, Timeline, Rail             float32
	Touch                                       bool
}

func ValidDensity(value string) bool {
	return value == "compact" || value == "standard" || value == "touch"
}

func (p Prefs) EditorDensity() string {
	if ValidDensity(p.Density) {
		return p.Density
	}
	return "standard"
}

func (p Prefs) Metrics() EditorMetrics {
	switch p.EditorDensity() {
	case "compact":
		return EditorMetrics{
			Control: 28, Field: 27, Splitter: 5, Padding: 5, Gap: 4,
			ToolInset: 6, PanelInset: 9, Layer: 28, Chip: 24, Section: 26,
			Card: 62, CardWidth: 116, Timeline: 126, Rail: 72,
		}
	case "touch":
		return EditorMetrics{
			Control: 44, Field: 44, Splitter: 14, Padding: 9, Gap: 11,
			ToolInset: 10, PanelInset: 14, Layer: 46, Chip: 44, Section: 44,
			Card: 86, CardWidth: 154, Timeline: 174, Rail: 104, Touch: true,
		}
	default:
		return EditorMetrics{
			Control: 32, Field: 31, Splitter: 6, Padding: 7, Gap: 8,
			ToolInset: 9, PanelInset: 14, Layer: 36, Chip: 26, Section: 30,
			Card: 76, CardWidth: 135, Timeline: 151, Rail: 78,
		}
	}
}

func (m EditorMetrics) Target(width float32) float32 {
	if m.Touch {
		return max(width, m.Control)
	}
	return width
}

func (p panel) densityPicker() {
	names := []string{"compact", "standard", "touch"}
	idx := 1
	for i, name := range names {
		if name == p.EditorDensity() {
			idx = i
		}
	}
	m, v := p.Metrics(), p.workbench()
	selected := ui.NewSignal(idx)
	strip := ui.SegmentedBase(selected)
	strip.Group.Label(p.T("editorDensity")).OnChange(func() {
		if next := names[selected.Peek()]; next != p.EditorDensity() {
			p.densityFocus = next
			p.Do("density", next)
		}
	}).Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Padding(2), s.Radius(9), s.Height(m.Control+4), s.Align(s.Stretch), s.Background(v.hover)).Children(func() {
		for _, name := range names {
			segment := strip.Segment()
			p.tabLabel(segment, p.T("density."+name), v)
			// The menu contents remount at the new control size. Only
			// restore focus if this specific switch caused the remount.
			if name == p.densityFocus {
				p.densityFocus = ""
				segment.AutoFocus(ui.FocusOptions{PreventScroll: true})
			}
		}
	})
}

// Bound long, flat menus to the available screen, including user-defined
// workspace lists. The native menu handles dismissal, focus and type-ahead.
func (p Prefs) scrollMenu(open *ui.Signal[bool], label string, choices []Choice, run func(string)) ui.Element {
	c := ui.Current()
	disabled := !slices.ContainsFunc(choices, func(q Choice) bool { return !q.Disabled })
	trigger := p.Button(label, false, disabled, func() {}).Label(label)
	menu := trigger.MenuBase(open)
	menu.Popup(func(panel ui.Element) {
		p.appearance().kit.PaintDialog(c, panel)
		v := p.workbench()
		// Use the space on the larger side of the trigger. The file menu
		// starts higher than workspace actions and fits more rows.
		bounds := trigger.Bounds()
		room := max(bounds.Y, c.Size().Get().Height-bounds.Y-bounds.H)
		panel.Scrollbars(true).ScrollbarStyle(p.Scrollbars()).Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Width(260), s.MaxHeight(max(100, room-22)), s.Padding(6), s.Gap(0), s.Align(s.Stretch), s.Radius(10), s.Overflow(s.Scroll))
		for _, q := range choices {
			item := menu.Item().Label(q.Label).Tooltip(q.Label).Disabled(q.Disabled).FocusRing(true)
			item.Style(s.Padding(0, 14), s.Height(p.Metrics().Control), s.NoShrink(true), s.Radius(6), s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(v.hover)), s.Focused(s.Background(v.selected), s.TextColor(v.selectedText)), s.Pressed(s.Background(v.pressed)), s.Disabled(s.Cursor(s.CursorDefault))).
				OnClick(func() { run(q.ID) }).Children(func() {
				ui.Text(q.Label).Style(flex, s.FontSize(14), s.SingleLine(true)).PassThrough(true)
				if q.Selected {
					ui.Text("✓").Style(s.FontWeight(s.Bold)).PassThrough(true)
				}
			})
		}
	}, ui.Placement{EdgeMargin: 8, Offset: 4})
	return trigger
}
