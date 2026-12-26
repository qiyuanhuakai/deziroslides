// Package ui provides the native editor. The host owns all document state.
package ui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
)

//go:embed strings.json
var languages []byte

var phrases map[string][2]string

func init() {
	if err := json.Unmarshal(languages, &phrases); err != nil {
		panic(err)
	}
}

type Prefs struct {
	FontUnit     string `json:"fontUnit,omitempty"`
	NoPreviews   bool   `json:"noPreviews,omitempty"`
	Language     string `json:"language"`
	Material     string `json:"material"`
	Dark         bool   `json:"dark"`
	Strip        bool   `json:"strip"`
	Auto         bool   `json:"auto"`
	AutoInstall  bool   `json:"autoInstall"`
	Keep         bool   `json:"keep"`
	WheelZoom    bool   `json:"wheelZoom,omitempty"`
	ReverseWheel bool   `json:"reverseWheel,omitempty"`
}

// Locale also drives MyGo's built-in text editing and accessibility labels.
func (p Prefs) Locale() string {
	if p.Language == "en" {
		return "en"
	}
	return "zh-Hans"
}
func (p Prefs) SizeUnit() string {
	if p.FontUnit == "pt" {
		return "pt"
	}
	return "px"
}
func (p Prefs) T(key string) string {
	if pair, ok := phrases[key]; ok {
		if p.Language == "en" {
			return pair[1]
		}
		return pair[0]
	}
	return key
}
func (p Prefs) Vibrancy() mygo.Vibrancy {
	switch p.Material {
	case "mica":
		return mygo.VibrancyMica
	case "acrylic":
		return mygo.VibrancyAcrylic
	}
	// The UI kit draws the in-window material. MyGo independently enables
	// the system backdrop only for a translucent, blurred window.
	window := p.appearance().kit.DesktopWindow(true)
	if window.BackdropBlur > 0 && window.Fill[3] < 255 {
		return mygo.VibrancyGlass
	}
	return mygo.VibrancyNone
}

type Object = map[string]any
type Card struct {
	ID, Title, Note string
	Duration        int
	Ops             []Object
	Starts          map[string]int
}
type Model struct {
	SourceKind string
	Subscene   bool
	Ordinary   bool
	Prefs
	PageID, PageTitle, Layout, Background, Transition, ThemeID, RouteID string
	PageNumber, PageCount                                               int
	Routes, Unplaced                                                    []string
	CustomLayouts                                                       []string
	Labels                                                              map[string]string
	Title, Scope, Version, Update, Available                            string
	Index                                                               int
	Cards                                                               []Card // 0 is always Base
	Objects                                                             []Object
	Selected                                                            []string
	Camera                                                              Object
	Fonts                                                               []string
	Width, Height                                                       float64
	Dirty, Undo, Redo, Ortho, ReadOnly                                  bool
}
type Action func(name, value string)
type Shell struct {
	Logo                       *ui.Bitmap
	Window                     *mygo.Window
	Maximized, inspectorHidden *ui.Signal[bool]
	panelWidth                 *ui.Signal[float32]
	Surface                    ui.Element
	Model                      *ui.Signal[*Model]
	Content                    func()
	WideDialog                 *ui.Signal[bool]
	Do                         Action
	tab                        *ui.Signal[string]
	settings                   *ui.Signal[bool]
	spatial, camera            *ui.Signal[bool]
	compactTimeline            *ui.Signal[bool]
	timelinePage               string
	hadSteps                   bool
	selectedEffects            *ui.Signal[bool]
	openEffect                 *ui.Signal[string]
	effectContext              string
	lastObject                 string
	timeline, inspectorScroll  *ui.ScrollState
	note                       *ui.Signal[string]
	noteID, noteBase           string
	lastIndex                  int
}

func New(m *Model, do Action) *Shell {
	return &Shell{Maximized: ui.NewSignal(false), inspectorHidden: ui.NewSignal(false), panelWidth: ui.NewSignal(defaultInspector), Model: ui.NewSignal(m), Do: do, WideDialog: ui.NewSignal(false),
		tab: ui.NewSignal("properties"), settings: ui.NewSignal(false), timeline: ui.NewScrollState(),
		spatial: ui.NewSignal(false), camera: ui.NewSignal(false), compactTimeline: ui.NewSignal(false),
		selectedEffects: ui.NewSignal(false), openEffect: ui.NewSignal(""),
		inspectorScroll: ui.NewScrollState(), lastIndex: -1}
}

func (w *Shell) PendingNote() (id, value string) {
	if w.note != nil && w.noteID != "" && w.note.Peek() != w.noteBase {
		return w.noteID, w.note.Peek()
	}
	return "", ""
}

type panel struct {
	*Shell
	*Model
	controls.Kit
	palette theme.Tokens
}

func (p panel) run(key string) func() { return func() { p.Do(key, "") } }
func (p panel) button(key string, primary bool, fn func()) ui.Element {
	return p.Kit.Button(ui.Current(), controls.ButtonOptions{Label: p.T(key), Primary: primary}).OnClick(fn).Style(s.Height(32), s.Padding(0, 12))
}
func (p panel) caption(key string) {
	ui.Text(p.T(key)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
}
func (p panel) heading(key string) {
	ui.Text(p.T(key)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
}
func (p panel) menu(name string, keys []string, pick func(string)) ui.Element {
	items := make([]controls.MenuChoice, len(keys))
	for i, key := range keys {
		items[i] = controls.MenuChoice{ID: key, Label: p.T(key), Disabled: (key == "save" || key == "saveAs") && p.ReadOnly}
	}
	return p.Kit.Menu(ui.Current(), ui.NewSignal(false), p.T(name), items, pick)
}
func (p panel) choice(key string, options []string, cur string, fn func(string)) {
	label := func(value string) string {
		if (key == "route" || key == "pageLayout") && p.Labels[key+"."+value] != "" {
			return p.Labels[key+"."+value]
		}
		if key == "direction" {
			return p.T("dir." + value)
		}
		if key == "fontFamily" {
			switch value {
			case "system-ui", "sans-serif", "serif", "monospace":
				return p.T("font." + value)
			}
			return value
		}
		return p.T(value)
	}
	choices := make([]patterns.SelectOption, len(options))
	disabled := p.ReadOnly && key != "material" && key != "language" && key != "fontUnit"
	for i, o := range options {
		choices[i] = patterns.SelectOption{Value: o, Label: label(o)}
		if key == "fontFamily" {
			choices[i].FontFamily = o
		}
	}
	c, inputs, v := ui.Current(), p.appearance().inputs, ui.NewSignal(cur)
	var field ui.Element
	if key == "fontFamily" {
		field = inputs.SearchSelect(c, patterns.SearchSelectOptions{
			Label: p.T(key), Placeholder: p.T("searchFont"), NoMatches: p.T("noFonts"),
			Value: v, Choices: choices, OnChange: fn, Disabled: disabled,
		})
	} else {
		field = inputs.Select(c, v, p.T(key), choices, disabled).OnChange(func() { fn(v.Peek()) })
	}
	field.Style(s.Grow(1), s.MinWidth(0), s.Height(31))
}
func (p panel) segments(label, cur string, keys []string, fn func(string)) {
	options := make([]controls.RadioOption, len(keys))
	for i, key := range keys {
		options[i] = controls.RadioOption{Value: key, Label: p.T(key), Disabled: label == "scope" && (p.ReadOnly || p.Index == 0 && key != "global")}
	}
	p.appearance().form.Choices(ui.Current(), p.T(label), func() string { return cur }, options, true, nil, fn)
}
func (p panel) toggle(key string, on bool) {
	p.appearance().form.Toggle(ui.Current(), ui.NewSignal(on), p.T(key)).
		Disabled(p.ReadOnly && (key == "lockedLayout" || key == "visible")).OnChange(p.run(key))
}
func str(v any) string {
	if v == nil {
		return ""
	}
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}
func (p panel) field(label string, initial any, key string) {
	p.valueField(label, initial, key, false)
}

func (p panel) valueField(label string, initial any, key string, mixed bool) {
	size, numeric := initial.(float64)
	points := numeric && key == "style.fontSize" && p.SizeUnit() == "pt"
	if points {
		initial = math.Round(size*0.75*1e6) / 1e6
	}
	val := str(initial)
	if mixed {
		val = ""
	}
	signal := ui.NewSignal(val)
	c, inputs := ui.Current(), p.appearance().inputs
	field := inputs.TextField
	switch initial.(type) {
	case int, float64:
		field = inputs.NumberField
	}
	input := field(c, signal, p.T(label))
	if mixed {
		input.Placeholder(p.T("mixed")).Label(p.T(label) + " · " + p.T("mixed"))
	}
	controls.BindFieldCommit(c, input, signal, func() bool { return p.ReadOnly }, func(next string) {
		if next != val {
			if points {
				if v, err := strconv.ParseFloat(next, 64); err == nil {
					next = str(math.Round(v*4/3*1e6) / 1e6)
				}
			}
			p.Do(key, next)
		}
	}).Style(s.MinWidth(0), s.Grow(1), s.Height(31), s.Padding(4, 8), s.FontSize(13))
}
func (p panel) property(name string, val any, key string) {
	ui.Row().Style(row).Children(func() {
		ui.Text(p.T(name)).Style(s.Width(78), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		p.field(name, val, key)
	})
}
func (p panel) pair(o Object, prefix string, keys ...string) {
	ui.Row().Style(row).Children(func() {
		for _, k := range keys {
			ui.Row().Style(s.Grow(1), s.Width(0), s.Align(s.Center), s.Gap(4)).Children(func() {
				v := o[k]
				if v == nil {
					v = 0
					if k == "scale" || k == "opacity" {
						v = 1
					}
				}
				caption := strings.ToUpper(strings.ReplaceAll(k, "rotate", "R"))
				switch k {
				case "w":
					caption = p.T("shortWidth")
				case "h":
					caption = p.T("shortHeight")
				case "scale":
					caption = p.T("scale")
				case "pivotX", "pivotY":
					caption = p.T(k)
				}
				p.caption(caption)
				p.field(k, v, prefix+k)
			})
		}
	})
}

var row = s.Of(s.Align(s.Center), s.Gap(8), s.NoShrink(true))
var flex = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
var fill = s.Of(s.Width(s.Fill), s.Height(s.Fill))
