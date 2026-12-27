package stage

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type ShapeGrip struct {
	Key string  `json:"key"`
	X   float32 `json:"x"`
	Y   float32 `json:"y"`
}
type ShapeGeometry struct {
	Ops    [][]float32  `json:"ops"`
	Insets [4]float32   `json:"insets"`
	Ports  [][2]float32 `json:"ports"`
	Grips  []ShapeGrip  `json:"grips,omitempty"`
	Open   bool         `json:"open,omitempty"`
}

func (g *ShapeGeometry) Path() *ui.Path {
	path := new(ui.Path)
	for _, v := range g.Ops {
		switch v[0] {
		case 0:
			path.MoveTo(v[1], v[2])
		case 1:
			path.LineTo(v[1], v[2])
		case 2:
			path.QuadTo(v[1], v[2], v[3], v[4])
		case 3:
			path.CubeTo(v[1], v[2], v[3], v[4], v[5], v[6])
		case 4:
			path.Close()
		}
	}
	return path
}
func (n *Node) Ports() [][2]float32 {
	if n.Geometry != nil && len(n.Geometry.Ports) > 0 {
		return n.Geometry.Ports
	}
	return [][2]float32{{.5, 0}, {1, .5}, {.5, 1}, {0, .5}}
}
func (e *Evaluator) Shapes(request ...store.O) ([]*ShapeGeometry, error) {
	res, err := e.Sample(0, 0, store.O{"shapes": request})
	if err != nil {
		return nil, err
	}
	return res.Shapes, nil
}
func (n *Node) Hollow() bool {
	if n.Kind != "shape" || n.Text != "" || n.Appearance["gradient"] != nil {
		return false
	}
	st := n.Style
	fill := st["bg"]
	if fill == nil {
		fill = st["fill"]
	}
	return colorOf(fill, "#e6edff", 1).A == 0
}

func (n *Node) hitOutline(x, y, pad float32, solid bool) bool {
	m := n.Transform
	k := min(math.Hypot(float64(m[0]), float64(m[1])), math.Hypot(float64(m[2]), float64(m[3])))
	pad = pad/float32(max(.01, k)) + value(n.Style, "borderWidth", 2)/2
	g := n.Geometry
	if g == nil {
		if n.Shape == "diamond" {
			return math.Abs(float64(math.Abs(float64(x/n.Width-.5))+math.Abs(float64(y/n.Height-.5))-.5))*float64(min(n.Width, n.Height)) <= float64(pad)
		}
		if n.Shape == "ellipse" || n.Shape == "circle" {
			return math.Abs(math.Hypot(float64(x/n.Width-.5), float64(y/n.Height-.5))-.5)*float64(min(n.Width, n.Height)) <= float64(pad)
		}
		return min(x, y, n.Width-x, n.Height-y) <= pad
	}
	// Accumulate the winding number and distance together without allocating
	// a flattened copy for every move over the canvas.
	var a, b, ox, oy float32
	winding := 0
	segment := func(u, v float32) bool {
		dx, dy := u-a, v-b
		t := max(0, min(1, ((x-a)*dx+(y-b)*dy)/max(1e-6, dx*dx+dy*dy)))
		q, r := x-a-t*dx, y-b-t*dy
		if q*q+r*r <= pad*pad {
			return true
		}
		if (b <= y) != (v <= y) && a+(y-b)*dx/dy > x {
			if b <= y {
				winding++
			} else {
				winding--
			}
		}
		a, b = u, v
		return false
	}
	for _, v := range g.Ops {
		switch v[0] {
		case 0:
			a, b, ox, oy = v[1], v[2], v[1], v[2]
		case 1:
			if segment(v[1], v[2]) {
				return true
			}
		case 2, 3:
			x0, y0 := a, b
			for i := 1; i <= 32; i++ {
				t := float32(i) / 32
				u := 1 - t
				if v[0] == 2 {
					if segment(u*u*x0+2*t*u*v[1]+t*t*v[3], u*u*y0+2*t*u*v[2]+t*t*v[4]) {
						return true
					}
				} else if segment(u*u*u*x0+3*t*u*u*v[1]+3*t*t*u*v[3]+t*t*t*v[5], u*u*u*y0+3*t*u*u*v[2]+3*t*t*u*v[4]+t*t*t*v[6]) {
					return true
				}
			}
		case 4:
			if segment(ox, oy) {
				return true
			}
		}
	}
	return solid && !g.Open && winding != 0
}
func (n *Node) EdgeLabel() (float32, float32) {
	if len(n.Route) == 2 {
		return n.Path[2], n.Path[3]
	}
	return n.EdgePoint(.5)
}
