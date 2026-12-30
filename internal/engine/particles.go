package engine

import "math"

// The budget counts both particle heads and trail segments. Sampling is a
// pure function of the cue and its clock, also used for native hit testing.
const ParticleBudget = 80000

type particleCue struct {
	a    Object
	path *Path
	raw  float64
}
type Spark struct {
	X, Y, U, V, Diameter float32
	R, G, B, A           float32
	Trail                bool
}
type Emitter struct {
	count, segments              int
	seed                         uint32
	raw, rate, trail, gain, size float32
	first, last                  [4]byte
	Blur                         float32
}

func NewEmitter(a Object, raw float64, quality int) Emitter {
	quality = max(0, min(quality, 8))
	trail := num(a["trail"], .038)
	first, ok := rgba(str(a["color"]))
	if !ok {
		first = [4]byte{0x5a, 0xcb, 0xef, 0xff}
	}
	last, ok := rgba(str(a["endColor"]))
	if !ok {
		last = first
	}
	rate := num(a["rate"], 1)
	if truth(a["reverse"]) {
		rate = -rate
	}
	b := Emitter{
		count:    min(ParticleBudget, int(math.Ceil(num(a["count"], 42)/float64(int(1)<<max(0, quality-1))))),
		segments: int(math.Ceil(min(10, trail*60) / float64(quality+1))),
		seed:     uint32(num(a["seed"], 1)), rate: float32(rate), trail: float32(math.Copysign(trail, rate)),
		raw: float32(raw), gain: float32(unit(num(a["intensity"], 1) * min(1, raw*18, (1-raw)*18))),
		size: float32(num(a["amount"], 5)), first: first, last: last,
	}
	if quality == 0 && a["effect"] != "trail" {
		b.Blur = float32(clamp(num(a["feather"], 3), 0, 16))
	}
	return b
}
func (e Emitter) HasTrail() bool { return e.segments > 0 }
func (e Emitter) Emit(budget int, pos func(float32) (float32, float32), visit func(Spark)) int {
	if e.gain <= 0 || budget <= 0 {
		return 0
	}
	used := 0
	for i := range min(budget, e.count) {
		p, q := float32(SeedAt(e.seed, i*2)), float32(SeedAt(e.seed, i*2+1))
		t := p + e.raw*e.rate
		t -= float32(math.Floor(float64(t)))
		blend := func(i int) float32 { return (float32(e.first[i])*(1-t) + float32(e.last[i])*t) / 255 }
		size := min(80, max(.5, e.size*(.5+.7*q)))
		x, y := pos(t)
		v := Spark{X: x, Y: y, U: x, V: y, Diameter: size, R: blend(0), G: blend(1), B: blend(2), A: blend(3) * e.gain * (.5 + .5*q)}
		visit(v)
		used++
		opacity := v.A
		v.Diameter, v.Trail = .6*size, true
		for j := 1; j <= e.segments && used < budget; j++ {
			f := t - e.trail*float32(j)/float32(e.segments)
			v.X, v.Y = v.U, v.V
			v.U, v.V = pos(max(0, min(1, f)))
			v.A = opacity * (1 - (float32(j)-.5)/float32(e.segments))
			visit(v)
			used++
			if f <= 0 || f >= 1 {
				break
			}
		}
		if used >= budget {
			break
		}
	}
	return used
}

func Orbit(box [4]float32, t float32) (float32, float32) {
	theta := float64(t) * 2 * math.Pi
	return box[0] + box[2]*(.5+.5*float32(math.Cos(theta))), box[1] + box[3]*(.5+.5*float32(math.Sin(theta)))
}
func EdgePoint(a [7]float32, route [][2]float32, t float32) (float32, float32) {
	if len(route) == 2 {
		pts := [4][2]float32{{a[0], a[1]}, route[0], route[1], {a[4], a[5]}}
		t = max(0, min(1, t)) * 3
		i := min(2, int(t))
		q := t - float32(i)
		x, y := pts[i], pts[i+1]
		return x[0] + q*(y[0]-x[0]), x[1] + q*(y[1]-x[1])
	}
	u := 1 - t
	return u*u*a[0] + 2*t*u*a[2] + t*t*a[4], u*u*a[1] + 2*t*u*a[3] + t*t*a[5]
}

func (s *Surface) HasParticles() bool { return len(s.Sample.particles) > 0 }

// Particles streams paint commands to a bounded host buffer. Hidden
// objects and clipped views do not consume any of the effect budget.
func (s *Surface) Particles(budget int, visit func(Spark)) (count int, blur float32) {
	if !s.HasParticles() {
		return
	}
	budget = min(ParticleBudget, budget)
	for j := range s.Nodes {
		n := &s.Nodes[j]
		if n.Alpha <= 0 {
			continue
		}
		for _, m := range s.Sample.particles[n.ID] {
			if count >= budget {
				return
			}
			box := [4]float32{float32(n.Box[0]), float32(n.Box[1]), float32(n.Box[2]), float32(n.Box[3])}
			var edge [7]float32
			var route [][2]float32
			if w := n.Wire; w != nil {
				for i, x := range w.Path {
					edge[i] = float32(x)
				}
				for _, q := range w.Route {
					route = append(route, [2]float32{float32(q[0]), float32(q[1])})
				}
			}
			emitter := NewEmitter(m.a, m.raw, int(s.Sample.Quality))
			blur = max(blur, emitter.Blur)
			count += emitter.Emit(budget-count, func(t float32) (float32, float32) {
				if m.path != nil {
					return m.path.XY(t)
				}
				if n.Wire != nil {
					return EdgePoint(edge, route, t)
				}
				return Orbit(box, t)
			}, visit)
		}
	}
	return
}
