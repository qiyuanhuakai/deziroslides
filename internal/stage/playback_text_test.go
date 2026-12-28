package stage

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
	if e.IncomingText(1) != nil {
		t.Fatal("wrong boundary")
	}
	queue := e.IncomingText(2)
	if queue == nil || len(queue.labels) != 1 || queue.labels[0] != next {
		t.Fatal("expected only one incoming label")
	}
	r := NewRenderer()
	defer r.Release()
	calls := 0
	v := TextViewport{bounds: ui.Rect{W: 1920, H: 1080}, scale: 1.5}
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
	for queue.Prime(r, [2]TextViewport{v, v}) {
	}
	if calls != 4 || len(queue.labels) != 0 {
		t.Fatalf("warmup did not resume %d %d", calls, len(queue.labels))
	}
	q.frame.Camera = true
	if e.IncomingText(2) != nil {
		t.Fatal("camera motion is not stable")
	}
}
