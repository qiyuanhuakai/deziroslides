package ui

import (
	"bytes"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/desktop"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/patterns"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/themes"
)

// The native canvas and the standalone HTML player share the app palette.
type CanvasTheme struct {
	Background string            `json:"background"`
	Surface    string            `json:"surface"`
	Text       string            `json:"text"`
	Muted      string            `json:"muted"`
	Accent     string            `json:"accent"`
	Selected   string            `json:"selected"`
	Border     string            `json:"border"`
	Radius     int               `json:"radius"`
	Blur       float64           `json:"blur"`
	Tools      map[string]string `json:"tools,omitempty"`
}

type appearance struct {
	kit              controls.Kit
	styles           desktop.Styles
	normal, fallback desktop.Backdrop
	form             *patterns.Form
	toolbar          *patterns.Toolbar
	inputs           *patterns.Inputs
	tokens           theme.Tokens
	canvas           CanvasTheme
	recipe           string
	dark             bool
}

type variant struct {
	material string
	dark     bool
}

// Only the original ui-native skins are used under the MITNC-1.0 option.
// Keep preference keys stable even when recipe filenames differ.
var materials = []string{"flat", "glass", "scifi", "cove", "folio"}

func (p Prefs) ThemeKey() string {
	switch p.Material {
	case "macos", "mica":
		return "flat"
	case "liquid-glass":
		return "glass"
	case "acrylic":
		return "cove"
	}
	if _, ok := appearances[variant{p.Material, p.Dark}]; ok {
		return p.Material
	}
	return "flat"
}

var appearances = loadAppearances()

func loadAppearances() map[variant]*appearance {
	result := make(map[variant]*appearance, 2*len(materials))
	for _, key := range materials {
		id := key
		switch key {
		case "flat":
			id = "macos"
		case "glass":
			id = "liquid-glass"
		}
		data, err := themes.Read(id)
		if err != nil {
			panic(err)
		}
		compiled, err := controls.ReadCompiledTheme(bytes.NewReader(data))
		if err != nil {
			panic(err)
		}
		spec, err := themes.ReadSkin(id)
		if err != nil {
			panic(err)
		}
		skin, err := desktop.CompileSkin(compiled, spec, nil)
		if err != nil {
			panic(err)
		}
		for _, mode := range []string{"light", "dark"} {
			a := bindAppearance(id, mode, skin)
			result[variant{key, a.dark}] = a
		}
	}
	return result
}

func bindAppearance(id, mode string, skin desktop.Skin) *appearance {
	kit, err := skin.Kit(mode)
	if err != nil {
		panic(err)
	}
	// Resolve the window at paint time. The presenter and editor can have
	// different compositor support even while sharing the immutable recipe.
	opts := desktop.Options{TransparentCanvas: func() bool { return ui.Current().Vibrancy().Get() }}
	styles, err := desktop.FromSkin(skin, mode, theme.Select(mode), opts, nil)
	if err != nil {
		panic(err)
	}
	normal, err := skin.Backdrop(mode, true)
	if err != nil {
		panic(err)
	}
	fallback, err := skin.Backdrop(mode, false)
	if err != nil {
		panic(err)
	}
	look, err := skin.Appearance(mode)
	if err != nil {
		panic(err)
	}
	t := kit.DesktopTokens(theme.Select(mode))
	color := func(role string) string {
		c, ok := kit.PaletteColor(role)
		if !ok {
			panic("missing " + id + " theme role " + role)
		}
		return fmt.Sprintf("#%02x%02x%02x%02x", c[0], c[1], c[2], c[3])
	}
	canvas := CanvasTheme{Background: t.Background, Surface: color("surface"), Border: color("border"),
		Text: t.Text, Muted: t.Muted, Accent: t.Accent, Selected: t.Selected, Radius: t.Radius,
		Blur: float64(kit.DesktopWindow(true).BackdropBlur), Tools: toolbarVars(look.Toolbar())}
	// A toolbar floats over arbitrary slide colors. Match FloatingBar's
	// opaque backing, even when the window palette itself is translucent.
	canvas.Tools["--tool-surface"] = t.Panel
	return &appearance{kit: kit, styles: styles, form: styles.Form(), inputs: styles.Inputs(), toolbar: styles.Toolbar(),
		normal: normal, fallback: fallback, tokens: t, canvas: canvas, recipe: id, dark: mode == "dark"}
}

// Project the desktop recipe into CSS variables for the offline player.
func toolbarVars(t theme.ToolbarAppearance) map[string]string {
	css := map[string]string{
		"--tool-size":     fmt.Sprintf("%gpx", t.Button.Width),
		"--tool-radius":   fmt.Sprintf("%gpx", t.Button.Radius),
		"--tool-stroke":   fmt.Sprintf("%gpx", t.Button.BorderWidth),
		"--tool-duration": fmt.Sprintf("%dms", t.TransitionMs),
	}
	hex := func(c [4]uint8) string { return fmt.Sprintf("#%02x%02x%02x%02x", c[0], c[1], c[2], c[3]) }
	state := func(prefix string, w *theme.WidgetStyle) {
		if w == nil {
			return
		}
		css[prefix+"radius"] = fmt.Sprintf("%gpx", w.Radius)
		css[prefix+"stroke"] = fmt.Sprintf("%gpx", w.BorderWidth)
		css[prefix+"fill"] = hex(w.Fill)
		css[prefix+"ink"] = hex(w.Text)
		css[prefix+"border"] = hex(w.Border)
		css[prefix+"offset"] = fmt.Sprintf("%gpx %gpx", w.TranslateX, w.TranslateY)
		var shadows []string
		for _, s := range w.Shadows {
			v := s.Values
			shadow := fmt.Sprintf("%gpx %gpx %gpx %gpx %s", v[0], v[1], v[2], v[3], hex(s.Color))
			if s.Inset {
				shadow = "inset " + shadow
			}
			shadows = append(shadows, shadow)
		}
		if len(shadows) > 0 {
			css[prefix+"shadow"] = strings.Join(shadows, ", ")
		}
	}
	state("--tool-", &t.Button)
	state("--tool-hover-", t.Hover)
	state("--tool-pressed-", t.Pressed)
	state("--tool-selected-", &t.Selected)
	menu := t.Menu.Root
	state("--menu-", &menu.Panel)
	state("--menu-item-", &menu.Item)
	state("--menu-active-", &menu.ActiveItem)
	css["--menu-duration"] = fmt.Sprintf("%dms", t.Menu.TransitionMs)
	return css
}

func (p Prefs) appearance() *appearance {
	return appearances[variant{p.ThemeKey(), p.Dark}]
}
func (p Prefs) CanvasTheme() CanvasTheme { return p.appearance().canvas }

// Preserve the recipe's alpha on chrome without losing the solid accessibility fallback.
func (a *appearance) chrome(c *ui.Context) s.Attr {
	return s.Background(func() s.Color {
		if prefs := c.Preferences(); !prefs.HighContrast && !prefs.ReduceTransparency {
			if surface, ok := a.kit.PaletteColor("surface"); ok {
				// MyGo distinguishes an unset color from an explicit RGBA value.
				return s.RGBA(surface[0], surface[1], surface[2], float32(surface[3])/255)
			}
		}
		color := a.kit.Theme(c).Surface
		color.A = 255
		return color
	})
}

// WindowBase keeps the MyGo root clear behind a composited window. Mount
// once per native window, outside any content rebuilt on skin changes.
func WindowBase(prefs func() Prefs) {
	c := ui.Current()
	look := ui.NewMemo(func() *appearance { return prefs().appearance() })
	backdrop := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if p := c.Preferences(); backdrop.Get() && !p.ReduceTransparency && !p.HighContrast {
			return s.Background(s.Transparent)
		}
		return s.Background(look.Get().kit.Theme(c).Background)
	}))
}

func (a *appearance) window(c *ui.Context) ui.Element {
	return a.kit.Scope(c).MaterialFunc(func() ui.Material {
		if c.Vibrancy().Get() {
			return a.normal
		}
		return a.fallback
	})
}

// GlassRim installs pointer listeners once per rounded panel. The native
// recipe handles reduced motion, high contrast and reduced transparency.
func (p Prefs) GlassRim(panel ui.Element) {
	if a := p.appearance(); a.recipe == "liquid-glass" {
		panel.Style(desktop.GlassRim(ui.Current(), panel, a.dark, nil))
	}
}
