package stage

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
)

func TestTransitionTextWarmup(t *testing.T) {
	next := &Node{Kind: "text", Text: "Incoming", Width: 120, Height: 32, Transform: [8]float32{1, 0, 0, 1, 15, 30}}
	moving, clock := *next, *next
	moving.Transform[1] = 1
	clock.TimeFields = true
	q := &transitionRecipe{frame: Frame{Width: 1280, Height: 720, Nodes: []*Node{&moving, next, &clock, next, next}},
		Rows: []transitionRow{
			{Alphas: [2]float64{0, 1}},
			{Alphas: [2]float64{1, 0}},
			{Alphas: [2]float64{0, 1}},
			{Alphas: [2]float64{0, 1}, Pair: &transitionPair{}},
			{Alphas: [2]float64{0, 1}},
		}}
	e := &Evaluator{live: &playbackPlan{transition: q, transitionAt: 2}}
	if e.IncomingContent(1) != nil {
		t.Fatal("wrong boundary")
	}
	queue := e.IncomingContent(2)
	if queue == nil || len(queue.labels) != 1 || queue.labels[0] != next {
		t.Fatal("expected only one incoming label")
	}
	r := NewRenderer()
	defer r.Release()
	calls := 0
	v := PlaybackViewport{bounds: ui.Rect{W: 1920, H: 1080}, scale: 1.5}
	v.warm = func(l *ui.TextLayout, scale, k, x, dx float32, c s.Color, skip int, end time.Time) int {
		calls++
		if l == nil || scale != 1.5 || k != 1.5 || dx != 33.75 || c.A == 0 || end.IsZero() {
			t.Fatal("invalid viewport")
		}
		if skip == 0 {
			return 3
		}
		if skip != 3 {
			t.Fatalf("wrong glyph offset %d", skip)
		}
		return 0
	}
	for queue.Prime(r, [2]PlaybackViewport{v, v}) {
	}
	if calls != 4 || len(queue.labels) != 0 {
		t.Fatalf("warmup did not resume %d %d", calls, len(queue.labels))
	}
	q.frame.Camera = true
	if e.IncomingContent(2) != nil {
		t.Fatal("camera motion is not stable")
	}
}

func TestMovingPageGlyphsUseLocalCoordinates(t *testing.T) {
	q := &transitionRecipe{frame: Frame{Width: 1280, Height: 720}, motion: engine.PageMotion{Zoom: .35}}
	for j, k := range []float32{1.175, .825} {
		row := transitionRow{}
		row.Alphas[j] = 1
		q.Rows = append(q.Rows, row)
		q.frame.Nodes = append(q.frame.Nodes, &Node{Kind: "text", Text: "Zoom", Width: 160, Height: 36, Transform: [8]float32{k, 0, 1e-15, k, 35, 45, 1e-18, 0}})
	}
	e := &Evaluator{live: &playbackPlan{transition: q, transitionAt: 2}}
	queue := e.IncomingContent(2)
	if queue == nil || len(queue.labels) != 2 {
		t.Fatal("need both moving pages")
	}
	r := NewRenderer()
	defer r.Release()
	calls := 0
	v := PlaybackViewport{bounds: ui.Rect{W: 1600, H: 900}, scale: 1.5}
	v.warm = func(l *ui.TextLayout, scale, k, x, dx float32, c s.Color, skip int, end time.Time) int {
		if k != 1.25 || dx != 0 {
			t.Fatalf("unexpected moving glyph pose %g %g", k, dx)
		}
		calls++
		return 0
	}
	for queue.Prime(r, [2]PlaybackViewport{v, {}}) {
	}
	if calls != 2 {
		t.Fatal("did not prepare both sides of the boundary")
	}
}
