package stage

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep only the physical viewport and a stateless SDK hook. Painters
// expire at the end of a frame and cannot be retained across idle time.
type TextViewport struct {
	bounds ui.Rect
	scale  float32
	warm   func(*ui.TextLayout, float32, float32, float32, float32, s.Color, int, time.Time) int
}

func (v *TextViewport) Observe(p *ui.Painter, box ui.Rect) {
	if ready, ok := any(p).(interface {
		SlideTextWarmer() func(*ui.TextLayout, float32, float32, float32, float32, s.Color, int, time.Time) int
	}); ok {
		*v = TextViewport{box, p.Scale(), ready.SlideTextWarmer()}
	}
}

// TextAhead holds immutable references to the first few incoming labels
// only. No reference back to the evaluator or its display slots.
type TextAhead struct {
	w, h                  float32
	labels                []*Node
	display, skip, rounds int
}

func (e *Evaluator) IncomingText(index int) *TextAhead {
	if e.live == nil || e.live.transitionAt != index {
		return nil
	}
	q := e.live.transition
	if q == nil || q.frame.Camera {
		return nil
	}
	pending := &TextAhead{w: q.frame.Width, h: q.frame.Height}
	total := 0
	for i, row := range q.Rows {
		n := q.frame.Nodes[i]
		if row.Pair != nil || row.Alphas[0] != 0 || row.Alphas[1] <= 0 || len(n.Motion) != 0 || n.Text == "" || len(n.Text) > 1536 || n.Kind != "text" && n.Kind != "shape" || n.TimeFields {
			continue
		}
		m := n.Transform
		if m[0] != 1 || m[1] != 0 || m[2] != 0 || m[3] != 1 || m[6] != 0 || m[7] != 0 {
			continue
		}
		pending.labels = append(pending.labels, n)
		total += len(n.Text)
		if total >= 3072 || len(pending.labels) == 32 {
			break
		}
	}
	if len(pending.labels) == 0 {
		return nil
	}
	return pending
}

// Prime yields after a small number of glyphs. Called only on the UI
// thread between draws and only while the navigation target is unchanged.
func (t *TextAhead) Prime(r *Renderer, view [2]TextViewport) bool {
	t.rounds++
	end := time.Now().Add(1500 * time.Microsecond)
	for len(t.labels) > 0 {
		v := view[t.display]
		n := t.labels[0]
		if v.warm != nil && v.bounds.W > 0 && v.bounds.H > 0 && t.w > 0 && t.h > 0 {
			k := min(v.bounds.W/t.w, v.bounds.H/t.h)
			dx := (v.bounds.X + (v.bounds.W-k*t.w)/2 + n.Transform[4]*k) * v.scale
			b := content(n)
			l := r.layout(n, b)
			ink := colorOf(n.Style["color"], "#17223b", 1)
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
		if time.Now().After(end) {
			break
		}
	}
	return len(t.labels) > 0 && t.rounds < 18
}
