package ui

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/themes"
)

func TestOfficialAppearances(t *testing.T) {
	recipes := map[string]string{"flat": "macos", "glass": "liquid-glass", "scifi": "scifi", "cove": "cove", "folio": "folio"}
	if len(materials) != len(recipes) || len(appearances) != 2*len(recipes) {
		t.Fatalf("unexpected catalog: %v", materials)
	}
	for material, id := range recipes {
		if !slices.Contains(materials, material) {
			t.Fatal("missing theme", material)
		}
		data, err := themes.Read(id)
		if err != nil {
			t.Fatal(err)
		}
		var theme struct {
			ID, License string
			Modes       map[string]struct {
				Tokens  CanvasTheme
				Recipes struct {
					Window struct {
						Default struct{ BackdropBlur *float64 }
					}
				}
			}
		}
		if err := json.Unmarshal(data, &theme); err != nil {
			t.Fatal(err)
		}
		if theme.ID != id || theme.License != "LicenseRef-MITNC-1.0 OR GPL-3.0-only" {
			t.Fatalf("%s: %s (%s)", material, theme.ID, theme.License)
		}
		for _, mode := range []string{"light", "dark"} {
			t.Run(material+"/"+mode, func(t *testing.T) {
				p := Prefs{Material: material, Dark: mode == "dark"}
				a := p.appearance()
				if preset, variant := a.kit.DesktopPreset(); preset != id || variant != mode || a.form == nil || a.inputs == nil || a.toolbar == nil {
					t.Fatalf("missing desktop design %q/%q (got %q/%q)", id, mode, preset, variant)
				}
				strength, _ := a.kit.DesktopBlur()
				if material == "glass" || material == "cove" {
					if p.Vibrancy() != mygo.VibrancyGlass || strength <= 0 || a.kit.DesktopWindow(true).Fill[3] >= 255 {
						t.Error("missing translucent backdrop")
					}
				} else if p.Vibrancy() != mygo.VibrancyNone {
					t.Error("opaque theme requested system blur")
				}
				if w := a.kit.DesktopWindow(false); w.Fill[3] != 255 && w.Gradient == nil {
					t.Error("missing opaque fallback")
				}
				skin := theme.Modes[mode]
				want, got := skin.Tokens, p.CanvasTheme()
				// The canvas is opaque, overlay surfaces retain recipe alpha.
				want.Background = want.Background[:7]
				if len(want.Surface) == 7 {
					want.Surface += "ff"
				}
				if len(want.Border) == 7 {
					want.Border += "ff"
				}
				if material == "glass" {
					want.Radius = 8
				}
				// Explicit window paint overrides the generic blur token.
				if blur := skin.Recipes.Window.Default.BackdropBlur; blur != nil {
					want.Blur = *blur
				}
				if p.appearance().recipe != id || math.Abs(got.Blur-want.Blur) > 0.00001 {
					t.Errorf("wrong recipe or backdrop for %s: %s, %f (want %f)", material, p.appearance().recipe, got.Blur, want.Blur)
				}
				got.Blur = want.Blur
				size := map[string]string{"flat": "32px", "glass": "32px", "scifi": "30px", "cove": "32px", "folio": "28px"}[material]
				radius := map[string]string{"flat": "9px", "glass": "9px", "scifi": "3px", "cove": "16px", "folio": "0px"}[material]
				if got.Tools["--tool-size"] != size || got.Tools["--tool-radius"] != radius || got.Tools["--tool-selected-fill"] == got.Tools["--tool-fill"] && got.Tools["--tool-selected-ink"] == got.Tools["--tool-ink"] {
					t.Errorf("wrong toolbar for %s: %+v", material, got.Tools)
				}
				if (material == "flat" || material == "glass") && (got.Tools["--tool-stroke"] != "2px" || got.Tools["--tool-pressed-offset"] != "2px 2px") {
					t.Error("original toolbar lost pressed treatment")
				}
				if material == "glass" && got.Tools["--tool-shadow"] == "" {
					t.Error("missing glass highlights")
				}
				got.Tools = nil
				if !reflect.DeepEqual(got, want) {
					t.Errorf("canvas mismatch\ngot  %+v\nwant %+v", got, want)
				}
			})
		}
	}
}

func TestLegacyMaterials(t *testing.T) {
	for key, want := range map[string]string{"mica": "flat", "acrylic": "cove", "unknown": "flat", "macos": "flat", "liquid-glass": "glass", "": "flat"} {
		for _, dark := range []bool{true, false} {
			p := Prefs{Material: key, Dark: dark}
			if p.ThemeKey() != want || p.appearance() != appearances[variant{want, dark}] {
				t.Errorf("migration: %s -> %s", key, p.ThemeKey())
			}
		}
	}
}

func TestLiveAppearancePreservesSettingsAndNote(t *testing.T) {
	m := Model{Prefs: Prefs{Material: "flat", Language: "zh"}, Scope: "global", Cards: []Card{{}, {ID: "s1", Title: "Step 1", Note: "Original"}}, Index: 1}
	w := New(&m, func(k, v string) {})
	a := ui.NewTester(w.View, 1280, 780)
	defer a.Close()
	a.Frame()
	w.note.Set("Pending")
	w.settings.Set(true)
	a.Frame()
	for _, key := range materials {
		for _, dark := range []bool{false, true} {
			next := m
			next.Material, next.Dark, next.Language = key, dark, "en"
			w.Model.Set(&next)
			a.Frame()
			if !a.HasText(next.T("material")) || !a.HasText(next.T("close")) {
				t.Fatalf("lost settings dialog after switching to %s, dark=%v: %v", key, dark, a.Texts())
			}
			if id, text := w.PendingNote(); id != "s1" || text != "Pending" {
				t.Fatalf("lost note after switching to %s, dark=%v", key, dark)
			}
		}
	}
}

func TestRecipeControlsAtMinimumSize(t *testing.T) {
	for _, material := range materials {
		for _, lang := range []string{"zh", "en"} {
			t.Run(material+"/"+lang, func(t *testing.T) {
				m := Model{Prefs: Prefs{Material: material, Language: lang, Auto: true, Dark: true}, Scope: "from-step", Index: 1, Cards: []Card{{}, {ID: "s1"}}}
				var key, value string
				w := New(&m, func(k, v string) { key, value = k, v })
				view := ui.NewTester(w.View, 1074, 630)
				defer view.Close()
				view.Frame()
				click := func(name string) {
					t.Helper()
					if err := view.Click(m.T(name)); err != nil {
						t.Fatalf("click %q: %v, %v", name, err, view.Texts())
					}
					view.Frame()
				}
				if r, ok := view.Find(m.T("scope")); !ok || r.H > 48 {
					t.Errorf("scope must fit in the toolbar: %+v", r)
				}
				for _, demo := range []string{"example", "exampleReport", "exampleExplore", "timings"} {
					click("file")
					click(demo)
					if key != demo {
						t.Errorf("menu event: %s", key)
					}
				}
				click("step-only")
				if key != "scope" || value != "step-only" {
					t.Errorf("scope event: %s %s", key, value)
				}
				click("settings")
				click("dark")
				if key != "dark" {
					t.Errorf("switch event: %s", key)
				}
				click(material)
				next := "glass"
				if material == next {
					next = "flat"
				}
				click(next)
				if key != "material" || value != next {
					t.Errorf("select must return stable keys: %s %s", key, value)
				}
				click("close")
			})
		}
	}
}
