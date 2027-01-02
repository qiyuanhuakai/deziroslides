//go:build !js || !wasm || !dzs_compiled

package store

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/schema"
	js "github.com/santhosh-tekuri/jsonschema/v6"
)

func schemaFor(name string) *js.Schema {
	// A relative resource name becomes a file URL rooted at the launch
	// directory. Keep all $refs in the same embedded namespace, even when
	// the shell starts us in a directory containing spaces, Unicode, # or %.
	const base = "deziro://schema/"
	fast := name == "projected-fast"
	if fast {
		name = "projected"
	}
	c := js.NewCompiler()
	c.UseLoader(js.SchemeURLLoader{}) // Never load schemas from disk or the network.
	// A projected scene uses the self-contained v1 schema. Only the
	// presentation has cross-file references to motion and scene types.
	files := map[string][]byte{"deziro.schema.json": schema.Document}
	if name == "deziro-v2.schema.json" || name == "motion.schema.json" {
		files["deziro-v2.schema.json"] = schema.Presentation
		files["motion.schema.json"] = schema.Motion
	}
	for file, src := range files {
		doc, err := js.UnmarshalJSON(bytes.NewReader(src))
		if err != nil {
			panic(err)
		}
		if name == "projected" && file == "deziro.schema.json" {
			// A v2 keyframe may consist entirely of lowered content fields,
			// e.g. highlighted lines. Preserve the v1 on-disk contract.
			defs := Obj(Obj(doc)["$defs"])
			if fast {
				preferTaggedUnion(defs, "element", "type", "shape")
				preferTaggedUnion(defs, "op", "action", "update")
				preferTaggedUnion(defs, "updateAnim", "type", "morph")
				preferTaggedUnion(defs, "enterExit", "type", "fade")
			}
			patch := Obj(defs["patch"])
			for _, key := range strings.Fields("appearance lockAspect codeLines source language data gridCursor assetId datasetId crop mask fit caption alt semanticZoom billboard screenFixed anchor") {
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
var projectedFast = sync.OnceValue(func() *js.Schema { return schemaFor("projected-fast") })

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

// A projected scene can contain thousands of shapes and update operations.
// The ordinary oneOf validator tries every alternative, even after a match.
// Short-circuit only if every branch requires an object with a distinct tag.
// If a schema evolves so this is no longer provable, leave it untouched.
func preferTaggedUnion(defs O, name, field, preferred string) {
	union := Obj(defs[name])
	items := List(union["oneOf"])
	if len(union) != 1 || len(items) < 2 {
		return
	}
	first := 0
	seen := make(map[string]bool)
	for i, item := range items {
		branch := Obj(item)
		if ref := Str(branch["$ref"]); ref != "" {
			key, local := strings.CutPrefix(ref, "#/$defs/")
			if !local || strings.ContainsAny(key, "/~%") {
				return
			}
			branch = Obj(defs[key])
		}
		if branch["type"] != "object" || !slices.Contains(List(branch["required"]), any(field)) {
			return
		}
		tag := Obj(Obj(branch["properties"])[field])
		values := List(tag["enum"])
		if v, ok := tag["const"]; ok {
			values = []any{v}
		}
		if len(values) == 0 {
			return
		}
		for _, v := range values {
			s := Str(v)
			if s == "" || seen[s] {
				return
			}
			seen[s] = true
			if s == preferred {
				first = i
			}
		}
	}
	items[0], items[first] = items[first], items[0]
	delete(union, "oneOf")
	union["anyOf"] = items
}

func validateProjection(d O, old *Plan) error {
	view := d
	if old != nil {
		view = sceneValidationView(d, old.Doc, true)
	}
	if projectedFast().Validate(view) == nil {
		return nil
	}
	// Retain the original branch order and row addresses in diagnostics.
	return validateAgainst(d, projectedContract())
}
