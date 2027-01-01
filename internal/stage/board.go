package stage

import (
	"cmp"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func rect(q [4]float32) ui.Rect { return ui.Rect{X: q[0], Y: q[1], W: q[2], H: q[3]} }
func inside(b [4]float32, x, y float32) bool {
	return x >= b[0] && x <= b[0]+b[2] && y >= b[1] && y <= b[1]+b[3]
}

func (n *Node) Matrix() ui.Matrix {
	m := n.Transform
	return ui.Matrix{A: m[0], B: m[1], C: m[2], D: m[3], X: m[4], Y: m[5], G: m[6], H: m[7]}
}

func (n *Node) Point(x, y float32) (float32, float32) {
	m := n.Transform
	z := 1 + m[6]*x + m[7]*y
	if z == 0 {
		return 0, 0
	}
	return (m[0]*x + m[2]*y + m[4]) / z, (m[1]*x + m[3]*y + m[5]) / z
}

// Local solves the perspective transform at the pointer. Using an AABB here
// would make the empty corners of rotated or tilted objects eat clicks.
func (n *Node) Local(x, y float32) (float32, float32, bool) {
	u, v, ok := n.inversePoint(x, y)
	return u, v, ok && u >= 0 && v >= 0 && u <= n.Width && v <= n.Height
}

// Unlike Local, inversePoint accepts valid points outside the object,
// for example a partial stroke or the outer edge of a halo.
func (n *Node) inversePoint(x, y float32) (float32, float32, bool) {
	m := n.Transform
	a, b, c, d := m[0]-m[6]*x, m[1]-m[6]*y, m[2]-m[7]*x, m[3]-m[7]*y
	det := a*d - b*c
	if det < 1e-8 && det > -1e-8 {
		return 0, 0, false
	}
	x -= m[4]
	y -= m[5]
	u, v := (x*d-y*c)/det, (a*y-b*x)/det
	return u, v, true
}

func (n *Node) On(x, y, pad float32) bool {
	if n.ComparisonOnly || n.Alpha < .005 {
		return false
	}
	b := n.Box
	if x < b[0]-pad || y < b[1]-pad || x > b[0]+b[2]+pad || y > b[1]+b[3]+pad {
		return false
	}
	if n.Kind == "edge" {
		a, d := n.Path[0], n.Path[1]
		steps := 32
		if len(n.Route) == 2 {
			steps = 3
		}
		for i := 1; i <= steps; i++ {
			u, v := n.EdgePoint(float32(i) / float32(steps))
			dx, dy := u-a, v-d
			t := max(0, min(1, ((x-a)*dx+(y-d)*dy)/max(.001, dx*dx+dy*dy)))
			if math.Hypot(float64(a+t*dx-x), float64(d+t*dy-y)) <= float64(pad+value(n.Style, "strokeWidth", 3)/2) {
				return true
			}
			a, d = u, v
		}
		return false
	}
	u, v, ok := n.Local(x, y)
	if !ok {
		return false
	}
	if n.Geometry != nil {
		return n.hitOutline(u, v, pad, true)
	}
	a, d := float64(2*u/n.Width-1), float64(2*v/n.Height-1)
	switch {
	case n.Shape == "diamond" || n.Mask == "diamond":
		return math.Abs(a)+math.Abs(d) <= 1
	case n.Shape == "ellipse" || n.Shape == "circle" || n.Mask == "circle":
		return a*a+d*d <= 1
	}
	return true
}
func (n *Node) EdgePoint(t float32) (float32, float32) {
	return engine.EdgePoint(n.Path, n.Route, t)
}

type Hit struct {
	Frame *Frame
	Pane  *Pane
	Node  *Node
	Head  bool
	X, Y  float32
}

func (h Hit) View() string {
	if h.Pane != nil {
		return h.Pane.ID
	}
	return ""
}
func (h Hit) ID() string {
	if h.Node != nil {
		return h.Node.ID
	}
	return ""
}
func (f *Frame) Hit(x, y, pad float32, filter func(*Node) bool) Hit {
	hit := Hit{Frame: f, X: x, Y: y}
	for i := len(f.Panes) - 1; i >= 0; i-- {
		v := f.Panes[i]
		if v.Opacity < .3 || !inside(v.Box, x, y) {
			continue
		}
		hit.Pane = v
		head := v.Head
		if head == 0 {
			head = min(v.Box[3]*.24, 46*min(f.Width/1280, f.Height/720))
		}
		hit.Head = y < v.Box[1]+head || v.Summary > .5 && x < v.Box[0]+v.Box[2]*.24
		if hit.Head || v.Frame == nil || !inside(v.Clip, x, y) || v.Pose[2] <= 0 {
			return hit
		}
		hit.X = (x - v.Pose[0]) / v.Pose[2]
		hit.Y = (y - v.Pose[1]) / v.Pose[2]
		pad /= v.Pose[2]
		hit.Frame = v.Frame
		break
	}
	for j := len(hit.Frame.Nodes) - 1; j >= 0; j-- {
		n := hit.Frame.Nodes[j]
		if !n.Master && (filter == nil || filter(n)) && n.On(hit.X, hit.Y, pad) {
			if n.Hollow() {
				u, v, _ := n.Local(hit.X, hit.Y)
				if !n.hitOutline(u, v, pad, false) {
					if hit.Node == nil {
						hit.Node = n
					}
					continue
				}
			}
			hit.Node = n
			break
		}
	}
	return hit
}

func (f *Frame) Layout() store.O {
	result := store.O{}
	for _, v := range f.Panes {
		result[v.ID] = store.O{"x": v.Box[0], "y": v.Box[1], "w": v.Box[2], "h": v.Box[3], "opacity": v.Opacity, "summary": v.Summary, "priority": v.Priority}
	}
	return result
}

// Label paints with the same shaping rules as page text. Auto shrink is
// constrained to the given box and never changes the document.
func (r *Renderer) Label(p *ui.Painter, box ui.Rect, raw string, size, weight float32, color s.Color, align string) {
	if box.W <= 0 || box.H <= 0 || raw == "" || color.A == 0 {
		return
	}
	n := &Node{Kind: "label", Text: raw, Style: store.O{"fontSize": float64(size), "fontWeight": float64(weight), "textAlign": align}, Width: box.W, Height: box.H, AutoFit: true}
	l := r.layout(n, box)
	p.Clip(box, 0, func() { l.draw(p, box.X, box.Y, color) })
}

// PaneChrome describes the visible labels and rules in parent coordinates.
// Both the live painter and editable exports use this layout.
type PaneChrome struct {
	Fill, Border, Rule s.Color
	Radius             float32
	Divider            ui.Rect
	Labels             []PaneLabel
}
type PaneLabel struct {
	Kind         string
	Box          ui.Rect
	Text         string
	Size, Weight float32
	Ink          s.Color
	Align        string
}

func (v *Pane) Chrome(alpha float32, noStep string) PaneChrome {
	cell := rect(v.Box)
	a := v.Opacity * alpha
	bg := "#111827"
	if v.Frame != nil {
		bg = cmp.Or(v.Frame.Background, bg)
	}
	fill := colorOf(bg, "#111827", a)
	ink, soft := s.RGB(23, 35, 60), s.RGB(65, 80, 104)
	if int(fill.R)*299+int(fill.G)*587+int(fill.B)*114 < 135000 {
		ink, soft = s.RGB(238, 245, 255), s.RGB(198, 214, 231)
	}
	accent := tint(ink, a)
	if v.Accent != "" {
		accent = colorOf(v.Accent, "#2481ee", a)
	}
	f := v.FontSize
	rad := min(cell.H/6, f*.55)

	chrome := PaneChrome{Fill: fill, Border: tint(soft, a*.14), Radius: rad}
	label := func(kind string, box ui.Rect, text string, size, weight float32, ink s.Color, align string) {
		if text != "" && box.W > 0 && box.H > 0 && ink.A > 0 {
			chrome.Labels = append(chrome.Labels, PaneLabel{kind, box, text, size, weight, ink, align})
		}
	}
	x, y, w, h := cell.X, cell.Y, cell.W, cell.H
	if v.Head > 0 || v.Summary > 0 {
		nameW := w * .48
		if v.Caption == "" {
			nameW = w
		}
		nameW += (.24*w - nameW) * v.Summary
		headH := v.Head + (h-v.Head)*v.Summary
		label("title", ui.Rect{X: x + f*.8, Y: y, W: nameW - 1.25*f, H: headH}, v.Title, f, 700, accent, "left")
		if v.Summary < .15 {
			label("caption", ui.Rect{X: x + nameW, Y: y, W: w - nameW - f*.8, H: v.Head}, v.Caption, f*.92, 500, tint(soft, a), "right")
			weight := max(float32(.55), f*.04)
			chrome.Divider = ui.Rect{X: x + f*.55, Y: y + v.Head - weight/2, W: w - f*1.1, H: weight}
			chrome.Rule = tint(soft, a*.28)
		} else {
			label("summary", ui.Rect{X: x + w*.56, Y: y + f*.25, W: w * .42, H: h - .5*f}, v.Description, f, 500, tint(ink, a*v.Summary), "left")
		}
	}
	if v.Missing {
		label("missing", ui.Rect{X: x + f, Y: y + v.Head, W: w - 2*f, H: h - v.Head}, cmp.Or(noStep, "—"), f, 500, tint(soft, a), "center")
	}
	if len(v.Roles) > 0 {
		var title, topic, caption string
		var body []string
		for _, item := range v.Roles {
			switch item[0] {
			case "Title":
				title = item[1]
			case "Heading":
				topic = item[1]
			case "Body":
				body = append(body, item[1])
			case "Caption":
				caption = item[1]
			}
		}
		pad := f * .8
		top := y + v.Head + pad
		if topic != "" {
			label("heading", ui.Rect{X: x + pad, Y: top, W: w - 2*pad, H: 1.6 * f}, topic, f*.82, 600, accent, "left")
			top += 1.6 * f
		}
		label("topic", ui.Rect{X: x + pad, Y: top, W: w - 2*pad, H: v.Clip[1] - top}, title, 1.18*f, 700, tint(ink, a), "left")
		y0 := v.Clip[1] + v.Clip[3] + pad
		bottom := y + h - pad
		if caption != "" {
			bottom -= 2.8 * f
			label("foot", ui.Rect{X: x + pad, Y: bottom, W: w - 2*pad, H: 2.8 * f}, caption, .8*f, 400, tint(soft, a), "left")
		}
		label("body", ui.Rect{X: x + pad, Y: y0, W: w - 2*pad, H: bottom - y0}, strings.Join(body, "\n"), f, 400, tint(ink, a), "left")
	}

	return chrome
}

func (r *Renderer) pane(p *ui.Painter, v *Pane, alpha float32, marks []store.O, view ui.Matrix) {
	cell := rect(v.Box)
	a := v.Opacity * alpha
	if a <= 0 || cell.W <= 0 || cell.H <= 0 {
		return
	}

	chrome := v.Chrome(alpha, r.NoStep)
	p.Clip(cell, chrome.Radius, func() {
		p.Fill(cell, chrome.Fill, chrome.Radius)
		if v.Frame != nil && !v.Missing {
			p.Clip(rect(v.Clip), 0, func() {
				p.Transform(ui.Matrix{A: v.Pose[2], D: v.Pose[2], X: v.Pose[0], Y: v.Pose[1]}, func() {
					previous := r.renderScale
					r.renderScale *= v.Pose[2]
					r.paintFrame(p, v.Frame, a, marks, ui.Matrix{A: v.Pose[2], D: v.Pose[2], X: v.Pose[0], Y: v.Pose[1]}.Then(view))
					r.renderScale = previous
				})
			})
		}

		for _, l := range chrome.Labels {
			r.Label(p, l.Box, l.Text, l.Size, l.Weight, l.Ink, l.Align)
		}
		if b := chrome.Divider; b.W > 0 {
			p.Line(b.X, b.Y+b.H/2, b.X+b.W, b.Y+b.H/2, b.H, chrome.Rule)
		}
		p.Border(cell, chrome.Border, .85, chrome.Radius)
	})
}

func (r *Renderer) paintFrame(p *ui.Painter, f *Frame, alpha float32, marks []store.O, view ui.Matrix) {
	r.paintStack(p, f, alpha, marks, view)
	r.effects(p, f, alpha)
	for _, v := range f.Panes {
		r.pane(p, v, alpha, marks, view)
	}
}

func (r *Renderer) paintNodes(p *ui.Painter, f *Frame, alpha float32, marks []store.O, view ui.Matrix) {
	// One invocation owns this scratch node. Transforms and clips
	// execute immediately. A replayable canvas copies its input in
	// layer before recording. Nested groups have independent scratch.
	var scratch *Node
	for i := 0; i < len(f.Nodes); {
		if j := r.paintPathRun(p, f, i, alpha, marks, view); j > i {
			i = j
			continue
		}
		if j := r.paintVectorRun(p, f, i, alpha, marks, view); j > i {
			i = j
			continue
		}
		if j := r.paintTraceRun(p, f, i, alpha, marks, view); j > i {
			i = j
			continue
		}
		n := f.Nodes[i]
		i++
		if n.ComparisonOnly || n.Alpha <= 0 {
			continue
		}
		// Plain faces at full parent opacity are read-only. Other nodes
		// can acquire local alpha, an anchor, equation state or blur.
		q := n
		if alpha != 1 || n.Spawn != nil || len(n.Motion) != 0 || !plainShapeFace(n) {
			if scratch == nil {
				scratch = new(Node)
			}
			*scratch = *n
			scratch.Alpha *= alpha
			q = scratch
		}
		if n.Kind == "edge" {
			r.wire(p, q)
			continue
		}
		if n.Spawn != nil {
			r.anchor(f, q)
		}
		p.Transform(q.Matrix(), func() {
			r.decorate(p, q)
			if n.Comparison != nil {
				r.compare(p, f, q)
			}
			for _, mark := range marks {
				if mark["sceneId"] == f.Scene && mark["elementId"] == n.ID {
					b := ui.Rect{X: -4, Y: -4, W: n.Width + 8, H: n.Height + 8}
					p.Shadow(b, 7, 0, 0, 12, 2, tint(s.RGB(255, 193, 58), alpha*.7))
					p.Border(b, tint(s.RGB(255, 193, 58), alpha), 3, 7)
				}
			}
		})
	}
}
