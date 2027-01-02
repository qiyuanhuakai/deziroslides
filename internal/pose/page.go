package pose

import (
	"cmp"
	"maps"
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// BindTransition adapts a core midpoint to the same slots as ordinary
// animation. The transition planner is shared with the native adapter,
// including object matching, depth, background color and page zoom.
func BindTransition(deck *engine.Deck, index int) *Program {
	p := deck.Plan
	total := TransitionDuration(p, index)
	if total == 0 {
		return nil
	}
	// Leave sparse pages in the ordinary DOM. A presenter or atlas sampling
	// a distant page must not turn into a second full-deck cache.
	if !((index > 1 && PrepareStep(&p.Steps[index-2])) || (index < len(p.Steps) && PrepareStep(&p.Steps[index])) || len(p.Steps[index-1].Transition.Base.Order) >= MinTracks) {
		return nil
	}
	f, err := deck.Render(index, total/2, nil)
	if err != nil || f == nil || len(f.Events) != 0 || len(f.Composites) > 0 || len(f.Misses) > 0 {
		return nil
	}
	plan := CompileTransition(p, index, f)
	if plan == nil {
		return nil
	}
	q := &Program{transition: plan, duration: total, items: make([]poseItem, len(plan.Rows)), template: Frame{Scene: f.Scene, Step: index, Width: float32(f.Width), Height: float32(f.Height), CameraState: f.CameraState, Camera: f.Camera}}
	for i, j := range plan.Order {
		n := &f.Nodes[j]
		if pair := plan.Rows[i].Pair; pair != nil && n.Kind == "shape" && len(pair.Numbers) != 0 {
			// Border width and radius are immutable in a retained vector brush.
			return nil
		}
		if n.Projected == nil || n.Plot != nil || n.Chart != "" || n.Kind != "text" && n.Kind != "shape" && n.Kind != "equation" && n.Kind != "image" || plan.Rows[i].Pair != nil && plan.Rows[i].Pair.Match {
			return nil
		}
		m := n.Projected
		// Reject true perspective at the midpoint. The adapter rechecks each sample. Roundoff from the
		// homography of coplanar objects is below this subpixel bound.
		if math.Abs(m.Transform[6]*n.Width)+math.Abs(m.Transform[7]*n.Height) > 1e-10 {
			return nil
		}
		item := &q.items[i]
		v := &item.base
		*v = Node{Input: n.Object, Slot: i, ID: n.ID, Source: n.Source, Type: store.Str(n.Object["type"]), Kind: n.Kind, Shape: store.Str(n.Object["shape"]), Text: n.Text, Parents: n.Parents, Style: n.Style, Appearance: store.Obj(n.Object["x-appearance"]), Alt: store.Str(n.Object["x-alt"]), Geometry: m.Outline, Z: n.Z, Width: float32(n.Width), Height: float32(n.Height)}
		v.StableFace = plan.Rows[i].Pair == nil
		for k, x := range m.Transform {
			v.Transform[k] = float32(x)
		}
		for k, x := range m.Quad() {
			v.Box[k] = float32(n.Box[k])
			v.Quad[k] = [2]float32{float32(x[0]), float32(x[1])}
		}
		for _, a := range n.Motion {
			spec := store.Obj(a["a"])
			switch spec["kind"] {
			case "path", "shapePath", "keyframes", "pulse", "camera.move":
			case "trace":
				if item.effect != nil {
					return nil
				}
				item.effect = &poseCue{spec: spec}
				ink := maps.Clone(spec)
				ink["r"] = a["r"]
				v.Motion = []store.O{ink}
			default:
				return nil
			}
		}
	}
	return q
}
func (q *Program) sampleTransition(ms float64, b *Buffer) *Frame {
	t := q.transition
	r := Ease("inOutQuad", ms/t.Duration)
	out := q.template
	out.Background = t.Background.At(r)
	if b != nil {
		out.Nodes = b.list[:0]
	} else {
		out.Nodes = make([]*Node, 0, len(t.Rows))
	}
	ordered := true
	var last int64
	for i, row := range t.Rows {
		var n *Node
		if b != nil {
			n = &b.nodes[i]
		} else {
			n = new(Node)
		}
		*n = q.items[i].base
		n.Borrowed = b != nil
		if !row.Apply(n, t.Motion, r, ms) {
			return nil
		}
		if n.Alpha <= 0 {
			continue
		}
		if len(out.Nodes) > 0 && n.Z < last {
			ordered = false
		}
		last = n.Z
		out.Nodes = append(out.Nodes, n)
	}
	if !ordered {
		slices.SortStableFunc(out.Nodes, func(a, b *Node) int { return cmp.Compare(a.Z, b.Z) })
	}
	return &out
}
