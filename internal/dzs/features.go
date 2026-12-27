package dzs

import (
	"maps"
	"slices"
	"strings"
)

const (
	Semantics   = "authoring.semantics.v1"
	Components  = "authoring.components.v1"
	Protections = "authoring.protection.v1"
	Controls    = "authoring.controls.v1"
	Recording   = "recording.v1"
	Keyframes   = "motion.keyframes.v1"
	Timeline    = "motion.timeline.v1"
	Geometry    = "motion.geometry.v1"
	SpaceMap    = "space.map.v1"
	Layout      = "views.layout.v1"
	Decoration  = "motion.decoration.v1"
)

func Supported(features []any) bool {
	for _, v := range features {
		switch v {
		case Semantics, Components, Protections, Controls, Recording, Timeline, Keyframes, Geometry, SpaceMap, Layout, Decoration:
		default:
			return false
		}
	}
	return true
}

// Derive capabilities from the editable source on every save, including
// templates and selections. Do not promote an optional GPU backend to a
// reader requirement. Unknown optional extensions survive unchanged.
func Features(d Object) ([]any, []any) {
	req, opt := map[string]bool{}, map[string]bool{}
	var visit func(any)
	visit = func(value any) {
		switch o := value.(type) {
		case Object:
			for k, feature := range map[string]string{"entities": Semantics, "relations": Semantics, "occurrences": Semantics, "overrides": Semantics, "beats": Semantics, "components": Components, "instances": Components, "controls": Controls, "protections": Protections, "recordings": Recording} {
				if len(array(o[k])) > 0 {
					req[feature] = true
				}
			}
			for _, raw := range array(o["routes"]) {
				if len(obj(obj(raw)["stops"])) > 0 {
					req[Semantics] = true
				}
			}
			if len(obj(o["appearance"])) > 0 {
				opt[Decoration] = true
			}
			if len(array(o["initialViewIds"])) > 0 || o["mode"] == "focus" {
				req[Semantics] = true
			}
			if len(obj(o["viewLayout"])) > 0 || len(obj(o["sync"])) > 0 {
				req[Layout] = true
			}
			if len(obj(o["motionStyle"])) > 0 || has(o, "minDurationMs") || o["enter"] == true {
				req[Timeline] = true
			}
			if has(o, "frame") && (has(o, "sceneId") || has(o, "base")) || has(o, "spaceParentId") || has(o, "spaceOverviewId") || has(o, "spaceCollapsed") || len(array(o["namedViews"])) > 0 {
				req[SpaceMap] = true
			}
			if t := obj(o["transition"]); t != nil && (slices.Contains([]string{"cover", "pushIn", "pullOut"}, str(t["type"])) || len(array(t["matches"])) > 0) {
				req[Geometry] = true
			}
			for _, v := range array(o["motion"]) {
				k := str(obj(v)["kind"])
				switch k {
				case "glow", "shadow", "particles", "blur", "flow":
					opt[Decoration] = true
				case "keyframes":
					req[Keyframes] = true
					req[Timeline] = true
				case "layout":
					req[Layout] = true
					req[Timeline] = true
				case "transform", "split", "merge", "match", "copyTransform", "follow", "path", "mask", "unfold", "reflow", "dataMorph", "trace", "write":
					req[Geometry] = true
					req[Timeline] = true
				default:
					req[Timeline] = true
				}
				if strings.HasPrefix(k, "camera.") {
					req[Geometry] = true
				}
			}
			for _, k := range []string{"scenes", "slides", "sections", "meta", "masters", "layouts", "steps", "base", "elements", "ops", "element", "set"} {
				if x, ok := o[k]; ok {
					visit(x)
				}
			}
		case []any:
			for _, v := range o {
				visit(v)
			}
		}
	}
	visit(d)
	list := func(m map[string]bool) []any {
		out := []any{}
		for _, k := range slices.Sorted(maps.Keys(m)) {
			out = append(out, k)
		}
		return out
	}
	return list(req), list(opt)
}
func updateFeatures(m, d Object) error {
	if !Supported(array(m["requiredFeatures"])) {
		return Fail("UNSUPPORTED_FEATURE", Manifest)
	}
	req, opt := Features(d)
	for _, v := range array(m["optionalFeatures"]) {
		if !slices.Contains(req, v) && !slices.Contains(opt, v) && v != Decoration {
			opt = append(opt, v)
		}
	}
	m["requiredFeatures"], m["optionalFeatures"] = req, opt
	return nil
}
