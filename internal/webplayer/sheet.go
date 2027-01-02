package webplayer

import (
	"encoding/binary"
	"maps"
	"math"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/motion"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/pose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// One immutable set of brushes per active step, shared by all views of the
// session. The ordinary frame path remains authoritative for hit testing,
// capture, event-driven state, unsupported brushes and non-affine geometry.
type sheetProgram struct {
	at       int
	id       uint32
	program  *pose.Program
	scratch  pose.Buffer
	faces    []Face
	estimate int
	palette  []string
	dom      []domPose
	order    []int
	base     uint32
	probed   bool
	extent   [2]float32
}

// Sheet carries the ordered vector paint operations. Text continues to use
// the normal browser layout, accessibility and font pipeline. Order indices
// interleave both kinds of drawing, including text behind a moving shape.
type Sheet struct {
	PathStep int      `json:"pathStep,omitempty"`
	ID       uint32   `json:"id"`
	Faces    []Face   `json:"faces,omitempty"`
	Colors   []string `json:"colors,omitempty"`
	RGBA     int      `json:"rgbaCount,omitempty"`
	Count    int      `json:"count"`
	Runs     int      `json:"runs"`
	data     []byte
}
type Face struct {
	Shape  string              `json:"shape"`
	Open   bool                `json:"open,omitempty"`
	Fill   string              `json:"fill,omitempty"`
	Stroke string              `json:"stroke,omitempty"`
	Width  float32             `json:"width,omitempty"`
	Radius float32             `json:"radius,omitempty"`
	Ink    *engine.TraceStroke `json:"ink,omitempty"`
	Points [][2]float32        `json:"points,omitempty"`
}

// Only an acknowledged audience view may prepare its immediate successor.
// An ordinary DOM frame has no sheet ID. In that case only the most recent
// stationary main frame can warm up the next transition. A seek retires both
// entries. Report whether this is a new, valid idle boundary. The browser
// uses that signal to defer heap work without an extra animation clock.
func (s *Session) prepareSheets(index int, ack uint32) bool {
	if index <= 0 || index >= len(s.deck.Plan.Steps) {
		return false
	}
	if ack == 0 {
		if s.ordinaryAt != index {
			return false
		}
	} else if ack != s.sheet.id || s.sheet.program == nil || s.sheet.at != index {
		return false
	}
	step := s.deck.Plan.Steps[index]
	if step.Transition == nil || s.prelude[0].at == -(index+1) {
		return false
	}
	s.prelude = [2]sheetProgram{}
	s.compileSheet(&s.prelude[0], -(index + 1))
	if s.prelude[0].program == nil && pose.PrepareStep(&s.deck.Plan.Steps[index-1]) {
		// Live controls rule out a static sheet, but not the ordinary endpoints.
		s.deck.PrepareBoundary(index + 1)
	}
	if s.prelude[0].program != nil {
		if at := pose.IndexAt(s.deck.Plan, index+1, float64(step.Duration)); at > 0 {
			s.compileSheet(&s.prelude[1], at)
		}
	}
	return true
}
func (s *Session) bindSheet(at int) {
	for i := range s.prelude {
		if s.prelude[i].at == at {
			s.sheet = s.prelude[i]
			s.prelude[i] = sheetProgram{}
			if i == 1 {
				s.prelude[0] = sheetProgram{}
			}
			return
		}
	}
	s.prelude = [2]sheetProgram{}
	s.compileSheet(&s.sheet, at)
}
func (s *Session) compileSheet(b *sheetProgram, at int) {
	s.sheetID++
	if s.sheetID == 0 {
		s.sheetID++
	}
	*b = sheetProgram{at: at, id: s.sheetID}
	p := s.deck.Plan
	meta := engine.Meta(p)
	if len(store.List(meta["x-links"])) > 0 || len(store.List(meta["x-variables"])) > 0 || len(store.Obj(meta["x-variables"])) > 0 {
		return
	}
	var q *pose.Program
	if at < 0 {
		q = pose.BindTransition(s.deck, -at)
	} else {
		q = pose.BindDisplay(p, at)
	}
	if q == nil || q.HasEvents() {
		return
	}
	faces := make([]Face, q.Len())
	shapes := 0
	for i := range faces {
		n := q.Base(i)
		fx := q.Effect(i)
		switch n.Type {
		case "group":
			continue
		case "text":
			// Unpaired posters remain DOM images, never canvas brushes.
			// Preserve their IDs, alternative text and video launch data.
			if at < 0 && fx == nil && n.Kind == "image" && n.StableFace && store.Str(n.Input["x-assetId"]) != "" {
				continue
			}
			if fx != nil || n.Kind != "text" && n.Kind != "equation" || n.Input["x-assetId"] != nil {
				return
			}
			continue
		}
		if n.Text != "" || n.Input["x-assetId"] != nil || n.TimeFields || n.Alt != "" {
			return
		}
		for k := range n.Style {
			switch k {
			case "bg", "color", "fill", "border", "borderWidth", "radius":
			default:
				return
			}
		}
		switch n.Shape {
		case "ellipse", "pill", "rect", "freeform", "polyline":
		default:
			return
		}
		face := Face{Shape: n.Shape, Open: n.Geometry != nil && n.Geometry.Open, Radius: float32(store.Num(n.Style["radius"], 14))}
		face.Fill, face.Stroke = face.paint(n.Style)
		def := 2.
		if face.Open {
			def = 3
		}
		face.Width = float32(store.Num(n.Style["borderWidth"], def))
		if fx != nil {
			points := store.List(fx["controlPoints"])
			if fx["kind"] != "trace" || !face.Open || face.Stroke != "transparent" || len(points) < 2 {
				return
			}
			ink := engine.ResolveTrace(fx, n.Style, 0)
			face.Ink = &ink
			for _, v := range points {
				a := store.Obj(v)
				if a == nil {
					return
				}
				face.Points = append(face.Points, [2]float32{float32(store.Num(a["x"], 0)), float32(store.Num(a["y"], 0))})
			}
		}
		faces[i] = face
		shapes++
	}
	if shapes == 0 {
		return
	}
	b.program, b.faces = q, faces
	b.estimate = shapes * 4 * 15
}

func (f *Face) paint(st store.O) (string, string) {
	fill, stroke := store.Str(st["bg"]), store.Str(st["border"])
	if f.Open {
		fill = ""
		if stroke == "" {
			stroke = store.Str(st["color"])
			if stroke == "" {
				stroke = "#3870ba"
			}
		}
	} else {
		if fill == "" {
			fill = store.Str(st["fill"])
		}
		if fill == "" {
			fill = "#e6edff"
		}
	}
	return fill, stroke
}

func (s *Session) sampleSheet(r Request) *Packet {
	idx := pose.IndexAt(s.deck.Plan, r.Index, r.MS)
	if idx < 1 {
		if r.Index < 1 || s.deck.Plan.Steps[r.Index-1].Transition == nil || r.MS >= float64(s.deck.Plan.Steps[r.Index-1].Duration) {
			return nil
		}
		idx = -r.Index
	}
	b := &s.sheet
	if b.at != idx {
		s.bindSheet(idx)
	}
	if b.program == nil {
		return nil
	}
	var opts Object
	if x := r.Options["explore"]; x != nil {
		if len(store.Obj(store.Obj(x)["shared"])) > 0 || len(store.List(store.Obj(store.Obj(x)["local"])["simulationInputs"])) > 0 {
			return nil
		}
		opts = Object{"explore": x}
	}
	if !b.program.CompatibleAt(r.Index, opts) {
		return nil
	}
	for key := range r.Options {
		switch key {
		case "explore", "interactive", "continuous", "viewportScale", "outputScale", "quality", "layoutProgress", "detailLevels":
		case "flat":
			if r.Options[key] == true {
				return nil
			}
		default:
			return nil
		}
	}
	f := b.program.Sample(r.Index, r.MS, nil, &b.scratch)
	if f == nil {
		return nil
	}
	p := &Packet{Scene: f.Scene, Step: f.Step, Time: f.Time, Background: f.Background, Camera: f.Camera, Nodes: []Node{}, State: store.State{Camera: f.CameraState, Elements: map[string]Object{}, Order: []string{}}, Quality: store.Num(r.Options["quality"], 0)}
	buf := r.Scratch[:0]
	if cap(buf) < b.estimate {
		buf = make([]byte, 0, b.estimate)
	}
	t := &Sheet{ID: b.id, data: buf}
	// A synchronous buffer borrower has consumed the previous packet.
	if r.Scratch != nil {
		clear(b.palette)
		t.Colors = b.palette[:0]
	}
	b.order = b.order[:0]
	if r.Sheet != b.id {
		t.Faces = b.faces
		// Only a positive, bound step can be probed. The active cursor can
		// already be inside it when the browser first sees its faces.
		if b.at > 0 && len(b.faces) <= 256 {
			t.PathStep = b.at
		}
	}
	runs := 0
	for z := 0; z < len(f.Nodes); {
		n := f.Nodes[z]
		if n.Type == "text" {
			b.order = append(b.order, z)
			z++
			continue
		}
		// A lone shape between two labels does not merit a full-screen
		// backing store. Keep short, inexpensive runs at their exact DOM depth.
		end, cost := z, 0
		for end < len(f.Nodes) && f.Nodes[end].Type != "text" {
			item := f.Nodes[end]
			cost += 8
			if item.Geometry != nil {
				cost += len(item.Geometry.Ops)
			}
			if len(item.Motion) > 0 {
				cost += 64
			}
			end++
		}
		if cost <= 32 && end-z < len(f.Nodes) {
			for ; z < end; z++ {
				b.order = append(b.order, z)
			}
			continue
		}
		runs++
		if runs > 12 {
			return nil
		}
		for ; z < end; z++ {
			n = f.Nodes[z]
			if !t.push(n, z, &b.faces[n.Slot], b.program.HasCamera() || idx < 0) {
				return nil
			}
		}
	}
	if r.Scratch != nil && cap(t.Colors) <= 32768 {
		b.palette = t.Colors
	}
	s.domPatch(b, r, p, f.Nodes)
	b.estimate = min(len(t.data), 2<<20)
	t.Runs = runs
	p.Sheet = t
	return p
}
func (p *Packet) addDOM(n *pose.Node, z int) {
	a := maps.Clone(n.Input)
	a["style"], a["w"], a["h"], a["content"] = n.Style, n.Width, n.Height, n.Text
	if n.Geometry != nil {
		delete(a, "x-appearance")
	}
	p.State.Elements[n.ID] = a
	p.State.Order = append(p.State.Order, n.ID)
	m := &[8]float64{}
	quad := &[4]engine.Point{}
	u := Node{Outline: n.Geometry, ID: n.ID, Source: n.Source, Parents: n.Parents, Transform: m, Corners: quad, Z: int64(z), Alpha: float64(n.Alpha)}
	for i, v := range n.Transform {
		m[i] = float64(v)
	}
	for i, v := range n.Quad {
		quad[i] = engine.Point{float64(v[0]), float64(v[1])}
		u.Box[i] = float64(n.Box[i])
	}
	p.Nodes = append(p.Nodes, u)
}

// Color index 0 retains the static value. Changes are frame-local so a
// continuously interpolated color cannot grow an unbounded intern table.
func (t *Sheet) color(c, base string) float32 {
	if c == base {
		return 0
	}
	if n := len(t.Colors); n > 0 && t.Colors[n-1] == c {
		return float32(n)
	}
	t.Colors = append(t.Colors, c)
	return float32(len(t.Colors))
}

// A frame may change hundreds of independent colors. Put canonical
// #rrggbbaa ramps in the same transfer as the vector commands. The
// first other CSS token keeps the entire palette on the string path.
func (t *Sheet) packPalette() {
	n := len(t.Colors)
	if n < 32 || len(t.data)+4*n > 16<<20 {
		return
	}
	buf := t.data
	for _, color := range t.Colors {
		if len(color) != 9 || strings.IndexAny(color, "ABCDEF") >= 0 {
			return
		}
		rgba, ok := motion.RGBA(color)
		if !ok {
			return
		}
		buf = append(buf, rgba[:]...)
	}
	t.data, t.RGBA, t.Colors = buf, n, nil
}

func words(dst []byte, v ...float32) []byte {
	for _, x := range v {
		dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(x))
	}
	return dst
}

// Each record starts with 15 float32 words: slot, order, alpha, 6 affine
// coefficients, width, height, 2 color indices, trace progress, op count.
// Path commands use engine.ShapeGeometry's opcodes and local coordinates.
func (t *Sheet) push(n *pose.Node, z int, f *Face, camera bool) bool {
	m := n.Transform
	// Only camera cues can change depth across this plane. Without a camera,
	// solving the four-corner homography can still leave a cancellation
	// residual around 1e-16. It is affine by construction.
	if camera && math.Abs(float64(m[6]*n.Width))+math.Abs(float64(m[7]*n.Height)) > 1e-10 || n.Text != "" || n.Width <= 0 || n.Height <= 0 {
		return false
	}
	fill, stroke := f.paint(n.Style)
	progress := float32(0)
	var ops [][]float32
	if f.Ink != nil {
		if len(n.Motion) != 1 || stroke != "transparent" {
			return false
		}
		a := n.Motion[0]
		progress = float32(engine.TraceProgress(a, store.Num(a["r"], 0)))
	} else if n.Geometry != nil {
		if n.Geometry.Open != f.Open {
			return false
		}
		ops = n.Geometry.Ops
	}
	t.data = words(t.data, float32(n.Slot), float32(z), n.Alpha, m[0], m[1], m[2], m[3], m[4], m[5], n.Width, n.Height, t.color(fill, f.Fill), t.color(stroke, f.Stroke), progress, float32(len(ops)))
	for _, op := range ops {
		t.data = words(t.data, op...)
	}
	t.Count++
	return len(t.data) <= 16<<20
}
