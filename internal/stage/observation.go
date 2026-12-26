package stage

import (
	"math"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/fontlist"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Observation contains measured geometry only. No text content, notes,
// document media or browser objects cross this boundary.
type Observation struct {
	Links  []Connection  `json:"links,omitempty"`
	Misses [][2]string   `json:"misses,omitempty"`
	Sample int           `json:"sample"`
	Scene  string        `json:"scene"`
	View   string        `json:"view,omitempty"`
	Camera bool          `json:"camera"`
	Width  float64       `json:"width"`
	Height float64       `json:"height"`
	Items  []Measurement `json:"items"`
}
type Connection struct {
	ID   string     `json:"id"`
	From string     `json:"from"`
	To   string     `json:"to"`
	Ends [4]float64 `json:"ends"`
}
type Box [4]float64
type Measurement struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Z           int64   `json:"z"`
	Box         Box     `json:"box"`
	Alpha       float64 `json:"alpha"`
	Lines       []Box   `json:"lines,omitempty"`
	Family      string  `json:"family,omitempty"`
	Size        float64 `json:"size,omitempty"`
	Projected   float64 `json:"projected,omitempty"`
	Contrast    float64 `json:"contrast,omitempty"`
	Coverage    float64 `json:"coverage,omitempty"`
	Covers      string  `json:"covers,omitempty"`
	Opaque      bool    `json:"opaque,omitempty"`
	Interactive bool    `json:"interactive,omitempty"`
	Keyboard    bool    `json:"keyboard,omitempty"`
}

func (n *Node) lineBox(x, y, w, h float32) Box {
	m := n.Transform
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range [][2]float32{{x, y}, {x + w, y}, {x, y + h}, {x + w, y + h}} {
		u, v := p[0], p[1]
		z := m[6]*u + m[7]*v + 1
		if z <= 0 {
			return Box{}
		}
		xx, yy := float64((m[0]*u+m[2]*v+m[4])/z), float64((m[1]*u+m[3]*v+m[5])/z)
		x0 = min(x0, xx)
		x1 = max(x1, xx)
		y0 = min(y0, yy)
		y1 = max(y1, yy)
	}
	return Box{x0, y0, x1 - x0, y1 - y0}
}

// Frame IR quads already include the perspective divide. Use the same
// projected edge as Web, including tilt, rather than an affine derivative.
func (n *Node) projectedScale() float64 {
	a, b := n.Quad[0], n.Quad[3]
	if n.Height > 0 && n.Quad != [4][2]float32{} {
		return math.Hypot(float64(b[0]-a[0]), float64(b[1]-a[1])) / float64(n.Height)
	}
	return math.Hypot(float64(n.Transform[2]), float64(n.Transform[3]))
}
func level(v uint8) float64 {
	x := float64(v) / 255
	if x <= .04045 {
		return x / 12.92
	}
	return math.Pow((x+.055)/1.055, 2.4)
}
func (r *Renderer) Measure(f *Frame, minimum float64, full bool) (Observation, []any) {
	report := Observation{Misses: f.Misses, Width: float64(f.Width), Height: float64(f.Height), Scene: f.Scene, Camera: f.Camera}
	var issues []any
	type line struct {
		id   string
		rect Box
	}
	var lines []line
	var faces fontlist.Inspector
	for _, n := range f.Nodes {
		if n.Alpha > 0 {
			for _, name := range r.FontFamilies(n) {
				if absent, _ := faces.Missing(name, "A", 400, false); absent {
					issues = append(issues, store.O{"id": n.ID, "code": "FONT_MISSING", "family": name, "fallback": "system-ui"})
				}
			}
		}
		if n.Kind == "edge" && full && n.Alpha >= .12 && n.Draw >= .999 {
			e := n.Path
			report.Links = append(report.Links, Connection{ID: n.ID, From: n.From, To: n.To, Ends: [4]float64{float64(e[0]), float64(e[1]), float64(e[4]), float64(e[5])}})
		}
		if n.Alpha <= 0 || n.Kind == "edge" {
			continue
		}
		b := Box{float64(n.Box[0]), float64(n.Box[1]), float64(n.Box[2]), float64(n.Box[3])}
		d := Measurement{ID: n.ID, Kind: n.Kind, Box: b, Alpha: float64(n.Alpha), Z: n.Z}
		if b[0] < -1 || b[1] < -1 || b[0]+b[2] > report.Width+1 || b[1]+b[3] > report.Height+1 {
			issues = append(issues, store.O{"code": "OUTSIDE_PAGE", "id": n.ID, "box": b})
		}
		st := n.Style
		fill := st["bg"]
		if fill == nil {
			fill = st["fill"]
		}
		def := "transparent"
		if n.Kind == "shape" {
			def = "#e6edff"
		}
		bg := colorOf(fill, def, 1)
		d.Opaque = bg.A > 240 && n.Alpha > .94 && n.Shape != "ellipse" && n.Shape != "diamond"
		if n.Kind != "image" && strings.TrimSpace(n.Text) != "" {
			rect := content(n)
			m := r.layout(n, rect).metrics
			d.Family = m.Family
			d.Size = store.Num(st["fontSize"], 26)
			d.Projected = d.Size * n.projectedScale()
			if m.Height > rect.H+1 || m.Width > rect.W+1 || m.Truncated {
				issues = append(issues, store.O{"code": "CONTENT_OVERFLOW", "id": n.ID, "width": float64(m.Width), "height": float64(m.Height), "box": []any{float64(rect.W), float64(rect.H)}})
			}
			if size := smallestType(n, d.Size); size < minimum {
				issues = append(issues, store.O{"code": "FONT_TOO_SMALL", "id": n.ID, "sizePx": size, "minPx": minimum})
			}
			for _, l := range m.Lines {
				bounds := n.lineBox(rect.X+l.X, rect.Y+l.Y, l.Width, l.Height)
				if bounds[2] > 1 && bounds[3] > 1 {
					if full {
						d.Lines = append(d.Lines, bounds)
					}
					if n.Kind == "text" && n.Alpha >= .12 && len(lines) < 4096 {
						lines = append(lines, line{n.ID, bounds})
					}
				}
			}
			if full {
				fg := colorOf(st["color"], "#17223b", 1)
				if bg.A == 0 {
					bg = colorOf(f.Background, "#fff", 1)
				}
				if bg.A == 255 && fg.A == 255 && n.Alpha > .95 {
					a := .2126*level(fg.R) + .7152*level(fg.G) + .0722*level(fg.B)
					b := .2126*level(bg.R) + .7152*level(bg.G) + .0722*level(bg.B)
					d.Contrast = (max(a, b) + .05) / (min(a, b) + .05)
				}
			}
		}
		if full {
			report.Items = append(report.Items, d)
		}
	}
	pairs := map[[2]string]bool{}
	for i, a := range lines {
		if len(pairs) >= 64 {
			break
		}
		for _, b := range lines[i+1:] {
			if a.id == b.id || pairs[[2]string{a.id, b.id}] {
				continue
			}
			x, y := a.rect, b.rect
			w := min(x[0]+x[2], y[0]+y[2], report.Width) - max(x[0], y[0], 0)
			h := min(x[1]+x[3], y[1]+y[3], report.Height) - max(x[1], y[1], 0)
			if w > 2 && h > min(x[3], y[3])*.25 {
				pairs[[2]string{a.id, b.id}] = true
				issues = append(issues, store.O{"code": "TEXT_OVERLAP", "id": a.id, "other": b.id, "fraction": math.Round(1000*w*h/min(x[2]*x[3], y[2]*y[3])) / 1000})
			}
		}
	}
	return report, issues
}

// MeasureScene preserves per-view identity: IDs are local to each scene.
// Report coordinates in their own viewport and projected sizes on the page.
func (r *Renderer) MeasureScene(f *Frame, minimum float64, full bool) ([]Observation, []any) {
	var samples []Observation
	var issues []any
	var visit func(*Frame, string, float64)
	visit = func(frame *Frame, view string, scale float64) {
		sample, local := r.Measure(frame, minimum, full)
		sample.View = view
		if full {
			for i := range sample.Items {
				sample.Items[i].Projected *= scale
			}
			samples = append(samples, sample)
		}
		for _, issue := range local {
			it := store.Obj(issue)
			it["scene"] = frame.Scene
			if view != "" {
				it["view_id"] = view
			}
			issues = append(issues, it)
		}
		for _, v := range frame.Panes {
			if v.Frame != nil && !v.Missing && v.Opacity > 0 && v.Pose[2] > 0 {
				visit(v.Frame, v.ID, scale*float64(v.Pose[2]))
			}
		}
	}
	visit(f, "", 1)
	return samples, issues
}
