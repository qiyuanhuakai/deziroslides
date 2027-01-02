//go:build e2e

package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/audiocapture"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/testpacks"
)

// Drive only synthetic documents, on the window thread. The native widget
// and pointer tests exercise actual hit testing, focus, menus and shortcuts.
// Here we also check the OS windows, renderer, storage, and worker handoffs.
type desktopRun struct {
	*host
	dir string
}

func init() {
	if os.Getenv("SLIDES_SMOKE") != "" || os.Getenv("SLIDES_ISOLATED") != "" {
		testWindowOptions = func(o *mygo.WindowOptions) { o.DisableFocus = true; o.SkipTaskbar = true; o.Hidden = true }
		microphoneBackend = audiocapture.NewFakeBackend(nil, nil)
	}
	ready = append(ready, func(h *host) {
		dir := os.Getenv("SLIDES_SMOKE")
		if dir == "" {
			return
		}
		go func() {
			defer mygo.App.Quit()
			cleanup := testpacks.Setup(".")
			defer cleanup()
			r := desktopRun{h, dir}
			checkDesktop(os.MkdirAll(dir, 0700))
			r.wait("editor startup", func() bool { return h.editor.cv != nil && h.editor.frame != nil })
			if snap := h.doc.Read(); snap.Dirty || len(snap.Book.Pages) != 1 || len(snap.Book.Scenes["s1"].Steps) != 0 {
				log.Fatal("startup slide is not a clean static page")
			}
			switch {
			case os.Getenv("SLIDES_ONLY_AUTHOR") != "":
				r.authoring()
			case os.Getenv("SLIDES_ONLY_RECORDING") != "":
				r.recording()
			case os.Getenv("SLIDES_ONLY_STAGE") != "":
				r.stage()
			default:
				r.capture("welcome", h.win)
				r.actOn("material", "glass")
				r.actOn("dark", "")
				r.actOn("language", "English")
				r.capture("welcome-glass", h.win)
				r.actOn("language", "中文")
				r.actOn("dark", "")
				r.actOn("material", "flat")
				r.stage()
				r.exploration()
				r.document()
			}
			log.Print("Native desktop smoke passed")
		}()
	})
}
func checkDesktop(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func requireDesktop(ok bool, message string) {
	if !ok {
		log.Fatal(message)
	}
}

func (r desktopRun) wait(name string, ready func() bool) {
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
		var ok bool
		var pending *mygo.Window
		mygo.RunOnMain(func() {
			ok = ready()
			// Isolated smoke windows are deliberately hidden. Some backends
			// suppress their redraws entirely. Drive the real draw callback
			// for a waiting sample, without acknowledging it in the test.
			if !ok && r.show != nil && r.show.surface != nil && r.show.surface.play.ready != nil {
				pending = r.show.audience
			}
		})
		if pending != nil && !pending.IsDestroyed() {
			_, err := pending.CapturePage()
			checkDesktop(err)
		}
		if ok {
			return
		}
		time.Sleep(18 * time.Millisecond)
	}
	mygo.RunOnMain(func() {
		log.Printf("page=%q scene=%q step=%d problem=%s", r.slideID, r.sceneID, r.index, r.editor.problem)
		if d := r.editor.dialog.Peek(); d != nil && d.active() {
			log.Printf("dialog %q: %q", d.kind, d.err.Peek())
		}
		if s := r.show; s != nil {
			if v := s.review; v != nil {
				log.Printf("review displayed=%t paused=%t video=%.17g target=%.17g bookmark=%t",
					v.displayed, v.paused, v.videoMS, v.pauseTime, r.editor.returnTo.Peek() != nil)
			}
			log.Printf("stage %d target %d drawn %d candidate %t: %s", s.surface.index(), s.surface.play.request, s.surface.play.committed, s.surface.play.ready != nil, s.surface.warning.Peek())
		}
	})
	log.Fatalf("native desktop timed out: %s", name)
}
func (r desktopRun) actOn(k, v string) {
	mygo.RunOnMain(func() {
		if err := r.act(k, v); err != nil {
			log.Fatalf("%s %q: %v", k, v, err)
		}
	})
}
func (r desktopRun) open(doc O) {
	p, err := store.Compile(doc)
	checkDesktop(err)
	mygo.RunOnMain(func() {
		requireDesktop(!r.doc.Visible().Dirty, "test must not discard edits")
		requireDesktop(r.openEditor(&store.Project{Plan: p}, false), "open failed")
		requireDesktop(r.editor.frame != nil && r.editor.problem == "", "unable to sample editor: "+r.editor.problem)
	})
}
func (r desktopRun) example(kind string) {
	doc, err := store.NewExample(kind, "en", "")
	checkDesktop(err)
	r.open(doc)
}
func (r desktopRun) capture(name string, w *mygo.Window) image.Image {
	requireDesktop(w != nil, name+": no window")
	data, err := w.CapturePage()
	checkDesktop(err)
	im, err := png.Decode(bytes.NewReader(data))
	checkDesktop(err)
	b := im.Bounds()
	colors := map[uint32]bool{}
	for y := 0; y < b.Dy(); y += 8 {
		for x := 0; x < b.Dx(); x += 8 {
			rr, g, bb, _ := im.At(x, y).RGBA()
			colors[(rr>>8)<<16|g&0xff00|bb>>8] = true
		}
	}
	checkDesktop(os.WriteFile(filepath.Join(r.dir, name+".png"), data, 0600))
	requireDesktop(b.Dx() > 500 && b.Dy() > 300 && len(colors) >= 8, fmt.Sprintf("%s blank native window (%s, %d colors)", name, b, len(colors)))
	return im
}

func (r desktopRun) play(mode presentationMode) *show {
	var s *show
	mygo.RunOnMain(func() {
		checkDesktop(r.startPresentation(0, mode))
		r.speaker()
		s = r.show
		requireDesktop(s != nil && s.audience != nil && s.speaker != nil, "missing native windows")
	})
	r.wait("first native frame", func() bool { return s.surface.current != nil })
	return s
}
func (r desktopRun) stage() {
	r.example("flow")
	reporting := os.Getenv("SLIDES_TEST_GRAPHICS") != ""
	if reporting {
		mygo.RunOnMain(r.editor.startTrace)
	}
	sh := r.play(readingView)
	a := sh.surface
	r.wait("flow title", func() bool {
		f := a.current
		return f != nil && len(f.Nodes) > 4 && f.ByID("part1") != nil && f.ByID("part1").Text == "Order"
	})
	img := r.capture("native-stage", sh.audience)
	var blue int
	for y := 0; y < img.Bounds().Dy(); y += 6 {
		for x := 0; x < img.Bounds().Dx(); x += 6 {
			red, _, b, alpha := img.At(x, y).RGBA()
			if alpha > 32768 && b > red+10000 {
				blue++
			}
		}
	}
	requireDesktop(blue >= 20, "missing native chart")
	r.capture("speaker", sh.speaker)
	mygo.RunOnMain(func() { a.command("next") })
	r.wait("first animation", func() bool {
		return a.current.Step == 1 && sh.leader.Status == "idle" && a.play.visible.status == "idle" && a.play.visible.ms == sh.leader.Position
	})
	mygo.RunOnMain(func() { sh.speaker.Destroy() })
	r.wait("speaker closed", func() bool { return sh.speaker == nil })
	mygo.RunOnMain(func() {
		r.speaker()
		requireDesktop(sh.speaker != nil && sh.leader.Step != nil && *sh.leader.Step == sh.public.ID(1), "lost state on speaker reconnect")
		a.command("prev")
	})
	r.wait("reverse", func() bool { return a.current.Step == 0 })
	if reporting {
		mygo.RunOnMain(func() {
			r.editor.endTrace()
			playback := r.editor.perf.playback
			requireDesktop(playback != nil && len(playback.recent()) > 0, "missing measured draws")
			g := graphicsStats(playback.recent())
			log.Printf("Editor graphics %+v, audience %+v, samples %d/%d", r.editor.gpu.info, g.Last, g.Submit.Samples, len(playback.recent()))
			requireDesktop(r.editor.gpu.info.Backend != "", "missing editor graphics backend")
			if os.Getenv("MYGO_GPU") == "0" {
				requireDesktop(!r.editor.gpu.info.Hardware && r.editor.gpu.info.Fallback == "disabled", "software fallback mislabeled")
			}
		})
	}
	mygo.RunOnMain(r.stopShow)
	matrix, err := store.NewExample("matrix", "en", "")
	checkDesktop(err)
	// The built-in comparison has static panes. Supply a real child animation
	// so the test cannot succeed by advancing just the parent clock.
	for _, v := range store.List(store.Find(matrix, "scenes", "scene")["views"]) {
		pane := store.Find(matrix, "scenes", store.Str(store.Obj(v)["sceneId"]))
		pane["steps"] = []any{O{"id": "highlight", "title": "Highlight", "ops": []any{O{"op_id": "glow", "targetId": "bar", "action": "update", "set": O{"opacity": .25}, "anim": O{"type": "morph", "duration": 550}}}}}
	}
	r.open(matrix)
	sh = r.play(fullShow)
	a = sh.surface
	r.wait("overview", func() bool { return len(a.current.Panes) >= 4 })
	r.capture("matrix", sh.audience)
	mygo.RunOnMain(func() { a.focusView(a.current.Panes[0].ID, false) })
	r.wait("focus", func() bool { return len(a.current.Panes) == 1 && a.layoutFrom == nil })
	r.capture("focused", sh.audience)
	mygo.RunOnMain(func() { a.command("next") })
	r.wait("single animation", func() bool {
		return len(a.current.Panes) == 1 && a.current.Panes[0].Frame != nil && a.current.Panes[0].Frame.Step == 1 && sh.leader.Status == "idle"
	})
	mygo.RunOnMain(r.stopShow)
	log.Print("Native rendering, playback, reconnect and single-column focus passed")
}

func (r desktopRun) exploration() {
	doc, err := store.NewExample("explore", "", "")
	checkDesktop(err)
	store.Find(doc, "slides", "first")["note"] = "PRIVATE_LIVE_SENTINEL"
	store.Find(doc, "scenes", "origin")["note"] = "PRIVATE_NESTED_SENTINEL"
	r.open(doc)
	s := r.play(fullShow)
	a := s.surface
	mygo.RunOnMain(func() {
		requireDesktop(!strings.Contains(jsonText(s.public), "PRIVATE_"), "speaker metadata in public plan")
		requireDesktop(strings.Contains(a.note, "PRIVATE_LIVE_SENTINEL"), "speaker note missing")
		a.event("activate", O{"elementId": "count"})
	})
	r.wait("data binding", func() bool { n := a.current.ByID("number"); return n != nil && strings.Contains(n.Text, "1") })
	mygo.RunOnMain(func() { a.command("next") })
	time.Sleep(230 * time.Millisecond)
	mygo.RunOnMain(func() { a.event("activate", O{"elementId": "tick1"}) })
	r.wait("nested note", func() bool { return strings.Contains(a.note, "PRIVATE_NESTED_SENTINEL") })
	mygo.RunOnMain(func() { a.event("activate", O{"elementId": "middle"}) })
	r.wait("second level", func() bool { return len(store.List(s.leader.Explore["stack"])) == 2 })
	r.capture("explore", s.audience)
	mygo.RunOnMain(func() {
		stack := store.List(s.leader.Explore["stack"])
		position := store.Num(store.Obj(stack[0])["positionMs"], -1)
		requireDesktop(position > 0 && position < 1600, "missing mid-step position")
		a.command("escape")
	})
	r.wait("one level back", func() bool { return len(store.List(s.leader.Explore["stack"])) == 1 })
	mygo.RunOnMain(func() { a.command("home") })
	r.wait("main line", func() bool { return len(store.List(s.leader.Explore["stack"])) == 0 })
	mygo.RunOnMain(r.stopShow)
	log.Print("Private notes, variables, nested scenes and return passed")
}
