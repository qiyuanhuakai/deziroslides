package dzs

import (
	"maps"
	"slices"
	"strings"
)

const (
	Storage     = "storage.series.v1"
	ShapePath   = "motion.contours.v1"
	Algorithm   = "science.events.v1"
	Semantics   = "authoring.semantics.v1"
	Components  = "authoring.components.v1"
	Protections = "authoring.protection.v1"
	Controls    = "authoring.controls.v1"
	Recording   = "recording.v1"
	Keyframes   = "motion.keyframes.v1"
	Direct      = "content.layout.v1"
	Sequence    = "motion.sequence.v1"
	Timeline    = "motion.timeline.v1"
	Geometry    = "motion.geometry.v1"
	SpaceMap    = "space.map.v1"
	Layout      = "views.layout.v1"
	Decoration  = "motion.decoration.v1"
	Generators  = "science.generators.v1"
	Simulations = "science.dynamics.v1"
	Composites  = "visual.composites.v1"
	Diagrams    = "science.diagrams.v1"
	Parameters  = "authoring.parameters.v2"
)

func Supported(features []any) bool {
	for _, v := range features {
		switch v {
		case Storage, Semantics, Components, Protections, Controls, Recording, Timeline, Keyframes, Sequence, Direct, Geometry, SpaceMap, Layout, Decoration, Diagrams, Generators, Simulations, Composites, Parameters, Algorithm, ShapePath:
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
			if len(array(o["generators"])) > 0 {
				req[Generators] = true
			}
			if len(array(o["simulations"])) > 0 {
				req[Simulations] = true
			}
			if len(array(o["composites"])) > 0 {
				req[Composites] = true
			}
			if obj(o["algorithm"]) != nil {
				req[Algorithm] = true
			}
			if len(array(o["diagrams"])) > 0 {
				req[Diagrams] = true
			}
			if len(array(o["parameters"])) > 0 {
				for _, p := range array(o["parameters"]) {
					item := obj(p)
					if has(item, "variableId") || item["presenter"] == true {
						req[Parameters] = true
					}
					for _, v := range array(item["bindings"]) {
						b := obj(v)
						if has(b, "actionId") || has(b, "motionKind") || has(b, "factor") || has(b, "offset") {
							req[Parameters] = true
						}
					}
				}
			}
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
			// Preserve earlier readers for cosmetic-only changes. Source-relative
			// crops, custom paths, labels and trimmed media alter visible content.
			if directContent(o) {
				req[Direct] = true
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
			for _, point := range array(obj(obj(o["appearance"])["geometry"])["points"]) {
				if obj(point)["move"] == true || obj(point)["close"] == true {
					req[ShapePath] = true
					break
				}
			}
			if has(o, "stopBefore") || has(o, "joinNext") {
				req[Sequence] = true
			}
			for _, v := range array(o["motion"]) {
				if obj(v)["relativePath"] == true || has(obj(v), "dataOrder") {
					req[Sequence] = true
				}
				k := str(obj(v)["kind"])
				switch k {
				case "glow", "shadow", "particles", "blur", "flow":
					opt[Decoration] = true
				case "shapePath":
					req[Timeline], req[ShapePath] = true, true
				case "keyframes":
					for _, u := range array(obj(v)["keys"]) {
						if mode := str(obj(u)["ease"]); mode == "spring" || mode == "inertia" {
							req[Sequence] = true
						}
					}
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

func directContent(o Object) bool {
	if o["x-timeFields"] == true || obj(o["crop"])["space"] == "source" || len(obj(obj(o["appearance"])["geometry"])) > 0 {
		return true
	}
	if a := obj(o["anchor"]); a != nil && (has(a, "router") || a["arrowStart"] == true || has(obj(a["from"]), "port") || has(obj(a["to"]), "port")) {
		return true
	}
	if style := obj(o["style"]); style != nil && (has(style, "boxMode") || style["flipX"] == true || style["flipY"] == true || has(style, "borderDash") || has(style, "codeTheme")) {
		return true
	}
	data := obj(o["data"])
	for _, k := range []string{"partStyles", "cellStyles", "rowStyles", "columnStyles", "labelOverrides", "playback"} {
		if len(obj(data[k])) > 0 {
			return true
		}
	}
	for _, item := range array(data["items"]) {
		if obj(obj(item)["crop"])["space"] == "source" {
			return true
		}
	}
	return false
}
