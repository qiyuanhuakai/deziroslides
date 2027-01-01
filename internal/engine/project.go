package engine

import "math"

type Box [4]float64
type Projection struct {
	stamp                   *PaintID
	Outline                 *ShapeGeometry `json:"outline,omitempty"`
	World                   Matrix         `json:"world"`
	Mat                     Matrix         `json:"mat"`
	Alpha                   float64        `json:"alpha"`
	Box                     Box            `json:"box"`
	Corners                 [4]Point       `json:"corners"`
	Depth                   float64        `json:"depth"`
	Back                    bool           `json:"back"`
	Transform               [8]float64     `json:"transform"`
	Offset                  Point          `json:"offset"`
	w, h, zoom, perspective float64
	center                  Point
	billboard, mixed        bool
}
type Geometry struct {
	Objects           map[string]*Projection
	Camera            Matrix
	Center            Point
	Zoom, Perspective float64
	From, To          *Geometry
}

func cameraPoint(m Matrix, c Point, zoom, dist, x, y float64) Point {
	p := m.Transform(x, y, 0)
	z := zoom / max(100/dist, 1-p[2]/dist)
	return Point{c[0] + z*p[0], c[1] + z*p[1]}
}
func (g *Geometry) Page(x, y float64) Point {
	return cameraPoint(g.Camera, g.Center, g.Zoom, g.Perspective, x, y)
}
func (g *Projection) point(x, y float64) Point {
	return cameraPoint(g.Mat, g.center, g.zoom, g.perspective, x, y)
}
func (g *Projection) At(u, v float64) Point {
	x, y := u*g.w, v*g.h
	if (g.mixed || g.billboard) && g.w != 0 && g.h != 0 {
		m := g.Transform
		d := 1 + m[6]*x + m[7]*y
		if math.Abs(d) > 1e-12 {
			return Point{(m[0]*x + m[2]*y + m[4]) / d, (m[1]*x + m[3]*y + m[5]) / d}
		}
	}
	pt := g.point(x, y)
	return Point{pt[0] + g.Offset[0], pt[1] + g.Offset[1]}
}
func boundaryPoint(pt Point, w, h, px, py float64) Point {
	x, y := pt[0]-w/2, pt[1]-h/2
	if x == 0 && y == 0 {
		return Point{w / 2, py}
	}
	f := min(max(0, w/2-px)/max(.00001, math.Abs(x)), max(0, h/2-py)/max(.00001, math.Abs(y)))
	return Point{w/2 + x*f, h/2 + y*f}
}

// PageZoom returns the change in scale over a page transition. The two
// pages share the slope but reach their normal size at opposite ends.
func PageZoom(mode string) float64 {
	switch mode {
	case "pushIn":
		return .35
	case "pullOut":
		return -.35
	}
	return 0
}

// PageMotion is the fixed part of the projection of unpaired objects.
// It owns no source frames or element maps.
type PageMotion struct {
	Center, Shift Point
	Zoom          float64
	Cover         bool
}

func (m *Mix) PageMotion() PageMotion {
	return PageMotion{Point{m.Width / 2, m.Height / 2}, Point{m.DX, m.DY}, PageZoom(m.Mode), m.Mode == "cover"}
}

func (p PageMotion) Offset(r float64, incoming bool) (Point, float64) {
	if incoming {
		r--
	} else if p.Cover {
		r = 0
	}
	return Point{p.Shift[0] * r, p.Shift[1] * r}, p.Zoom * r
}

func (g *Projection) blend(m *Mix, id string, from, to *Geometry) {
	key := m.Prev[id]
	if key == "" {
		key = m.Pairs[id]
	}
	src, dst := from.Objects[key], to.Objects[id]
	r := m.Ratio
	g.mixed = true
	if src != nil && dst != nil {
		for j, p := range src.Corners {
			g.Corners[j] = p.lerp(dst.Corners[j], r)
		}
		g.Alpha = mix(src.Alpha, dst.Alpha, r)
		g.Depth = mix(src.Depth, dst.Depth, r)
		return
	}
	a, alpha := src, 1-r
	if a == nil {
		a, alpha = dst, r
	}
	if a == nil {
		return
	}
	motion := m.PageMotion()
	shift, zoom := motion.Offset(r, src == nil)
	for j, pt := range a.Corners {
		g.Corners[j] = Point{pt[0] + shift[0] + (pt[0]-motion.Center[0])*zoom, pt[1] + shift[1] + (pt[1]-motion.Center[1])*zoom}
	}
	if m.DX != 0 || m.DY != 0 {
		alpha = 1
	}
	g.Alpha, g.Depth = a.Alpha*alpha, a.Depth
}

// Derive the homography from the four actual projected corners, including
// near-plane clipping and the mixed view of two independent cameras.
func (g *Projection) finish() {
	tl, tr, br, bl := g.Corners[0], g.Corners[1], g.Corners[2], g.Corners[3]
	l, t := min(tl[0], tr[0], br[0], bl[0]), min(tl[1], tr[1], br[1], bl[1])
	dx, dy := g.Offset[0], g.Offset[1]
	g.Box = Box{l + dx, t + dy, max(tl[0], tr[0], br[0], bl[0]) - l, max(tl[1], tr[1], br[1], bl[1]) - t}
	g.Back = (tr[0]-tl[0])*(bl[1]-tl[1]) < (tr[1]-tl[1])*(bl[0]-tl[0])
	if g.w == 0 || g.h == 0 {
		return
	}
	x1, x2, x3 := tr[0]-br[0], bl[0]-br[0], tl[0]-tr[0]+br[0]-bl[0]
	y1, y2, y3 := tr[1]-br[1], bl[1]-br[1], tl[1]-tr[1]+br[1]-bl[1]
	det := x1*y2 - x2*y1
	u, v := 0., 0.
	if math.Abs(det) >= 1e-9 {
		u, v = (x3*y2-x2*y3)/det, (x1*y3-x3*y1)/det
	}
	gx, gy := u/g.w, v/g.h
	g.Transform = [8]float64{(tr[0]*(1+u)-tl[0])/g.w + dx*gx, (tr[1]*(1+u)-tl[1])/g.w + dy*gx, (bl[0]*(1+v)-tl[0])/g.h + dx*gy, (bl[1]*(1+v)-tl[1])/g.h + dy*gy, tl[0] + dx, tl[1] + dy, gx + 0, gy + 0}
}

func Project(f Frame, width, height float64, flat bool, spawn func(*Track) Point) *Geometry {
	return project(f, width, height, flat, spawn, nil)
}
func project(f Frame, width, height float64, flat bool, spawn func(*Track) Point, memo *projectionMemo) *Geometry {
	s, c := f.State, f.State.Camera
	cam := Identity()
	if !flat {
		cam = rotation(c)
	}
	cam = cam.translate(-num(c["x"], width/2), -num(c["y"], height/2), 0)
	dist := num(c["perspective"], 1000)
	if flat || dist <= 0 {
		dist = math.Inf(1)
	}
	result := &Geometry{Objects: make(map[string]*Projection, len(s.Elements)), Camera: cam, Center: Point{width / 2, height / 2}, Zoom: num(c["zoom"], 1), Perspective: dist}
	var slots []projectedLeaf
	if memo != nil {
		slots = memo.prepare(f, result, flat)
	}
	if m := f.Mix; m != nil {
		result.From, result.To = memo.endpoints(m, width, height, flat)
	}
	// A nil entry means that its projection is in progress. Anchor cycles
	// cannot trigger unbounded recursion, including in a temporary draft.
	var element func(string) *Projection
	element = func(id string) *Projection {
		if g, ok := result.Objects[id]; ok {
			return g
		}
		o := s.Elements[id]
		if o == nil {
			return nil
		}
		result.Objects[id] = nil
		parent := element(str(o["parentId"]))
		fx, appearance, anchor := f.FX[id], obj(o["x-appearance"]), obj(o["x-anchor"])
		w, h := num(o["w"], 0), num(o["h"], 0)
		x, y := num(o["pivotX"], w/2), num(o["pivotY"], h/2)
		m := Identity()
		if parent != nil {
			m = parent.World
		}
		m = objectMatrix(m, o, num(fx["scale"], 1), num(appearance["depth"], 0), flat)
		target := str(anchor["targetId"])
		fixed := o["x-screenFixed"] == true && target == ""
		g := &Projection{World: m, Mat: cam.mul(m), w: w, h: h, center: result.Center, zoom: result.Zoom, perspective: dist, Outline: shapeOf(o)}
		if fixed {
			g.Mat = Identity().translate(-width/2, -height/2, 0).mul(m)
			g.zoom = 1
			g.perspective = math.Inf(1)
		}
		var attached *Projection
		if w != 0 && h != 0 && target != "" && target != id && !oneOf(s.Elements[target]["type"], "edge", "group") {
			attached = element(target)
		}
		hidden := false
		if w != 0 && h != 0 && (truth(o["x-billboard"]) || attached != nil) {
			g.billboard = true
			pivot := g.point(w/2, h/2)
			if attached != nil {
				pivot = attached.At(num(anchor["u"], .5), num(anchor["v"], .5))
			}
			pivot[0] += num(anchor["dx"], 0)
			pivot[1] += num(anchor["dy"], 0)
			if attached != nil && attached.Alpha == 0 {
				if anchor["hidden"] == "boundary" {
					pivot = boundaryPoint(pivot, width, height, w/2, h/2)
				} else {
					hidden = true
				}
			}
			k := 1.
			if anchor["fixed"] != true {
				z := g.Mat.Transform(w/2, h/2, 0)[2]
				k = g.zoom * math.Sqrt(m.scale2()) / max(100/g.perspective, 1-z/g.perspective)
			}
			dx, dy := w*k/2, h*k/2
			g.Corners = [4]Point{{pivot[0] - dx, pivot[1] - dy}, {pivot[0] + dx, pivot[1] - dy}, {pivot[0] + dx, pivot[1] + dy}, {pivot[0] - dx, pivot[1] + dy}}
		} else {
			g.Corners = [4]Point{g.point(0, 0), g.point(w, 0), g.point(w, h), g.point(0, h)}
		}
		if !hidden && o["visible"] != false && f.Time >= num(appearance["startMs"], math.Inf(-1)) && f.Time <= num(appearance["endMs"], math.Inf(1)) && f.Layers[str(o["x-layerId"])] != false {
			g.Alpha = num(o["opacity"], 1) * num(fx["alpha"], 1)
			if parent != nil {
				g.Alpha *= parent.Alpha
			}
		}
		g.Depth = g.Mat.Transform(x, y, 0)[2]
		if attached != nil {
			g.Depth = attached.Depth + .1
		}
		if f.Mix != nil {
			g.blend(f.Mix, id, result.From, result.To)
		}
		label := obj(fx["labelOffset"])
		g.Offset = Point{num(fx["dx"], 0) + num(label["x"], 0), num(fx["dy"], 0) + num(label["y"], 0)}
		if attached == nil && parent != nil {
			g.Offset[0] += parent.Offset[0]
			g.Offset[1] += parent.Offset[1]
		}
		if len(f.Parallax) == 2 && !flat && !fixed && attached == nil && o["type"] != "group" {
			amount := clamp(g.Depth/dist, -1, 1) * num(appearance["parallax"], 1)
			g.Offset[0] += f.Parallax[0] * amount
			g.Offset[1] += f.Parallax[1] * amount
		}
		if track, ok := fx["spawn"].(*Track); ok && spawn != nil {
			from, pivot := spawn(track), g.point(x, y)
			for i := range 2 {
				g.Offset[i] += (from[i] - pivot[i]) * (1 - num(fx["progress"], 0))
			}
		}
		g.finish()
		result.Objects[id] = g
		return g
	}
	for index, id := range s.Order {
		if s.Elements[id]["type"] == "edge" {
			continue
		}
		g := element(id)
		if slots != nil && slots[index].source != nil && slots[index].projection == nil && g != nil {
			g.stamp = &PaintID{}
			slots[index].projection = g
		}
	}
	return result
}
func (g *Geometry) LocalDelta(dx, dy float64, o Object, zoom float64) Point {
	parent := g.Objects[str(o["parentId"])]
	if parent == nil {
		return Point{dx / zoom, dy / zoom}
	}
	m := parent.World
	det := (m[0][0]*m[1][1] - m[1][0]*m[0][1]) * zoom
	if math.Abs(det) < 1e-7 {
		return Point{}
	}
	return Point{(dx*m[1][1] - dy*m[0][1]) / det, (dy*m[0][0] - dx*m[1][0]) / det}
}
