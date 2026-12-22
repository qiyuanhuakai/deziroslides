package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"strings"
	"time"
)

var playback = mygo.NewEvent[presenter.State]("playback")

type show struct {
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
)

func (h *host) startPresentation(index int, mode presentationMode) error {
	r := h.doc.Read()
	route, err := r.Route(h.routeID, false)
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
	public, err := route.Playback(false)
	if err != nil {
		return err
	}
	r.Plan, err = route.Playback(true)
	if err != nil {
		return err
	}
	h.stopShow()
	s := &show{leader: presenter.New(r, index, h.prefs.Keep), start: time.Now(), stop: make(chan struct{}), release: mygo.Power.KeepAwake("DeziroSlides", true)}
	s.public = public
	s.rehearse = mode == rehearsal
	h.show = s
	ds := mygo.Screen.Displays()
	title := h.prefs.T("audience")
	if mode == readingView {
		title = h.prefs.T("readingView")
	}
	external := mode != readingView && len(ds) > 1
	s.audience = mygo.NewWindow(mygo.WindowOptions{Title: title, Width: 1200, Height: 720, URL: "/?mode=audience", BackgroundColor: "#000000", Hidden: true})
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
	s.audience.OnClosed(func() {
		if h.show == s {
			h.finishShow()
		}
	})
	s.audience.Show()
	if mode != readingView {
		s.audience.SetFullScreen(true)
	}
	if external {
		h.speaker()
	}
	go h.broadcast(s)
	return nil
}

// A speaker may finish its first sync before the audience starts the
// rehearsal clock. Both windows receive the latest snapshot, even when
// there has not been a keypress since the first sync.
func (h *host) broadcast(s *show) {
	tick := time.NewTimer(180 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-tick.C:
			next := 180 * time.Millisecond
			mygo.RunOnMain(func() {
				if h.show == s {
					s.emit()
					if s.leader.Automatic && s.leader.Remaining > 0 && s.leader.Status == "idle" {
						next = max(18*time.Millisecond, min(next, time.Duration(s.leader.Remaining*1e6)))
					}
				}
			})
			tick.Reset(next)
		}
	}
}
func (h *host) speaker() {
	s := h.show
	if s.speaker != nil && !s.speaker.IsDestroyed() {
		s.speaker.Focus()
		return
	}
	s.speaker = mygo.NewWindow(mygo.WindowOptions{Title: h.prefs.T("presenter"), TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true, Width: 1140, Height: 755, MinWidth: 780, MinHeight: 540, BackgroundColor: "#151922", URL: "/?mode=speaker"})
	s.speaker.OnClosed(func() { s.speaker = nil })
}
func (h *host) stopShow() {
	s := h.show
	if s == nil {
		return
	}
	h.show = nil
	close(s.stop)
	s.release()
	for _, w := range []*mygo.Window{s.speaker, s.audience} {
		if w != nil && !w.IsDestroyed() {
			w.Destroy()
		}
	}
}
func (h *host) finishShow() {
	s := h.show
	if s == nil {
		return
	}
	review := s.rehearse && s.leader.Rehearsing
	if review {
		s.leader.Snapshot(s.now())
	}
	h.stopShow()
	if review && !h.win.IsDestroyed() {
		// Never write to the document from a presentation window. Reconcile
		// the original revision only after the author reviews the measurements.
		if err := h.author("timings", O{"stops": s.leader.Plan.Stops, "revision": s.leader.Revision, "visits": s.leader.Timings()}); err != nil {
			h.report(err)
		}
	}
}
func (s *show) now() float64 { return float64(time.Since(s.start)) / 1e6 }
func (s *show) emit() {
	state := s.leader.Snapshot(s.now())
	for _, w := range []*mygo.Window{s.audience, s.speaker} {
		if w != nil && !w.IsDestroyed() {
			playback.Emit(w, state)
		}
	}
}
func (b *Bridge) Sync(ctx context.Context) (O, error) {
	var data O
	w := mygo.CallerWindow(ctx)
	mygo.RunOnMain(func() {
		if s := b.h.show; s != nil {
			plan := s.public
			if w != nil && s.speaker == w {
				plan = s.leader.Plan
			}
			if plan == nil {
				return
			}
			if w != nil && s.audience == w {
				s.leader.BeginTiming(s.rehearse, s.now())
			}
			data = O{"plan": plan, "prefs": b.h.prefs, "theme": b.h.prefs.CanvasTheme(), "state": s.leader.Snapshot(s.now())}
		}
	})
	if data == nil {
		return nil, fmt.Errorf("no presentation")
	}
	return data, nil
}
func (b *Bridge) FloatingNote(ctx context.Context, session string) string {
	w := mygo.CallerWindow(ctx)
	var note string
	mygo.RunOnMain(func() {
		if s := b.h.show; s != nil && w != nil && w == s.audience && s.leader.Session == session {
			note = s.leader.FloatingNote()
		}
	})
	return note
}
func (b *Bridge) Clock() float64 {
	var ms float64
	mygo.RunOnMain(func() {
		if s := b.h.show; s != nil {
			ms = s.now()
		}
	})
	return ms
}
func (b *Bridge) SaveTimings(visits []presenter.Timing) error {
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
func (b *Bridge) Input(session string, in presenter.Input) {
	mygo.RunOnMain(func() { b.h.input(session, in) })
}
func (h *host) input(session string, in presenter.Input) {
	s := h.show
	if s == nil || session != s.leader.Session {
		return
	}
	if in.Type == "speaker" {
		h.speaker()
		return
	}
	if s.leader.Dispatch(in, s.now()) {
		h.finishShow()
		return
	}
	s.emit()
}
