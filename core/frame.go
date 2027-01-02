package core

import (
	"context"
	"sort"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/expr"
	"github.com/qiyuanhuakai/deziroslides/core/motion"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
)

// Inputs contains only declared public controls and already verified reaction
// states. A missing handler uses the saved, in-document fallback.
type Inputs struct {
	Controls  Object                     `json:"controls,omitempty"`
	Reactions map[string]reaction.Result `json:"reactions,omitempty"`
}

// Frame is an immutable view. It never retains the provider or the engine.
// Keep a Frame across a jump or even after the scene has been closed.
type Frame struct {
	c           *compiled
	step, count int
	t           float64
	vars        Object
	override    map[Target]any
}

func (c *compiled) frame(ctx context.Context, step, count int, t float64, in *Inputs) (Frame, error) {
	if err := ctx.Err(); err != nil {
		return Frame{}, err
	}
	f := Frame{c: c, step: step, count: count, t: t}
	if in == nil {
		in = &Inputs{}
	}
	if len(c.doc.Controls)+len(c.doc.Bindings)+len(c.doc.Handlers)+len(in.Controls)+len(in.Reactions) == 0 {
		return f, nil
	}
	f.vars = Object{}
	for id, s := range c.doc.Controls {
		f.vars[id] = s.Default
	}
	for id, value := range in.Controls {
		s, ok := c.doc.Controls[id]
		if !ok {
			return Frame{}, invalid(id, "unknown control")
		}
		if err := s.ValidateAt(id, value); err != nil {
			return Frame{}, err
		}
		if n, ok := contract.Number(value); ok {
			value = n
		}
		f.vars[id] = value
	}
	f.override = map[Target]any{}
	budget := 1000000
	ec := expr.Context{Vars: f.vars, Clock: Object{"step": float64(step), "progress": t, "event": float64(count)}, Budget: &budget}
	for i, b := range c.doc.Bindings {
		if i%256 == 0 {
			if err := ctx.Err(); err != nil {
				return Frame{}, err
			}
		}
		v, err := expr.Evaluate(b.Expr, ec)
		if err != nil {
			return Frame{}, invalid(b.Target.Entity, "invalid expression: "+err.Error())
		}
		if !c.members[b.Target.Entity].valid(b.Target, v) {
			return Frame{}, invalid(b.Target.Entity, "binding result outside target domain")
		}
		f.override[b.Target] = v
	}
	left := len(in.Reactions)
	for _, h := range c.doc.Handlers {
		r := h.Initial
		if next, ok := in.Reactions[h.ID]; ok {
			left--
			r = next
		}
		err := h.Visit(r, func(id, field string, v any) {
			if field == "label" {
				field = "text"
			}
			f.override[Target{Entity: id, Field: field}] = v
		})
		if err != nil {
			return Frame{}, err
		}
	}
	if left > 0 {
		return Frame{}, invalid("reactions", "unknown handler")
	}
	return f, nil
}

func (f Frame) Step() int         { return f.step }
func (f Frame) Progress() float64 { return f.t }
func (f Frame) EventCount() int   { return f.count }
func (f Frame) Milestone() string {
	if f.step == 0 {
		return ""
	}
	return f.c.doc.Stops[f.step-1].ID
}
func (f Frame) LastEvent() string {
	if f.count == 0 {
		return ""
	}
	return f.c.doc.Events[f.count-1].ID
}
func (f Frame) Control(id string) (any, bool) { v, ok := f.vars[id]; return v, ok }
func (f Frame) Active(id string) bool         { return f.c.members[id].active(f.count) }
func (f Frame) IDs() []string {
	ids := make([]string, 0, len(f.c.order))
	for _, id := range f.c.order {
		if f.Active(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// Sample interpolates with the starting key's curve, in both directions.
func (tr Track) sample(t float64) any {
	keys := tr.Keys
	if t >= 1 {
		return keys[len(keys)-1].Value
	}
	i := sort.Search(len(keys), func(i int) bool { return keys[i].T > t })
	if i == 0 {
		return keys[0].Value
	}
	a, b := keys[i-1], keys[i]
	if t == a.T || a.Ease == "hold" {
		return a.Value
	}
	r := motion.Curve(Object{"ease": a.Ease}, (t-a.T)/(b.T-a.T), true)
	if tr.Target.Field == "fill" || tr.Target.Field == "stroke" {
		return motion.ColorMix(a.Value.(string), b.Value.(string), r)
	}
	if x, ok := a.Value.(float64); ok {
		return x + (b.Value.(float64)-x)*r
	}
	return a.Value
}

func (f Frame) last(h []revision) (any, bool) {
	i := sort.Search(len(h), func(i int) bool { return h[i].stop > f.step || h[i].stop == f.step && h[i].event > f.count })
	if i == 0 {
		return nil, false
	}
	x := h[i-1]
	if tr := x.track; tr != nil {
		if f.step == x.stop {
			return tr.sample(f.t), true
		}
		return tr.Keys[len(tr.Keys)-1].Value, true
	}
	return x.value, true
}

func (f Frame) delta(m *member, t Target) (any, bool) {
	if v, ok := f.override[t]; ok {
		return v, true
	}
	return f.last(m.history[t])
}

func (f Frame) Cell(id, row, column string) (any, bool) {
	t := Target{Entity: id, Row: row, Column: column}
	m := f.c.members[id]
	if !m.active(f.count) || m.cells == nil {
		return nil, false
	}
	if v, ok := f.delta(m, t); ok {
		return v, true
	}
	v, ok := m.cells[t]
	return v, ok
}
func (f Frame) Relation(id string) (Relation, bool) {
	v, _ := f.last(f.c.relations[id])
	r, ok := v.(Relation)
	return r, ok && f.Active(r.From) && f.Active(r.To)
}
func (f Frame) Relations() []Relation {
	var out []Relation
	for _, id := range contract.Sorted(f.c.relations) {
		if r, ok := f.Relation(id); ok {
			out = append(out, r)
		}
	}
	return out
}
func (f Frame) Range(id string) (Span, bool) {
	m := f.c.members[id]
	if !m.active(f.count) {
		return Span{}, false
	}
	v, _ := f.delta(m, Target{Entity: id, Field: "span"})
	r, ok := v.(Span)
	return r, ok
}
func (f Frame) Selected(id string) bool {
	m := f.c.members[id]
	if !m.active(f.count) {
		return false
	}
	v, _ := f.delta(m, Target{Entity: id, Field: "selected"})
	return v == true
}

func (f Frame) Mark(id, key string) (batch.Mark, bool) {
	m := f.c.members[id]
	if !m.active(f.count) || m.layer == nil {
		return batch.Mark{}, false
	}
	b, ok := m.layer.Lookup(key)
	if !ok {
		return batch.Mark{}, false
	}
	return f.sampleMark(m, id, b), true
}

// MarkAt is for ordered draw passes. No per-frame key table or expanded
// object list is needed, including when only a few members have changed.
func (f Frame) MarkAt(id string, i int) (batch.Mark, bool) {
	m := f.c.members[id]
	if !m.active(f.count) || m.layer == nil {
		return batch.Mark{}, false
	}
	b := m.layer.At(i)
	if b.Key == "" {
		return b, false
	}
	return f.sampleMark(m, id, b), true
}
func (f Frame) LayerVisible(id string) (bool, float64) {
	m := f.c.members[id]
	if !m.active(f.count) || m.layer == nil {
		return false, 0
	}
	visible := !m.hidden
	opacity := 1.
	if v, ok := f.delta(m, Target{Entity: id, Field: "visible"}); ok {
		visible = v == true
	}
	if v, ok := f.delta(m, Target{Entity: id, Field: "opacity"}); ok {
		opacity, _ = contract.Number(v)
	}
	return visible, opacity
}
func (f Frame) sampleMark(m *member, id string, b batch.Mark) batch.Mark {
	if m.hidden || len(m.history[Target{Entity: id, Field: "visible"}]) > 0 || len(m.history[Target{Entity: id, Field: "opacity"}]) > 0 || len(f.override) > 0 {
		visible, op := f.LayerVisible(id)
		if !visible {
			op = 0
		}
		b = f.sampleMember(m, id, b)
		b.Opacity *= op
		return b
	}
	return f.sampleMember(m, id, b)
}
func (f Frame) sampleMember(m *member, id string, b batch.Mark) batch.Mark {
	fields := m.markFields[b.Key]
	if len(fields) == 0 && len(f.override) == 0 {
		return b
	}
	visible := true
	apply := func(t Target) {
		v, ok := f.delta(m, t)
		if !ok {
			return
		}
		n, _ := contract.Number(v)
		switch t.Field {
		case "x":
			b.X = n
		case "y":
			b.Y = n
		case "endX":
			b.EndX = n
		case "endY":
			b.EndY = n
		case "width":
			b.Width = n
		case "height":
			b.Height = n
		case "fill":
			b.Fill, _ = v.(string)
		case "label":
			b.Label, _ = v.(string)
		case "radius":
			b.Width, b.Height = 2*n, 2*n
		case "opacity":
			b.Opacity = n
		case "visible":
			visible = v != false
		}
	}
	if len(f.override) > 0 {
		for _, k := range []string{"x", "y", "endX", "endY", "width", "height", "fill", "label", "radius", "opacity", "visible"} {
			apply(Target{Entity: id, Field: k, Key: b.Key})
		}
	} else {
		for _, t := range fields {
			apply(t)
		}
	}
	if !visible {
		b.Opacity = 0
	}
	return b
}

// Pose exposes only immutable scalars. Path vertices and grid axes need
// copying only once when the viewer prepares the scene.
type Pose struct {
	ID, Kind, Role, Text, Fill, Stroke, Font, Align, Resource             string
	X, Y, Width, Height, Rotation, StrokeWidth, Radius, FontSize, Opacity float64
	Bold, Visible, Selected                                               bool
	Value                                                                 any
	Count                                                                 int
}

func (f Frame) Pose(id string) (Pose, bool) {
	m := f.c.members[id]
	if !m.active(f.count) || m.entity == nil {
		return Pose{}, false
	}
	e := m.entity
	p := Pose{ID: id, Kind: e.Kind, Role: e.Role, Text: e.Text, Fill: e.Fill, Stroke: e.Stroke, Font: e.Font, Align: e.Align, Resource: e.Resource,
		X: e.X, Y: e.Y, Width: e.Width, Height: e.Height, Rotation: e.Rotation, StrokeWidth: e.StrokeWidth, Radius: e.Radius, FontSize: e.FontSize,
		Opacity: 1, Bold: e.Bold, Visible: e.Visible == nil || *e.Visible, Value: e.Value, Count: len(e.Points)}
	if e.Opacity != nil {
		p.Opacity = *e.Opacity
	}
	if len(m.history)+len(f.override) == 0 {
		return p, true
	}
	if m.cells == nil && len(f.override) == 0 {
		for t, revs := range m.history {
			if v, ok := f.last(revs); ok {
				p.set(t.Field, v)
			}
		}
	} else {
		for _, k := range []string{"x", "y", "width", "height", "rotation", "strokeWidth", "radius", "fontSize", "opacity", "text", "label", "visible", "fill", "stroke", "bold", "value", "selected", "count"} {
			if v, ok := f.delta(m, Target{Entity: id, Field: k}); ok {
				p.set(k, v)
			}
		}
	}
	return p, true
}
func (p *Pose) set(k string, v any) {
	n, _ := contract.Number(v)
	switch k {
	case "x":
		p.X = n
	case "y":
		p.Y = n
	case "rotation":
		p.Rotation = n
	case "width":
		p.Width = n
	case "height":
		p.Height = n
	case "strokeWidth":
		p.StrokeWidth = n
	case "radius":
		p.Radius = n
	case "fontSize":
		p.FontSize = n
	case "opacity":
		p.Opacity = n
	case "visible":
		p.Visible = v.(bool)
	case "selected":
		p.Selected = v.(bool)
	case "bold":
		p.Bold = v.(bool)
	case "fill":
		p.Fill = v.(string)
	case "stroke":
		p.Stroke = v.(string)
	case "text", "label":
		p.Text = v.(string)
	case "value":
		p.Value = v
	case "count":
		p.Count = int(min(n, 1e9))
	}
}
