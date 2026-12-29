package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
)

// All secondary surfaces share the shell's resolved recipe and its
// reduced-transparency fallback. Labels are translated at the call site so
// arbitrary slide titles are never mistaken for strings in the UI catalog.
type Command = controls.ContextAction
type Choice = controls.MenuChoice

func (p Prefs) NativeRoot() ui.Element {
	c := ui.Current()
	c.SetMenuPresentation(ui.PopoverMenus)
	return p.appearance().window(c).Style(fill)
}

func (p Prefs) Chrome() s.Attr { return p.appearance().chrome(ui.Current()) }
func (p Prefs) Button(label string, primary, disabled bool, fn func()) ui.Element {
	return p.appearance().kit.Button(ui.Current(), controls.ButtonOptions{Label: label, Primary: primary, Disabled: disabled}).OnClick(fn).Style(s.Height(32), s.Padding(0, 11), s.FontSize(13), s.NoShrink(true), s.SingleLine(true))
}
func (p Prefs) Icon(id, label string, active, disabled bool, fn func()) ui.Element {
	svg := icons[id]
	if svg == nil {
		return p.Button(label, active, disabled, fn)
	}
	return p.appearance().toolbar.IconButton(ui.Current(), svg, label, active, disabled).OnClick(fn).Label(label)
}
func (p Prefs) Field(label string, sig *ui.Signal[string]) *ui.TextInputElement {
	v := p.appearance().inputs.TextField(ui.Current(), sig, label)
	v.Style(s.MinWidth(0), s.Height(32), s.FontSize(13), s.Padding(4, 8))
	return v
}
func (p Prefs) Area(label string, v *ui.Signal[string], readOnly, mono bool) *ui.TextAreaElement {
	return p.appearance().kit.TextArea(ui.Current(), v, controls.FieldOptions{Label: label, ReadOnly: readOnly, Monospace: mono})
}
func (p Prefs) Range(label string, signal *ui.Signal[float64], low, high, step float64) ui.Element {
	return p.appearance().kit.Slider(signal, controls.SliderOptions{Label: label, Min: low, Max: high, Step: step}).Style(s.Height(27), s.MinWidth(0), s.Grow(1))
}
func (p Prefs) Toggle(label string, on bool, fn func(bool)) ui.Element {
	v := ui.NewSignal(on)
	return p.appearance().form.Toggle(ui.Current(), v, label).OnChange(func() { fn(v.Peek()) })
}
func (p Prefs) ContextMenu(el ui.Element, open *ui.Signal[bool], items func() []Command) {
	if open == nil {
		open = ui.NewSignal(false)
	}
	p.appearance().kit.AttachContextMenu(ui.Current(), el, open, items)
}
func (p Prefs) Menu(open *ui.Signal[bool], label string, items []Choice, run func(string)) ui.Element {
	if open == nil {
		open = ui.NewSignal(false)
	}
	return p.scrollMenu(open, label, items, run).Style(s.Height(32), s.FontSize(13), s.Padding(0, 10), s.SingleLine(true))
}

// Use the same scalable chevron as deziro-ui's Select control. Keep it
// separate from the accessible label and let the menu own the whole hit area.
func menuChevron(button ui.Element, label string) ui.Element {
	size, gap := float32(16), float32(5)
	if label == "" {
		size, gap = 18, 0
	}
	return button.Style(s.Gap(gap), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Icon(controls.Glyph("ChevronDown")).Style(s.Width(size), s.Height(size), s.NoShrink(true)).PassThrough(true)
	})
}

func (p Prefs) DropMenu(open *ui.Signal[bool], label string, items []Choice, run func(string)) ui.Element {
	return menuChevron(p.Menu(open, label, items, run), label)
}
func (p Prefs) ToolDropdown(label string, items []Choice, run func(string)) ui.Element {
	return menuChevron(p.ToolMenu(label, items, run), label)
}

func (p Prefs) Select(label, cur string, items []Choice, run func(string)) ui.Element {
	v := ui.NewSignal(cur)
	opts := make([]patterns.SelectOption, 0, len(items))
	for _, item := range items {
		if !item.Disabled {
			opts = append(opts, patterns.SelectOption{Value: item.ID, Label: item.Label})
		}
	}
	return p.scrollSelect(label, v, opts, len(opts) == 0).OnChange(func() { run(v.Peek()) }).Style(s.Height(32), s.MinWidth(0), s.FontSize(13))
}
func (p Prefs) Dialog(open *ui.Signal[bool], body func(ui.Element)) {
	ui.Dialog(open, func(panel ui.Element) {
		if a := p.appearance(); a.recipe != "" {
			a.kit.PaintDialog(ui.Current(), panel)
		}
		body(panel)
	})
}

func (p Prefs) FontPicker(family *ui.Signal[string], families []string) ui.Element {
	opts := make([]patterns.SelectOption, 0, len(families))
	for _, f := range families {
		opts = append(opts, patterns.SelectOption{Value: f, Label: f, FontFamily: f})
	}
	return p.appearance().inputs.SearchSelect(ui.Current(), patterns.SearchSelectOptions{
		Label: p.T("fontFamily"), Placeholder: p.T("searchFont"), NoMatches: p.T("noFonts"), Value: family, Choices: opts, OnChange: family.Set,
	}).Style(s.MinWidth(0), s.Width(s.Fill), s.Height(32))
}

func (p Prefs) ToolNumber(label, initial string, mixed bool, commit func(string)) ui.Element {
	value := ui.NewSignal(initial)
	ctx := ui.Current()
	field := p.appearance().inputs.NumberField(ctx, value, label)
	if mixed {
		field.Placeholder("—").Label(label + " · " + p.T("mixed"))
	}
	controls.BindFieldCommit(ctx, field, value, func() bool { return false }, func(next string) {
		if next != initial && next != "" {
			commit(next)
		}
	})
	return field.Style(s.MinWidth(0), s.Padding(0, 4), s.FontSize(13), s.Height(p.Metrics().Control))
}
