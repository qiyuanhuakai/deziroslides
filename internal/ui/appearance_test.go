package ui

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziro-ui/packages/ui-native/themes"
)

func TestOfficialAppearances(t *testing.T) {
	for material, id := range map[string]string{"flat": "macos", "glass": "liquid-glass"} {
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
		if theme.ID != id || theme.License != "MIT" {
			t.Fatalf("%s: %s (%s)", material, theme.ID, theme.License)
		}
		for _, mode := range []string{"light", "dark"} {
			t.Run(material+"/"+mode, func(t *testing.T) {
				p := Prefs{Material: material, Dark: mode == "dark"}
				skin := theme.Modes[mode]
				want, got := skin.Tokens, p.CanvasTheme()
				// Explicit window paint overrides the generic blur token.
				if blur := skin.Recipes.Window.Default.BackdropBlur; blur != nil {
					want.Blur = *blur
				}
				if p.appearance().recipe != id || math.Abs(got.Blur-want.Blur) > 0.00001 {
					t.Errorf("wrong recipe or backdrop for %s: %s, %f (want %f)", material, p.appearance().recipe, got.Blur, want.Blur)
				}
				got.Blur = want.Blur
				if got != want {
					t.Errorf("canvas mismatch\ngot  %+v\nwant %+v", got, want)
				}
			})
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
	for _, key := range []string{"glass", "mica", "acrylic", "flat"} {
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
