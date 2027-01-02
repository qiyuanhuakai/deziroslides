// Package core constructs and samples self-contained animation scenes. A
// scene has no knowledge of pages, display drivers, archives or extensions
// on disk. Its wire format is data, never a Go callback or a host handle.
package core

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
)

type (
	Object     = contract.Object
	Schema     = contract.Schema
	Diagnostic = contract.Diagnostic
)

const (
	Format      = "scene.v1"
	MaxBytes    = 64 << 20
	MaxEntities = 100000
	MaxEvents   = 250000
	MaxStops    = 20000
	MaxKeys     = 500000
)

type Identity struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

type Origin struct {
	Package      Identity   `json:"package"`
	Export       string     `json:"export"`
	Definition   string     `json:"definition"`
	InputHash    string     `json:"inputHash"`
	Dependencies []Identity `json:"dependencies,omitempty"`
}

// Snapshot owns all its data. Source and external analysis results are
// version references, not instructions to fetch or re-run anything.
type Snapshot struct {
	Title      string                `json:"title,omitempty"`
	Background string                `json:"background,omitempty"`
	Format     string                `json:"format"`
	ID         string                `json:"id,omitempty"`
	Width      float64               `json:"width,omitempty"`
	Height     float64               `json:"height,omitempty"`
	Initial    Initial               `json:"initial"`
	Stops      []Stop                `json:"stops,omitempty"`
	Events     []Event               `json:"events,omitempty"`
	Tracks     []Track               `json:"tracks,omitempty"`
	Controls   map[string]Schema     `json:"controls,omitempty"`
	Bindings   []Binding             `json:"bindings,omitempty"`
	Handlers   []reaction.Definition `json:"handlers,omitempty"`
	Resources  map[string]Resource   `json:"resources,omitempty"`
	Source     *Origin               `json:"source,omitempty"`
	Result     *ResultInfo           `json:"result,omitempty"`
	HostOnly   []string              `json:"hostOnly,omitempty"`
}

type ResultInfo struct {
	Name       string         `json:"name"`
	Method     string         `json:"method,omitempty"`
	Revision   string         `json:"revision"`
	Convention string         `json:"convention,omitempty"`
	Parameters map[string]any `json:"parameters,omitempty"`
}
type Resource struct {
	MIME             string `json:"mime"`
	Data             []byte `json:"data"`
	License          string `json:"license,omitempty"`
	Credit           string `json:"credit,omitempty"`
	NoRedistribution bool   `json:"noRedistribution,omitempty"`
}

type Initial struct {
	HiddenLayers []string      `json:"hiddenLayers,omitempty"`
	Labels       []Entity      `json:"labels,omitempty"`
	Entities     []Entity      `json:"entities,omitempty"`
	Layers       []batch.Layer `json:"layers,omitempty"`
	Relations    []Relation    `json:"relations,omitempty"`
}

// An Entity stores local coordinates in scene pixels. Rectangles, text,
// images and grids start at (x,y). Points of a path are relative to it.
type Entity struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind,omitempty"`
	Role        string   `json:"role,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	X           float64  `json:"x"`
	Y           float64  `json:"y"`
	Width       float64  `json:"width,omitempty"`
	Height      float64  `json:"height,omitempty"`
	Radius      float64  `json:"radius,omitempty"`
	Rotation    float64  `json:"rotation,omitempty"`
	Opacity     *float64 `json:"opacity,omitempty"`
	Visible     *bool    `json:"visible,omitempty"`
	Fill        string   `json:"fill,omitempty"`
	Stroke      string   `json:"stroke,omitempty"`
	StrokeWidth float64  `json:"strokeWidth,omitempty"`
	Text        string   `json:"text,omitempty"`
	FontSize    float64  `json:"fontSize,omitempty"`
	Font        string   `json:"font,omitempty"`
	Bold        bool     `json:"bold,omitempty"`
	Align       string   `json:"align,omitempty"`
	Value       any      `json:"value,omitempty"`
	Points      []Point  `json:"points,omitempty"`
	Closed      bool     `json:"closed,omitempty"`
	Resource    string   `json:"resource,omitempty"`
	Grid        *Grid    `json:"grid,omitempty"`
	Crop        *Crop    `json:"crop,omitempty"`
}

// Crop is normalized to the oriented source, before scaling to the box.
type Crop struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Grid distinguishes an uncomputed cell (no entry), a missing result (null)
// and a value, including zero. Labels are independent from stable keys.
type Grid struct {
	View         *GridView  `json:"view,omitempty"`
	Style        *GridStyle `json:"style,omitempty"`
	Rows         []string   `json:"rows"`
	Columns      []string   `json:"columns"`
	RowLabels    []string   `json:"rowLabels,omitempty"`
	ColumnLabels []string   `json:"columnLabels,omitempty"`
	Type         string     `json:"type"`
	Cells        []Cell     `json:"cells,omitempty"`
}
type Cell struct {
	Row    string `json:"row"`
	Column string `json:"column"`
	Value  any    `json:"value"`
}

type Relation struct {
	Stroke string  `json:"stroke,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Curve  float64 `json:"curve,omitempty"`
	Label  string  `json:"label,omitempty"`
	ID     string  `json:"id"`
	From   string  `json:"from"`
	To     string  `json:"to"`
	Role   string  `json:"role,omitempty"`
}

type Stop struct {
	Note     string  `json:"note,omitempty"`
	ID       string  `json:"id"`
	Name     string  `json:"name,omitempty"`
	Duration float64 `json:"duration,omitempty"`
}
type Target struct {
	Entity string `json:"entity"`
	Field  string `json:"field,omitempty"`
	Row    string `json:"row,omitempty"`
	Column string `json:"column,omitempty"`
	Key    string `json:"key,omitempty"`
}

// Span includes both endpoints. Endpoints are keys, never array indexes.
type Span struct {
	First string `json:"first"`
	Last  string `json:"last"`
	Color string `json:"color"`
}
type Event struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Target    Target    `json:"target"`
	Value     any       `json:"value,omitempty"`
	New       *Entity   `json:"new,omitempty"`
	Relation  *Relation `json:"relation,omitempty"`
	Span      *Span     `json:"span,omitempty"`
	Sources   []string  `json:"sources,omitempty"`
	Revision  string    `json:"revision,omitempty"`
	Milestone string    `json:"milestone,omitempty"`
	At        float64   `json:"at,omitempty"`
}

type Binding struct {
	Target Target `json:"target"`
	Expr   any    `json:"expr"`
}
type Track struct {
	Target    Target `json:"target"`
	Milestone string `json:"milestone"`
	Keys      []Key  `json:"keys"`
}
type Key struct {
	T     float64 `json:"t"`
	Value any     `json:"value"`
	Ease  string  `json:"ease,omitempty"`
}

func (s Snapshot) Bytes() ([]byte, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, contract.Error("invalid_output", "scene", err.Error())
	}
	if len(raw) > MaxBytes {
		return nil, contract.Error("budget_exceeded", "scene", "encoded scene too large")
	}
	return raw, nil
}

var digest = regexp.MustCompile("^[0-9a-f]{64}$")

func DigestKey(s string) bool { return digest.MatchString(s) }
func MemberKey(s string) bool {
	if len(s) > 256 {
		return false
	}
	for _, k := range strings.Split(s, "/") {
		if !contract.Key(k) {
			return false
		}
	}
	return true
}
func invalid(path, msg string) error     { return contract.Error("invalid_input", path, msg) }
func unavailable(path, msg string) error { return contract.Error("not_portable", path, msg) }
func closed() error                      { return contract.Error("closed", "", "closed handle") }
func diag(err error, ref string) *Diagnostic {
	d := contract.Explain(err)
	if d.Ref == "" {
		d.Ref = ref
	}
	return d
}
