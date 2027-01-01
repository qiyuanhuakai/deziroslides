package stage

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
)

// Keep only the physical viewport and a stateless SDK hook. Painters
// expire at the end of a frame and cannot be retained across idle time.
type PlaybackViewport struct {
	bounds   ui.Rect
	hardware bool
	scale    float32
	warm     func(*ui.TextLayout, float32, float32, float32, float32, s.Color, int, time.Time) int
}

func (v *PlaybackViewport) Observe(p *ui.Painter, box ui.Rect) {
	*v = PlaybackViewport{bounds: box, scale: p.Scale(), hardware: p.Accelerated()}
	if ready, ok := any(p).(interface {
		SlideTextWarmer() func(*ui.TextLayout, float32, float32, float32, float32, s.Color, int, time.Time) int
	}); ok {
		v.warm = ready.SlideTextWarmer()
	}
}

// TransitionAhead holds immutable references to the first few incoming assets
// only. No reference back to the evaluator or its display slots.
type TransitionAhead struct {
	batch                 *pictureBatch
	w, h                  float32
	labels, pictures      []*Node
	movingPage, glyphs    bool
	display, skip, rounds int
}

func (e *Evaluator) IncomingContent(index int) *TransitionAhead {
	if e.live == nil || e.live.transitionAt != index {
		return nil
	}
	q := e.live.transition
	if q == nil {
		q = e.transitionHints(index)
	}
	if q == nil || q.frame.Camera {
		return nil
	}
	pending := &TransitionAhead{w: q.frame.Width, h: q.frame.Height, movingPage: q.motion.Zoom != 0 || q.motion.Shift != (engine.Point{})}
	total := 0
	for i, row := range q.Rows {
		n := q.frame.Nodes[i]
		picture := (n.Kind == "image" && n.Asset != "") || n.Chart != ""
		if picture && row.Pair == nil && row.Alphas[1] > 0 && len(pending.pictures) < 4 {
			pending.pictures = append(pending.pictures, n)
		}
		if total >= 3072 || len(pending.labels) >= 32 || row.Pair != nil || !pending.movingPage && (row.Alphas[0] != 0 || row.Alphas[1] <= 0) || len(n.Motion) != 0 || n.Text == "" || len(n.Text) > 1536 || n.Kind != "text" && n.Kind != "shape" || n.TimeFields {
			continue
		}
		m := n.Transform
		// Moving glyphs use local coordinates on both pages. Their
		// transform supplies the translation and the remaining scale.
		k := float32(1 - q.motion.Zoom*.5)
		if row.Alphas[0] > 0 {
			k = float32(1 + q.motion.Zoom*.5)
		}
		if m[0] != k || m[3] != k || 1+m[1] != 1 || 1+m[2] != 1 || 1+16384*m[6] != 1 || 1+16384*m[7] != 1 {
			continue
		}
		pending.labels = append(pending.labels, n)
		total += len(n.Text)
	}
	if len(pending.labels)+len(pending.pictures) == 0 {
		return nil
	}
	return pending
}

// Interaction and simulation can change any pose on either side. Use
// the ordinary midpoint for resource hints only, never to display a frame.
// The idle caller drops these hints as soon as the next input arrives.
func (e *Evaluator) transitionHints(index int) *transitionRecipe {
	p := e.live.source
	if p == nil || index <= 0 || index > len(p.Steps) || e.live.author {
		return nil
	}
	step := p.Steps[index-1]
	if step.Transition == nil || step.Duration <= 0 ||
		len(step.Transition.Base.Order)+len(p.At(index-1).S.Order) > 4096 || e.bindPage(index, nil) != nil {
		return nil
	}
	s, err := e.eval.Render(index, float64(step.Duration)/2, nil)
	if err != nil || s.Camera || s.Sample.Mix == nil {
		return nil
	}
	m := s.Sample.Mix
	q := &transitionRecipe{frame: Frame{Width: float32(s.Width), Height: float32(s.Height)}, motion: m.PageMotion()}
	for i := range s.Nodes {
		v := &s.Nodes[i]
		if (v.Text == "" && v.Kind != "image" && v.Chart == "") || m.Pairs[v.ID] != "" {
			continue
		}
		row := transitionRow{}
		if m.Prev[v.ID] != "" {
			row.Alphas[0] = v.Alpha
		} else {
			row.Alphas[1] = v.Alpha
		}
		q.Rows = append(q.Rows, row)
		q.frame.Nodes = append(q.frame.Nodes, e.node(v, false))
	}
	return q
}

// Waiting signals when the sampler can resume without polling for pixels.
// A new input or shutdown may discard this channel without waiting on it.
func (t *TransitionAhead) Waiting() <-chan struct{} {
	if t.batch != nil && len(t.labels) == 0 {
		select {
		case <-t.batch.worker.done:
		default:
			return t.batch.worker.done
		}
	}
	return nil
}

// Prime yields after one upload or a few glyphs. Called only on the UI
// thread between draws and only while the navigation target is unchanged.
func (t *TransitionAhead) Prime(r *Renderer, view [2]PlaybackViewport) bool {
	// Finish glyph uploads on their own turn. The worker never sees
	// the viewport, the live painter or the destination texture.
	if t.glyphs && len(t.labels) == 0 && t.batch == nil {
		if r.PrepareGlyphs != nil {
			r.PrepareGlyphs()
		}
		t.glyphs = false
		return false
	}
	if len(t.pictures) > 0 {
		batch := r.primePictures(t.pictures, t.w, t.h, view[0])
		if r.PrepareBitmap != nil && view[0].hardware {
			t.batch = batch
		}
		t.pictures = nil
	}
	t.rounds++
	end := time.Now().Add(1500 * time.Microsecond)
	if t.batch != nil && !t.batch.next(r) {
		t.batch = nil
	}
	for len(t.labels) > 0 && time.Now().Before(end) {
		v := view[t.display]
		n := t.labels[0]
		if v.warm != nil && v.bounds.W > 0 && v.bounds.H > 0 && t.w > 0 && t.h > 0 {
			k := min(v.bounds.W/t.w, v.bounds.H/t.h)
			dx := (v.bounds.X + (v.bounds.W-k*t.w)/2 + n.Transform[4]*k) * v.scale
			if t.movingPage {
				dx = 0
			}
			b := content(n)
			l := r.layout(n, b)
			ink := colorOf(n.Style["color"], "#17223b", 1)
			t.glyphs = r.PrepareGlyphs != nil
			t.skip = v.warm(l.shaped, v.scale, k, b.X, dx, ink, t.skip, end)
		} else {
			t.skip = 0
		}
		if t.skip == 0 {
			t.display++
			if t.display == len(view) {
				t.display = 0
				t.labels = t.labels[1:]
			}
		}
	}
	if t.rounds >= 18 {
		t.labels = nil
	}
	return len(t.labels) > 0 || t.batch != nil || t.glyphs
}
