package store

import "math"

// Affine row-major 3x4 matrices. Last row is implicitly (0,0,0,1).
type Matrix [12]float64

var identity = Matrix{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}

func (a Matrix) mul(b Matrix) (c Matrix) {
	for i := 0; i < 12; i += 4 {
		for j := 0; j < 4; j++ {
			c[i+j] = a[i]*b[j] + a[i+1]*b[4+j] + a[i+2]*b[8+j]
		}
		c[i+3] += a[i+3]
	}
	return
}

const rad = math.Pi / 180

func rotation(x, y, z float64) Matrix {
	sx, cx := math.Sincos(x * rad)
	sy, cy := math.Sincos(y * rad)
	sz, cz := math.Sincos(z * rad)
	return Matrix{cz * cy, cz*sy*sx - sz*cx, cz*sy*cx + sz*sx, 0, sz * cy, sz*sy*sx + cz*cx, sz*sy*cx - cz*sx, 0, -sy, cy * sx, cy * cx, 0}
}
func pivot(o O) (float64, float64) {
	return Num(o["pivotX"], Num(o["w"], 0)/2), Num(o["pivotY"], Num(o["h"], 0)/2)
}
func local(o O) Matrix {
	m := rotation(Num(o["rotateX"], 0), Num(o["rotateY"], 0), Num(o["rotateZ"], 0))
	scale := Num(o["scale"], 1)
	for i := range m {
		m[i] *= scale
	}
	x, y := pivot(o)
	m[3] = Num(o["x"], 0) + x - m[0]*x - m[1]*y
	m[7] = Num(o["y"], 0) + y - m[4]*x - m[5]*y
	m[11] = Num(o["z"], 0) - m[8]*x - m[9]*y
	return m
}
func (s State) World(id string) Matrix {
	m := identity
	for id != "" {
		o := s.Elements[id]
		m = local(o).mul(m)
		id = Str(o["parentId"])
	}
	return m
}
func (m Matrix) inverse() Matrix {
	f := m[0]*m[0] + m[1]*m[1] + m[2]*m[2]
	n := Matrix{m[0] / f, m[4] / f, m[8] / f, 0, m[1] / f, m[5] / f, m[9] / f, 0, m[2] / f, m[6] / f, m[10] / f, 0}
	for i := 0; i < 12; i += 4 {
		n[i+3] = -n[i]*m[3] - n[i+1]*m[7] - n[i+2]*m[11]
	}
	return n
}
func round(x float64) float64 {
	v := math.Round(x*1e9) / 1e9
	if v == 0 {
		return 0
	}
	return v
}
func (s State) reparent(id string, parent any) (O, bool) {
	old := s.World(id)
	base := s.World(Str(parent))
	m := base.inverse().mul(old)
	scale := math.Sqrt(m[0]*m[0] + m[4]*m[4] + m[8]*m[8])
	y := math.Atan2(-m[8], math.Hypot(m[0], m[4])) / rad
	x, z := math.Atan2(m[9], m[10])/rad, math.Atan2(m[4], m[0])/rad
	if math.Hypot(m[0], m[4]) < 1e-12*scale {
		x = 0
		z = math.Atan2(-m[1], m[5]) / rad
	}
	angle := func(v float64) float64 {
		if round(v) == -180 {
			return 180
		}
		return round(v)
	}
	a, b := pivot(s.Elements[id])
	p := O{"parentId": parent, "x": round(m[3] - a + m[0]*a + m[1]*b), "y": round(m[7] - b + m[4]*a + m[5]*b), "z": round(m[11] + m[8]*a + m[9]*b), "scale": round(scale), "rotateX": angle(x), "rotateY": round(y), "rotateZ": angle(z)}
	got := base.mul(local(With(s.Elements[id], p)))
	for i, v := range got {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(old[i]-v) > 1e-4 {
			return nil, false
		}
	}
	return p, round(scale) > 0
}
func (s State) Shown(id string) bool {
	for id != "" {
		o := s.Elements[id]
		if o == nil || o["visible"] == false || Num(o["opacity"], 1) == 0 {
			return false
		}
		if o["type"] == "edge" {
			return s.Shown(Str(o["from"])) && s.Shown(Str(o["to"]))
		}
		id = Str(o["parentId"])
	}
	return true
}
func (s State) Bounds(id string, w, h float64) [4]float64 {
	o := s.Elements[id]
	c := s.Camera
	if o["type"] == "edge" {
		a, b := s.Bounds(Str(o["from"]), w, h), s.Bounds(Str(o["to"]), w, h)
		x, y := a[0]+a[2]/2, a[1]+a[3]/2
		u, v := b[0]+b[2]/2, b[1]+b[3]/2
		return [4]float64{min(x, u), min(y, v), math.Abs(x - u), math.Abs(y - v)}
	}
	world := s.World(id)
	world[3] -= Num(c["x"], w/2)
	world[7] -= Num(c["y"], h/2)
	m := rotation(Num(c["tiltX"], 0), 0, -Num(c["roll"], 0)).mul(rotation(0, Num(c["tiltY"], 0), 0)).mul(world)
	p := Num(c["perspective"], 1200)
	l, t, r, b := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, x := range []float64{0, Num(o["w"], 0)} {
		for _, y := range []float64{0, Num(o["h"], 0)} {
			f := Num(c["zoom"], 1) * p / max(100, p-m[8]*x-m[9]*y-m[11])
			xx := w/2 + f*(m[0]*x+m[1]*y+m[3])
			yy := h/2 + f*(m[4]*x+m[5]*y+m[7])
			l = min(l, xx)
			t = min(t, yy)
			r = max(r, xx)
			b = max(b, yy)
		}
	}
	return [4]float64{l, t, r - l, b - t}
}
