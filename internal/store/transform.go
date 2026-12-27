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
		end := func(key string) [4]float64 {
			a := Obj(Obj(o["x-anchor"])[key])
			if id := Str(o[key]); id != "" {
				if a == nil {
					return s.Bounds(id, w, h)
				}
				obj := s.Elements[id]
				m := s.World(id)
				x, y := Num(a["u"], .5)*Num(obj["w"], 0), Num(a["v"], .5)*Num(obj["h"], 0)
				return s.projectCorner(m, x, y, w, h)
			}
			return s.projectCorner(identity, Num(a["x"], 0), Num(a["y"], 0), w, h)
		}
		a, b := end("from"), end("to")
		x, y := a[0]+a[2]/2, a[1]+a[3]/2
		u, v := b[0]+b[2]/2, b[1]+b[3]/2
		l, t, r, bottom := min(x, u), min(y, v), max(x, u), max(y, v)
		if a := Obj(o["x-anchor"]); a["router"] == "elbow" {
			bend := Num(a["bend"], 0)
			if a["vertical"] == true {
				q := (y+v)/2 + bend
				t = min(t, q)
				bottom = max(bottom, q)
			} else {
				q := (x+u)/2 + bend
				l = min(l, q)
				r = max(r, q)
			}
		}
		return [4]float64{l, t, r - l, bottom - t}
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

func (s State) projectCorner(m Matrix, x, y, w, h float64) [4]float64 {
	c := s.Camera
	m[3] -= Num(c["x"], w/2)
	m[7] -= Num(c["y"], h/2)
	m = rotation(Num(c["tiltX"], 0), 0, -Num(c["roll"], 0)).mul(rotation(0, Num(c["tiltY"], 0), 0)).mul(m)
	p := Num(c["perspective"], 1200)
	k := Num(c["zoom"], 1) * p / max(100, p-m[8]*x-m[9]*y-m[11])
	return [4]float64{w/2 + k*(m[0]*x+m[1]*y+m[3]), h/2 + k*(m[4]*x+m[5]*y+m[7])}
}

// Unproject inverts a slide camera at z=0. Keep the editor's orthographic
// layout mode in sync with project.ts, including pan and zoom.
func (s State) Unproject(x, y, w, h float64, flat bool) (float64, float64, bool) {
	c := s.Camera
	zoom := Num(c["zoom"], 1)
	if zoom <= 0 {
		return 0, 0, false
	}
	dx, dy := (x-w/2)/zoom, (y-h/2)/zoom
	cx, cy := Num(c["x"], w/2), Num(c["y"], h/2)
	if flat {
		return dx + cx, dy + cy, true
	}
	m := rotation(Num(c["tiltX"], 0), 0, -Num(c["roll"], 0)).mul(rotation(0, Num(c["tiltY"], 0), 0))
	p := Num(c["perspective"], 1200)
	a, b, d, f := m[0]+dx*m[8]/p, m[1]+dx*m[9]/p, m[4]+dy*m[8]/p, m[5]+dy*m[9]/p
	det := a*f - b*d
	if math.Abs(det) < 1e-8 {
		return 0, 0, false
	}
	return cx + (dx*f-dy*b)/det, cy + (dy*a-dx*d)/det, true
}
