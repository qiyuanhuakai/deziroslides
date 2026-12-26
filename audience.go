package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

var surfaceLost = mygo.NewEvent[bool]("audience-lost")

// A WebView's child composition clears its whole placement, including
// transparent pixels. Draw the scene and annotations after it, then expose
// just the visible controls. The WebView handles keyboard, pointer and AT.
type audienceSurface struct {
	renderer  *stage.Renderer
	controls  *ui.Signal[*mygo.WebView]
	plane     ui.Element
	current   *stage.Delta
	lost      bool
	windows   [][5]float32
	ink       presenter.State
	windowSeq uint64
}

func (a *audienceSurface) view() {
	full := s.Of(s.Width(s.Fill), s.Height(s.Fill))
	a.plane = ui.Box().Style(full).DrawOver(func(p *ui.Painter, rect ui.Rect) {
		if a.lost || a.current == nil {
			return
		}
		// A lost renderer cannot be fixed inside Draw. The next snapshot or
		// paint request will hand off to the existing compatibility player.
		defer func() {
			if recover() != nil {
				a.lost = true
			}
		}()
		a.renderer.Paint(p, rect, a.current)
		a.drawInk(p, rect)
		for _, v := range a.windows {
			b := ui.Rect{X: rect.X + rect.W*v[0], Y: rect.Y + rect.H*v[1], W: rect.W * v[2], H: rect.H * v[3]}
			r := min(rect.W*v[4], b.W/2, b.H/2)
			p.Hole(b, [4]float32{r, r, r, r})
		}
	})
	a.plane.Children(func() {
		ui.Dynamic(func() {
			if view := a.controls.Get(); view != nil {
				ui.WebView(view).Style(full)
			}
		})
	})
}
func (s *show) createAudience(title, preference string) {
	settings := mygo.WindowOptions{Title: title, Width: 1200, Height: 720, BackgroundColor: "#000000", Hidden: true}
	if testWindowOptions != nil {
		testWindowOptions(&settings)
	}
	choice, renderer := stage.Select(s.public, preference)
	s.selection = choice
	if renderer != nil {
		surface := &audienceSurface{renderer: renderer, controls: ui.NewSignal[*mygo.WebView](nil)}
		settings.Content = ui.View(surface.view)
		w := mygo.NewWindow(settings)
		s.audience = w
		s.surface = surface
		v, err := w.NewWebView(mygo.WebViewOptions{URL: "/?mode=audience", Transparent: true})
		if err == nil {
			surface.controls.Set(v)
			return
		}
		s.surface = nil
		w.Destroy()
		settings.Content = nil
		s.selection.Report("stageSurface", "", "", "")
	}
	settings.URL = "/?mode=audience"
	s.audience = mygo.NewWindow(settings)
}
func (s *show) audiencePage() *mygo.Page {
	if s.surface != nil {
		if w := s.surface.controls.Peek(); w != nil {
			return w.Page()
		}
	}
	return s.audience.Page()
}

func (s *show) freeze(why stage.Reason) {
	if s.frozen != nil {
		return
	}
	now := s.snapshot()
	now.ClockHold = true
	if now.Status == "playing" {
		now.Status = "paused"
	}
	now.ClipPlaying = false
	now.Timer.Running = false
	s.frozen = &now
	s.selection.Report(why.Code, why.Scene, why.ID, why.Detail)
	s.emit()
}
func (s *show) thaw() {
	if s.frozen == nil {
		return
	}
	// Move the time origin, not the playhead. Do not dispatch another seek,
	// run an enter trigger twice or add the handoff latency to a recording.
	s.start = time.Now().Add(-time.Duration(s.frozen.Sent * 1e6))
	s.frozen = nil
	s.emit()
}

// PaintAudience accepts only the audience's latest acknowledged delta. No
// external callers, document paths or remote resources enter the painter.
func (b *Bridge) PaintAudience(ctx context.Context, session, raw string) (string, error) {
	page := mygo.CallerPage(ctx)
	if len(raw) > 32<<20 {
		return "", errors.New("FRAME_LIMIT")
	}
	var delta stage.Delta
	if err := json.Unmarshal([]byte(raw), &delta); err != nil {
		return "", err
	}
	var err error
	status := "ok"
	mygo.RunOnMain(func() {
		sh := b.h.show
		if sh == nil || sh.leader.Session != session || sh.surface == nil || page != sh.audiencePage() {
			err = errors.New("STALE_SESSION")
			return
		}
		a := sh.surface
		if sh.frozen != nil || sh.selection.Backend != "mygo" {
			status = "web"
			return
		}
		if a.lost {
			sh.freeze(stage.Reason{Code: "stageSurface", Scene: delta.Scene})
			status = "web"
			return
		}
		if err = delta.Resolve(a.current); err != nil {
			return
		}
		if why := a.renderer.Check(&delta.Frame); why != nil {
			sh.freeze(*why)
			status = "web"
			return
		}
		a.current = &delta
		a.plane.Repaint()
	})
	return status, err
}
func (b *Bridge) AudienceFallback(ctx context.Context, session string, ready bool) (O, error) {
	page := mygo.CallerPage(ctx)
	var result O
	mygo.RunOnMain(func() {
		sh := b.h.show
		if sh == nil || sh.leader.Session != session || sh.surface == nil || page != sh.audiencePage() {
			return
		}
		if ready {
			sh.surface.current = nil
			sh.surface.lost = true
			sh.surface.plane.Repaint()
			sh.thaw()
		} else if sh.selection.Backend == "mygo" {
			sh.freeze(stage.Reason{Code: "stageSurface"})
		}
		result = O{"stage": sh.selection, "state": sh.snapshot()}
	})
	if result == nil {
		return nil, errors.New("STALE_SESSION")
	}
	return result, nil
}

func (a *audienceSurface) updateInk(v presenter.State) {
	old := a.ink
	a.ink = v
	if old.Laser != v.Laser || old.Blackout != v.Blackout || len(old.Strokes) != len(v.Strokes) {
		a.plane.Repaint()
		return
	}
	for i, st := range v.Strokes {
		if st.ID != old.Strokes[i].ID || len(st.Points) != len(old.Strokes[i].Points) {
			a.plane.Repaint()
			return
		}
	}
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

// Regions are normalized to the current content box, independent of DPI.
// No overlay or screenshot pixels are transferred on pointer movements.
func (b *Bridge) AudienceControls(ctx context.Context, session string, sequence uint64, raw string) error {
	if len(raw) > 8192 {
		return errors.New("REGION_LIMIT")
	}
	var rows [][5]float32
	if json.Unmarshal([]byte(raw), &rows) != nil || len(rows) > 64 {
		return errors.New("INVALID_REGION")
	}
	for _, r := range rows {
		for _, v := range r {
			if v < -4 || v > 4 {
				return errors.New("INVALID_REGION")
			}
		}
	}
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		sh := b.h.show
		if sh == nil || sh.leader.Session != session || sh.surface == nil || page != sh.audiencePage() {
			return
		}
		if a := sh.surface; sequence > a.windowSeq {
			a.windows = rows
			a.windowSeq = sequence
			a.plane.Repaint()
		}
	})
	return nil
}
