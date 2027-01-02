package core

import (
	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/motion"
	"math"
	"slices"
)

func color(c string) bool      { _, ok := motion.RGBA(c); return ok }
func bound(x float64) bool     { return math.Abs(x) <= 1e7 }
func dimension(x float64) bool { return x > 0 && x <= 100000 }
func unit(x float64) bool      { return x >= 0 && x <= 1 }
func text(v any, n int) bool   { s, ok := v.(string); return ok && contract.Label(s, n) }
func scalar(v any) string {
	switch v.(type) {
	case bool:
		return "boolean"
	case string:
		if text(v, 65536) {
			return "string"
		}
	}
	if _, ok := contract.Number(v); ok {
		return "number"
	}
	return ""
}
func stringKeys(keys []string, labels []string) (map[string]int, error) {
	if len(keys) == 0 || len(keys) > 250000 || len(labels) != 0 && len(labels) != len(keys) {
		return nil, invalid("axis", "invalid axis length")
	}
	index := make(map[string]int, len(keys))
	for i, k := range keys {
		if _, ok := index[k]; ok || !contract.Key(k) || len(labels) > 0 && !contract.Label(labels[i], 1024) {
			return nil, invalid(k, "invalid axis key or label")
		}
		index[k] = i
	}
	return index, nil
}

// Members share their immutable payload, including paths and column data.
// Only fields that ever change need an associated history.
type member struct {
	entity        *Entity
	layer         *batch.Index
	hidden        bool
	rows, columns map[string]int
	first, last   int
	cells         map[Target]any
	history       map[Target][]revision
	markFields    map[string][]Target
}

func (m *member) active(n int) bool { return m != nil && n >= m.first && (m.last == 0 || n < m.last) }

func (m *member) initGrid(g *Grid) error {
	if !slices.Contains([]string{"number", "string", "boolean"}, g.Type) || len(g.Cells) > MaxEvents {
		return invalid(m.entity.ID, "invalid grid")
	}
	var err error
	if m.rows, err = stringKeys(g.Rows, g.RowLabels); err != nil {
		return err
	}
	if m.columns, err = stringKeys(g.Columns, g.ColumnLabels); err != nil {
		return err
	}
	if !m.viewOK(g.View) || !g.Style.valid() {
		return invalid(m.entity.ID, "invalid grid view or palette")
	}
	m.cells = make(map[Target]any, len(g.Cells))
	for _, cell := range g.Cells {
		k := Target{Entity: m.entity.ID, Row: cell.Row, Column: cell.Column}
		if _, ok := m.cells[k]; ok || !m.valid(k, cell.Value) {
			return invalid(k.Entity, "invalid or duplicate cell")
		}
		m.cells[k] = cell.Value
	}
	return nil
}

func (c *compiled) add(e *Entity, n int) error {
	if !MemberKey(e.ID) || c.members[e.ID] != nil || len(c.members) >= MaxEntities {
		return invalid(e.ID, "invalid or duplicate member")
	}
	if !contract.Label(e.Role, 256) || len(e.Tags) > 64 || !contract.Label(e.Font, 128) || !contract.Label(e.Text, 65536) || !slices.Contains([]string{"", "left", "right", "center"}, e.Align) || e.Value != nil && scalar(e.Value) == "" {
		return invalid(e.ID, "invalid member metadata")
	}
	for _, t := range e.Tags {
		if !contract.Label(t, 128) {
			return invalid(e.ID, "invalid tag")
		}
	}
	if !bound(e.X) || !bound(e.Y) || !bound(e.Rotation) || e.Width != 0 && !dimension(e.Width) || e.Height != 0 && !dimension(e.Height) || e.Radius != 0 && !dimension(e.Radius) || e.FontSize != 0 && !dimension(e.FontSize) || e.StrokeWidth != 0 && !dimension(e.StrokeWidth) || e.Opacity != nil && !unit(*e.Opacity) || e.Fill != "" && !color(e.Fill) || e.Stroke != "" && !color(e.Stroke) {
		return invalid(e.ID, "invalid geometry or appearance")
	}
	if (e.Kind == "image") != (e.Resource != "") || (e.Kind == "grid") != (e.Grid != nil) || (e.Kind == "path" || e.Kind == "line") != (len(e.Points) > 0) {
		return invalid(e.ID, "wrong payload for primitive")
	}
	if r := e.Crop; r != nil && (e.Kind != "image" || !unit(r.X) || !unit(r.Y) || !unit(r.Width) || !unit(r.Height) || r.Width == 0 || r.Height == 0 || r.X+r.Width > 1+1e-12 || r.Y+r.Height > 1+1e-12) {
		return invalid(e.ID, "invalid source crop")
	}
	m := &member{entity: e, first: n}
	switch e.Kind {
	case "text":
	case "image":
		if _, ok := c.doc.Resources[e.Resource]; !ok {
			return unavailable(e.ID, "missing image "+e.Resource)
		}
		c.used[e.Resource] = true
	case "line", "path":
		if len(e.Points) < 2 || len(e.Points) > MaxKeys || e.Kind == "line" && len(e.Points) != 2 {
			return invalid(e.ID, "invalid vertex count")
		}
		for _, p := range e.Points {
			if !bound(p.X) || !bound(p.Y) {
				return invalid(e.ID, "invalid point")
			}
		}
	case "circle", "rect", "ellipse":
	case "grid":
		if err := m.initGrid(e.Grid); err != nil {
			return err
		}
	default:
		return invalid(e.ID, "unknown primitive")
	}
	c.members[e.ID] = m
	c.order = append(c.order, e.ID)
	return nil
}

func (m *member) valid(t Target, x any) bool {
	if t.Row != "" || t.Column != "" {
		_, r := m.rows[t.Row]
		_, c := m.columns[t.Column]
		return r && c && t.Key == "" && t.Field == "" && (x == nil || scalar(x) == m.entity.Grid.Type)
	}
	if m.layer != nil && t.Key == "" {
		if t.Field != "visible" && t.Field != "opacity" {
			return false
		}
	} else if m.layer != nil {
		// Two aliases writing the same dimensions make sparse replay depend
		// on the order of overrides. A circle uses radius, other marks use
		// width and height.
		if (t.Field == "radius" && m.layer.Kind() != "circle") || ((t.Field == "width" || t.Field == "height") && m.layer.Kind() == "circle") {
			return false
		}
		if _, ok := m.layer.Lookup(t.Key); !ok || !slices.Contains([]string{"x", "y", "endX", "endY", "width", "height", "opacity", "fill", "visible", "label", "radius"}, t.Field) {
			return false
		}
	} else if t.Key != "" {
		return false
	}
	n, num := contract.Number(x)
	switch t.Field {
	case "visible", "selected", "bold":
		_, ok := x.(bool)
		return ok
	case "fill", "stroke":
		s, ok := x.(string)
		return ok && color(s)
	case "text", "label":
		return text(x, 65536)
	case "value":
		return m.entity != nil && m.entity.Value != nil && scalar(x) == scalar(m.entity.Value)
	case "width", "height", "fontSize":
		return num && dimension(n)
	case "radius", "strokeWidth":
		return num && n >= 0 && n <= 100000
	case "opacity":
		return num && unit(n)
	case "endX", "endY":
		return num && m.layer != nil && m.layer.Kind() == "line" && bound(n)
	case "rotation", "x", "y":
		return num && bound(n)
	case "count":
		return num && n >= 0 && n <= 1e12 && n == math.Trunc(n)
	}
	return false
}

func (m *member) span(s *Span) bool {
	if s == nil || !color(s.Color) {
		return false
	}
	a, ok := m.columns[s.First]
	b, ok2 := m.columns[s.Last]
	return ok && ok2 && a <= b
}
func (c *compiled) relation(r *Relation, n int) bool {
	return r != nil && MemberKey(r.ID) && contract.Label(r.Role, 256) && contract.Label(r.Label, 1024) && (r.Stroke == "" || color(r.Stroke)) && r.Width >= 0 && r.Width <= 1024 && bound(r.Curve) && c.members[r.From].active(n) && c.members[r.To].active(n)
}
func validResource(key string, r Resource) bool {
	return len(r.Data) > 0 && len(r.Data) <= 32<<20 && contract.Digest(r.Data) == key && contract.Label(r.License, 4096) && contract.Label(r.Credit, 1024) && slices.Contains([]string{"image/png", "image/jpeg", "image/webp", "image/gif"}, r.MIME)
}
