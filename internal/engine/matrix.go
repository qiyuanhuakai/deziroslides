package engine

import "math"

const degrees = 180 / math.Pi

// Matrix stores three rows of a 4x4 affine transform. The implicit final
// row is [0,0,0,1]. Composition acts on column vectors (CSS order).
type Matrix [3][4]float64
type Vec3 [3]float64

func Identity() Matrix { return Matrix{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}} }
func (m Matrix) Transform(x, y, z float64) Vec3 {
	var p Vec3
	for i, row := range m {
		p[i] = row[0]*x + row[1]*y + row[2]*z + row[3]
	}
	return p
}
func (m Matrix) translate(x, y, z float64) Matrix {
	for i, row := range m {
		m[i][3] += row[0]*x + row[1]*y + row[2]*z
	}
	return m
}
func (m Matrix) scale(k float64) Matrix {
	for i := range 3 {
		for j := range 3 {
			m[i][j] *= k
		}
	}
	return m
}
func (m Matrix) mul(b Matrix) Matrix {
	var c Matrix
	for i, x := range m {
		for j := range 4 {
			c[i][j] = x[0]*b[0][j] + x[1]*b[1][j] + x[2]*b[2][j]
		}
		c[i][3] += x[3]
	}
	return c
}
func (m Matrix) rotate(x, y, z float64) Matrix {
	if x == 0 && y == 0 && z == 0 {
		return m
	}
	sx, cx := math.Sincos(x * (math.Pi / 180))
	sy, cy := math.Sincos(y * (math.Pi / 180))
	sz, cz := math.Sincos(z * (math.Pi / 180))
	return m.mul(Matrix{{cz * cy, cz*sy*sx - sz*cx, cz*sy*cx + sz*sx, 0},
		{sz * cy, sz*sy*sx + cz*cx, sz*sy*cx - cz*sx, 0}, {-sy, cy * sx, cy * cx, 0}})
}
func (m Matrix) scale2() float64 { return square(m[0][0]) + square(m[1][0]) + square(m[2][0]) }
func (m Matrix) local(p Vec3) Vec3 {
	var v Vec3
	d := max(1e-12, m.scale2())
	for i := range p {
		p[i] -= m[i][3]
	}
	for i := range v {
		v[i] = (m[0][i]*p[0] + m[1][i]*p[1] + m[2][i]*p[2]) / d
	}
	return v
}
func rotation(c Object) Matrix {
	return Identity().rotate(0, 0, -num(c["roll"], 0)).rotate(num(c["tiltX"], 0), 0, 0).rotate(0, num(c["tiltY"], 0), 0)
}
func objectMatrix(m Matrix, o Object, scale, depth float64, flat bool) Matrix {
	x, y := num(o["pivotX"], num(o["w"], 0)/2), num(o["pivotY"], num(o["h"], 0)/2)
	z, rx, ry := num(o["z"], 0)+depth, num(o["rotateX"], 0), num(o["rotateY"], 0)
	if flat {
		z, rx, ry = 0, 0, 0
	}
	return m.translate(num(o["x"], 0)+x, num(o["y"], 0)+y, z).rotate(rx, ry, num(o["rotateZ"], 0)).scale(scale*num(o["scale"], 1)).translate(-x, -y, 0)
}
func world(s State, id string) Matrix {
	var chain []Object
	for id != "" && len(chain) <= len(s.Order) {
		o := s.Elements[id]
		if o == nil {
			break
		}
		chain = append(chain, o)
		id = str(o["parentId"])
	}
	m := Identity()
	for i := len(chain) - 1; i >= 0; i-- {
		m = objectMatrix(m, chain[i], 1, 0, false)
	}
	return m
}
