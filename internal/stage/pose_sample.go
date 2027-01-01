package stage

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// All arithmetic up to the display list uses the same precision as Deck.
// In particular, seeking doesn't integrate a velocity from the last frame.
type poseMatrix struct {
	a, b, c, d, x, y, depth, scaleZ, alpha float64
}
type poseSample struct {
	restyle, reshape          bool
	local                     poseValues
	propagate                 bool
	projection                poseProjection
	styleReady, geometryReady bool
	style, appearance         store.O
	geometry                  *ShapeGeometry
	paint                     posePaint
	colors                    *poseColors
	colorTime                 float64
	poseMatrix
	text   string
	w, h   float64
	node   *Node
	steady bool
}

func poseEase(e string, r float64) float64 {
	switch e {
	case "linear":
		return r
	case "inQuad":
		return r * r
	case "outBack":
		const k = 1.70158
		t := 1 - r
		return 1 - ((k+1)*t*t*t - k*t*t)
	case "outQuad":
		return 1 - (1-r)*(1-r)
	case "inCubic":
		return math.Pow(r, 3)
	case "outCubic":
		return 1 - math.Pow(1-r, 3)
	}
	n := 2.0
	if e == "inOutCubic" {
		n = 3
	}
	if r < .5 {
		return math.Pow(r*2, n) / 2
	}
	return 1 - math.Pow(2-2*r, n)/2
}
func blendPose(from, to, r float64) float64 {
	if r == 1 {
		return to
	}
	return from + (to-from)*r
}
func (edit *poseEdit) apply(v *poseValues, r float64) {
	if edit.keys&poseW != 0 {
		v.w = blendPose(v.w, edit.to.w, r)
	}
	if edit.keys&poseH != 0 {
		v.h = blendPose(v.h, edit.to.h, r)
	}
	if edit.keys&poseX != 0 {
		v.x = blendPose(v.x, edit.to.x, r)
	}
	if edit.keys&poseY != 0 {
		v.y = blendPose(v.y, edit.to.y, r)
	}
	if edit.keys&poseZ != 0 {
		v.z = blendPose(v.z, edit.to.z, r)
	}
	if edit.keys&poseAlpha != 0 {
		v.alpha = blendPose(v.alpha, edit.to.alpha, r)
	}
	if edit.keys&poseScale != 0 {
		v.scale = blendPose(v.scale, edit.to.scale, r)
	}
	if edit.keys&poseAngle != 0 {
		v.angle = blendPose(v.angle, edit.to.angle, r)
	}
}

func (it *poseItem) at(ms float64, canvas *canvasPose, slot int) (poseValues, string, *poseColors, float64, posePaint) {
	var colors *poseColors
	var colorTime float64
	v, text := it.local, it.base.Text
	for i := range it.edits {
		edit := &it.edits[i]
		if ms < edit.start {
			break
		}
		r := 1.0
		if ms < edit.end {
			r = poseEase(edit.ease, (ms-edit.start)/(edit.end-edit.start))
		} else if edit.keys&poseText != 0 {
			text = edit.text
		}
		edit.apply(&v, r)
		if edit.colors != nil {
			colors, colorTime = edit.colors, r
		}
	}
	for i := range it.paths {
		it.paths[i].apply(&v, ms)
	}
	ink := it.channelsAt(ms, &v)
	// Authoring patches follow the evaluated state, before the visual pulse.
	if canvas != nil {
		if edit, ok := canvas.changes[slot]; ok {
			edit.apply(&v, 1)
		}
	}
	if len(it.pulses) > 0 {
		scale := 1.0
		for i := range it.pulses {
			cue := &it.pulses[i]
			t, phase := cue.time(ms)
			if phase < 0 || phase > 0 && !cue.hold {
				continue
			}
			r, raw := cue.progress(t, phase)
			if !cue.hold {
				r = math.Sin(raw * math.Pi)
			}
			scale *= 1 + store.Num(cue.spec["intensity"], .075)*r
		}
		v.scale *= scale
	}
	return v, text, colors, colorTime, ink
}

func (c *poseCue) time(ms float64) (float64, int) {
	if c.offset > 0 || c.offset == 0 && ms < c.start {
		return 0, -1
	}
	if c.offset < 0 || ms >= c.start+c.duration {
		return c.duration, 1
	}
	return ms - c.start, 0
}
func (c *poseCue) progress(t float64, phase int) (r, raw float64) {
	if phase > 0 {
		return 1, 1
	}
	raw = t / math.Max(1, c.duration)
	r = raw
	switch c.ease {
	case "smooth":
		r = raw * raw * (3 - 2*raw)
	case "classic":
		if raw < .5 {
			r = 2 * raw * raw
		} else {
			r = 1 - 2*(1-raw)*(1-raw)
		}
	case "in":
		r = raw * raw * raw
	case "out":
		r = 1 - math.Pow(1-raw, 3)
	}
	return min(1, max(0, r)), raw
}

func (c *poseCue) apply(v *poseValues, ms float64) {
	t, phase := c.time(ms)
	if phase < 0 {
		return
	}
	r, _ := c.progress(t, phase)
	p := c.path
	ti, xi := 0, 1
	if p.Fields() == "htwxy" {
		ti, xi = 1, 3
	}
	lo, hi := 1, p.Len()-1
	for lo < hi {
		mid := (lo + hi) / 2
		if p.At(mid, ti) < r {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	start := p.At(lo-1, ti)
	f := min(1, max(0, (r-start)/max(1e-7, p.At(lo, ti)-start)))
	mix := func(j int) float64 {
		a := p.At(lo-1, j)
		return a + (p.At(lo, j)-a)*f
	}
	x, y := mix(xi), mix(xi+1)
	if p.Fields() == "htwxy" {
		v.w, v.h = max(.001, mix(2)), max(.001, mix(0))
	}
	if c.relative {
		x += v.x
		y += v.y
	}
	v.x, v.y = x, y
	if p.Fields() == "txyz" {
		z := mix(3)
		if c.relative {
			z += v.z
		}
		v.z = z
	}
}
func (c *poseCue) action(t float64, phase int) []store.O {
	a := maps.Clone(c.spec)
	c.fillAction(a, t, phase)
	return []store.O{a}
}
func (c *poseCue) fillAction(a store.O, t float64, phase int) {
	a["r"], a["raw"] = c.progress(t, phase)
	a["t"], a["duration"] = t, c.duration
	a["future"], a["past"], a["active"] = phase < 0, phase > 0, phase == 0
}
func (c *poseCue) motion(ms float64, b *PlaybackBuffer, i int) ([]store.O, bool) {
	if c == nil {
		return nil, false
	}
	t, phase := c.time(ms)
	if phase < 0 {
		return c.future, false
	}
	if phase > 0 {
		return c.past, false
	}
	if b == nil {
		return c.action(t, 0), true
	}
	if b.actions[i] == nil {
		b.actions[i] = maps.Clone(c.spec)
	}
	c.fillAction(b.actions[i], t, 0)
	return b.actions[i : i+1 : i+1], true
}

func sameActions(a, b []store.O) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (it *poseItem) transform(m poseMatrix, v poseValues) poseMatrix {
	px, py := it.pivotX, it.pivotY
	if !it.anchorX {
		px = v.w / 2
	}
	if !it.anchorY {
		py = v.h / 2
	}
	x, y := v.x+px, v.y+py
	m.x += m.a*x + m.c*y
	m.y += m.b*x + m.d*y
	m.depth += m.scaleZ * v.z
	if v.angle != 0 {
		angle := (math.Pi / 180) * v.angle
		co, si := math.Cos(angle), math.Sin(angle)
		m.a, m.b, m.c, m.d = m.a*co+m.c*si, m.b*co+m.d*si, m.a*-si+m.c*co, m.b*-si+m.d*co
	}
	m.a *= v.scale
	m.b *= v.scale
	m.c *= v.scale
	m.d *= v.scale
	m.scaleZ *= v.scale
	m.x += m.a*-px + m.c*-py
	m.y += m.b*-px + m.d*-py
	m.alpha *= v.alpha
	return m
}

// Follow project.ts even for nearly affine quads. Rounding the corners to
// float32 before constructing the homography can change a thin outline.
func (q *poseProgram) project(n *Node, it *poseItem, m poseMatrix, w, h float64) {
	u, v := q.width/2, q.height/2
	scale := 1.0
	if !it.fixed {
		scale = 1 / max(100/q.distance, 1-m.depth/q.distance)
	}
	tx, ty := m.x-u, m.y-v
	x, y := [4]float64{}, [4]float64{}
	for j, p := range [4][2]float64{{0, 0}, {w, 0}, {w, h}, {0, h}} {
		x[j] = u + scale*(m.a*p[0]+m.c*p[1]+tx)
		y[j] = v + scale*(m.b*p[0]+m.d*p[1]+ty)
	}

	projectCorners(n, x, y, w, h)
}

func projectCorners(n *Node, x, y [4]float64, w, h float64) {
	n.Width, n.Height = float32(w), float32(h)
	for j := range 4 {
		n.Quad[j] = [2]float32{float32(x[j]), float32(y[j])}
	}
	left, top := min(x[0], x[1], x[2], x[3]), min(y[0], y[1], y[2], y[3])
	n.Box = [4]float32{float32(left), float32(top), float32(max(x[0], x[1], x[2], x[3]) - left), float32(max(y[0], y[1], y[2], y[3]) - top)}
	n.Back = (x[1]-x[0])*(y[3]-y[0]) < (y[1]-y[0])*(x[3]-x[0])
	dx1, dx2, dx3 := x[1]-x[2], x[3]-x[2], x[0]-x[1]+x[2]-x[3]
	dy1, dy2, dy3 := y[1]-y[2], y[3]-y[2], y[0]-y[1]+y[2]-y[3]
	det := dx1*dy2 - dx2*dy1
	gx, gy := 0.0, 0.0
	if math.Abs(det) >= 1e-9 {
		gx = (dx3*dy2 - dx2*dy3) / det
		gy = (dx1*dy3 - dx3*dy1) / det
	}
	n.Transform = [8]float32{float32((x[1]*(1+gx) - x[0]) / w), float32((y[1]*(1+gx) - y[0]) / w), float32((x[3]*(1+gy) - x[0]) / h), float32((y[3]*(1+gy) - y[0]) / h), float32(x[0]), float32(y[0]), float32(gx/w + 0.0), float32(gy/h + 0.0)}
}

func (e *Evaluator) samplePoses(q *poseProgram, index int, ms float64, sequence uint64, last *Delta, canvas *canvasPose, b *PlaybackBuffer) *Delta {
	started := time.Now()
	d := &Delta{Frame: q.template, Sequence: sequence}
	ms = min(ms, q.duration)
	d.Time = q.elapsed + ms
	if index != q.template.Step {
		d.Step = index
		d.Events = q.entryEvents
		d.Time = 0
		ms = -1
	}
	d.Highlights = []store.O{}
	if last != nil && last.Scene == d.Scene && last.Step == d.Step {
		d.Base = last.Sequence
	}
	if b != nil {
		d.Nodes = b.list[:0]
	} else {
		d.Nodes = make([]*Node, 0, len(q.items))
	}
	var camera viewMatrix
	var viewChanged bool
	if len(q.camera) > 0 {
		view, changed := q.viewAt(ms, d)
		camera, viewChanged = view.matrix(), changed
	}
	stats := q.updateComponents(ms, canvas, viewChanged)
	if canvas != nil {
		q.addHandles(d, canvas)
	}
	sorted := true
	for i := range q.items {
		it, w := &q.items[i], &q.world[i]
		if it.base.Type == "group" || w.alpha <= 0 {
			continue
		}
		pos := len(d.Nodes)
		depth := w.depth
		useCamera := len(q.camera) > 0 && !it.fixed
		if useCamera {
			px, py := it.pivotX, it.pivotY
			if !it.anchorX {
				px = w.w / 2
			}
			if !it.anchorY {
				py = w.h / 2
			}
			depth = camera.axis(2, w.poseMatrix).at(px, py)
		}
		z := poseOrder(depth, pos, it.fixed)
		// A waiting or completed cue has an immutable action slice. Keep
		// the node while its geometry, order and action are all unchanged.
		motion, active := it.effect.motion(ms, b, i)
		node := w.node
		if node == nil || node.Z != z || !sameActions(node.Motion, motion) {
			// A cached node can outlive any one slot. Only cache stable
			// poses, and never let a borrowed action escape into q.world.
			var content *frameContent
			if b != nil && (!w.steady || active) {
				content = &b.content[i]
				node = &b.nodes[i]
				w.node = nil
			} else {
				node = new(Node)
				w.node = node
			}
			*node = it.base
			if !w.applyPaint(node, it, content, &stats) {
				w.node = nil
				return nil
			}
			node.Text, node.Alpha, node.Z = w.text, float32(w.alpha), z
			node.Motion = motion
			v := &w.projection
			if v.ready {
				node.Width, node.Height = float32(w.w), float32(w.h)
				node.Transform, node.Quad, node.Box = v.transform, v.quad, v.box
			} else {
				stats.Projected++
				if useCamera {
					q.projectView(node, it, w.poseMatrix, w.w, w.h, &camera)
				} else {
					q.project(node, it, w.poseMatrix, w.w, w.h)
				}
				if node.Back {
					w.node = nil
					return nil
				}
				v.transform, v.quad, v.box, v.ready = node.Transform, node.Quad, node.Box, true
			}
		}
		if pos > 0 && d.Nodes[pos-1].Z > z {
			sorted = false
		}
		d.Nodes = append(d.Nodes, node)
	}
	if !sorted {
		slices.SortStableFunc(d.Nodes, func(a, b *Node) int { return cmp.Compare(a.Z, b.Z) })
	}
	out := e.finishPlayback(d, last, b, started)
	e.latest.Components = stats
	return out
}

func poseOrder(depth float64, pos int, fixed bool) int64 {
	if fixed {
		return 2147483100 + int64(pos)
	}
	return int64(min(2100000000, max(0, 1e9+math.Floor(depth*1e4+.5)+float64(pos))))
}

func (e *Evaluator) finishPlayback(d, last *Delta, b *PlaybackBuffer, started time.Time) *Delta {
	sequence := d.Sequence
	stat := SampleStats{Sequence: sequence, Base: d.Base}
	if b != nil {
		d.Order = b.order[:len(d.Nodes)]
	} else {
		d.Order = make([]string, len(d.Nodes))
	}
	for i, n := range d.Nodes {
		d.Order[i] = n.ID
		switch {
		case d.Base == 0 || i >= len(last.Nodes) || last.Nodes[i].ID != n.ID:
			stat.Replacements++
		case last.Nodes[i] == n:
			stat.Reused++
		default:
			stat.Changes++
		}
	}
	d.receipt = &streamReceipt{revision: e.revision, sequence: sequence, scene: d.Scene}
	if b != nil {
		d.receipt.slot = b.slot
		copy(b.receipt, d.Nodes)
		d.receipt.nodes = b.receipt[:len(d.Nodes)]
	} else {
		d.receipt.nodes = slices.Clone(d.Nodes)
	}
	stat.Evaluate = time.Since(started)
	e.latest = stat
	return d
}
