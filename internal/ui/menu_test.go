package ui

import "testing"

func TestMenuRecipe(t *testing.T) {
	for _, m := range []string{"flat", "glass"} {
		for _, dark := range []bool{true, false} {
			tools := Prefs{Material: m, Dark: dark}.CanvasTheme().Tools
			if tools["--menu-item-ink"] != tools["--menu-active-ink"] || tools["--menu-active-ink"] != map[bool]string{true: "#f5f5f7ff", false: "#1d1d1fff"}[dark] {
				t.Fatalf("incorrect menu foreground for %s dark=%v", m, dark)
			}
			if tools["--menu-active-ink"] == "" || tools["--menu-active-fill"] == "" {
				t.Fatal("missing recipe")
			}
		}
	}
}
