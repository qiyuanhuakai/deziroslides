package batch

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/expr"
)

// Mapping is an explicit persistent binding. The table itself stays with
// the author. A layer contains only the visible projection and provenance.
type Mapping struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Role    string   `json:"role,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	X       string   `json:"x"`
	Y       string   `json:"y"`
	Key     string   `json:"key"`
	Label   string   `json:"label,omitempty"`
	Group   string   `json:"group_by,omitempty"`
	Value   string   `json:"value,omitempty"`
	Radius  float64  `json:"radius,omitempty"`
	Width   float64  `json:"width,omitempty"`
	Height  float64  `json:"height,omitempty"`
	Fill    string   `json:"fill,omitempty"`
	Missing string   `json:"missing,omitempty"`
	Bind    Record   `json:"bind,omitempty"`
}

type Change struct {
	DX      float64  `json:"dx,omitempty"`
	DY      float64  `json:"dy,omitempty"`
	Fill    string   `json:"fill,omitempty"`
	Opacity *float64 `json:"opacity,omitempty"`
	Label   *string  `json:"label,omitempty"`
	Radius  *float64 `json:"radius,omitempty"`
}
type Delta struct {
	Keys   []string `json:"keys"`
	Change Change   `json:"change"`
	Origin string   `json:"origin"`
}

// Layer holds columns plus one sparse delta per edit, not per mark.
// Positions are scene-local centers. Line ends are provided for segments.
type Layer struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Role     string    `json:"role,omitempty"`
	Tags     []string  `json:"tags,omitempty"`
	Source   string    `json:"source,omitempty"`
	Revision string    `json:"revision,omitempty"`
	Fill     string    `json:"fill"`
	Width    float64   `json:"width"`
	Height   float64   `json:"height"`
	Keys     []string  `json:"keys"`
	X        []float64 `json:"x"`
	Y        []float64 `json:"y"`
	EndX     []float64 `json:"endX,omitempty"`
	EndY     []float64 `json:"endY,omitempty"`
	Values   []float64 `json:"values,omitempty"`
	Size     []float64 `json:"size,omitempty"`
	Opacity  []float64 `json:"opacity,omitempty"`
	Colors   []string  `json:"colors,omitempty"`
	Labels   []string  `json:"labels,omitempty"`
	Groups   []string  `json:"groups,omitempty"`
	// Nulls are distinct from zero, empty text and not-yet-calculated cells.
	Missing []int   `json:"missing,omitempty"`
	Edits   []Delta `json:"edits,omitempty"`
}

type Mark struct {
	Key, Label, Group, Fill                         string
	X, Y, EndX, EndY, Width, Height, Opacity, Value float64
	Missing                                         bool
}
type MappingReport struct {
	Missing int      `json:"missing"`
	Omitted int      `json:"omitted"`
	Keys    []string `json:"sample,omitempty"`
}

var paint = regexp.MustCompile(`^#(?:[[:xdigit:]]{3}|[[:xdigit:]]{6}|[[:xdigit:]]{8})$`)

func validSize(v float64) bool { return v > 0 && v <= 100000 }
func bound(v float64) bool     { return math.Abs(v) <= 1e7 }
func (c Change) Check() error {
	if !bound(c.DX) || !bound(c.DY) || c.Fill != "" && !paint.MatchString(c.Fill) || c.Opacity != nil && !(*c.Opacity >= 0 && *c.Opacity <= 1) || c.Radius != nil && !validSize(*c.Radius) || c.Label != nil && !contract.Label(*c.Label, 2048) {
		return invalid("edit", "invalid mark override")
	}
	return nil
}
func (l *Layer) Validate() error {
	n := len(l.Keys)
	if !contract.Key(l.ID) || !paint.MatchString(l.Fill) || !contract.Label(l.Role, 128) || len(l.Tags) > 64 || !contract.Label(l.Source, 128) || !contract.Label(l.Revision, 128) {
		return invalid(l.ID, "invalid layer metadata or color")
	}
	if !slices.Contains([]string{"circle", "rect", "label", "line"}, l.Kind) || !validSize(l.Width) || !validSize(l.Height) {
		return invalid(l.ID, "invalid kind or size")
	}
	if n < 1 || n > MaxRows || len(l.X) != n || len(l.Y) != n || len(l.Edits) > 1024 {
		return invalid(l.ID, "invalid layer size")
	}
	if l.Kind == "line" && (len(l.EndX) != n || len(l.EndY) != n) || l.Kind != "line" && (len(l.EndX)+len(l.EndY) > 0) {
		return invalid(l.ID, "segment endpoints required only for lines")
	}
	for _, k := range l.Tags {
		if !contract.Label(k, 128) {
			return invalid(l.ID, "invalid tag")
		}
	}
	for _, count := range []int{len(l.Labels), len(l.Values), len(l.Groups), len(l.Opacity), len(l.Colors), len(l.Size)} {
		if count != 0 && count != n {
			return invalid(l.ID, "inconsistent column lengths")
		}
	}
	keys := make(map[string]bool, n)
	for i, k := range l.Keys {
		if _, ok := rowKey(k); !ok || keys[k] {
			return invalid(rowPath(l.ID, k), "invalid or duplicate key")
		}
		keys[k] = true
		if !bound(l.X[i]) || !bound(l.Y[i]) || l.Kind == "line" && (!bound(l.EndX[i]) || !bound(l.EndY[i])) ||
			len(l.Labels) > 0 && !contract.Label(l.Labels[i], 2048) || len(l.Groups) > 0 && !contract.Label(l.Groups[i], 256) ||
			len(l.Colors) > 0 && !paint.MatchString(l.Colors[i]) || len(l.Size) > 0 && !validSize(l.Size[i]) ||
			len(l.Opacity) > 0 && !(l.Opacity[i] >= 0 && l.Opacity[i] <= 1) || len(l.Values) > 0 && !contract.Finite(l.Values[i]) {
			return invalid(rowPath(l.ID, k), "invalid coordinate, measurement or style")
		}
	}
	for i, k := range l.Missing {
		if k < 0 || k >= n || i > 0 && l.Missing[i-1] >= k {
			return invalid(l.ID, "invalid missing value index")
		}
	}
	count := 0
	for _, delta := range l.Edits {
		if err := delta.Change.Check(); err != nil {
			return err
		}
		if delta.Origin != "manual" && delta.Origin != "author" {
			return invalid("origin", "unknown override source")
		}
		count += len(delta.Keys)
		if count > MaxCells {
			return budget("edits", "too many overrides")
		}
		seen := map[string]bool{}
		for _, k := range delta.Keys {
			if !keys[k] || seen[k] {
				return invalid(rowPath(l.ID, k), "unbound or duplicate override")
			}
			seen[k] = true
		}
	}
	return nil
}

func (t *Table) Map(ctx context.Context, m Mapping) (Layer, MappingReport, error) {
	var report MappingReport
	if m.Key != t.key {
		return Layer{}, report, invalid(m.Key, "row key must match the authorized dataset")
	}
	if !numeric(t.Type(m.X)) || !numeric(t.Type(m.Y)) {
		return Layer{}, report, invalid("position", "numeric x and y columns required")
	}
	for _, k := range []string{m.Label, m.Group, m.Value} {
		if k != "" && t.cols[k] == nil {
			return Layer{}, report, invalid(k, "missing column")
		}
	}
	if m.Value != "" && !numeric(t.Type(m.Value)) {
		return Layer{}, report, invalid(m.Value, "numeric value column required")
	}
	if m.Kind == "" {
		m.Kind = "circle"
	}
	if m.Fill == "" {
		m.Fill = "#4488cc"
	}
	if m.Radius == 0 {
		m.Radius = 3
	}
	if m.Width == 0 {
		m.Width = m.Radius * 2
	}
	if m.Height == 0 {
		m.Height = m.Radius * 2
	}
	if m.Kind == "line" {
		return Layer{}, report, invalid("kind", "supply endpoints as a line layer")
	}
	if m.Missing != "" && m.Missing != "error" && m.Missing != "ignore" && m.Missing != "mark" {
		return Layer{}, report, invalid("missing", "invalid policy")
	}
	bind := map[string]*formula{}
	names := contract.Sorted(m.Bind)
	for _, key := range names {
		f, err := t.compile(m.Bind[key])
		if err != nil {
			return Layer{}, report, err
		}
		if !(key == "fill" && f.kind == "string" || (key == "opacity" || key == "radius") && numeric(f.kind)) {
			return Layer{}, report, invalid(key, "invalid binding type or property")
		}
		bind[key] = f
	}
	l := Layer{ID: m.ID, Kind: m.Kind, Role: m.Role, Tags: slices.Clone(m.Tags), Fill: m.Fill, Width: m.Width, Height: m.Height, Source: t.id, Revision: t.revision}
	left := 16_000_000
	for i, p := range t.positions {
		if err := require(ctx, i); err != nil {
			return Layer{}, report, err
		}
		k := t.keys[p]
		x, y := t.cols[m.X].get(p), t.cols[m.Y].get(p)
		col := ""
		for _, name := range []string{m.X, m.Y, m.Group, m.Value, m.Label} {
			if name != "" && t.cols[name].get(p) == nil {
				col = name
				break
			}
		}
		if col != "" {
			report.Missing++
			if len(report.Keys) < 5 {
				report.Keys = append(report.Keys, k)
			}
			if m.Missing == "ignore" {
				report.Omitted++
				continue
			}
			if m.Missing != "mark" || x == nil || y == nil {
				return Layer{}, report, invalid(rowPath(col, k), "missing value, marks require a valid position")
			}
			l.Missing = append(l.Missing, len(l.Keys))
		}
		l.Keys = append(l.Keys, k)
		l.X = append(l.X, x.(float64))
		l.Y = append(l.Y, y.(float64))
		if m.Group != "" {
			l.Groups = append(l.Groups, expr.Text(t.cols[m.Group].get(p)))
		}
		if m.Label != "" {
			l.Labels = append(l.Labels, expr.Text(t.cols[m.Label].get(p)))
		}
		if m.Value != "" {
			v, _ := contract.Number(t.cols[m.Value].get(p))
			l.Values = append(l.Values, v)
		}
		for _, key := range names {
			v, err := bind[key].value(p, &left)
			if err != nil {
				return Layer{}, report, invalid(rowPath(key, k), err.Error())
			}
			n, _ := contract.Number(v)
			switch key {
			case "fill":
				str, _ := v.(string)
				l.Colors = append(l.Colors, str)
			case "opacity":
				l.Opacity = append(l.Opacity, n)
			case "radius":
				l.Size = append(l.Size, n*2)
			}
		}
	}
	if len(l.Keys) == 0 {
		return Layer{}, report, invalid(l.ID, "no rows to draw")
	}
	if err := l.Validate(); err != nil {
		return Layer{}, report, err
	}
	return l, report, nil
}

// Rebind carries edits only to surviving keys. Removed keys remain available
// to the caller as explicit review conflicts, never positional matches.
func (l Layer) Rebind(old Layer) (Layer, []string, error) {
	if err := l.Validate(); err != nil {
		return Layer{}, nil, err
	}
	if l.ID != old.ID || l.Source != old.Source || l.Kind != old.Kind {
		return Layer{}, nil, invalid(l.ID, "unrelated layer")
	}
	alive := make(map[string]bool, len(l.Keys))
	for _, k := range l.Keys {
		alive[k] = true
	}
	lost := map[string]bool{}
	l.Edits = slices.Clone(l.Edits)
	for _, d := range old.Edits {
		var keys []string
		for _, k := range d.Keys {
			if alive[k] {
				keys = append(keys, k)
			} else {
				lost[k] = true
			}
		}
		if len(keys) > 0 {
			d.Keys = keys
			l.Edits = append(l.Edits, d)
		}
	}
	return l, contract.Sorted(lost), l.Validate()
}
func (l Layer) base(i int) Mark {
	x := Mark{Key: l.Keys[i], Fill: l.Fill, Width: l.Width, Height: l.Height, X: l.X[i], Y: l.Y[i], Opacity: 1}
	if l.Kind == "line" {
		x.EndX = l.EndX[i]
		x.EndY = l.EndY[i]
	}
	if len(l.Values) > 0 {
		x.Value = l.Values[i]
	}
	if len(l.Size) > 0 {
		x.Width = l.Size[i]
		x.Height = x.Width
	}
	if len(l.Groups) > 0 {
		x.Group = l.Groups[i]
	}
	if len(l.Labels) > 0 {
		x.Label = l.Labels[i]
	}
	if len(l.Colors) > 0 {
		x.Fill = l.Colors[i]
	}
	if len(l.Opacity) > 0 {
		x.Opacity = l.Opacity[i]
	}
	_, x.Missing = slices.BinarySearch(l.Missing, i)
	return x
}

func (l Layer) String() string { return fmt.Sprintf("%s: %d %s", l.ID, len(l.Keys), l.Kind) }
