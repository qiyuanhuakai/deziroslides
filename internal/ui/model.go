// Package ui provides the native editor. The host owns all document state.
package ui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
)

//go:embed strings.json
var languages []byte

//go:embed themes.json
var palettes []byte
var phrases map[string][2]string
var colors map[string][]any

func init() {
	if err := json.Unmarshal(languages, &phrases); err != nil {
		panic(err)
	}
	if err := json.Unmarshal(palettes, &colors); err != nil {
		panic(err)
	}
}

type Prefs struct {
	Language    string `json:"language"`
	Material    string `json:"material"`
	Dark        bool   `json:"dark"`
	Strip       bool   `json:"strip"`
	Auto        bool   `json:"auto"`
	AutoInstall bool   `json:"autoInstall"`
	Keep        bool   `json:"keep"`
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
	return map[string]mygo.Vibrancy{"mica": mygo.VibrancyMica, "acrylic": mygo.VibrancyAcrylic, "glass": mygo.VibrancyGlass}[p.Material]
}
func (p Prefs) tokens() theme.Tokens {
	a := colors[p.Material]
	if a == nil {
		a = colors["flat"]
	}
	t := theme.Select("light")
	t.Background = a[0].(string)
	t.Panel = a[1].(string)
	t.Accent = a[2].(string)
	t.Selected = a[3].(string)
	t.Text = "#182338"
	t.Muted = "#5c6a80"
	t.Border = "#d9e1ed"
	if p.Dark {
		t = theme.Select("dark")
		t.Background = "#171c28"
		t.Panel = "#222939"
		t.Border = "#384258"
		t.Accent = "#789afe"
		t.Selected = "#304264"
		if p.Material == "glass" {
			t.Accent = "#ab8aff"
		}
		if p.Material == "acrylic" {
			t.Accent = "#50ccc3"
		}
	}
	t.Radius = int(a[4].(float64))
	t.FontSize = 13
	t.FontFamilies = []string{"Segoe UI", "Microsoft YaHei UI", "Noto Sans CJK SC", "sans-serif"}
	return t
}

type Object = map[string]any
type Card struct {
	ID, Title, Note string
	Duration        int
	Ops             []Object
}
type Model struct {
	Prefs
	Title, Scope, Version, Update, Available string
	Index                                    int
	Cards                                    []Card // 0 is always Base
	Objects                                  []Object
	Selected                                 []string
	Camera                                   Object
	Fonts                                    []string
	Width, Height                            float64
	Dirty, Undo, Redo, Ortho, ReadOnly       bool
}
type Action func(name, value string)
type Shell struct {
	Surface                   ui.Element
	Model                     *ui.Signal[*Model]
	Web                       *ui.Signal[*mygo.WebView]
	Do                        Action
	tab                       *ui.Signal[string]
	settings                  *ui.Signal[bool]
	timeline, inspectorScroll *ui.ScrollState
	note                      *ui.Signal[string]
	noteID, noteBase          string
	lastIndex                 int
}

func New(m *Model, do Action) *Shell {
	return &Shell{Model: ui.NewSignal(m), Web: ui.NewSignal[*mygo.WebView](nil), Do: do,
		tab: ui.NewSignal("properties"), settings: ui.NewSignal(false), timeline: ui.NewScrollState(),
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
	return p.Kit.Button(ui.Current(), controls.ButtonOptions{Label: p.T(key), Primary: primary}).OnClick(fn).Style(s.Height(32), s.Padding(0, 12), s.Radius(p.palette.Radius))
}
func (p panel) caption(key string) {
	ui.Text(p.T(key)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
}
func (p panel) heading(key string) {
	ui.Text(p.T(key)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
}
func (p panel) choice(key string, options []string, cur string, fn func(string)) {
	label := func(value string) string {
		if key == "direction" {
			return p.T("dir." + value)
		}
		if key == "fontFamily" {
			return value
		}
		return p.T(value)
	}
	labels := make([]string, len(options))
	for i, o := range options {
		labels[i] = label(o)
	}
	v := ui.NewSignal(label(cur))
	ui.Select(v, labels).Style(s.Grow(1), s.MinWidth(0), s.Height(31)).Label(p.T(key)).OnChange(func() {
		for i, l := range labels {
			if l == v.Peek() {
				fn(options[i])
				return
			}
		}
	})
}
func (p panel) toggle(key string, on bool) {
	v := ui.NewSignal(on)
	ui.Row().Style(row).Children(func() {
		ui.Text(p.T(key)).Style(s.FontSize(13))
		ui.Spacer()
		ui.Switch(v, "").Label(p.T(key)).OnChange(p.run(key))
	})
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
	val := str(initial)
	signal := ui.NewSignal(val)
	p.Kit.CommitField(ui.Current(), signal, controls.FieldOptions{Label: p.T(label)}, nil, func(next string) {
		if next != val {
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
				p.caption(strings.ToUpper(strings.ReplaceAll(k, "rotate", "R")))
				p.field(k, v, prefix+k)
			})
		}
	})
}

var row = s.Of(s.Align(s.Center), s.Gap(8), s.NoShrink(true))
var flex = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
var fill = s.Of(s.Width(s.Fill), s.Height(s.Fill))
