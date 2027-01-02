// Package store validates documents and compiles each transition once. Committed
// documents, tracks and snapshots are immutable. Editors mutate private copies.
package store

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

type O = map[string]any
type Problem struct {
	Code   string   `json:"code"`
	Path   string   `json:"path"`
	IDs    []string `json:"ids,omitempty"`
	Detail string   `json:"detail,omitempty"`
	Index  *int     `json:"command_index,omitempty"`
}

func (p *Problem) Error() string {
	return strings.TrimSpace(fmt.Sprintf("%s %s %s %s", p.Code, p.Path, strings.Join(p.IDs, ", "), p.Detail))
}
func issue(code, path string, ids ...string) *Problem {
	return &Problem{Code: code, Path: path, IDs: ids}
}
func Obj(v any) O { x, _ := v.(O); return x }

// List also accepts a compact, read-only sequence supplied by the renderer.
// Materialize conventional JSON values only when a generic consumer asks.
func List(v any) []any {
	if x, ok := v.([]any); ok {
		return x
	}
	if x, ok := v.(interface{ JSONList() []any }); ok {
		return x.JSONList()
	}
	return nil
}
func Str(v any) string { x, _ := v.(string); return x }
func Num(v any, def float64) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case float32: // Native canvas coordinates before saving a document.
		return float64(x)
	}
	return def
}
func Has(o O, k string) bool { _, ok := o[k]; return ok }
func Ensure(o O, k string) O {
	v := Obj(o[k])
	if v == nil {
		v = O{}
		o[k] = v
	}
	return v
}
func clone(v any) any { return cloneValue(v, false) }
func cloneValue(v any, keepPaths bool) any {
	switch x := v.(type) {
	case trajectory.Track:
		if keepPaths {
			return x
		}
		rows := x.JSONList()
		if c, ok := x.(*trajectory.Contours); ok {
			for i, row := range rows {
				Obj(row)["points"] = c.Path(i).JSONList()
			}
		}
		return rows
	case *trajectory.Path:
		if keepPaths {
			return x
		}
		return x.JSONList()
	case O:
		return copyObject(x, keepPaths)
	case []any:
		a := make([]any, len(x))
		for i, v := range x {
			a[i] = cloneValue(v, keepPaths)
		}
		return a
	}
	return v
}
func Copy(o O) O { return copyObject(o, false) }
func copyObject(o O, keepPaths bool) O {
	v := make(O, len(o))
	for k, x := range o {
		v[k] = cloneValue(x, keepPaths)
	}
	return v
}
func Blank() O {
	return O{"schemaVersion": "1.0.0", "meta": O{}, "base": O{"elements": []any{}}, "steps": []any{}}
}
func Parse(b []byte) (O, error) {
	var d O
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, &Problem{Code: "INVALID_JSON", Detail: err.Error()}
	}
	return d, nil
}

func pointer(k string) string { return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1") }

func Viewport(d O) (float64, float64) {
	v := Obj(Obj(d["meta"])["viewport"])
	return Num(v["width"], 1280), Num(v["height"], 720)
}
func Definition(doc O, id string) O {
	if plane := Find(doc, "planes", id); plane != nil {
		return plane
	}
	for _, v := range List(Obj(doc["base"])["elements"]) {
		if Obj(v)["id"] == id {
			return Obj(v)
		}
	}
	for _, v := range List(doc["steps"]) {
		for _, u := range List(Obj(v)["ops"]) {
			if e := Obj(Obj(u)["element"]); e["id"] == id {
				return e
			}
		}
	}
	return nil
}
func Apply(dst, patch O) {
	for k, v := range patch {
		if k == "style" {
			style := Ensure(dst, k)
			for key, val := range Obj(v) {
				if val == nil {
					delete(style, key)
				} else {
					style[key] = val
				}
			}
		} else {
			dst[k] = v
		}
	}
}
func With(obj, patch O) O {
	v := maps.Clone(obj)
	if v == nil && len(patch) > 0 {
		v = O{}
	}
	if Has(patch, "style") && Has(v, "style") {
		v["style"] = maps.Clone(Obj(v["style"]))
	}
	Apply(v, patch)
	return v
}

type State struct {
	Camera   O            `json:"camera"`
	Elements map[string]O `json:"elements"`
	Order    []string     `json:"order"`
}

func (s State) fork() State {
	return State{maps.Clone(s.Camera), maps.Clone(s.Elements), append([]string{}, s.Order...)}
}
func (s State) get(id string) O {
	if id == "" {
		return s.Camera
	}
	return s.Elements[id]
}
func (s *State) set(id string, o O) {
	if id == "" {
		s.Camera = o
	} else {
		s.Elements[id] = o
	}
}
func (s State) Objects() []O {
	a := make([]O, 0, len(s.Order))
	for _, id := range s.Order {
		a = append(a, s.Elements[id])
	}
	return a
}

type Track struct {
	Start  int    `json:"start"`
	End    int    `json:"end"`
	ID     string `json:"id"`
	Action string `json:"action"`
	Patch  O      `json:"patch,omitempty"`
	Anim   O      `json:"anim,omitempty"`
	Temp   bool   `json:"temp,omitempty"`
	OpID   string `json:"opId,omitempty"`
	index  int
	path   string
}

// MotionTrack stores a resolved time range and the validated, editable intent.
// No rendered geometry or transient view state is serialized.
type MotionTrack struct {
	Start int `json:"start"`
	End   int `json:"end"`
	Spec  O   `json:"spec"`
}

// TimeWindow is a non-destructive stop within an authored step. A relative
// source index survives route flattening, cross-page transitions and spans.
type TimeWindow struct {
	Ahead  int `json:"ahead"`
	Offset int `json:"offset"`
	Total  int `json:"total"`
}

type Step struct {
	Join       *int          `json:"-"`
	Hold       int           `json:"holdMs,omitempty"`
	Window     *TimeWindow   `json:"window,omitempty"`
	Span       []Step        `json:"span,omitempty"`
	Motion     []MotionTrack `json:"motion,omitempty"`
	Enter      bool          `json:"enter,omitempty"`
	Duration   int           `json:"durationMs"`
	Tracks     []*Track      `json:"tracks"`
	Transition *Transition   `json:"transition,omitempty"`
	P, S       State         `json:"-"`
}
type Plan struct {
	Doc   O      `json:"document"`
	Base  State  `json:"base"`
	Steps []Step `json:"steps"`
	Stops []Stop `json:"stops,omitempty"`
	Book  *Book  `json:"-"`
}

func (p *Plan) At(i int) Step {
	if i == 0 {
		return Step{P: p.Base, S: p.Base}
	}
	return p.Steps[i-1]
}
func (p *Plan) Index(id string) int {
	if id == "" {
		return 0
	}
	if len(p.Stops) > 0 {
		for i, stop := range p.Stops {
			if stop.Key == id {
				return i
			}
		}
		return -1
	}
	for i, v := range List(p.Doc["steps"]) {
		if Obj(v)["id"] == id {
			return i + 1
		}
	}
	return -1
}
func (p *Plan) ID(i int) string {
	if i <= 0 || i > len(p.Steps) {
		return ""
	}
	if len(p.Stops) > 0 {
		return p.Stops[i].Key
	}
	return Str(Obj(List(p.Doc["steps"])[i-1])["id"])
}
