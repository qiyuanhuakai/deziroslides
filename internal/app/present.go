package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"strings"
	"time"
	"weak"
)

type show struct {
	titleKey        string
	host            *host
	tick            chan struct{}
	take            *liveTake
	review          *liveReplay
	route, document string
	writableBook    bool
	selection       stage.Selection
	surface         *audienceSurface
	microphone      *micInput
	micRequest      uint64

	leader            *presenter.Leader
	public            *store.Plan
	start             time.Time
	audience, speaker *mygo.Window
	release           func()
	stop              chan struct{}
	rehearse          bool
}

func init() {
	ready = append(ready, func(h *host) {
		h.actions["play"] = func() error { return h.present(0) }
		h.actions["reading"] = func() error { return h.startPresentation(-1, readingView) }
		h.actions["current"] = func() error { return h.present(-1) }
		h.actions["recordings"] = func() error { return h.author("recordings", nil) }
		h.actions["rehearse"] = func() error {
			if h.readonly {
				return fmt.Errorf("%s", h.prefs.T("readonly"))
			}
			return h.startPresentation(0, rehearsal)
		}
		h.actions["timings"] = func() error {
			r := h.doc.Read()
			p, err := r.Route(h.routeID, false)
			if err != nil {
				return err
			}
			return h.author("timings", O{"stops": p.Stops, "revision": r.Revision})
		}
		h.actions["reopen"] = func() error {
			if h.show == nil {
				return h.present(-1)
			}
			h.speaker()
			return nil
		}
		h.win.OnClosed(h.stopShow)
	})
}
func (h *host) present(index int) error {
	return h.startPresentation(index, fullShow)
}

type presentationMode int

const (
	fullShow presentationMode = iota
	rehearsal
	readingView
	recordShow
	replayShow
)

func (h *host) startPresentation(index int, mode presentationMode) error {
	return h.startSession(index, mode, h.routeID, nil)
}
func (h *host) startSession(index int, mode presentationMode, routeID string, setup func(*show) error) error {
	if h.show != nil && h.show.take != nil && h.show.take.capture != nil {
		return errors.New(h.prefs.T("recInProgress"))
	}
	r := h.doc.Read()
	route, err := r.Route(routeID, false)
	if err != nil {
		return err
	}
	if index < 0 {
		index = h.index
		if route.Book != nil {
			index = route.Locate(h.slideID, h.index)
			if index < 0 {
				return fmt.Errorf("%s", h.prefs.T("offRoute"))
			}
		}
	}
	public, err := route.InteractivePlayback(!h.readonly && mode != recordShow && mode != replayShow && pkgmanager.Enabled("playback"))
	if err != nil {
		return err
	}
	stage.PreparePlayback(public)
	r.Plan, err = route.Playback(true)
	if err != nil {
		return err
	}
	h.stopShow()
	s := &show{host: h, tick: make(chan struct{}, 1), leader: presenter.New(r, index, h.prefs.Keep), start: time.Now(), stop: make(chan struct{}), release: mygo.Power.KeepAwake("DeziroSlides", true)}
	s.public = public
	s.route, s.document = routeID, r.DocumentID()
	s.writableBook = route.Book != nil && !h.readonly
	if setup != nil {
		if err := setup(s); err != nil {
			s.release()
			return err
		}
	}
	if mode == recordShow {
		s.leader.BeginTiming(false, 0)
		s.leader.Automatic = false
		s.pauseCapture()
	}
	s.rehearse = mode == rehearsal
	h.show = s
	// A collection requested by indexing must never fire during playback.
	reclaimAfter.Store(0)
	ds := mygo.Screen.Displays()
	s.titleKey = "audience"
	if mode == readingView {
		s.titleKey = "readingView"
	}
	external := mode != readingView && len(ds) > 1
	if err := s.createAudience(h.prefs.T(s.titleKey)); err != nil {
		h.stopShow()
		return err
	}
	s.start = time.Now()
	if s.review != nil {
		s.review.begun = true
		s.review.origin = s.now()
	} else {
		s.leader.BeginTiming(s.rehearse, s.now())
	}
	s.emit()
	if external {
		s.audience.SetBounds(ds[1].Bounds)
	} else if mode == readingView {
		// Keep the resizable preview over the editor, including on secondary displays.
		r := h.win.Bounds()
		if r.Width > 0 && r.Height > 0 {
			width, height := min(1200, r.Width*9/10), min(720, r.Height*9/10)
			s.audience.SetBounds(mygo.Rectangle{X: r.X + (r.Width-width)/2, Y: r.Y + (r.Height-height)/2, Width: width, Height: height})
		}
	}
	s.watchAudience()
	if testWindowOptions == nil {
		s.audience.Show()
		if s.surface != nil {
			s.surface.plane.Focus()
		}
		if mode != readingView {
			s.audience.SetFullScreen(true)
		}
	}
	if mode != replayShow && (external || mode == recordShow) {
		h.speaker()
	}
	go h.broadcast(s)
	return nil
}

// Leave a little lead time for submission to a 60 Hz compositor.
const playbackInterval = 16 * time.Millisecond

// The leader owns navigation and recording time on the main thread. The
// render worker may skip a sample, never a navigation or recording event.
func (h *host) broadcast(s *show) {
	timer := time.NewTimer(playbackInterval)
	var beat time.Time
	defer timer.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-s.tick:
			// input already emitted the new state on the GUI thread.
			// Wake an idle clock for the next frame. During a run, keep
			// its deadline even if pointer events arrive faster than it.
			if beat.IsZero() {
				beat = time.Now().Add(playbackInterval)
				timer.Reset(playbackInterval)
			}
			continue
		case <-timer.C:
		}
		tickStart := time.Now()
		next := time.Millisecond * 140
		mygo.RunOnMain(func() {
			if h.show != s {
				return
			}
			s.pulse()
			if s.surface.moving() {
				deferReclaim()
				next = playbackInterval
			}
			if s.review != nil {
				next = playbackInterval
				if s.review.finished && !s.review.paused && s.now()-s.review.origin > s.review.replay.Duration+650 {
					h.finishShow()
					return
				}
			} else if s.take != nil && s.take.capture != nil && s.take.capture.Complete {
				h.finishShow()
				return
			}
			if s.leader.Automatic && s.leader.Remaining > 0 && s.leader.Status == "idle" {
				next = max(playbackInterval, min(next, time.Duration(s.leader.Remaining*1e6)))
			}
		})
		// Charge both timer jitter and GUI work against the same clock.
		// The leader advances by elapsed time, never by frame count.
		var delay time.Duration
		beat, delay = nextBeat(beat, tickStart, time.Now(), next)
		timer.Reset(delay)
	}
}

// Carry small delays forward instead of slowly slipping out of phase
// with a 60 Hz display. After a long stall discard old deadlines without
// sending a burst of stale frames.
func nextBeat(beat, start, now time.Time, interval time.Duration) (time.Time, time.Duration) {
	if interval != playbackInterval {
		return time.Time{}, max(time.Millisecond, interval-now.Sub(start))
	}
	if beat.IsZero() || start.Sub(beat) >= playbackInterval {
		beat = start
	}
	due := beat.Add(playbackInterval)
	if now.Sub(due) >= playbackInterval {
		due = now
	}
	return due, max(time.Millisecond, due.Sub(now))
}

func (h *host) speaker() {
	s := h.show
	if s == nil || s.review != nil {
		return
	}
	if s.speaker != nil && !s.speaker.IsDestroyed() {
		if testWindowOptions == nil {
			s.speaker.Focus()
		}
		return
	}
	config := mygo.WindowOptions{Title: h.prefs.T("presenter"), TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true, Width: 1140, Height: 755, MinWidth: 780, MinHeight: 540, Vibrancy: h.prefs.Vibrancy(), Content: ui.View(s.surface.speakerView)}
	s.speaker = newThemedWindow(config)
	s.speaker.SetIcon(icon)
	s.watchSpeaker()
	s.surface.maximized.Set(s.speaker.IsMaximized())
	if s.take != nil && s.take.ready {
		s.surface.speaker.setup.Set(true)
	}
	s.emit()
}

func (s *show) watchAudience() {
	// A closed native window can outlive its surface. Its callbacks must
	// not keep the playback plans, JS evaluator or speaker notes alive.
	session := weak.Make(s)
	s.audience.OnClosed(func() {
		if live := session.Value(); live != nil && live.host.show == live {
			live.host.finishShow()
		}
	})
}

func (s *show) watchSpeaker() {
	session := weak.Make(s)
	maximize := func(v bool) {
		if live := session.Value(); live != nil && live.host.show == live {
			live.surface.maximized.Set(v)
		}
	}
	offMax := s.speaker.OnMaximize(func() { maximize(true) })
	offNormal := s.speaker.OnUnmaximize(func() { maximize(false) })
	s.speaker.OnClosed(func() {
		offMax()
		offNormal()
		s := session.Value()
		if s == nil {
			return
		}
		s.speaker = nil
		s.surface.clearMonitor()
		s.surface.speaker.setup.Set(false)
		s.surface.speaker.more.Set(false)
		s.surface.speaker.grid.Set(false)
		s.surface.speaker.mapOpen.Set(false)
		s.stopMic()
		if s.host.show == s && s.take != nil {
			if s.take.capture != nil {
				if s.take.voice {
					s.take.voice = false
					s.take.problem = "MIC_DISCONNECTED"
				}
				s.pauseCapture()
				s.emit()
			}
		}
	})
}

func (h *host) stopShow() {
	s := h.show
	if s == nil {
		return
	}
	h.show = nil
	close(s.stop)
	s.stopMic()
	if s.surface != nil {
		s.surface.live.close()
		s.surface.media.close()
	}
	if s.review != nil {
		go s.review.closeSound()
	}
	s.release()
	for _, w := range []*mygo.Window{s.speaker, s.audience} {
		if w != nil && !w.IsDestroyed() {
			w.Destroy()
		}
	}
	if s.surface != nil {
		s.surface.renderer.Release()
		requestReclaim()
	}
}
func (h *host) finishShow() {
	s := h.show
	if s == nil {
		return
	}
	s.stopMic()
	draft := h.draftCapture(s)
	review := s.rehearse && s.leader.Rehearsing
	if review {
		s.leader.Snapshot(s.now())
	}
	h.stopShow()
	if (draft || s.take != nil && s.take.visit != "") && !h.win.IsDestroyed() {
		if err := h.author("recordings", O{"pending": draft}); err != nil {
			h.report(err)
		}
	}
	if review && !h.win.IsDestroyed() {
		// Never write to the document from a presentation window. Reconcile
		// the original revision only after the author reviews the measurements.
		if err := h.author("timings", O{"stops": s.leader.Plan.Stops, "revision": s.leader.Revision, "visits": s.leader.Timings()}); err != nil {
			h.report(err)
		}
	}
}
func (s *show) now() float64 {
	if s.take != nil && s.take.paused != nil {
		return s.take.paused.Sent
	}
	return float64(time.Since(s.start)) / 1e6
}
func (s *show) snapshot() presenter.State {
	if s.review != nil {
		return s.playbackSnapshot()
	}
	if s.take != nil && s.take.paused != nil {
		v := *s.take.paused
		s.leader.Sequence++
		v.Sequence = s.leader.Sequence
		v.ClockHold = true
		return v
	}
	state := s.leader.Snapshot(s.now())
	s.logSample(state, presenter.Input{})
	return state
}

// Commands publish synchronously. Between commands a still slide only
// needs the presenter clocks, toolbar visibility and a pending preview.
// Recording, interactive transitions and media keep their full cadence.
func (s *show) pulse() {
	a := s.surface
	if s.take == nil && s.review == nil && s.microphone == nil && !s.rehearse &&
		a != nil && a.sampled && !a.moving() && s.leader.RefreshClock(&a.ink, s.now()) {
		a.offerPreview()
		a.refreshMenus()
		if s.speaker != nil {
			a.refreshClocks()
		}
		return
	}
	s.emit()
}

func (s *show) emit() {
	state := s.snapshot()
	if s.surface != nil {
		s.surface.update(state)
	}
}

func (b *editorServices) SaveTimings(visits []presenter.Timing) error {
	data, err := json.MarshalIndent(O{"format": "deziroslides.timings/1", "visits": visits}, "", "  ")
	if err != nil {
		return err
	}
	var path string
	mygo.RunOnMain(func() {
		h := b.h
		path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: h.win, Title: h.prefs.T("timingSave"), DefaultPath: "DeziroSlides.timings.json", Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}})
	})
	if err != nil || path == "" {
		return err
	}
	if strings.HasSuffix(strings.ToLower(path), ".deziro.json") {
		return fmt.Errorf("INVALID_TIMINGS")
	}
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		path += ".timings.json"
		if _, stat := os.Lstat(path); !errors.Is(stat, os.ErrNotExist) {
			return fmt.Errorf("FILE_EXISTS")
		}
	}
	return store.AtomicWrite(path, data)
}

func (h *host) input(session string, in presenter.Input) {
	s := h.show
	if s == nil || session != s.leader.Session {
		return
	}
	if s.surface != nil {
		s.surface.inputAt(in)
	}
	if s.review != nil {
		if in.Type == "exit" {
			h.finishShow()
		} else {
			s.replayInput(in)
		}
		return
	}
	if in.Type == "speaker" {
		h.speaker()
		return
	}
	if s.take != nil && s.take.paused != nil && in.Type != "exit" {
		return
	}
	if s.take != nil && s.take.capture != nil {
		if in.ID == "" {
			return
		}
		s.snapshot()
	}
	if s.leader.Dispatch(in, s.now()) {
		h.finishShow()
		return
	}
	s.logSample(s.leader.State, in)
	if s.take != nil && s.take.capture != nil && s.take.capture.Complete {
		h.finishShow()
		return
	}
	s.emit()
	select {
	case s.tick <- struct{}{}:
	default:
	}
}
