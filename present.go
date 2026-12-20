package main

import (
	"context"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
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
}

func init() {
	ready = append(ready, func(h *host) {
		h.actions["play"] = func() error { return h.present(0) }
		h.actions["current"] = func() error { return h.present(-1) }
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
	h.show = s
	ds := mygo.Screen.Displays()
	s.audience = mygo.NewWindow(mygo.WindowOptions{Title: h.prefs.T("audience"), Width: 1200, Height: 720, URL: "/?mode=audience", BackgroundColor: "#000000", Hidden: true})
	if len(ds) > 1 {
		s.audience.SetBounds(ds[1].Bounds)
	}
	s.audience.OnClosed(func() {
		if h.show == s {
			h.stopShow()
		}
	})
	s.audience.Show()
	s.audience.SetFullScreen(true)
	if len(ds) > 1 {
		h.speaker()
	}
	go func() {
		tick := time.NewTicker(180 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-s.stop:
				return
			case <-tick.C:
				mygo.RunOnMain(func() {
					if h.show == s {
						s.emit()
					}
				})
			}
		}
	}()
	return nil
}
func (h *host) speaker() {
	s := h.show
	if s.speaker != nil && !s.speaker.IsDestroyed() {
		s.speaker.Focus()
		return
	}
	s.speaker = mygo.NewWindow(mygo.WindowOptions{Title: h.prefs.T("presenter"), Width: 1140, Height: 755, MinWidth: 780, MinHeight: 540, BackgroundColor: "#151922", URL: "/?mode=speaker"})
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
			data = O{"plan": plan, "prefs": b.h.prefs, "state": s.leader.Snapshot(s.now())}
		}
	})
	if data == nil {
		return nil, fmt.Errorf("no presentation")
	}
	return data, nil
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
		h.stopShow()
		return
	}
	s.emit()
}
