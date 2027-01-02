package core

import (
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"sort"
)

// Axis origins are stable keys. Follow recenters on the supplied cursor, or
// the marked columns of a track. No view operation changes a cell value.
type GridView struct {
	Row     string `json:"row,omitempty"`
	Column  string `json:"column,omitempty"`
	Rows    int    `json:"rows,omitempty"`
	Columns int    `json:"columns,omitempty"`
	Follow  bool   `json:"follow,omitempty"`
}

// GridScale maps precomputed values to a fixed visual domain, independent
// of viewport, filter or ordering. Values outside the scale are clamped.
type GridScale struct {
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Low  string  `json:"low"`
	High string  `json:"high"`
}
type GridStyle struct {
	Scale   *GridScale `json:"scale,omitempty"`
	Fill    string     `json:"fill,omitempty"`
	Ink     string     `json:"ink,omitempty"`
	Header  string     `json:"header,omitempty"`
	Accent  string     `json:"accent,omitempty"`
	Source  string     `json:"source,omitempty"`
	Trail   string     `json:"trail,omitempty"`
	Missing string     `json:"missing,omitempty"`
	Pending string     `json:"pending,omitempty"`
}

func (s *GridStyle) valid() bool {
	if s == nil {
		return true
	}
	if a := s.Scale; a != nil && (!(a.Min < a.Max) || !contract.Finite(a.Max-a.Min) || !color(a.Low) || !color(a.High)) {
		return false
	}
	for _, c := range []string{s.Fill, s.Ink, s.Header, s.Accent, s.Source, s.Trail} {
		if c != "" && !color(c) {
			return false
		}
	}
	return contract.Label(s.Missing, 16) && contract.Label(s.Pending, 16)
}
func (m *member) viewOK(v *GridView) bool {
	if v == nil {
		return true
	}
	_, r := m.rows[v.Row]
	_, c := m.columns[v.Column]
	return v.Rows >= 0 && v.Rows <= 256 && v.Columns >= 0 && v.Columns <= 256 &&
		viewSize(v.Rows)*viewSize(v.Columns) <= 4096 && (v.Row == "" || r) && (v.Column == "" || c)
}
func viewSize(n int) int {
	if n == 0 {
		return 32
	}
	return n
}

type GridAxis struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Index int    `json:"index"`
}
type GridEntry struct {
	Value   any    `json:"value"`
	Present bool   `json:"present"`
	Active  bool   `json:"active,omitempty"`
	Source  bool   `json:"source,omitempty"`
	Visit   int    `json:"visit,omitempty"`
	Mark    string `json:"mark,omitempty"`
}

// GridTile is detached and row-major. Index refers to the original axis.
// Visit is one-based, so clipping never connects non-adjacent path segments.
type GridTile struct {
	Rows        []GridAxis  `json:"rows"`
	Columns     []GridAxis  `json:"columns"`
	Cells       []GridEntry `json:"cells"`
	RowCount    int         `json:"rowCount"`
	ColumnCount int         `json:"columnCount"`
	Style       GridStyle   `json:"style"`
	Cursor      string      `json:"cursor,omitempty"`
}

func window(keys, labels []string, start, n int) []GridAxis {
	n = min(len(keys), viewSize(n))
	start = min(max(0, start), len(keys)-n)
	a := make([]GridAxis, n)
	for j := range a {
		i := j + start
		a[j] = GridAxis{Key: keys[i], Label: keys[i], Index: i}
		if len(labels) > 0 {
			a[j].Label = labels[i]
		}
	}
	return a
}

// GridWindow costs O(visible cells + sources) checkpoint lookups, independent
// of the number of hidden rows, hidden columns and earlier visits.
func (f Frame) GridWindow(id string, override *GridView) (GridTile, error) {
	m := f.c.members[id]
	var out GridTile
	if !m.active(f.count) || m.cells == nil || !m.viewOK(override) {
		return out, invalid(id, "invalid grid or viewport")
	}
	g := m.entity.Grid
	if g.Style != nil {
		out.Style = *g.Style
		if g.Style.Scale != nil {
			out.Style.Scale = contract.Ptr(*g.Style.Scale)
		}
	}
	var v GridView
	if override != nil {
		v = *override
	} else if g.View != nil {
		v = *g.View
	}
	y, x := m.rows[v.Row], m.columns[v.Column]
	var active Target
	var sources map[Target]bool
	span, marked := f.Range(id)
	a, b := m.columns[span.First], m.columns[span.Last]
	if at, ok := f.delta(m, Target{Entity: id, Field: "cursor"}); ok {
		e := &f.c.doc.Events[at.(int)-1]
		active, out.Cursor = e.Target, e.ID
		if len(e.Sources) > 0 {
			sources = make(map[Target]bool, len(e.Sources))
		}
		for _, key := range e.Sources {
			ref := f.c.doc.Events[f.c.eventByID[key]-1].Target
			if ref.Entity == id && ref.Row != "" {
				sources[ref] = true
			}
		}
		if v.Follow {
			y = m.rows[active.Row] - viewSize(v.Rows)/2
			x = m.columns[active.Column] - viewSize(v.Columns)/2
		}
	} else if marked && v.Follow {
		x = (a+b)/2 - viewSize(v.Columns)/2
	}
	out.RowCount, out.ColumnCount = len(g.Rows), len(g.Columns)
	out.Rows = window(g.Rows, g.RowLabels, y, v.Rows)
	out.Columns = window(g.Columns, g.ColumnLabels, x, v.Columns)
	out.Cells = make([]GridEntry, 0, len(out.Rows)*len(out.Columns))
	for _, r := range out.Rows {
		for _, c := range out.Columns {
			k := Target{Entity: id, Row: r.Key, Column: c.Key}
			q := GridEntry{Active: active == k, Source: sources[k]}
			q.Value, q.Present = f.Cell(id, r.Key, c.Key)
			if marked && c.Index >= a && c.Index <= b {
				q.Mark = span.Color
			}
			k.Field = "visit"
			if n, ok := f.delta(m, k); ok {
				q.Visit = n.(int)
			}
			out.Cells = append(out.Cells, q)
		}
	}
	return out, nil
}

// Visits returns only the ordered path events present at this exact frame.
// Repeated visits are retained and no path is inferred from cell values.
func (f Frame) Visits(id string) []Target {
	m := f.c.members[id]
	if !m.active(f.count) || m.cells == nil {
		return nil
	}
	h := m.history[Target{Entity: id, Field: "trail"}]
	n := sort.Search(len(h), func(j int) bool { return h[j].event > f.count })
	if n == 0 {
		return nil
	}
	path := make([]Target, n)
	for i, r := range h[:n] {
		path[i] = f.c.doc.Events[r.event-1].Target
	}
	return path
}
