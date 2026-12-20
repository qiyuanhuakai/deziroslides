package ui

import (
	"bytes"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/controls"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/theme"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/themes"
)

// CanvasTheme is resolved next to the native Kit. The embedded editor gets
// the exact same palette, including the recipe's translucent surface color.
type CanvasTheme struct {
	Background string  `json:"background"`
	Surface    string  `json:"surface"`
	Text       string  `json:"text"`
	Muted      string  `json:"muted"`
	Accent     string  `json:"accent"`
	Selected   string  `json:"selected"`
	Border     string  `json:"border"`
	Radius     int     `json:"radius"`
	Blur       float64 `json:"blur"`
}

type appearance struct {
	kit     controls.Kit
	tokens  theme.Tokens
	canvas  CanvasTheme
	recipe  string
	opacity uint8
}

type variant struct {
	material string
	dark     bool
}

// Keep the saved settings keys stable across upgrades. The native MIT module
// calls FlatWhite "macos". ui-presets is not needed to load either recipe.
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
			result[variant{key, dark}] = &appearance{kit: kit, tokens: t, canvas: canvas, recipe: id, opacity: 255}
		}
	}
	for _, key := range []string{"mica", "acrylic"} {
		for _, dark := range []bool{false, true} {
			result[variant{key, dark}] = customAppearance(key, dark)
		}
	}
	return result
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

func (a *appearance) window(c *ui.Context) ui.Element {
	if a.recipe != "" {
		return a.kit.WindowSurface(c)
	}
	bg := s.Hex(a.tokens.Background)
	bg.A = a.opacity
	return a.kit.Scope(c).Style(s.Background(bg))
}
