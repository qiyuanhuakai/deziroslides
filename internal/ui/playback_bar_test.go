package ui

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var updatePlayerThemes = flag.Bool("update-player-themes", false, "write standalone theme defaults")

// The independent file player has no native host to send it a palette.
// Keep a tiny snapshot in sync without linking MyGo into the WASM player.
func TestStandalonePlayerThemes(t *testing.T) {
	path := filepath.Join("..", "..", "frontend", "overlay", "player-themes.json")
	want, err := json.MarshalIndent(map[string]CanvasTheme{
		"light": Prefs{Material: "flat"}.CanvasTheme(),
		"dark":  Prefs{Material: "flat", Dark: true}.CanvasTheme(),
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if *updatePlayerThemes {
		if err := os.WriteFile(path, want, 0644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Fatal("standalone player themes out of date: run go generate ./internal/ui")
	}
}

func TestPlaybackLayout(t *testing.T) {
	v := PlaybackBar
	if v.HideAfterMS <= 0 || v.EdgeHeight <= 0 || len(v.Ink) == 0 ||
		v.MinWidth["inkWithViews"] < v.MinWidth["ink"] {
		t.Fatal("invalid toolbar timing or layout")
	}
	seen := map[string]bool{}
	for _, group := range [][]string{v.Navigation, v.Ink, v.Window} {
		for _, id := range group {
			if seen[id] {
				t.Fatal("duplicate command", id)
			}
			seen[id] = true
			icon := id
			switch id {
			case "find":
				continue
			case "speaker":
				icon = "popout"
			case "more":
				icon = "chevron"
			}
			if v.Icons[icon] == "" || icons[icon] == nil {
				t.Fatal("missing shared playback icon", icon)
			}
		}
	}
}

func TestChromePaintsDeclaredSurface(t *testing.T) {
	p := Prefs{Material: "flat"}
	w := ui.NewTester(func() {
		ui.Box().Style(s.Background(s.RGB(0, 0, 0)), s.Width(64), s.Height(64)).Children(func() {
			ui.Box().Style(p.Chrome(), s.Width(64), s.Height(64))
		})
	}, 64, 64)
	defer w.Close()
	w.Frame()
	if c := w.Image().RGBAAt(32, 32); c.R < 160 || c.G < 160 || c.B < 160 {
		t.Fatalf("chrome left the black backdrop visible: %v", c)
	}
}
