package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"slices"
	"strings"

	"github.com/chromedp/chromedp"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type movieEngine struct {
	doc       *exporter.Delivery
	evaluator *stage.Evaluator
	render    *stage.Renderer
	browser   context.Context
	close     func()
	omit      []string
	only      []string
}

var errSurface = errors.New("MOVIE_SURFACE_LOST")

func newMovieEngine(ctx context.Context, d *exporter.Delivery, web bool) (*movieEngine, error) {
	m := &movieEngine{doc: d, close: func() {}}
	if !web && d.Options.Target != "html" && d.Options.Target != "web" && (d.Options.Target != "" || os.Getenv("DZS_BROWSER") == "") {
		pick, renderer := stage.Select(d.Plan, "stageAuto")
		for _, issue := range pick.Reasons {
			d.Fallback = append(d.Fallback, issue)
		}
		if renderer != nil {
			evaluator, e := stage.NewEvaluator(d.Plan)
			if e == nil {
				m.render, m.evaluator = renderer, evaluator
				if why := m.probe(ctx); why == nil {
					d.Renderer = "mygo.offscreen"
					return m, nil
				} else {
					d.Fallback = append(d.Fallback, *why)
				}
			} else {
				d.Fallback = append(d.Fallback, stage.Reason{Code: "stageRuntime"})
			}
			m.render, m.evaluator = nil, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d.Renderer = "chromium.headless"
	browser, release, e := openBrowser(ctx, d.Width, d.Height)
	if e != nil {
		return nil, e
	}
	m.browser, m.close = browser, release
	if d.Timeline.Alpha {
		if e = transparentBrowser(browser); e != nil {
			release()
			return nil, e
		}
	}
	start, err := browserCall("dzsHeadless", O{"format": "movie", "plan": d.Plan, "options": d.Options, "width": d.Width, "height": d.Height})
	if err != nil {
		release()
		return nil, err
	}
	ok, err := chromedp.Run(browser, chromedp.Evaluate[bool](start, chromedp.EvalAwaitPromise))
	if err != nil || !ok {
		release()
		return nil, errors.New("MOVIE_RENDER_FAILED")
	}
	return m, nil
}
func (m *movieEngine) probe(ctx context.Context) *stage.Reason {
	if m.doc.Timeline.Recording != nil {
		for _, v := range m.doc.Timeline.Recording.Segments {
			for _, e := range v.Visit.Events {
				if e.Pose != nil && e.Pose.Clip != "" {
					return &stage.Reason{Code: "stageMedia", Scene: v.Visit.SceneID}
				}
			}
		}
	}
	for _, segment := range m.doc.Timeline.Segments {
		if ctx.Err() != nil {
			break
		}
		if segment.Variant != "" || m.doc.Options.Mode != "" {
			return &stage.Reason{Code: "stageComparison", Scene: segment.Scene}
		}
		cursor := &recording.Cursor{}
		for _, idx := range []int{segment.First - 1, (segment.Last+segment.First)/2 - 1, segment.Last - 1} {
			if idx < 0 || idx >= m.doc.Timeline.Frames {
				continue
			}
			v := m.doc.FrameAt(idx, cursor)
			frame, e := m.evaluator.Sample(v.Index, *v.Position, frameOptions(m.doc, v.Still))
			if e != nil {
				return &stage.Reason{Code: "stageRuntime", Scene: v.Scene}
			}
			if why := m.render.Check(frame); why != nil {
				return why
			}
		}
	}
	return nil
}
func movieOverlay(state *presenter.State, w, h float32) func(*ui.Painter, ui.Rect) {
	if state == nil || !state.Laser.Active && len(state.Strokes) == 0 && state.Blackout != "black" && state.Blackout != "white" {
		return nil
	}
	a := &audienceSurface{ink: *state, current: &stage.Delta{Frame: stage.Frame{Width: w, Height: h}}}
	return a.drawInk
}
func (m *movieEngine) paint(ctx context.Context, v exporter.MovieFrame) (img image.Image, err error) {
	defer func() {
		if recover() != nil {
			img = nil
			err = errSurface
		}
	}()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	d := m.doc
	if m.render != nil {
		frame, e := m.evaluator.Sample(v.Index, *v.Position, frameOptions(d, v.Still))
		if e != nil || m.render.Check(frame) != nil {
			return nil, errSurface
		}
		if m.only != nil || len(m.omit) > 0 {
			frame.Nodes = slices.DeleteFunc(frame.Nodes, func(n *stage.Node) bool {
				return m.only != nil && !slices.Contains(m.only, n.ID) || slices.Contains(m.omit, n.ID)
			})
		}
		if bg := d.Timeline.Background; strings.HasPrefix(bg, "#") {
			frame.Background = bg
		}
		delta := &stage.Delta{Frame: *frame}
		if state := v.Runtime; state != nil {
			delta.View.Zoom = float32(state.View.Zoom)
			delta.View.Center = [2]float32{float32(state.View.Center[0]), float32(state.View.Center[1])}
		}
		img = m.render.RenderMovie(delta, d.Width, d.Height, d.Timeline.Alpha, movieOverlay(v.Runtime, frame.Width, frame.Height))
	} else {
		request := O{"index": v.Index, "position_ms": *v.Position, "snapshot": v.Snapshot, "scene": v.Scene, "subplan": v.Subplan, "only": m.only, "omit": m.omit}
		if state := v.Runtime; state != nil && state.ClipID != "" {
			request["clip"] = O{"id": state.ClipID, "ms": state.ClipMS}
		}
		expr, e := browserCall("dzsMovie", request)
		if e != nil {
			return nil, e
		}
		result, e := chromedp.Run(m.browser, chromedp.Evaluate[struct {
			Ok     bool     `json:"ok"`
			Issues []string `json:"issues"`
		}](expr, chromedp.EvalAwaitPromise))
		if e != nil || !result.Ok {
			if e != nil && strings.Contains(e.Error(), "MOVIE_MEDIA_UNAVAILABLE") {
				return nil, errors.New("MOVIE_MEDIA_UNAVAILABLE")
			}
			return nil, fmt.Errorf("MOVIE_RENDER_FAILED %d", v.IndexInMovie+1)
		}
		if len(result.Issues) > 0 {
			return nil, fmt.Errorf("MOVIE_VIEW_FAILED %d", v.IndexInMovie+1)
		}
		shot, e := chromedp.Run(m.browser, chromedp.CaptureScreenshot())
		if e != nil {
			return nil, errors.New("CAPTURE_UNAVAILABLE")
		}
		img, e = png.Decode(bytes.NewReader(shot))
		if e != nil {
			return nil, e
		}
		w, h := store.Viewport(d.Plan.Doc)
		if overlay := movieOverlay(v.Runtime, float32(w), float32(h)); overlay != nil {
			target, ok := img.(draw.Image)
			if !ok {
				return nil, errors.New("MOVIE_FRAME")
			}
			ink := stage.Overlay(d.Width, d.Height, overlay)
			draw.Draw(target, target.Bounds(), ink, image.Point{}, draw.Over)
		}
	}
	if img == nil || img.Bounds().Dx() != d.Width || img.Bounds().Dy() != d.Height {
		return nil, errSurface
	}
	return img, nil
}

// Consecutive identical holds reuse the raster. Do not coalesce frames,
// draw in real time, or reuse a bitmap across visits or recorded input.
func (m *movieEngine) each(ctx context.Context, consume func(int, image.Image) error) error {
	cursor := &recording.Cursor{}
	t := m.doc.Timeline
	var prior exporter.MovieFrame
	var bitmap image.Image
	for i := 0; i < t.Frames; i++ {
		if e := ctx.Err(); e != nil {
			return e
		}
		frame := m.doc.FrameAt(i, cursor)
		if bitmap == nil || frame.Runtime != nil || frame.Segment != prior.Segment || *frame.Position != *prior.Position {
			var err error
			bitmap, err = m.paint(ctx, frame)
			if err != nil {
				return err
			}
		}
		if err := consume(i, bitmap); err != nil {
			return err
		}
		prior = frame
		progressDelivery(ctx, "exporting", i+1, t.Frames)
	}
	return nil
}
