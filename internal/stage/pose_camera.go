package stage

import (
	"math"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Only explicit, untargeted moves are independent of other scene objects.
// Fitting a selection, tracking, camera paths and look-at cues stay in Deck.
var cameraFields = [...]string{"x", "y", "zoom", "tiltX", "tiltY", "roll", "perspective"}

type viewPose [len(cameraFields)]float64
type viewCue struct {
	clock poseCue
	dest  viewPose
	set   uint8
}

func (q *poseProgram) addCamera(m store.MotionTrack, offset int) bool {
	a := m.Spec
	if len(store.List(a["targets"])) != 0 || a["rect"] != nil || a["lookPath"] != nil || a["path"] != nil || m.End < m.Start {
		return false
	}
	c := viewCue{clock: poseCue{offset: offset, start: float64(m.Start), duration: float64(m.End - m.Start), ease: store.Str(a["ease"])}}
	switch c.clock.ease {
	case "", "linear", "in", "out", "smooth", "classic":
	default:
		return false
	}
	props := store.Obj(a["camera"])
	for i, k := range cameraFields {
		if q.template.CameraState[k] == nil {
			return false
		}
		if props[k] == nil {
			continue
		}
		v := store.Num(props[k], math.NaN())
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return false
		}
		c.dest[i] = v
		c.set |= 1 << i
	}
	if offset <= 0 {
		q.camera = append(q.camera, c)
	}
	return true
}

func (q *poseProgram) viewAt(ms float64, d *Delta) (viewPose, bool) {
	var v viewPose
	for i, k := range cameraFields {
		v[i] = store.Num(q.template.CameraState[k], 0)
	}
	for i := range q.camera {
		c := &q.camera[i]
		at, phase := c.clock.time(ms)
		if phase < 0 {
			continue
		}
		t, _ := c.clock.progress(at, phase)
		for j := range v {
			if c.set&(1<<j) != 0 {
				v[j] += (c.dest[j] - v[j]) * t
			}
		}
		v[2] = max(.001, min(128, v[2]))
		v[6] = max(100, v[6])
	}
	d.Camera = math.Abs(v[2]-1) > .001 || math.Abs(v[0]-q.width/2) > .1 || math.Abs(v[1]-q.height/2) > .1 || v[3] != 0 || v[4] != 0 || v[5] != 0
	d.CameraState = make(store.O, len(v))
	for i, k := range cameraFields {
		d.CameraState[k] = v[i]
	}
	if q.view == v {
		return v, false
	}
	q.view = v
	return v, true
}

// The matrix order matches project.ts. Coordinates stay in double
// precision through the near-plane clamp, including for billboards.
type viewMatrix struct {
	rows           [3][4]float64
	zoom, distance float64
}

func (v viewPose) matrix() viewMatrix {
	const rad = math.Pi / 180
	sx, cx := math.Sin(v[3]*rad), math.Cos(v[3]*rad)
	sy, cy := math.Sin(v[4]*rad), math.Cos(v[4]*rad)
	sz, cz := math.Sin(-v[5]*rad), math.Cos(-v[5]*rad)
	m := viewMatrix{zoom: v[2], distance: v[6]}
	// Rz(-roll) Rx(tiltX), followed by Ry(tiltY) and the camera translation.
	for i, axis := range [3][3]float64{{cz, -sz * cx, sz * sx}, {sz, cz * cx, -cz * sx}, {0, sx, cx}} {
		a, b, c := axis[0]*cy-axis[2]*sy, axis[1], axis[0]*sy+axis[2]*cy
		m.rows[i] = [4]float64{a, b, c, -a*v[0] - b*v[1]}
	}
	return m
}

type projectedAxis struct{ a, b, origin float64 }

func (v *viewMatrix) axis(i int, m poseMatrix) projectedAxis {
	r := v.rows[i]
	return projectedAxis{r[0]*m.a + r[1]*m.b, r[0]*m.c + r[1]*m.d, r[0]*m.x + r[1]*m.y + r[2]*m.depth + r[3]}
}
func (a projectedAxis) at(x, y float64) float64 { return a.a*x + a.b*y + a.origin }

func (q *poseProgram) projectView(n *Node, it *poseItem, m poseMatrix, w, h float64, c *viewMatrix) {
	u, v := q.width/2, q.height/2
	a, b, z := c.axis(0, m), c.axis(1, m), c.axis(2, m)
	scale := func(x, y float64) float64 { return c.zoom / max(100/c.distance, 1-z.at(x, y)/c.distance) }
	var x, y [4]float64
	if it.billboard {
		rw, rh := w/2, h/2
		t := scale(rw, rh)
		cx, cy := u+t*a.at(rw, rh), v+t*b.at(rw, rh)
		ratio := c.zoom * math.Hypot(m.a, m.b) / max(100/c.distance, 1-z.at(rw, rh)/c.distance)
		x = [4]float64{cx - rw*ratio, cx + rw*ratio, cx + rw*ratio, cx - rw*ratio}
		y = [4]float64{cy - rh*ratio, cy - rh*ratio, cy + rh*ratio, cy + rh*ratio}
	} else {
		for i, p := range [4][2]float64{{0, 0}, {w, 0}, {w, h}, {0, h}} {
			t := scale(p[0], p[1])
			x[i] = u + t*a.at(p[0], p[1])
			y[i] = v + t*b.at(p[0], p[1])
		}
	}
	projectCorners(n, x, y, w, h)
}
