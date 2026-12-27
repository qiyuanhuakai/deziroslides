package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type sampleKey struct {
	index      int
	serial, ms float64
	layout     float32
	scene      string
}
type sampleJob struct {
	base     *stage.Delta
	key      sampleKey
	options  O
	wantNext bool
}
type livePointer struct {
	down, moved   bool
	hit           stage.Hit
	start         presenter.Point
	tool, gesture string
	button        int
	handle        O
	last          time.Time
	shift         bool
	value, fan    float64
}

// A native view is responsible for both painting and input. The private
// speaker view reuses the audience's sampled public frame; only notes and
// recording management access the private plan.
type audienceSurface struct {
	appearance                                                               *ui.Signal[int]
	speaker                                                                  privateControls
	show                                                                     *show
	prefs                                                                    desktop.Prefs
	renderer                                                                 *stage.Renderer
	eval                                                                     *stage.Evaluator
	jobs                                                                     chan sampleJob
	plane, monitor, nextPlane                                                ui.Element
	current, next                                                            *stage.Delta
	ink                                                                      presenter.State
	last                                                                     sampleKey
	sampled                                                                  bool
	nextAt                                                                   int
	scheduledNext                                                            bool
	layoutStart                                                              time.Time
	layoutFrom                                                               O
	layoutDuration                                                           time.Duration
	mode                                                                     string
	drawing, monitorDrawing                                                  livePointer
	cursor                                                                   *ui.Signal[string]
	hover                                                                    string
	wheel                                                                    float32
	lastWheel, wheelAt                                                       time.Time
	wakeTime                                                                 time.Time
	hovered                                                                  bool
	awake, pinned, menu, more, choices, toc, mapOpen, floating, widget, find *ui.Signal[bool]
	phaseOpen                                                                *ui.Signal[bool]
	slotOpen                                                                 [2]*ui.Signal[bool]
	marks                                                                    *ui.Signal[string]
	bar                                                                      *ui.Signal[string]
	clock                                                                    *ui.Signal[string]
	entry                                                                    *ui.Signal[string]
	warning                                                                  *ui.Signal[string]
	selected                                                                 *ui.Signal[int]
	noteSize                                                                 *ui.Signal[float32]
	minutes                                                                  *ui.Signal[string]
	first                                                                    string
	spread, orbit                                                            bool
	note                                                                     string
	maximized                                                                *ui.Signal[bool]
	cue                                                                      int
	media                                                                    nativeMedia
}

func newAudience(sh *show, prefs desktop.Prefs) (*audienceSurface, error) {
	evaluator, err := stage.NewEvaluator(sh.public)
	if err != nil {
		return nil, err
	}
	selection, r := stage.Select(sh.public, "stageNative")
	sh.selection = selection
	r.NoStep = prefs.T("noStage")
	a := &audienceSurface{show: sh, prefs: prefs, renderer: r, eval: evaluator, jobs: make(chan sampleJob, 1), nextAt: -1,
		slotOpen: [2]*ui.Signal[bool]{ui.NewSignal(false), ui.NewSignal(false)},
		cursor:   ui.NewSignal("pointer"), awake: ui.NewSignal(true), wakeTime: time.Now(), pinned: ui.NewSignal(false),
		menu: ui.NewSignal(false), more: ui.NewSignal(false), choices: ui.NewSignal(false), toc: ui.NewSignal(false), mapOpen: ui.NewSignal(false),
		floating: ui.NewSignal(false), widget: ui.NewSignal(false), find: ui.NewSignal(false), marks: ui.NewSignal(""), phaseOpen: ui.NewSignal(false), bar: ui.NewSignal(""),
		clock: ui.NewSignal(""), entry: ui.NewSignal(""), warning: ui.NewSignal(""), selected: ui.NewSignal(0),
		noteSize: ui.NewSignal(float32(22)), minutes: ui.NewSignal("10"), maximized: ui.NewSignal(false)}
	a.appearance = ui.NewSignal(0)
	a.speaker.init()
	r.Media = a.media.bitmap
	r.PrewarmTraces = true
	return a, nil
}
func (sh *show) createAudience(title string) error {
	a, err := newAudience(sh, sh.host.prefs)
	if err != nil {
		return err
	}
	sh.surface = a
	settings := mygo.WindowOptions{Title: title, Width: 1200, Height: 720, MinWidth: 500, MinHeight: 320, BackgroundColor: "#000000", Hidden: true, Content: ui.View(a.view)}
	if testWindowOptions != nil {
		testWindowOptions(&settings)
	}
	sh.audience = mygo.NewWindow(settings)
	sh.audience.SetIcon(icon)
	go a.run()
	return nil
}
func (a *audienceSurface) restyle(p desktop.Prefs) {
	old := a.prefs
	a.prefs = p
	if old.Dark == p.Dark && old.Material == p.Material && old.Language == p.Language {
		return
	}
	a.renderer.NoStep = p.T("noStage")
	// Change the widgets in both windows while keeping the live frame,
	// annotations, clocks, and the public/private session split.
	a.menu.Set(false)
	a.more.Set(false)
	a.choices.Set(false)
	a.phaseOpen.Set(false)
	for _, open := range a.slotOpen {
		open.Set(false)
	}
	a.speaker.more.Set(false)
	a.appearance.Set(a.appearance.Peek() + 1)
}
func (a *audienceSurface) view() {
	ui.Dynamic(func() { a.appearance.Get(); a.audienceContent() })
}
func (a *audienceSurface) audienceContent() {
	a.prefs.NativeRoot().Style(s.Background(s.RGB(0, 0, 0)), s.Overflow(s.Clip)).OnKey(a.key).Children(func() {
		a.plane = a.screen(false)
		a.bottom()
		a.floatingNote()
		a.indicators()
		a.dialogs()
	})
}
func (a *audienceSurface) screen(speaker bool) ui.Element {
	var el ui.Element
	d := &a.drawing
	if speaker {
		d = &a.monitorDrawing
	}
	el = ui.Box().Focusable().FocusRing(false).Label(a.prefs.T("audience")).
		Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Width(s.Fill), s.Background(s.RGB(0, 0, 0)), s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				switch a.cursor.Get() {
				case "laser":
					return s.Cursor(s.CursorNone)
				case "pen", "highlighter", "eraser":
					return s.Cursor(s.CursorCrosshair)
				case "divider":
					return s.Cursor(s.CursorResizeEW)
				case "link":
					return s.Cursor(s.CursorPointer)
				}
				return s.Of()
			})).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if a.current != nil {
				a.renderer.Paint(p, r, a.current)
				a.drawInk(p, r)
			}
			if a.ink.Status == "ended" {
				p.Fill(r, s.RGBA(0, 0, 0, .83), 0)
				a.renderer.Label(p, r, a.prefs.T("showEnded"), 22, 500, s.RGB(250, 250, 250), "center")
			}
		}).OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerPress {
			el.Focus()
		}
		a.pointer(d, el.Bounds(), e, speaker)
	}).OnPointerMove(func(x, y float32) {
		a.move(d, el.Bounds(), x, y, speaker)
	}).OnHover(func(in bool) {
		if !in && a.ink.Laser.Active {
			a.command("off")
		}
	}).OnScroll(func(e ui.ScrollEvent) bool { return a.scroll(el.Bounds(), e) })
	if speaker {
		a.prefs.ContextMenu(el, nil, a.privateMenu)
	} else {
		a.prefs.ContextMenu(el, a.menu, a.menuItems)
	}
	return el
}
func (a *audienceSurface) local() O { return store.Obj(a.ink.Explore["local"]) }
func (a *audienceSurface) def() O {
	meta := store.Obj(a.show.public.Doc["meta"])
	return store.Obj(store.Obj(meta["x-scenes"])[store.Str(a.local()["sceneId"])])
}
func (a *audienceSurface) index() int {
	if a.ink.Explore != nil {
		return int(store.Num(a.ink.Explore["index"], 0))
	}
	if a.ink.Step == nil {
		return 0
	}
	return max(0, a.show.public.Index(*a.ink.Step))
}
func (a *audienceSurface) wake() {
	a.wakeTime = time.Now()
	a.awake.Set(true)
}
func (a *audienceSurface) repaint() {
	a.plane.Repaint()
	if a.show.speaker != nil {
		a.monitor.Repaint()
	}
}
func (a *audienceSurface) prepare(st presenter.State) sampleJob {
	prev := a.ink
	before := a.index()
	a.ink = st
	i := a.index()
	if before != i {
		a.renderer.ResetDividers()
	}
	local := a.local()
	scene := store.Str(local["sceneId"])
	mode := fmt.Sprint(local["mode"], local["active"], local["override"])
	if a.mode != mode {
		if a.current != nil && len(a.current.Panes) > 0 && a.current.Scene == scene {
			a.layoutStart = time.Now()
			a.layoutFrom = a.current.Layout()
			a.layoutDuration = time.Duration(min(1500, max(0, store.Num(store.Obj(a.def()["viewLayout"])["durationMs"], 340)))) * time.Millisecond
		}
		a.mode = mode
	}
	opts := O{}
	if st.Explore != nil {
		opts["explore"] = st.Explore
	}
	key := sampleKey{index: i, ms: st.Position, serial: store.Num(st.Explore["serial"], 0), scene: scene, layout: 1}
	if a.layoutFrom != nil {
		if elapsed := time.Since(a.layoutStart); elapsed < a.layoutDuration {
			key.layout = float32(elapsed) / float32(a.layoutDuration)
			opts["previousLayout"] = a.layoutFrom
			opts["layoutProgress"] = key.layout
		} else {
			a.layoutFrom = nil
		}
	}
	if a.current != nil {
		a.current.View.Zoom = float32(st.View.Zoom)
		a.current.View.Center = [2]float32{float32(st.View.Center[0]), float32(st.View.Center[1])}
	}
	// The red dot replaces the local cursor only while it is drawn. A
	// temporary Ctrl laser can cover any tool without changing that tool.
	if prev.Tool != st.Tool || prev.Laser.Active != st.Laser.Active || prev.Blackout != st.Blackout || prev.Status != st.Status && st.Laser.Active {
		cursor := st.Tool
		if cursor == "laser" {
			cursor = "pointer"
		}
		if st.Laser.Active && st.Blackout != "white" && st.Blackout != "black" && st.Status != "ended" {
			cursor = "laser"
		}
		a.cursor.Set(cursor)
	}
	if prev.View != st.View || prev.Laser != st.Laser || prev.Blackout != st.Blackout || len(prev.Strokes) != len(st.Strokes) || prev.Status != st.Status {
		a.repaint()
	} else {
		for j, v := range st.Strokes {
			if v.ID != prev.Strokes[j].ID || len(v.Points) != len(prev.Strokes[j].Points) {
				a.repaint()
				break
			}
		}
	}
	var base *stage.Delta
	if a.current != nil {
		v := *a.current
		base = &v
	}
	return sampleJob{key: key, options: opts, base: base, wantNext: a.show.speaker != nil && a.nextAt != i}
}
func (a *audienceSurface) update(st presenter.State) {
	job := a.prepare(st)
	if !a.sampled || job.key != a.last || job.wantNext && !a.scheduledNext {
		a.last = job.key
		a.sampled = true
		if job.wantNext {
			a.scheduledNext = true
		}
		// One active sample and one latest request. A slow frame never
		// creates an unbounded queue or delays pointer/keyboard handling.
		select {
		case <-a.jobs:
		default:
		}
		a.jobs <- job
	}
	choosing := a.choices.Peek() || a.phaseOpen.Peek() || a.more.Peek() || a.slotOpen[0].Peek() || a.slotOpen[1].Peek()
	if time.Since(a.wakeTime) > 2200*time.Millisecond && !a.hovered && !a.pinned.Peek() && !a.menu.Peek() && !choosing && !a.widget.Peek() {
		a.awake.Set(false)
	}
	if a.show.review == nil && (a.show.speaker != nil || a.floating.Peek()) {
		a.note = a.show.leader.FloatingNote()
	}
	a.media.update(a)
	a.show.drainMic()
	if a.show.speaker != nil {
		a.updatePrivate()
	}
	local := a.local()
	a.bar.Set(fmt.Sprint(job.key.index, "/", local["mode"], local["active"], local["stageId"], local["linked"], local["sync"], local["tracking"], a.soloNumber(), local["beforeSolo"] != nil, st.Tool, st.Automatic, st.Status, st.Blackout, a.first, a.spread, a.orbit, a.note, st.Timer.Mode, st.Timer.Running))
	if !choosing && !a.speaker.more.Peek() {
		a.marks.Set(fmt.Sprint(a.bar.Peek(), a.pinned.Peek(), a.floating.Peek()))
	}
}
func (a *audienceSurface) run() {
	sh := a.show
	for {
		select {
		case <-sh.stop:
			return
		case job := <-a.jobs:
			f, err := a.eval.SampleDelta(job.key.index, job.key.ms, job.options, job.base)
			var next *stage.Frame
			if err == nil && job.wantNext && job.key.index < len(sh.public.Steps) {
				next, _ = a.eval.Sample(job.key.index+1, math.Inf(1), nil)
			}
			select {
			case <-sh.stop:
				return
			default:
			}
			mygo.RunOnMain(func() {
				if sh.host.show != sh || a.last.index != job.key.index || a.last.scene != job.key.scene || a.last.serial != job.key.serial {
					return
				}
				if err != nil {
					a.warning.Set(a.prefs.T("nativeFrameError") + " · " + err.Error())
					return
				}
				if job.wantNext {
					a.nextAt = job.key.index
					a.scheduledNext = false
					a.next = nil
					if next != nil {
						a.next = &stage.Delta{Frame: *next}
					}
					if sh.speaker != nil {
						a.nextPlane.Repaint()
					}
				}
				a.current = f
				a.current.View.Zoom = float32(a.ink.View.Zoom)
				a.current.View.Center = [2]float32{float32(a.ink.View.Center[0]), float32(a.ink.View.Center[1])}
				a.warning.Set(strings.Join(f.Issues, " · "))
				a.repaint()
			})
		}
	}
}
func (a *audienceSurface) moving() bool {
	return a.ink.Status == "playing" || a.layoutFrom != nil || a.ink.ClipPlaying
}

func (a *audienceSurface) drawInk(p *ui.Painter, box ui.Rect) {
	state, f := a.ink, a.current
	if state.Blackout == "white" || state.Blackout == "black" {
		shade := uint8(0)
		if state.Blackout == "white" {
			shade = 255
		}
		p.Fill(box, s.RGB(shade, shade, shade), 0)
		return
	}
	if len(state.Strokes) == 0 && !state.Laser.Active {
		return
	}
	k := min(box.W/f.Width, box.H/f.Height)
	w, h := f.Width*k, f.Height*k
	rect := ui.Rect{X: box.X + (box.W-w)/2, Y: box.Y + (box.H-h)/2, W: w, H: h}
	p.Clip(rect, 0, func() {
		for _, st := range state.Strokes {
			if len(st.Points) == 0 {
				continue
			}
			line := new(ui.Path).Cap(ui.RoundCap)
			c, weight := s.RGB(254, 66, 86), 4*k
			if st.Tool == "highlighter" {
				c, weight = s.RGBA(255, 226, 52, .5), 20*k
			}
			for i, pt := range st.Points {
				x, y := rect.X+float32(pt[0])*w, rect.Y+float32(pt[1])*h
				if i == 0 {
					line.MoveTo(x, y)
				} else {
					line.LineTo(x, y)
				}
				if len(st.Points) == 1 {
					p.Fill(ui.Rect{X: x - weight/2, Y: y - weight/2, W: weight, H: weight}, c, weight/2)
				}
			}
			if len(st.Points) > 1 {
				p.StrokePath(line, weight, c)
			}
		}
		if l := state.Laser; l.Active {
			x, y := rect.X+float32(l.X)*w, rect.Y+float32(l.Y)*h
			for _, rad := range []float32{14, 9, 5} {
				radius := rad * k
				p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: radius * 2, H: radius * 2}, s.RGBA(255, 37, 57, min(1, 25/(rad*rad))), radius)
			}
		}
	})
}
