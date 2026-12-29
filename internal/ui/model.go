// Package ui provides the native editor. The host owns all document state.
package ui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/graphics"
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
	"github.com/qiyuanhuakai/deziroslides/internal/store"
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
	ConfirmMotion bool              `json:"confirmMotion,omitempty"`
	Graphics      string            `json:"graphics,omitempty"`
	GPUHistory    *[4]graphics.Cost `json:"graphicsCosts,omitempty"`
	RecentShapes  string            `json:"recentShapes,omitempty"`
	NoSnap        bool              `json:"noSnap,omitempty"`
	Rulers        bool              `json:"rulers,omitempty"`
	SnapOff       uint16            `json:"snapOff,omitempty"`
	SnapGrid      bool              `json:"snapGrid,omitempty"`
	SnapReach     int               `json:"snapReach,omitempty"`
	GridStep      int               `json:"gridStep,omitempty"`
	Margin        int               `json:"safeMargin,omitempty"`
	Density       string            `json:"density,omitempty"`
	FontUnit      string            `json:"fontUnit,omitempty"`
	NoPreviews    bool              `json:"noPreviews,omitempty"`
	Language      string            `json:"language"`
	Material      string            `json:"material"`
	Dark          bool              `json:"dark"`
	Strip         bool              `json:"strip"`
	Auto          bool              `json:"auto"`
	UpdateChannel string            `json:"updateChannel,omitempty"`
	AutoInstall   bool              `json:"autoInstall"`
	Keep          bool              `json:"keep"`
	WheelZoom     bool              `json:"wheelZoom,omitempty"`
	ReverseWheel  bool              `json:"reverseWheel,omitempty"`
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
	Ops, Motion     []Object
	Starts          map[string]int
}
type Model struct {
	InlineText                  *store.TextFormat
	InlineBold, InlineMixedBold bool
	SourceKind                  string
	Subscene                    bool
	Ordinary                    bool
	Prefs
	PageID, PageTitle, Layout, Background, Transition, ThemeID, RouteID string
	PageNumber, PageCount                                               int
	Routes, Unplaced                                                    []string
	CustomLayouts                                                       []string
	Labels                                                              map[string]string
	UpdateLocked                                                        bool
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
	workspaceState
	Logo                       *ui.Bitmap
	Window                     *mygo.Window
	Maximized, inspectorHidden *ui.Signal[bool]
	panelWidth                 *ui.Signal[float32]
	Surface                    ui.Element
	Model                      *ui.Signal[*Model]
	Content                    func()
	MotionDock                 func()
	PartInspector              func() (string, func())
	TimeInspector              func()
	DrivenField                func(string, []string) string
	MotionInspector            func()
	AnimationPane              func()
	EntryPreview               func(string)
	EntryTargets               func() map[string]bool
	SelectMotion               func(string)
	MotionName                 func(Object) string
	// MotionValues is sampled only while the property inspector is visible.
	MotionValues                           func() (map[string]Object, Object)
	MotionKey                              func(string) (string, string, func())
	WideDialog                             *ui.Signal[bool]
	Do                                     Action
	tab                                    *ui.Signal[string]
	settings                               *ui.Signal[bool]
	densityFocus, themeFocus, channelFocus string
	optionScroll                           *ui.ScrollState
	spatial, camera                        *ui.Signal[bool]
	compactTimeline                        *ui.Signal[bool]
	timelinePage                           string
	hadSteps                               bool
	selectedEffects                        *ui.Signal[bool]
	openEffect                             *ui.Signal[string]
	effectContext                          string
	lastObject                             string
	timeline, inspectorScroll              *ui.ScrollState
	note                                   *ui.Signal[string]
	noteID, noteBase                       string
	lastIndex                              int
}

func New(m *Model, do Action) *Shell {
	return &Shell{workspaceState: newWorkspaceState(), Maximized: ui.NewSignal(false), inspectorHidden: ui.NewSignal(false), panelWidth: ui.NewSignal(defaultInspector), Model: ui.NewSignal(m), Do: do, WideDialog: ui.NewSignal(false),
		tab: ui.NewSignal("properties"), settings: ui.NewSignal(false), timeline: ui.NewScrollState(),
		spatial: ui.NewSignal(false), camera: ui.NewSignal(false), compactTimeline: ui.NewSignal(false),
		selectedEffects: ui.NewSignal(false), openEffect: ui.NewSignal(""),
		optionScroll: ui.NewScrollState(), inspectorScroll: ui.NewScrollState(), lastIndex: -1}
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
	return p.Kit.Button(ui.Current(), controls.ButtonOptions{Label: p.T(key), Primary: primary}).OnClick(fn).Style(s.Height(p.Metrics().Control), s.Padding(0, p.Metrics().ToolInset+3))
}
func (p panel) caption(key string) {
	ui.Text(p.T(key)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
}
func (p panel) heading(key string) {
	ui.Text(p.T(key)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
}
func (p panel) menuChoices(keys []string) []Choice {
	items := make([]Choice, len(keys))
	for i, key := range keys {
		items[i] = Choice{ID: key, Label: p.T(key), Disabled: (key == "save" || key == "saveAs") && p.ReadOnly}
	}
	return items
}
func (p panel) menu(name string, keys []string, pick func(string)) ui.Element {
	return p.Prefs.Menu(nil, p.T(name), p.menuChoices(keys), pick).Style(s.Height(p.Metrics().Control))
}
func (p panel) choice(key string, options []string, cur string, fn func(string)) {
	p.choiceValue(key, options, cur, false, fn)
}
func (p panel) fieldLock(key string) string {
	if p.DrivenField == nil {
		return ""
	}
	return p.DrivenField(key, p.Selected)
}
func (p panel) choiceValue(key string, options []string, cur string, mixed bool, fn func(string)) {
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
	reason := ""
	if key == "fontFamily" {
		reason = p.fieldLock("style.fontFamily")
	}
	disabled := reason != "" || p.ReadOnly && key != "material" && key != "language" && key != "fontUnit"
	for i, o := range options {
		choices[i] = patterns.SelectOption{Value: o, Label: label(o)}
		if key == "fontFamily" {
			choices[i].FontFamily = o
		}
	}
	if mixed {
		cur = ""
		choices = append([]patterns.SelectOption{{Value: "", Label: p.T("mixed"), Disabled: true}}, choices...)
	}
	c, inputs, v := ui.Current(), p.appearance().inputs, ui.NewSignal(cur)
	var field ui.Element
	if key == "fontFamily" {
		field = inputs.SearchSelect(c, patterns.SearchSelectOptions{
			Label: p.T(key), Placeholder: p.T("searchFont"), NoMatches: p.T("noFonts"),
			Value: v, Choices: choices, OnChange: fn, Disabled: disabled,
		})
	} else {
		field = p.scrollSelect(p.T(key), v, choices, disabled).OnChange(func() { fn(v.Peek()) })
	}
	if reason != "" {
		field.Tooltip(reason)
	}
	field.Style(s.Grow(1), s.MinWidth(0), s.Height(p.Metrics().Field))
}
func (p panel) toggle(key string, on bool) {
	p.toggleValue(key, on, false)
}
func (p panel) toggleValue(key string, on, mixed bool) {
	label := p.T(key)
	if mixed {
		label += " · " + p.T("mixed")
	}
	p.appearance().form.Toggle(ui.Current(), ui.NewSignal(on), label).
		Disabled(p.fieldLock(key) != "" || p.ReadOnly && (key == "lockedLayout" || key == "visible")).OnChange(p.run(key)).Style(s.MinHeight(p.Metrics().Target(0)))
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
	if numeric && strings.HasPrefix(key, "prop.") && store.Geometric(strings.TrimPrefix(key, "prop.")) {
		initial = math.Round(size*1000) / 1000
	}
	if numeric && key == "style.fontSize" {
		initial = math.Round(size*1e4) / 1e4
	}
	if points {
		initial = math.Round(size*.75*1e4) / 1e4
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
	if reason := p.fieldLock(key); reason != "" {
		input.ReadOnly(true).Tooltip(reason).Style(s.MinWidth(0), s.Grow(1), s.Height(p.Metrics().Field), s.Padding(4, 8), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		return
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
	}).Style(s.MinWidth(0), s.Grow(1), s.Height(p.Metrics().Field), s.Padding(4, 8), s.FontSize(13))
	p.keyButton(key, mixed)
}
func (p panel) keyButton(key string, mixed bool) {
	if p.MotionKey == nil || p.InlineText != nil || !p.MotionOpen() || p.fieldLock(key) != "" {
		return
	}
	glyph, help, run := p.MotionKey(strings.TrimPrefix(key, "prop."))
	if run == nil {
		return
	}
	if mixed {
		glyph = "◩"
		help = p.T("mixed") + " · " + help
	}
	p.button(glyph, glyph == "◆", run).Tooltip(help).Label(help).Style(s.NoShrink(true), s.Width(23), s.Height(24), s.MinWidth(0), s.Padding(0), s.FontSize(15))
}
func (p panel) fieldLabel(key string) {
	ui.Text(p.T(key)).Style(s.Width(78), s.NoShrink(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).TooltipTruncated()
}

// The same field stays mounted when expanded, preserving the selection,
// input method composition and caret while the surrounding list reflows.
func (p panel) titleField(label, value, key string) {
	c := ui.Current()
	draft := ui.NewSignal(value)
	ui.Row().Style(row).Children(func() {
		p.fieldLabel(label)
		focused := ui.NewSignal(false)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Width(0), s.Align(s.Stretch)).Children(func() {
			editor := p.Area(p.T(label), draft, p.ReadOnly, false).Lines(1, 1)
			editor.Style(s.MinWidth(0), s.Width(s.Fill), s.NoShrink(true), s.MinHeight(p.Metrics().Field), s.Height(s.Auto), s.Padding(min(5, p.Metrics().Padding-2), 8), s.FontSize(13),
				s.Dynamic(func() s.Attr {
					if focused.Get() {
						return s.TextColor(s.Palette.Text)
					}
					return s.TextColor(s.Transparent)
				})).
				Tooltip(func() string {
					if draft.Get() == "" {
						return p.T("titleHelp")
					}
					return draft.Get() + "\n" + p.T("titleHelp")
				})
			editor.ScrollbarStyle(p.Scrollbars()).Scrollbars(false)
			// A true single-line preview avoids the top of the next row
			// showing through at fractional display scales.
			ui.Dynamic(func() {
				if focused.Get() {
					return
				}
				ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Left(9), s.Right(9), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
					ui.Text(func() string { return strings.Join(strings.Fields(draft.Get()), " ") }).Style(flex, s.SingleLine(true), s.FontSize(13)).PassThrough(true)
				})
			})
			editor.OnSubmit(func() {
				if !editor.Composing() {
					c.Blur()
				}
			})
			editor.OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEscape || editor.Composing() {
					return false
				}
				draft.Set(value)
				c.Blur()
				return true
			})
			editor.OnFocus(func(on bool) {
				focused.Set(on)
				editor.Scrollbars(on)
				if on {
					editor.Lines(3, 7)
					return
				}
				editor.Lines(1, 1)
				if p.ReadOnly || draft.Peek() == value {
					return
				}
				m := p.Shell.Model.Peek()
				if key == "pageTitle" && (m.PageID != p.PageID || m.Subscene != p.Subscene || m.PageTitle != value) || key == "title" && m.Title != value {
					return
				}
				p.Do(key, draft.Peek())
			})
		})
	})
}
func (p panel) property(name string, val any, key string) {
	ui.Row().Style(row).Children(func() {
		p.fieldLabel(name)
		p.field(name, val, key)
	})
}
func (p panel) pair(o Object, prefix string, keys ...string) {
	p.selectionPair(o, nil, prefix, keys...)
}
func (p panel) selectionPair(o Object, sel objectSelection, prefix string, keys ...string) {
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
				p.valueField(k, v, prefix+k, sel.mixed(k))
			})
		}
	})
}

var row = s.Of(s.Align(s.Center), s.Gap(8), s.NoShrink(true))
var flex = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
var fill = s.Of(s.Width(s.Fill), s.Height(s.Fill))
