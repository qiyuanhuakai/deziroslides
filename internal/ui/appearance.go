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

// CanvasTheme is resolved next to the native Kit. The embedded editor gets
// the exact same palette, including the recipe's translucent surface color.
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
	kit     controls.Kit
	form    *patterns.Form
	toolbar *patterns.Toolbar
	inputs  *patterns.Inputs
	tokens  theme.Tokens
	canvas  CanvasTheme
	recipe  string
	opacity uint8
}

type variant struct {
	material string
	dark     bool
}

// Keep user preference keys independent of the upstream recipe names.
var appearances = loadAppearances()

func loadAppearances() map[variant]*appearance {
	result := map[variant]*appearance{}
	for key, id := range map[string]string{"flat": "macos", "glass": "liquid-glass"} {
		data, err := themes.Read(id)
		if err != nil {
			panic(err)
		}
		compiled, err := controls.ReadCompiledTheme(bytes.NewReader(data))
		if err != nil {
			panic(err)
		}
		material := map[string]string{"flat": "opaque", "glass": "liquid-glass"}[key]
		skin, err := desktop.CompileSkin(compiled, []byte(`{"material":"`+material+`"}`), nil)
		if err != nil {
			panic(err)
		}
		for dark, mode := range map[bool]string{false: "light", true: "dark"} {
			kit, err := compiled.Kit(mode)
			if err != nil {
				panic(err)
			}
			t := kit.DesktopTokens(theme.Select(mode))
			canvas := canvasPalette(t, 255)
			color := func(role string) string {
				c, ok := kit.PaletteColor(role)
				if !ok {
					panic("missing " + id + " theme role " + role)
				}
				return fmt.Sprintf("#%02x%02x%02x%02x", c[0], c[1], c[2], c[3])
			}
			canvas.Surface = color("surface")
			canvas.Border = color("border")
			canvas.Blur = float64(kit.DesktopWindow(true).BackdropBlur)
			look, err := skin.Appearance(mode)
			if err != nil {
				panic(err)
			}
			canvas.Tools = toolbarVars(look.Toolbar())
			result[variant{key, dark}] = &appearance{kit: kit, tokens: t, canvas: canvas, recipe: id, opacity: 255}
		}
	}
	for _, key := range []string{"mica", "acrylic"} {
		for _, dark := range []bool{false, true} {
			result[variant{key, dark}] = customAppearance(key, dark)
		}
	}
	// Keep pattern paint and window material bound to the very same kit.
	// The patterns are stateless. Each mounted control owns its signals.
	for _, a := range result {
		styles := desktop.FromRecipe(a.kit, a.tokens, desktop.Options{}, nil)
		a.form, a.inputs, a.toolbar = styles.Form(), styles.Inputs(), styles.Toolbar()
	}
	return result
}

// The WebView cannot mount MyGo widgets. Project their state paints from the
// same bundled desktop recipe, without exposing arbitrary CSS to documents.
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
func canvasPalette(t theme.Tokens, alpha uint8) CanvasTheme {
	return CanvasTheme{Background: t.Background, Surface: fmt.Sprintf("%s%02x", t.Panel, alpha), Text: t.Text, Muted: t.Muted, Accent: t.Accent, Selected: t.Selected, Border: t.Border, Radius: t.Radius, Blur: 20}
}

// Mica and Acrylic keep the app's own window tints and system backdrops.
func customAppearance(material string, dark bool) *appearance {
	t := theme.Select("light")
	t.Background, t.Panel, t.Accent, t.Selected, t.Radius = "#eff3fa", "#fbfcff", "#3b5bd6", "#e4ebff", 8
	t.Text, t.Muted, t.Border = "#182338", "#5c6a80", "#d9e1ed"
	opacity := uint8(234)
	if material == "acrylic" {
		t.Background, t.Panel, t.Accent, t.Selected, t.Radius = "#e4f1f4", "#f3fcff", "#057978", "#d4f3f1", 12
		opacity = 201
	}
	if dark {
		base := theme.Select("dark")
		base.Radius = t.Radius
		t = base
		t.Background, t.Panel, t.Border, t.Accent, t.Selected = "#171c28", "#222939", "#384258", "#789afe", "#304264"
		if material == "acrylic" {
			t.Accent = "#50ccc3"
		}
	}
	t.FontSize = 13
	t.FontFamilies = []string{"Segoe UI", "Microsoft YaHei UI", "Noto Sans CJK SC", "sans-serif"}
	return &appearance{kit: controls.NewKit(t, dark), tokens: t, canvas: canvasPalette(t, opacity), opacity: opacity}
}

func (p Prefs) appearance() *appearance {
	if a := appearances[variant{p.Material, p.Dark}]; a != nil {
		return a
	}
	return appearances[variant{"flat", p.Dark}]
}
func (p Prefs) CanvasTheme() CanvasTheme { return p.appearance().canvas }

// DesktopTokens supplies the opaque fallback. Preserve the recipe's alpha
// on chrome so that it doesn't cover the window material.
func (a *appearance) chrome(c *ui.Context) s.Attr {
	return s.Background(func() s.Color {
		color := a.kit.Theme(c).Surface
		if prefs := c.Preferences(); !prefs.HighContrast && !prefs.ReduceTransparency {
			if surface, ok := a.kit.PaletteColor("surface"); ok {
				return s.Color{R: surface[0], G: surface[1], B: surface[2], A: surface[3]}
			}
			color.A = a.opacity
		}
		return color
	})
}

func (a *appearance) window(c *ui.Context) ui.Element {
	if a.recipe != "" {
		kit := a.kit
		if a.canvas.Blur > 0 && !c.Vibrancy().Get() {
			// Fall back only on the window. In-app overlays still have a
			// backdrop to sample even without system compositing.
			kit = kit.WithOpaqueOverlays()
		}
		return kit.WindowSurface(c)
	}
	bg := s.Hex(a.tokens.Background)
	if prefs := c.Preferences(); c.Vibrancy().Get() && !prefs.ReduceTransparency && !prefs.HighContrast {
		bg.A = a.opacity
	}
	return a.kit.Scope(c).Style(s.Background(bg))
}
