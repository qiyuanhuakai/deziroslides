package compose

import (
	"cmp"
	"context"

	"math"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/motion"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
)

type builder struct {
	playback          O
	title, background string
	ctx               context.Context
	head              store.Snapshot
	scene             string
	old               O
	options           Options
	prior             *Binding
	binding           Binding
	report            Report
	width, height     float64
	lists             map[string][]any
	ids               map[string]map[string]O
	// Ordered sequence for deterministic selections across collections.
	elements []O
	byID     map[string]O
	first    map[string]string
	steps    map[string]O
	layers   map[string]batch.Layer
	commands []any
	assetIDs map[string]bool
	count    int
}

func newBuilder(ctx context.Context, h store.Snapshot, sid string, o Options, old *Binding, b Binding) *builder {
	w, height := store.Viewport(h.Doc)
	b.Values = O{}
	b.Datasets = map[string]string{}
	b.Baseline = map[string]O{}
	return &builder{
		ctx: ctx, head: h, scene: sid, old: store.Find(h.Doc, "scenes", sid), options: o, prior: old, binding: b, width: w, height: height,
		lists: map[string][]any{}, ids: map[string]map[string]O{}, steps: map[string]O{}, byID: map[string]O{}, first: map[string]string{}, layers: map[string]batch.Layer{},
	}
}

func validColor(c string) bool {
	if c == "" || c == "transparent" {
		return true
	}
	_, ok := motion.RGBA(c)
	return ok
}

func (x *builder) add(list string, node O) error {
	key := itemKey(list)
	id := store.Str(node[key])
	if id == "" || len(id) > 512 || strings.ContainsAny(id, "\x00\r\n") {
		return invalid(list, "stable member ID required")
	}
	if x.ids[list] == nil {
		x.ids[list] = map[string]O{}
	}
	if x.ids[list][id] != nil {
		return contract.Error("duplicate_key", id, "duplicate "+list+" member")
	}
	x.count++
	if x.count > maxRecords {
		return budget(list)
	}
	node[ownerKey] = x.binding.ID
	x.ids[list][id] = node
	x.lists[list] = append(x.lists[list], node)
	return nil
}
func (x *builder) step(id, title string, ms float64, enter bool) error {
	if ms < 0 || ms > 600000 || !contract.Label(title, 2048) {
		return invalid(id, "invalid stop")
	}
	step := O{"id": id, "title": title}
	if ms > 0 {
		step["minDurationMs"] = ms
	}
	if enter {
		step["enter"] = true
	}
	if err := x.add("steps", step); err != nil {
		return err
	}
	x.steps[id] = step
	return nil
}
func (x *builder) put(el O, when string) error {
	return x.putAt(el, when, 0)
}
func (x *builder) putAt(el O, when string, at float64) error {
	id := store.Str(el["id"])
	if x.byID[id] != nil {
		return contract.Error("duplicate_key", id, "the object ID is already in use")
	}
	x.byID[id] = el
	x.first[id] = when
	x.elements = append(x.elements, el)
	if when == "" {
		return x.add("elements", el)
	}
	if x.steps[when] == nil {
		return invalid(id, "declare the target step before the object")
	}
	return x.add("ops/"+when, O{"action": "create", "op_id": "create." + id, "element": el, "at": at})
}

func (x *builder) emit(i luaauthor.Item, values O) error {
	id := store.Str(i.Fields["id"])
	if i.Kind != "select" && !contract.Key(id) {
		return invalid("id", "a stable identifier is required")
	}
	switch i.Kind {
	case "step":
		var s struct {
			ID       string  `json:"id"`
			Title    string  `json:"title"`
			Duration float64 `json:"duration_ms"`
			Enter    bool    `json:"enter"`
		}
		if err := decode(i.Fields, &s); err != nil {
			return err
		}
		return x.step(s.ID, s.Title, s.Duration, s.Enter)
	case "parameter":
		var p Parameter
		if err := decode(i.Fields, &p); err != nil {
			return err
		}
		return x.parameter(p, values)
	case "motion":
		return x.animate(i)
	case "text", "formula", "shape", "path", "curve":
		var a primitive
		if err := decode(i.Fields, &a); err != nil {
			return err
		}
		el, err := a.element(i.Kind, x.width, x.height)
		if err != nil {
			return err
		}
		if err = x.put(el, i.Step); err != nil {
			return err
		}
		return x.bind(id, a.Bind)
	case "select":
		return x.selectMembers(i.Fields)
	case "batch":
		return x.batch(i)
	case "chart":
		return x.chart(i)
	case "component":
		return x.component(i)
	case "control":
		return x.control(i.Fields)
	case "event":
		return x.event(i.Fields)
	}
	return invalid(i.Kind, "unknown author operation")
}

func (x *builder) parameter(p Parameter, values O) error {
	if p.Mode == "" {
		p.Mode = "rebuild"
	}
	if p.Mode != "rebuild" || p.Default == nil || store.Has(x.binding.Values, p.ID) || p.Step != nil && *p.Step <= 0 {
		return invalid(p.ID, "use a unique rebuild parameter with a default, or declare a live control")
	}
	kind := p.Kind
	if kind == "color" {
		kind = "string"
	}
	if !slices.Contains([]string{"number", "integer", "boolean", "string"}, kind) {
		return invalid(p.ID, "unsupported parameter type")
	}
	schema := contract.Schema{Type: kind, Title: p.Label, Default: p.Default, Minimum: p.Min, Maximum: p.Max, Enum: p.Options}
	if kind == "string" {
		schema.MaxLength = contract.Ptr(1024)
	}
	if err := schema.Check(); err != nil {
		return err
	}
	v, ok := values[p.ID]
	if !ok {
		v = p.Default
	}
	if err := schema.ValidateAt(p.ID, v); err != nil {
		return err
	}
	if p.Kind == "color" && (!validColor(store.Str(v)) || !validColor(store.Str(p.Default))) {
		return invalid(p.ID, "invalid color")
	}
	x.binding.Parameters = append(x.binding.Parameters, p)
	x.binding.Values[p.ID] = v
	return nil
}

type primitive struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Role    string    `json:"role"`
	Tags    []string  `json:"tags"`
	Group   string    `json:"group"`
	X       *float64  `json:"x"`
	Y       *float64  `json:"y"`
	W       float64   `json:"w"`
	H       float64   `json:"h"`
	Width   float64   `json:"width"`
	Fill    string    `json:"fill"`
	Stroke  string    `json:"stroke"`
	Opacity *float64  `json:"opacity"`
	Radius  float64   `json:"radius"`
	Shape   string    `json:"shape"`
	Text    string    `json:"text"`
	Color   string    `json:"color"`
	Font    string    `json:"font"`
	Size    float64   `json:"font_size"`
	Weight  float64   `json:"weight"`
	Align   string    `json:"align"`
	Syntax  string    `json:"syntax"`
	Points  []float64 `json:"points"`
	Closed  bool      `json:"closed"`
	Fit     bool      `json:"fit"`
	Bind    O         `json:"bind"`
	Movable bool      `json:"movable"`
}

func coord(v *float64, d float64) float64 {
	if v == nil {
		return d
	}
	return *v
}

func (a primitive) element(kind string, w, h float64) (O, error) {
	if !contract.Label(a.Name, 1024) || !contract.Label(a.Group, 256) || !contract.Label(a.Role, 128) || len(a.Tags) > 64 || !contract.Label(a.Text, 1<<17) ||
		!contract.Label(a.Font, 256) || a.Opacity != nil && (*a.Opacity < 0 || *a.Opacity > 1) ||
		!validColor(a.Color) || !validColor(a.Fill) || !validColor(a.Stroke) ||
		math.Abs(coord(a.X, 0)) > 1e7 || math.Abs(coord(a.Y, 0)) > 1e7 || a.W < 0 || a.H < 0 || a.W > 1e5 || a.H > 1e5 || a.Width < 0 || a.Width > 1024 || a.Radius < 0 || a.Radius > 1e5 || a.Size < 0 || a.Size > 4096 || a.Weight < 0 || a.Weight > 1000 {
		return nil, invalid(a.ID, "invalid geometry, text, role or color")
	}
	style := O{}
	el := O{"id": a.ID, "style": style, "x": coord(a.X, w*.08), "y": coord(a.Y, h*.1), "w": cmp.Or(a.W, w*.84), "h": cmp.Or(a.H, h*.13)}
	if a.Name != "" {
		el["name"] = a.Name
	}
	if a.Role != "" {
		el["role"] = a.Role
	}
	if a.Group != "" {
		el["x-group"] = a.Group
	}
	if len(a.Tags) > 0 {
		for _, k := range a.Tags {
			if !contract.Label(k, 128) {
				return nil, invalid(a.ID, "invalid tag")
			}
		}
		el["x-tags"] = sliceOf(a.Tags)
	}
	if a.Opacity != nil {
		el["opacity"] = *a.Opacity
	}
	if a.Movable {
		el["x-movable"] = true
	}
	switch kind {
	case "text", "formula":
		el["type"] = "text"
		if kind == "formula" {
			if !slices.Contains([]string{"", "typst", "latex"}, a.Syntax) {
				return nil, invalid(a.ID, "use Typst or LaTeX")
			}
			el["type"] = "equation"
			el["source"] = a.Text
			el["data"] = O{"syntax": cmp.Or(a.Syntax, "typst"), "display": true}
		} else {
			el["content"] = a.Text
		}
		style["color"] = cmp.Or(a.Color, a.Fill, "#e3eefb")
		style["fontSize"] = cmp.Or(a.Size, 32.)
		style["fontWeight"] = cmp.Or(a.Weight, 500.)
		style["textAlign"] = cmp.Or(a.Align, "left")
		if a.Font != "" {
			style["fontFamily"] = a.Font
		}
	case "shape":
		el["type"] = "shape"
		el["shape"] = cmp.Or(a.Shape, "rect")
		if a.Text != "" {
			el["text"] = a.Text
		}
		style["bg"] = cmp.Or(a.Fill, "#4284e6")
		if a.Color != "" {
			style["color"] = a.Color
		}
		if a.Radius != 0 {
			style["radius"] = a.Radius
		}
		if a.Stroke != "" {
			style["border"] = a.Stroke
			style["borderWidth"] = cmp.Or(a.Width, 2.)
		}
	case "curve", "path":
		el["type"] = "shape"
		el["shape"] = "freeform"
		style["bg"] = cmp.Or(a.Fill, "transparent")
		style["border"] = cmp.Or(a.Stroke, "#61dafb")
		style["borderWidth"] = cmp.Or(a.Width, 3.)
		if err := geometry(el, a, w, h, kind == "curve"); err != nil {
			return nil, err
		}
	default:
		return nil, invalid(kind, "unknown primitive")
	}
	return el, nil
}

// Paths use document coordinates. The sampled mathematical curve uses an
// upward Y axis, a half-open closed interval and a single uniform scale.
func geometry(el O, a primitive, w, h float64, curve bool) error {
	n := len(a.Points)
	if n < 4 || n%2 != 0 || n > 65536 || a.Closed && n < 6 {
		return invalid(a.ID, "expected xy pairs")
	}
	left, top, right, bottom := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := 0; i < n; i += 2 {
		x, y := a.Points[i], a.Points[i+1]
		if math.Abs(x) > 1e7 || math.Abs(y) > 1e7 {
			return invalid(a.ID, "coordinate out of range")
		}
		left, top, right, bottom = min(left, x), min(top, y), max(right, x), max(bottom, y)
	}
	dx, dy := right-left, bottom-top
	if max(dx, dy) < 1e-10 {
		return invalid(a.ID, "zero-length path")
	}
	scale := 1.
	x, y := coord(a.X, 0)+left, coord(a.Y, 0)+top
	if curve || a.Fit {
		boxW, boxH := cmp.Or(a.W, w*.84), cmp.Or(a.H, h*.82)
		scale = 1 / math.Max(dx/boxW, dy/boxH)
		x = coord(a.X, (w-boxW)/2) + (boxW-dx*scale)*.5
		y = coord(a.Y, (h-boxH)/2) + (boxH-dy*scale)*.5
	}
	ew, eh := max(1., dx*scale), max(1., dy*scale)
	x -= (ew - dx*scale) * .5
	y -= (eh - dy*scale) * .5
	pts := make([]any, 0, n/2)
	for i := 0; i < n; i += 2 {
		px, py := a.Points[i]-left, a.Points[i+1]-top
		if curve {
			py = dy - py
		}
		pts = append(pts, O{"x": min(1., max(0., .5+(px-dx/2)*scale/ew)), "y": min(1., max(0., .5+(py-dy/2)*scale/eh))})
	}
	el["x"], el["y"], el["w"], el["h"] = x, y, ew, eh
	el["appearance"] = O{"geometry": O{"points": pts, "closed": a.Closed}}
	return nil
}

func (x *builder) animate(i luaauthor.Item) error {
	var a struct {
		ID        string   `json:"id"`
		Kind      string   `json:"kind"`
		At        float64  `json:"at_ms"`
		Duration  float64  `json:"duration_ms"`
		Ease      string   `json:"ease"`
		Property  string   `json:"property"`
		Keys      []any    `json:"keys"`
		Amount    *float64 `json:"amount"`
		Reverse   bool     `json:"reverse"`
		Direction string   `json:"direction"`
		Color     string   `json:"color"`
	}
	if err := decode(i.Fields, &a); err != nil {
		return err
	}
	if el := x.byID[i.Target]; el == nil {
		return invalid(i.Target, "target not created by this binding")
	}
	when := i.Step
	if when == "" {
		when = x.binding.ID + ".enter"
		if x.steps[when] == nil {
			if err := x.step(when, "", 0, true); err != nil {
				return err
			}
			x.steps[when]["autoMotion"] = true
		}
	}
	if x.steps[when] == nil {
		return invalid(when, "unknown step")
	}
	duration := cmp.Or(a.Duration, 600.)
	action := O{"id": a.ID, "kind": a.Kind, "version": 1., "targets": []any{i.Target}, "at": a.At, "durationMs": duration, "ease": cmp.Or(a.Ease, "linear")}
	if a.Amount != nil {
		action["amount"] = *a.Amount
	}
	if a.Property != "" {
		action["property"] = a.Property
	}
	if a.Keys != nil {
		action["keys"] = a.Keys
	}
	if a.Reverse {
		action["reverse"] = true
	}
	if a.Color != "" {
		action["color"] = a.Color
	}
	if a.Direction != "" {
		action["direction"] = a.Direction
	}
	if len(x.report.Samples) < 24 {
		for _, t := range []float64{a.At, a.At + duration*.5, a.At + duration} {
			x.report.Samples = append(x.report.Samples, Frame{x.scene, when, t})
		}
	}
	return x.add("motion/"+when, action)
}

func (x *builder) bind(id string, b O) error {
	for _, field := range contract.Sorted(b) {
		raw := b[field]
		if str, ok := raw.(string); ok {
			tree, err := batch.Formula(str)
			if err != nil {
				return err
			}
			raw = variableExpr(tree)
		}
		if !x.localExpr(raw) {
			return invalid(field, "use local controls and scalar expressions only")
		}
		if err := x.add("bindings", O{"id": id + "." + field, "targetId": id, "property": field, "expr": raw}); err != nil {
			return err
		}
	}
	return nil
}

func variableExpr(tree any) any {
	if t := store.Obj(tree); t != nil {
		if k := store.Str(t["input"]); k != "" {
			return O{"var": k}
		}
		args := store.List(t["args"])
		for i, v := range args {
			args[i] = variableExpr(v)
		}
	}
	return tree
}
func (x *builder) localExpr(tree any) bool {
	switch t := tree.(type) {
	case string, bool, float64:
		return true
	case O:
		if id := store.Str(t["var"]); id != "" {
			return len(t) == 1 && x.ids["variables"][id] != nil
		}
		if len(t) != 2 || store.Str(t["op"]) == "" || store.List(t["args"]) == nil {
			return false
		}
		for _, v := range store.List(t["args"]) {
			if !x.localExpr(v) {
				return false
			}
		}
		return true
	}
	return false
}

func (x *builder) control(f O) error {
	var d struct {
		ID      string  `json:"id"`
		Label   string  `json:"label"`
		Kind    string  `json:"kind"`
		Default any     `json:"default"`
		Min     float64 `json:"min"`
		Max     float64 `json:"max"`
		Step    float64 `json:"step"`
	}
	if err := decode(f, &d); err != nil {
		return err
	}
	v := O{"id": d.ID, "initial": d.Default, "scope": "local"}
	c := O{"id": d.ID + ".ctrl", "kind": d.Kind, "label": cmp.Or(d.Label, d.ID), "variableId": d.ID}
	switch d.Kind {
	case "slider":
		n, ok := contract.Number(d.Default)
		if !ok || d.Min >= d.Max || n < d.Min || n > d.Max || d.Step <= 0 {
			return invalid(d.ID, "declare a numeric default, range and positive step")
		}
		v["type"] = "number"
		c["min"] = d.Min
		c["max"] = d.Max
		c["step"] = d.Step
	case "switch":
		if _, ok := d.Default.(bool); !ok {
			return invalid(d.ID, "expected boolean")
		}
		v["type"] = "boolean"
	default:
		return invalid(d.ID, "use slider or switch")
	}
	if err := x.add("variables", v); err != nil {
		return err
	}
	return x.add("controls", c)
}
func (x *builder) event(f O) error {
	var d struct {
		ID       string `json:"id"`
		On       string `json:"on"`
		Target   string `json:"target"`
		Variable string `json:"variable"`
		Value    any    `json:"value"`
	}
	if err := decode(f, &d); err != nil {
		return err
	}
	if x.byID[d.Target] == nil || x.ids["variables"][d.Variable] == nil || !x.localExpr(d.Value) || !slices.Contains([]string{"click", "activate", "hover", "drag"}, d.On) {
		return invalid(d.ID, "expected own trigger, target and control")
	}
	return x.add("events", O{"id": d.ID, "on": O{"type": d.On, "elementId": d.Target}, "actions": []any{O{"type": "setVariable", "variableId": d.Variable, "value": d.Value}}})
}
