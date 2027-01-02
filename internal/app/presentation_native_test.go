package app

import (
	"encoding/binary"
	"fmt"
	"github.com/egoist/mygo"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/plugins/audiocapture"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func nativeSurface(t *testing.T, kind, locale string) *audienceSurface {
	t.Helper()
	d, err := store.NewExample(kind, locale, "")
	if kind == "explore" {
		raw, e := os.ReadFile("../../examples/explore.deziro.json")
		if e != nil {
			t.Fatal(e)
		}
		d, err = store.Parse(raw)
	}
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	r := db.Read()
	p, err := r.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	r.Plan, err = r.Playback(true)
	if err != nil {
		t.Fatal(err)
	}
	h := &host{doc: db, prefs: desktop.Prefs{Material: "flat", Language: locale, Dark: locale == "en"}}
	sh := &show{host: h, public: p, leader: presenter.New(r, 0, false), start: time.Now(), stop: make(chan struct{}), tick: make(chan struct{}, 1), writableBook: true}
	h.show = sh
	a, err := newAudience(sh, h.prefs)
	if err != nil {
		t.Fatal(err)
	}
	sh.surface = a
	sh.emit()
	initial := <-a.jobs
	initial.release()
	f, err := a.eval.Sample(0, math.Inf(1), initial.options)
	if err != nil {
		t.Fatal(err)
	}
	a.current = &stage.Delta{Frame: *f}
	a.updatePrivate()
	return a
}
func saveNativeUI(t *testing.T, v *ui.Tester, stem string) {
	t.Helper()
	dir := os.Getenv("SLIDES_RENDER_DIR")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, stem+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, v.Image()); err != nil {
		t.Fatal(err)
	}
}
func TestNativePresentationMenus(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, speaker := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/speaker-%t", lang, speaker), func(t *testing.T) {
				a := nativeSurface(t, "matrix", lang)
				view := a.view
				if speaker {
					view = a.speakerView
				}
				v := ui.NewTester(view, 1190, 740)
				defer v.Close()
				v.SetLocale(a.prefs.Locale())
				v.SetSystemMenus(true)
				v.Frame()
				saveNativeUI(t, v, fmt.Sprintf("native-%s-%t", lang, speaker))
				v.RightClickAt(ui.Point{X: 160, Y: 154})
				v.Frame()
				v.Advance(180 * time.Millisecond)
				v.Frame()
				name := a.prefs.T("menuTools")
				r, ok := v.Find(name)
				if !ok || v.SystemMenu() != nil {
					t.Fatalf("missing %s: %v", name, v.Texts())
				}
				v.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
				v.Frame()
				v.Advance(350 * time.Millisecond)
				v.Frame()
				saveNativeUI(t, v, fmt.Sprintf("native-menu-%s-%t", lang, speaker))
				if err := v.Click(a.prefs.T("pen")); err != nil {
					t.Fatalf("hover: %v %v", err, v.Texts())
				}
				v.Frame()
				if a.ink.Tool != "pen" || a.cursor.Peek() != "pen" {
					t.Fatal("pen not active")
				}
				v.Drag(ui.Point{X: 160, Y: 160}, ui.Point{X: 250, Y: 220})
				v.Frame()
				if len(a.ink.Strokes) == 0 {
					t.Fatal("pen did not draw")
				}
				a.command("eraser")
				v.Frame()
				v.ClickAt(ui.Point{X: 161, Y: 160})
				v.Frame()
				if len(a.ink.Strokes) != 0 {
					t.Fatal("eraser did not erase")
				}
				if speaker {
					a.note = "Testing\nA long speaker note"
					a.bar.Set("note")
					v.Frame()
					if !strings.Contains(strings.Join(v.Texts(), " "), "Testing") {
						t.Fatalf("note absent %v", v.Texts())
					}
				}
			})
		}
	}
}
func TestNativePhaseMenuStaysOpen(t *testing.T) {
	a := nativeSurface(t, "explore", "zh")
	a.jump(3, false)
	v := ui.NewTester(a.view, 1200, 690)
	defer v.Close()
	v.SetLocale(a.prefs.Locale())
	v.SetSystemMenus(true)
	v.Frame()
	items := a.modes()
	var label string
	for _, v := range items {
		if v.Selected {
			label = v.Label
		}
	}
	if err := v.Click(label); err != nil {
		t.Fatalf("trigger %q: %v %v", label, err, v.Texts())
	}
	v.Frame()
	a.wakeTime = time.Now().Add(-10 * time.Second)
	a.hovered = false
	a.show.emit()
	v.Advance(3 * time.Second)
	v.Frame()
	if !a.awake.Peek() || !a.choices.Peek() || v.SystemMenu() != nil {
		t.Fatalf("lost menu %v", v.Texts())
	}
	if err := v.Click(a.prefs.T("compare_single")); err != nil {
		t.Fatalf("click %v %v", err, v.Texts())
	}
	v.Frame()
	if a.local()["mode"] != "single" {
		t.Fatalf("mode %v", a.local()["mode"])
	}
	a.show.emit()
	v.Frame()
	if a.column(1) == false {
		t.Fatalf("single column could not advance %v", a.local())
	}
	if a.ink.Status != "playing" && a.soloNumber() != 1 {
		t.Fatalf("no solo animation, status=%s step=%d", a.ink.Status, a.soloNumber())
	}
	a.command("backGroup")
	a.show.emit()
	v.Frame()
	if a.local()["mode"] == "single" {
		t.Fatal("did not return to group")
	}
}
func TestNativeVoicePrivacyAndPCM(t *testing.T) {
	mic := &micInput{}
	data := []float32{0, .5, -.25, 1, -1}
	mic.accept(data, audiocapture.FrameInfo{})
	if len(mic.pending) > 0 {
		t.Fatal("level check saved audio")
	}
	mic.recording(true)
	mic.accept(data, audiocapture.FrameInfo{})
	mic.recording(false)
	mic.accept(data, audiocapture.FrameInfo{})
	var got []int16
	for b := mic.pending; len(b) > 0; b = b[2:] {
		got = append(got, int16(binary.LittleEndian.Uint16(b)))
	}
	if !slices.Equal(got, []int16{0, 16384, -8192, 32767, -32768}) {
		t.Fatal(got)
	}
}

func TestLiveAudienceAndSpeakerMenuLanguage(t *testing.T) {
	a := nativeSurface(t, "matrix", "zh")
	v := ui.NewTester(a.view, 1180, 710)
	defer v.Close()
	c := ui.NewTester(a.speakerView, 1180, 710)
	defer c.Close()
	a.command("pen")
	current := a.current
	for _, code := range []string{"zh", "en", "zh"} {
		p := a.prefs
		p.Language = code
		a.show.host.prefs = p
		a.restyle(p)
		for _, w := range []*ui.Tester{v, c} {
			w.SetSystemMenus(true)
			w.SetLocale(p.Locale())
			w.Frame()
			w.RightClickAt(ui.Point{X: 165, Y: 175})
			checkMenu(t, w, p.T("menuTools"))
			w.Key(0, ui.KeyEscape)
			w.Frame()
		}
		if a.current != current || a.ink.Tool != "pen" {
			t.Fatal("language switch reset session")
		}
	}
}

func TestPresentationNativeCompareDrag(t *testing.T) {
	a := nativeSurface(t, "flow", "zh")
	const id = "reference"
	a.current = &stage.Delta{Frame: stage.Frame{Scene: "left", Width: 1280, Height: 720, Background: "#ffffff", Nodes: []*stage.Node{
		{ID: "left", Type: "shape", Kind: "shape", Alpha: 1, Width: 900, Height: 440, Box: [4]float32{190, 140, 900, 440}, Transform: [8]float32{1, 0, 0, 1, 190, 140}, Style: O{"bg": "#ff0000"}, Comparison: &stage.Comparison{ID: "a", Reference: id, Fraction: .35}},
		{ID: id, Type: "shape", Kind: "shape", Alpha: 1, Width: 900, Height: 440, Box: [4]float32{190, 140, 900, 440}, Transform: [8]float32{1, 0, 0, 1, 190, 140}, Style: O{"bg": "#0000ff"}, ComparisonOnly: true},
	}}}
	w := ui.NewTester(a.view, 1280, 720)
	defer w.Close()
	w.SetLocale(a.prefs.Locale())
	w.SetSystemMenus(true)
	w.Frame()
	index := a.index()
	color := func() (uint32, uint32) { r, _, b, _ := w.Image().At(620, 350).RGBA(); return r >> 8, b >> 8 }
	if r, b := color(); r > 10 || b < 235 {
		t.Fatal("missing reference on right", r, b, a.plane.Bounds())
	}
	w.Drag(ui.Point{X: 510, Y: 360}, ui.Point{X: 860, Y: 350})
	w.Frame()
	if r, b := color(); r < 235 || b > 10 || a.index() != index {
		t.Fatal("divider drag advanced or fell through", r, b, a.index(), a.drawing)
	}
	saveNativeUI(t, w, "compare-native")
	w.RightClickAt(ui.Point{X: 767, Y: 301})
	checkMenu(t, w, a.prefs.T("pen"))
	w.Key(0, ui.KeyEscape)
	w.Frame()
	a.command("reset")
	w.Frame()
	if r, b := color(); r > 10 || b < 235 {
		t.Fatal("reset", r, b)
	}
}

// A platform can keep a closed window wrapper and its event subscriptions
// alive until the next window opens. Test with both wrappers retained.
func registerShowCallbacks(audience, speaker *mygo.Window) weak.Pointer[show] {
	s := &show{audience: audience, speaker: speaker, host: &host{}}
	s.watchAudience()
	s.watchSpeaker()
	return weak.Make(s)
}
func TestClosedWindowReleasesPlayback(t *testing.T) {
	audience, speaker := new(mygo.Window), new(mygo.Window)
	session := registerShowCallbacks(audience, speaker)
	runtime.GC()
	if session.Value() != nil {
		t.Fatal("closed window callbacks retained the show")
	}
	runtime.KeepAlive(audience)
	runtime.KeepAlive(speaker)
}

func TestStationaryPresentationKeepsInkAndUpdatesClocks(t *testing.T) {
	a := nativeSurface(t, "explore", "en")
	sh := a.show
	sh.leader.Strokes = make([]presenter.Stroke, 2048)
	sh.emit()
	stroke := &a.ink.Strokes[0]
	sequence := a.ink.Sequence
	sh.start = time.Now().Add(-3100 * time.Millisecond)
	a.wakeTime = time.Now().Add(-time.Minute)
	a.play.committed = a.play.request
	sh.speaker = &mygo.Window{}
	sh.pulse()
	if a.ink.Sequence != sequence || stroke != &a.ink.Strokes[0] || a.ink.Timer != sh.leader.Timer || a.ink.Timer.Value < 3000 || a.speaker.timer.Peek() != elapsedTime(a.ink.Timer.Value) || a.awake.Peek() {
		t.Fatalf("stationary pulse: %d => %d, timer=%v, label=%q, awake=%v", sequence, a.ink.Sequence, a.ink.Timer, a.speaker.timer.Peek(), a.awake.Peek())
	}
	select {
	case job := <-a.jobs:
		if !job.preview {
			t.Fatal("resampled the slide instead of offering a preview")
		}
	default:
		t.Fatalf("no preview for sample %d/%d, step %d/%d, next %d", a.play.committed, a.play.request, a.last.index, len(sh.public.Steps), a.nextAt)
	}
	a.wake()
	a.wakeTime = time.Now().Add(-time.Minute)
	a.more.Set(true)
	a.pinned.Set(true)
	sh.pulse()
	if !a.awake.Peek() || a.marks.Peek().pinned {
		t.Fatal("rebuilt an open menu")
	}
	a.more.Set(false)
	sh.pulse()
	if !a.marks.Peek().pinned || !a.awake.Peek() {
		t.Fatal("lost the queued pin change")
	}
	sh.leader.Timer = presenter.Timer{Mode: "down", Running: true, Value: 1}
	sh.emit()
	sh.start = sh.start.Add(-time.Second)
	sh.pulse()
	if a.ink.Timer.Running || a.speaker.timer.Peek() != "00:00" || a.ink.Sequence <= sequence {
		t.Fatal("countdown did not settle")
	}
}
