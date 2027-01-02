package store

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// The same property descriptors are embedded in the player, the editor and
// the MCP catalog. A path is a catalog key, never an arbitrary document path.
func KeyframeSpec(property string) O {
	return Obj(Obj(motionContract()["x-properties"])[property])
}

func propertyTarget(target, kind string) bool {
	switch target {
	case "any":
		return kind != ""
	case "object":
		return kind != "" && kind != "edge"
	case "box":
		return kind != "" && kind != "edge" && kind != "group"
	case "text":
		return kind == "text" || kind == "shape" || kind == "markdown"
	default:
		return target == kind
	}
}

// PropertyAvailable takes an authoring object or its compiled counterpart.
func PropertyAvailable(property string, object O) bool {
	spec := KeyframeSpec(property)
	if spec == nil {
		return false
	}
	target := Str(spec["target"])
	if target == "camera" {
		return object == nil
	}
	kind := Str(object["x-kind"])
	if kind == "" {
		kind = Str(object["type"])
	}
	return propertyTarget(target, kind)
}

var keyColor = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)

func keyNumber(spec O, value any, add bool) bool {
	n := Num(value, math.NaN())
	lo, hi := Num(spec["min"], 0), Num(spec["max"], 0)
	if add {
		lo = -hi
	}
	return n >= lo && n <= hi
}

func keyValueOK(spec O, value any, add bool) bool {
	switch spec["type"] {
	case "number":
		return keyNumber(spec, value, add)
	case "color":
		return keyColor.MatchString(Str(value))
	case "discrete":
		_, ok := value.(bool)
		return ok
	case "vector", "transform":
		o := Obj(value)
		components := List(spec["components"])
		if len(o) != len(components) {
			return false
		}
		for _, k := range components {
			name := Str(k)
			if !keyNumber(KeyframeSpec(name), o[name], add) {
				return false
			}
		}
		return true
	}
	return false
}

func validateProperty(a O, st, prev Step, path string) error {
	id, property := Str(a["id"]), Str(a["property"])
	spec := KeyframeSpec(property)
	if spec == nil {
		return issue("KEYFRAME_PROPERTY", path+"/property", id, property)
	}
	ids := motionIDs(a, "targets")
	if (spec["target"] == "camera") != (len(ids) == 0) {
		return issue("MOTION_TARGET", path+"/targets", id, property)
	}
	for i, k := range ids {
		o := st.S.Elements[k]
		if o == nil {
			o = prev.S.Elements[k]
		}
		if !PropertyAvailable(property, o) {
			return issue("KEYFRAME_PROPERTY", fmt.Sprintf("%s/targets/%d", path, i), id, property, k)
		}
	}
	add := a["blend"] == "add"
	if add && spec["add"] != true {
		return issue("KEYFRAME_BLEND", path+"/blend", id, property)
	}
	if a["additive"] == true || len(motionIDs(a, "to")) > 0 || Has(a, "followId") || Has(a, "viewId") {
		return issue("KEYFRAME_PROPERTY", path, id, property)
	}
	if source := Obj(a["preset"]); source != nil {
		if property != "position" {
			return issue("KEYFRAME_PROPERTY", path+"/preset", id, property)
		}
		if err := validateKeyTimes(source, path+"/preset"); err != nil {
			return err
		}
	}
	if k, ok := a["keys"].(*trajectory.Linear); ok {
		// Packing guarantees the clock and a uniform row structure. The
		// property, blend mode and component ranges are still contextual.
		switch {
		case !k.IsColor() && !k.XY() && spec["type"] == "number":
			for i := range k.Len() {
				if !keyNumber(spec, k.X(i, 0), add) {
					return issue("KEYFRAME_VALUE", fmt.Sprintf("%s/keys/%d/value", path, i), id, property)
				}
			}
			return nil
		case k.IsColor() && spec["type"] == "color":
			return nil
		case k.XY() && property == "position":
			x, y := KeyframeSpec("x"), KeyframeSpec("y")
			for i := range k.Len() {
				if !keyNumber(x, k.X(i, 0), add) || !keyNumber(y, k.Y(i, 0), add) {
					return issue("KEYFRAME_VALUE", fmt.Sprintf("%s/keys/%d/value", path, i), id, property)
				}
			}
			return nil
		}
	}
	keys := List(a["keys"])
	if len(keys) < 2 || len(keys) > 512 {
		return issue("MOTION_KEY_TIME", path+"/keys", id)
	}
	last := -1.
	for i, v := range keys {
		key := Obj(v)
		p := fmt.Sprintf("%s/keys/%d", path, i)
		t := Num(key["t"], -1)
		if !(t > last && t <= 1) || i == 0 && t != 0 || i == len(keys)-1 && t != 1 {
			return issue("MOTION_KEY_TIME", p+"/t", id)
		}
		last = t
		if !keyValueOK(spec, key["value"], add) {
			return issue("KEYFRAME_VALUE", p+"/value", id, property)
		}
		ease := Str(key["ease"])
		b := List(key["bezier"])
		if (ease != "spring" && (Has(key, "stiffness") || Has(key, "damping"))) || ease != "inertia" && Has(key, "inertia") ||
			(spec["type"] == "discrete" && ease != "" && ease != "hold") || (ease == "bezier") != Has(key, "bezier") ||
			ease == "bezier" && (len(b) != 4 || Num(b[0], -1) < 0 || Num(b[2], -1) < 0 || Num(b[0], 2) > 1 || Num(b[2], 2) > 1) {
			return issue("MOTION_CURVE", p+"/ease", id, property)
		}
	}
	return nil
}

// Attribute collisions are checked after scheduling. A vector occupies its
// component lanes as well, so a position and an X-only track cannot silently
// hide one another. At equal times the authored order is the tie breaker.
func propertyLanes(a O) []string {
	switch prop := Str(a["property"]); prop {
	case "position":
		return []string{"x", "y"}
	case "transform":
		return []string{"x", "y", "scale", "rotateZ"}
	case "camera.focus":
		return []string{"camera.x", "camera.y"}
	default:
		return []string{prop}
	}
}

func ordinaryWrites(op *Track, prop string) bool {
	if strings.HasPrefix(prop, "camera.") {
		return op.Action == "camera"
	}
	if prop == "visible" && (op.Action == "show" || op.Action == "hide") {
		return true
	}
	if key, ok := strings.CutPrefix(prop, "style."); ok {
		return Has(Obj(op.Patch["style"]), key)
	}
	return Has(op.Patch, prop)
}

func presetLanes(a O) []string {
	switch k := Str(a["kind"]); k {
	case "path":
		lanes := []string{"x", "y"}
		for _, dim := range []string{"z", "w", "h"} {
			for _, v := range List(a["path"]) {
				if Has(Obj(v), dim) {
					lanes = append(lanes, dim)
					break
				}
			}
		}
		return lanes
	case "follow":
		return []string{"x", "y", "z"}
	case "unfold", "reflow":
		axis := Str(a["axis"])
		if axis == "" {
			if k == "unfold" {
				axis = "z"
			} else {
				axis = "x"
			}
		}
		return []string{axis}
	case "fade", "float", "wipe", "reveal", "fadeOut", "collapse":
		return []string{"visible"}
	case "color":
		return []string{"style.color", "style.bg"}
	case "transform", "match", "merge", "copyTransform", "split":
		return []string{"x", "y", "z", "w", "h", "visible", "style.color", "style.bg"}
	case "camera.depth":
		return nil
	default:
		if strings.HasPrefix(k, "camera.") {
			return []string{"camera.x", "camera.y", "camera.zoom", "camera.roll", "camera.tiltX", "camera.tiltY"}
		}
	}
	return nil
}

// MotionProperties returns the compiler's writable leaf channels. A motion
// preset may own fewer fields at runtime, depending on the target and time.
func MotionProperties(a O) []string {
	if a["kind"] == "keyframes" {
		return propertyLanes(a)
	}
	return presetLanes(a)
}

func checkPropertyLanes(st *Step, paths map[string]string) error {
	type span struct {
		end int
		id  string
	}
	type usage struct{ property, preset span }
	lanes := map[leaf]usage{}
	for _, tr := range st.Motion {
		a := tr.Spec
		id := Str(a["id"])
		props := MotionProperties(a)
		keys := a["kind"] == "keyframes"
		if len(props) == 0 {
			continue
		}
		ids := motionIDs(a, "targets")
		if strings.HasPrefix(props[0], "camera.") {
			ids = []string{""}
		}
		for _, target := range ids {
			for _, p := range props {
				k := leaf{target, p}
				u := lanes[k]
				conflict := func(prev string) error { return issue("MOTION_CONFLICT", paths[id], prev, id, target, p) }
				if keys {
					if tr.Start < u.preset.end {
						return conflict(u.preset.id)
					}
					if tr.Start < u.property.end && !Has(a, "blend") {
						return conflict(u.property.id)
					}
					if tr.End >= u.property.end {
						u.property = span{tr.End, id}
					}
					for _, op := range st.Tracks {
						if op.ID == target && ordinaryWrites(op, p) && overlaps(op, &Track{Start: tr.Start, End: tr.End}) {
							return conflict(op.OpID)
						}
					}
				} else {
					if tr.Start < u.property.end {
						return conflict(u.property.id)
					}
					if tr.End >= u.preset.end {
						u.preset = span{tr.End, id}
					}
				}
				lanes[k] = u
			}
		}
	}
	return nil
}
