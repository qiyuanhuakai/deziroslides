package ui

import (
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
