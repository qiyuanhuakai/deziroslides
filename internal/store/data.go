// Package store validates documents and compiles each transition once. Committed
// documents, tracks and snapshots are immutable. Editors mutate private copies.
package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
	"github.com/qiyuanhuakai/deziroslides/schema"
	js "github.com/santhosh-tekuri/jsonschema/v6"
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

func schemaFor(name string) *js.Schema {
	// A relative resource name becomes a file URL rooted at the launch
	// directory. Keep all $refs in the same embedded namespace, even when
	// the shell starts us in a directory containing spaces, Unicode, # or %.
	const base = "deziro://schema/"
	c := js.NewCompiler()
	c.UseLoader(js.SchemeURLLoader{}) // Never load schemas from disk or the network.
	for file, src := range map[string][]byte{"deziro.schema.json": schema.Document, "deziro-v2.schema.json": schema.Presentation, "motion.schema.json": schema.Motion} {
		doc, err := js.UnmarshalJSON(bytes.NewReader(src))
		if err != nil {
			panic(err)
		}
		if name == "projected" && file == "deziro.schema.json" {
			// A v2 keyframe may consist entirely of lowered content fields,
			// e.g. highlighted lines. Preserve the v1 on-disk contract.
			patch := Obj(Obj(Obj(doc)["$defs"])["patch"])
			for _, key := range strings.Fields("appearance lockAspect codeLines source language data assetId datasetId crop mask fit caption alt semanticZoom billboard screenFixed anchor") {
				patch["anyOf"] = append(List(patch["anyOf"]), O{"required": []any{"x-" + key}})
			}
		}
		if err = c.AddResource(base+file, doc); err != nil {
			panic(err)
		}
	}
	if name == "projected" {
		name = "deziro.schema.json"
	}
	return c.MustCompile(base + name)
}

var contract = sync.OnceValue(func() *js.Schema { return schemaFor("deziro.schema.json") })
var presentationContract = sync.OnceValue(func() *js.Schema { return schemaFor("deziro-v2.schema.json") })
var projectedContract = sync.OnceValue(func() *js.Schema { return schemaFor("projected") })

func pointer(k string) string { return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1") }
func Validate(d O) error {
	validate := contract
	if v := Str(d["schemaVersion"]); v == PresentationVersion {
		validate = presentationContract
		d = pathSchemaView(d)
		// Raw media handles are checked separately; only the logical string
		// slot is relevant to the JSON schema. Never hydrate the entire library.
		var substituted []any
		for i, v := range List(d["assets"]) {
			a := Obj(v)
			if _, ok := a["data"].(*dzs.Blob); !ok {
				continue
			}
			if substituted == nil {
				d = maps.Clone(d)
				substituted = append([]any{}, List(d["assets"])...)
				d["assets"] = substituted
			}
			row := maps.Clone(a)
			row["data"] = ""
			substituted[i] = row
		}
	} else if v != "" && v != "1.0.0" {
		return issue("READ_ONLY_VERSION", "/schemaVersion", v)
	}
	return validateAgainst(d, validate())
}
func validateAgainst(d O, spec *js.Schema) error {
	if err := spec.Validate(d); err != nil {
		v := err.(*js.ValidationError)
		best := v
		var visit func(*js.ValidationError)
		visit = func(e *js.ValidationError) {
			if len(e.InstanceLocation) > len(best.InstanceLocation) {
				best = e
			}
			for _, ch := range e.Causes {
				visit(ch)
			}
		}
		visit(v)
		p := issue("INVALID_SCHEMA", "")
		var obj any = d
		for _, part := range best.InstanceLocation {
			p.Path += "/" + pointer(part)
			if a, ok := obj.([]any); ok {
				var i int
				fmt.Sscan(part, &i)
				if i < len(a) {
					obj = a[i]
				}
			} else {
				obj = Obj(obj)[part]
			}
			for _, k := range []string{"id", "op_id", "targetId"} {
				if id := Str(Obj(obj)[k]); id != "" {
					p.IDs = append(p.IDs, id)
				}
			}
		}
		p.Detail = best.Error()
		if len(p.Detail) > 500 {
			p.Detail = p.Detail[:500]
		}
		return p
	}
	return nil
}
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
