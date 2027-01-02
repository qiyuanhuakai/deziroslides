package engine

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Surface is an immutable, ordered paint list. Each comparison pane has an
// independent projection and timebase. No document resources are decoded
// by the sampler. The paint adapter chooses when to load fonts and images.
type Surface struct {
	Authored      State                 `json:"-"`
	Sample        Frame                 `json:"-"`
	Geo           *Geometry             `json:"-"`
	Scene         string                `json:"scene"`
	Step          int                   `json:"step"`
	Time          float64               `json:"time"`
	Width         float64               `json:"width"`
	Height        float64               `json:"height"`
	Background    string                `json:"background"`
	Camera        bool                  `json:"camera"`
	CameraState   Object                `json:"cameraState"`
	Settings      Object                `json:"settings,omitempty"`
	Misses        [][2]string           `json:"misses,omitempty"`
	Nodes         []PaintNode           `json:"nodes"`
	Composites    []Object              `json:"composites,omitempty"`
	EventRules    []Object              `json:"-"`
	Events        []Object              `json:"events,omitempty"`
	Controls      []Object              `json:"controls,omitempty"`
	Variables     Object                `json:"variables,omitempty"`
	Highlights    []Object              `json:"highlights,omitempty"`
	Mode          string                `json:"frameMode,omitempty"`
	Layout        Layout                `json:"layout,omitempty"`
	Panes         []Pane                `json:"panes,omitempty"`
	Issues        []string              `json:"issues,omitempty"`
	Matches       []Object              `json:"matches,omitempty"`
	Placement     Object                `json:"placement,omitempty"`
	DragSpace     map[string][4]float64 `json:"dragSpace,omitempty"`
	GroupPivots   map[string]Point      `json:"groupPivots,omitempty"`
	Edits         Object                `json:"edits,omitempty"`
	TimelineProbe map[string]Object     `json:"timelineProbe,omitempty"`
	Preview       Object                `json:"preview,omitempty"`
}
type Comparison struct {
	ID        string  `json:"id"`
	Reference string  `json:"reference"`
	Fraction  float32 `json:"fraction"`
}
type PaintNode struct {
	ID             string      `json:"id"`
	Source         string      `json:"source"`
	Parents        []string    `json:"parents,omitempty"`
	Kind           string      `json:"kind"`
	Z              int64       `json:"z"`
	Alpha          float64     `json:"alpha"`
	Box            Box         `json:"box"`
	Width          float64     `json:"width,omitempty"`
	Height         float64     `json:"height,omitempty"`
	Style          Object      `json:"style,omitempty"`
	Detail         string      `json:"detail,omitempty"`
	Text           string      `json:"text,omitempty"`
	Object         Object      `json:"object"`
	Projected      *Projection `json:"projection,omitempty"`
	Wire           *Wire       `json:"wire,omitempty"`
	Comparison     *Comparison `json:"comparison,omitempty"`
	ComparisonOnly bool        `json:"comparisonOnly,omitempty"`
	Plot           *DataPlot   `json:"plot,omitempty"`
	Chart          string      `json:"chart,omitempty"`
	Spawn          Object      `json:"spawn,omitempty"`
	Origin         *PaintNode  `json:"-"`
	Blur           float64     `json:"blur,omitempty"`
	Motion         []Object    `json:"motion,omitempty"`
}

func (p *Projection) Quad() [4]Point {
	q := p.Corners
	if p.Offset != (Point{}) {
		for i := range q {
			q[i][0] += p.Offset[0]
			q[i][1] += p.Offset[1]
		}
	}
	return q
}
func orderKey(o Object, depth float64, pos int) int64 {
	if o["type"] == "edge" && truth(obj(o["x-anchor"])["behind"]) {
		return int64(-1e9 + pos)
	}
	if truth(o["x-screenFixed"]) {
		return 2147483100 + int64(pos)
	}
	return int64(clamp(1e9+math.Floor(depth*10000+.5)+float64(pos), 0, 21e8))
}
func (d *Deck) stageFrame(i int, f Frame, flat bool) (Frame, Object) {
	meta := Meta(d.Plan)
	sid, _ := Address(d.Plan, i)
	info := Scene(d.Plan, sid)
	settings := f.Spatial
	if settings == nil {
		settings = obj(or(info["spatial"], meta["x-spatial"]))
	}
	if truth(settings["parallax"]) && f.Parallax == nil && !flat {
		x, y := num(f.State.Camera["tiltX"], 0), num(f.State.Camera["tiltY"], 0)
		if x != 0 || y != 0 {
			f.Parallax = []float64{y * 1.5, -x * 1.5}
		}
	}
	if layers := list(or(info["layers"], meta["x-layers"])); len(layers) > 0 {
		flags := make(Object, len(layers))
		for _, raw := range layers {
			l := obj(raw)
			flags[str(l["id"])] = l["visible"] != false
		}
		for k, v := range f.Layers {
			flags[k] = v
		}
		f.Layers = flags
	}
	return f, settings
}
func (d *Deck) frameBackground(i int, f Frame) string {
	if f.Background != "" {
		return f.Background
	}
	if i >= 0 && i < len(d.Plan.Stops) && d.Plan.Stops[i].Background != "" {
		return d.Plan.Stops[i].Background
	}
	return str(or(Meta(d.Plan)["x-background"], "#fff"))
}
func hasCamera(c Object, w, h float64) bool {
	return math.Abs(num(c["zoom"], 1)-1) > .001 || math.Abs(num(c["x"], w*.5)-w*.5) > .1 || math.Abs(num(c["y"], h*.5)-h*.5) > .1 || truth(c["tiltX"]) || truth(c["tiltY"]) || truth(c["roll"])
}
func rows(a any) []Object {
	values := list(a)
	if len(values) == 0 {
		return nil
	}
	out := make([]Object, len(values))
	for i, v := range values {
		out[i] = obj(v)
	}
	return out
}

func lastMotion(m []Object, kind string, started bool) Object {
	for i := len(m) - 1; i >= 0; i-- {
		if obj(m[i]["a"])["kind"] == kind && (!started || !truth(m[i]["future"])) {
			return m[i]
		}
	}
	return nil
}
func DetailLevel(size float64, z Object, prior string) string {
	start, end := num(z["labelAt"], 60), num(z["detailAt"], 160)
	gap := min((end-start)/2, max(0, num(z["hysteresis"], 4)))
	switch prior {
	case "overview":
		start += gap
		end += gap
	case "label":
		start -= gap
		end += gap
	case "detail":
		start -= gap
		end -= gap
	}
	if size < start {
		return "overview"
	}
	if size < end {
		return "label"
	}
	return "detail"
}

var countPattern = regexp.MustCompile(`<[^>]*>|[-+−]?[0-9][0-9,]*(?:\.[0-9]+)?`)

func fixed(v float64, digits int) string {
	if v == 0 {
		v = 0
	}
	return strconv.FormatFloat(v, 'f', min(18, max(0, digits)), 64)
}
func countText(s string, m Object) string {
	a := obj(m["a"])
	r := num(m["r"], 1)
	if r >= 1 {
		return s
	}
	return countPattern.ReplaceAllStringFunc(s, func(original string) string {
		if original[0] == '<' {
			return original
		}
		x, err := strconv.ParseFloat(strings.ReplaceAll(strings.Replace(original, "−", "-", 1), ",", ""), 64)
		if err != nil || !finite(x) {
			return original
		}
		_, frac, _ := strings.Cut(original, ".")
		value := fixed(mix(num(a["fromValue"], 0), x, r), int(num(a["precision"], float64(len(frac)))))
		if strings.Contains(original, ",") {
			whole, _, _ := strings.Cut(value, ".")
			offset := 0
			if value[0] == '-' {
				offset = 1
			}
			for i := len(whole) - 3; i > offset; i -= 3 {
				value = value[:i] + "," + value[i:]
			}
		}
		return value
	})
}

// RetirePaint returns cleared top-level lists and lookup tables after the
// adapter has detached its output. A live surface (including a particle
// source or delta base) must never be retired. Child views own their lists.
func (d *Deck) RetirePaint(f *Surface) {
	if f == nil {
		return
	}
	if f.Geo != nil && len(f.Geo.Objects) > 0 && len(f.Geo.Objects) <= 1024 {
		d.projection.spare, d.projection.count = f.Geo.Objects, len(f.Geo.Objects)
		clear(d.projection.spare)
		f.Geo.Objects = nil
	}
	if cap(f.Nodes) == 0 || cap(f.Nodes) > 1024 {
		return
	}
	clear(f.Nodes[:cap(f.Nodes)])
	d.spareNodes, f.Nodes = f.Nodes[:0], nil
}

// Keep one cleared list for a similarly sized frame, never a large scene's
// reference array for the rest of a small presentation.
func (d *Deck) paintList(n int) []PaintNode {
	a := d.spareNodes
	d.spareNodes = nil
	if a != nil && cap(a) >= n && cap(a) <= 2*n {
		return a
	}
	return make([]PaintNode, 0, n)
}
func (d *Deck) paint(i int, f Frame, opts Object, scale float64, past func(lag float64) Frame) *Surface {
	d.paintGeneration++
	defer d.expireCharts()
	w, h := d.Width, d.Height
	flat := truth(opts["flat"])
	if !f.Constrained {
		f = constrain(f, d.localIndex(i), w, h)
	}
	f, settings := d.stageFrame(i, f, flat)
	scene, _ := Address(d.Plan, i)
	var origins map[*Track]*PaintNode
	geo := project(f, w, h, flat, func(track *Track) Point {
		point, origin := d.spawnOrigin(i, track, flat, opts)
		if origin != nil {
			if origins == nil {
				origins = make(map[*Track]*PaintNode)
			}
			origins[track] = origin
		}
		return point
	}, &d.projection)
	def := Scene(d.Plan, scene)
	state := f.State
	out := &Surface{Authored: d.State(i), Sample: f, Geo: geo, Scene: scene, Step: i, Time: f.Time, Width: w, Height: h, Settings: settings, Background: d.frameBackground(i, f), CameraState: state.Camera, Camera: hasCamera(state.Camera, w, h), Controls: rows(def["controls"]), Nodes: d.paintList(len(state.Order))}
	if f.Mix != nil {
		out.Misses = f.Mix.Misses
	}
	stop := documentStep(d.Plan, i)
	if i >= 0 && i < len(d.Plan.Stops) {
		stop = d.Plan.Stops[i].StepID
	}
	out.EventRules = EventsAt(def, stop)
	for _, e := range out.EventRules {
		out.Events = append(out.Events, obj(e["on"]))
	}
	comparisons := false
	for _, id := range state.Order {
		o := state.Elements[id]
		if o == nil || o["type"] == "group" {
			continue
		}
		n := PaintNode{ID: id, Object: o, Kind: str(or(o["x-kind"], o["type"])), Style: obj(o["style"]), Motion: f.Motion[id]}
		depth := 0.
		if o["type"] == "edge" {
			link := geo.Wire(f, o, w, h)
			if link == nil {
				continue
			}
			n.Kind, n.Wire, n.Alpha, n.Box, n.Text = "edge", link, link.Alpha, link.Box, str(o["label"])
			n.Style = merge(n.Style, Object{"strokeWidth": link.Width})
		} else {
			p := geo.Objects[id]
			if p == nil || p.Alpha <= 0 {
				continue
			}
			n.Projected, n.Box, n.Alpha, depth = p, p.Box, p.Alpha, p.Depth
			n.Width, n.Height = num(o["w"], 1), num(o["h"], 1)
			if n.Width == 0 {
				n.Width = 1
			}
			if n.Height == 0 {
				n.Height = 1
			}
			if p.Back {
				n.Kind, n.Text = str(o["type"]), str(o["backContent"])
			} else {
				n.Text = str(or(o["content"], o["text"]))
				if obj(o["x-dataset"]) != nil {
					n.Plot = chartMotion(o, n.Motion)
					if n.Plot != nil && (len(n.Plot.Items) == 0 || n.Kind == "table" && n.Plot.Pos.Table >= 1) {
						n.Plot = nil
					}
					if n.Plot == nil && n.Kind == "chart" {
						n.Chart = d.chart(o, n.Motion, truth(opts["accessibleCharts"]))
					}
				}
				if z := obj(o["x-semanticZoom"]); z != nil && !flat {
					previous := obj(obj(opts["detailLevels"])[scene])
					level := DetailLevel(max(p.Box[2], p.Box[3])*scale, z, str(previous[id]))
					n.Detail = level
					if z[level] == false {
						n.Alpha = 0
					}
					if v, ok := z[level].(string); ok {
						n.Text = v
					}
				}
				if m := lastMotion(n.Motion, "count", false); m != nil && n.Text != "" {
					n.Text = countText(n.Text, m)
				}
			}
			if truth(o["x-slice"]) {
				if f.Quality >= 3 || settings["transparency"] == false {
					if alpha := num(o["opacity"], 1); alpha != 0 {
						n.Alpha /= alpha
					}
				} else if !has(o, "opacity") {
					n.Alpha *= .56
				}
			}
			if !flat && f.Quality == 0 && truth(settings["depthOfField"]) && !slices.Contains(list(settings["focusIds"]), any(id)) && !truth(o["x-screenFixed"]) && (o["type"] != "text" || truth(o["x-kind"]) && !oneOf(o["x-kind"], "markdown", "equation", "code")) {
				n.Blur = min(7, math.Abs(p.Depth-num(settings["focusZ"], 0))/120)
			}
			if m := lastMotion(n.Motion, "compare", true); m != nil {
				a := obj(m["a"])
				key := str(entry(ids(a["to"]), 0))
				n.Comparison = &Comparison{ID: str(a["id"]), Reference: key, Fraction: float32(unit(num(m["r"], 0) * num(a["pivot"], .5)))}
				comparisons = true
			}
		}
		for parent := str(o["parentId"]); parent != "" && len(n.Parents) < 100 && !slices.Contains(n.Parents, parent); parent = str(state.Elements[parent]["parentId"]) {
			n.Parents = append(n.Parents, parent)
		}
		if len(origins) > 0 && n.Wire == nil {
			fx := f.FX[id]
			for _, parent := range n.Parents {
				if fx["spawn"] != nil {
					break
				}
				fx = f.FX[parent]
			}
			if t, ok := fx["spawn"].(*Track); ok && origins[t] != nil {
				n.Origin = origins[t]
				n.Spawn = merge(obj(t.Anim["source"]), Object{"progress": fx["progress"], "key": n.Origin.Source})
			}
		}
		slices.Reverse(n.Parents)
		sourceID, owner := id, scene
		if f.Mix != nil && f.Mix.Prev[id] != "" {
			sourceID, owner = f.Mix.Prev[id], ""
			if i > 0 && i <= len(d.Plan.Stops) {
				owner = d.Plan.Stops[i-1].SceneID
			}
		}
		n.Source = owner + "/" + sourceID
		n.Z = orderKey(o, depth, len(out.Nodes))
		out.Nodes = append(out.Nodes, n)
	}
	if !slices.IsSortedFunc(out.Nodes, compareZ) {
		slices.SortStableFunc(out.Nodes, compareZ)
	}
	if comparisons {
		byID := map[string]*PaintNode{}
		for j := range out.Nodes {
			n := &out.Nodes[j]
			byID[n.ID] = n
		}
		for _, n := range out.Nodes {
			if c := n.Comparison; c != nil {
				if ref := byID[c.Reference]; ref != nil && ref.ID != n.ID {
					ref.ComparisonOnly = true
				} else {
					c.Reference = ""
				}
			}
		}
	}
	out.Composites = d.composites(i, f, def, geo, flat, past)
	if truth(opts["preview"]) {
		out.Matches = d.matches(i)
	}
	if truth(opts["handles"]) {
		out.handles(flat)
	}
	if req := obj(opts["placement"]); req != nil {
		out.placement(req)
	}
	return out
}
func compareZ(a, b PaintNode) int { return cmp.Compare(a.Z, b.Z) }
func (d *Deck) composites(i int, f Frame, def Object, geo *Geometry, flat bool, past func(float64) Frame) []Object {
	var groups []Object
	var history map[float64]*Geometry
	for _, raw := range list(def["composites"]) {
		group := obj(raw)
		effects := []any{}
		for _, effect := range list(group["effects"]) {
			fx := obj(effect)
			if fx["enabled"] == false {
				continue
			}
			if fx["kind"] == "motionBlur" && past != nil && num(f.Clock["stepMs"], 0) > 0 {
				id := str(or(fx["driverId"], entry(list(group["targets"]), 0)))
				if g := geo.Objects[id]; g != nil {
					lag := min(num(f.Clock["stepMs"], 0), num(fx["shutterMs"], 50))
					if history == nil {
						history = make(map[float64]*Geometry)
					}
					prev := history[lag]
					if prev == nil {
						u, _ := d.stageFrame(i, past(lag), flat)
						prev = Project(u, d.Width, d.Height, flat, nil)
						history[lag] = prev
					}
					if p := prev.Objects[id]; p != nil {
						a, b := p.At(.5, .5), g.At(.5, .5)
						dx, dy := a[0]-b[0], a[1]-b[1]
						k := min(1, 256/max(1, math.Hypot(dx, dy)))
						fx = merge(fx, Object{"dx": dx * k, "dy": dy * k})
						if f.Quality != 0 {
							fx["samples"] = min(4, num(fx["samples"], 8))
						}
					}
				}
			}
			effects = append(effects, fx)
		}
		groups = append(groups, Object{"id": group["id"], "targets": group["targets"], "effects": effects})
	}
	return groups
}
