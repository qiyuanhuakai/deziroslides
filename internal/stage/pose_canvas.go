package stage

import (
	"encoding/json"
	"maps"
	"math"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// NewCanvasEvaluator accepts an immutable local authoring plan. Edit mode
// also needs the unprojected parent bases and origins, even for transparent
// elements and groups that do not contribute pixels of their own.
func NewCanvasEvaluator(p *store.Plan) (*Evaluator, error) {
	if p.Book != nil || len(p.Stops) != 0 {
		return NewEvaluator(p)
	}
	e, err := NewPlaybackEvaluator(p)
	if err == nil && e.live != nil {
		e.live.author = true
	}
	return e, err
}

// An edit is a one-frame override. Keep the patch payload returned to the
// editor separate from its caller's gesture buffers and in JSON number form.
type canvasPose struct {
	patches store.O
	changes map[int]poseEdit
}

func (q *poseProgram) editPose(opts store.O) *canvasPose {
	for k, v := range opts {
		if k != "edit" && (k != "handles" || v != true) {
			return nil
		}
	}
	c := &canvasPose{}
	if opts["edit"] == nil {
		return c
	}
	raw, err := json.Marshal(opts["edit"])
	if err != nil || json.Unmarshal(raw, &c.patches) != nil {
		return nil
	}
	c.changes = make(map[int]poseEdit, len(c.patches))
	for id, v := range c.patches {
		i, found := q.slots[id]
		patch := store.Obj(v)
		if !found || patch == nil {
			return nil
		}
		edit, ok := poseEditFor(&store.Track{Action: "update", Patch: patch})
		if !ok || edit.keys&poseText != 0 {
			return nil
		}
		c.changes[i] = edit
	}
	return c
}

func (q *poseProgram) addHandles(d *Delta, c *canvasPose) {
	if c.patches != nil {
		d.Edits = store.O{"patches": c.patches, "offsets": store.O{}}
	}
	// Copy on the first actual change. In particular, moving a text box
	// never changes the drag vectors for a thousand sibling objects.
	space, pivots := q.space, q.pivots
	dirtySpace, dirtyPivots := space == nil, pivots == nil
	if dirtySpace {
		space = make(map[string][4]float64, len(q.items))
	}
	if dirtyPivots {
		pivots = make(map[string][2]float32)
	}
	for i := range q.items {
		it, w := &q.items[i], &q.world[i]
		zoom := 1.
		if !it.fixed {
			zoom = q.distance / math.Max(100, q.distance-w.depth)
		}
		delta := [4]float64{1 / zoom, 0, 0, 1 / zoom}
		if it.parent >= 0 {
			m := q.world[it.parent].poseMatrix
			det := (m.a*m.d - m.b*m.c) * zoom
			if math.Abs(det) < 1e-7 {
				delta = [4]float64{}
			} else {
				delta = [4]float64{m.d/det + 0, -m.b/det + 0, -m.c/det + 0, m.a/det + 0}
			}
		}
		id := it.base.ID
		if dirtySpace || space[id] != delta {
			if !dirtySpace {
				space = maps.Clone(space)
				dirtySpace = true
			}
			space[id] = delta
		}
		if it.base.Type != "group" {
			continue
		}
		x, y := 0., 0.
		if it.anchorX {
			x = it.pivotX
		}
		if it.anchorY {
			y = it.pivotY
		}
		u, v := q.width/2, q.height/2
		pivot := [2]float32{float32(u + zoom*(w.a*x+w.c*y+(w.x-u))), float32(v + zoom*(w.b*x+w.d*y+(w.y-v)))}
		if dirtyPivots || pivots[id] != pivot {
			if !dirtyPivots {
				pivots = maps.Clone(pivots)
				dirtyPivots = true
			}
			pivots[id] = pivot
		}
	}
	q.space, q.pivots = space, pivots
	d.DragSpace, d.GroupPivots = space, pivots
}
