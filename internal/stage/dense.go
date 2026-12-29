package stage

import (
	"encoding/binary"
	"hash/maphash"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Combine disjoint, opaque vector faces without changing the scene tree.
// Clipped faces, labels, blends, translucent points and highlights retain
// their ordered paint path. Adjacent AA fringes may overlap even if their
// mathematical contours don't, so require a gap in device pixels as well.
type vectorBatchKey struct{ scene, first string }
type vectorBatch struct {
	stamp uint64
	path  *ui.Path
}
type BatchStats struct{ Objects, Draws, Reused int }
type vectorRuns struct {
	paths resource.Table[vectorBatchKey, *vectorBatch]
	stats BatchStats
}

func (r *Renderer) BatchStats() BatchStats { return r.runs.stats }

func batchInk(n *Node) (s.Color, bool) {
	if n.Kind != "shape" || n.Alpha != 1 || n.ComparisonOnly || n.Comparison != nil || n.EditText != nil || n.Text != "" || n.SourceText != "" || n.Asset != "" || n.Caption != "" || n.Plot != nil ||
		len(n.Motion) != 0 || n.Spawn != nil || n.Blur != 0 || n.Style["shadow"] != nil || n.Style["border"] != nil || n.Style["clip"] == true || n.Style["borderDash"] != nil ||
		len(n.Appearance) > 0 || n.Back || n.Mask != "" || math.Abs(float64(n.Transform[6]*n.Width))+math.Abs(float64(n.Transform[7]*n.Height)) > 1e-8 || n.Width <= 0 || n.Height <= 0 {
		return s.Color{}, false
	}
	if g := n.Geometry; g != nil {
		if g.Open || len(g.Ops) > 32 || len(g.Ops) < 3 {
			return s.Color{}, false
		}
		for _, op := range g.Ops {
			// Batch only complete built-in commands. Malformed or future
			// contours must not index past the fixed-size geometry key.
			if len(op) == 0 || !(op[0] >= 0 && op[0] <= 4) || op[0] != float32(int(op[0])) || len(op) != [5]int{3, 3, 5, 7, 1}[int(op[0])] {
				return s.Color{}, false
			}
			for j := 1; j+1 < len(op); j += 2 {
				if op[j] < 0 || op[j] > n.Width+.0001 || op[j+1] < 0 || op[j+1] > n.Height+.0001 {
					return s.Color{}, false
				}
			}
		}
	} else if n.Shape != "ellipse" && n.Shape != "circle" && n.Shape != "diamond" && n.Shape != "hexagon" {
		return s.Color{}, false
	}
	col, _ := shapeFill(n)
	return col, col.A == 255
}
func batchContour(path *ui.Path, n *Node) {
	pt := n.Point
	move := func(x, y float32) { path.MoveTo(pt(x, y)) }
	line := func(x, y float32) { path.LineTo(pt(x, y)) }
	cube := func(x1, y1, x2, y2, x3, y3 float32) {
		a, b := pt(x1, y1)
		c, d := pt(x2, y2)
		e, f := pt(x3, y3)
		path.CubeTo(a, b, c, d, e, f)
	}
	if g := n.Geometry; g != nil {
		for _, v := range g.Ops {
			switch v[0] {
			case 0:
				move(v[1], v[2])
			case 1:
				line(v[1], v[2])
			case 2:
				a, b := pt(v[1], v[2])
				c, d := pt(v[3], v[4])
				path.QuadTo(a, b, c, d)
			case 3:
				cube(v[1], v[2], v[3], v[4], v[5], v[6])
			case 4:
				path.Close()
			}
		}
		return
	}
	w, h := n.Width, n.Height
	x, y := w/2, h/2
	switch n.Shape {
	case "ellipse", "circle":
		a, b := x*.55228475, y*.55228475
		move(x, 0)
		cube(x+a, 0, w, y-b, w, y)
		cube(w, y+b, x+a, h, x, h)
		cube(x-a, h, 0, y+b, 0, y)
		cube(0, y-b, x-a, 0, x, 0)
	case "hexagon":
		move(w/4, 0)
		line(3*w/4, 0)
		line(w, y)
		line(3*w/4, h)
		line(w/4, h)
		line(0, y)
	case "diamond":
		move(x, 0)
		line(w, y)
		line(x, h)
		line(0, y)
	}
	path.Close()
}

func batchIdentity(nodes []*Node) uint64 {
	var hash maphash.Hash
	hash.SetSeed(traceSeed)
	var buf [32]byte
	write := func(ops []float32) {
		for i, f := range ops {
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(f))
		}
		hash.Write(buf[:4*len(ops)])
	}
	for _, n := range nodes {
		hash.WriteString(n.Shape)
		write(n.Transform[:])
		write([]float32{n.Width, n.Height})
		if n.Geometry != nil {
			hash.WriteByte(byte(len(n.Geometry.Ops)))
			for _, op := range n.Geometry.Ops {
				write(op)
			}
		} else {
			hash.WriteByte(0)
		}
	}
	return hash.Sum64()
}

func (r *Renderer) paintVectorRun(p *ui.Painter, f *Frame, i int, alpha float32, marks []store.O, view ui.Matrix) int {
	const threshold = 10
	if alpha != 1 || len(f.Nodes)-i < threshold || len(marks) != 0 || view.G != 0 || view.H != 0 {
		return i
	}
	first := f.Nodes[i]
	col, ok := batchInk(first)
	if !ok {
		return i
	}
	scale := min(float32(math.Hypot(float64(view.A), float64(view.B))), float32(math.Hypot(float64(view.C), float64(view.D)))) * p.Scale()
	if scale <= 0 {
		return i
	}
	gap := 1.25 / scale
	var regions [256][4]float32
	j := i
outer:
	for ; j < min(len(f.Nodes), i+len(regions)); j++ {
		n := f.Nodes[j]
		if j != i {
			if c, valid := batchInk(n); !valid || c != col {
				break
			}
		}
		x, y := n.Point(n.Width/2, n.Height/2)
		m := n.Transform
		w := float32(math.Abs(float64(m[0]*n.Width))+math.Abs(float64(m[2]*n.Height))) / 2
		h := float32(math.Abs(float64(m[1]*n.Width))+math.Abs(float64(m[3]*n.Height))) / 2
		if w > 160 || h > 160 || w*h < .0001 {
			break
		}
		for _, b := range regions[:j-i] {
			if x+w+gap > b[0] && b[2]+gap > x-w && y+h+gap > b[1] && b[3]+gap > y-h {
				break outer
			}
		}
		regions[j-i] = [4]float32{x - w, y - h, x + w, y + h}
	}
	if j-i < threshold {
		return i
	}
	nodes := f.Nodes[i:j]
	stamp := batchIdentity(nodes)
	key := vectorBatchKey{f.Scene, first.ID}
	entry, _ := r.runs.paths.Get(key)
	if entry != nil && entry.stamp == stamp {
		r.runs.stats.Reused++
	} else {
		entry = &vectorBatch{stamp: stamp, path: new(ui.Path)}
		var cost int64
		for _, n := range nodes {
			batchContour(entry.path, n)
			cost += 320
			if n.Geometry != nil {
				cost += int64(40 * len(n.Geometry.Ops))
			}
		}
		r.runs.paths.Put(key, entry, cost)
	}
	p.FillPath(entry.path, col)
	r.runs.stats.Draws++
	r.runs.stats.Objects += len(nodes)
	return j
}
