package ui

import (
	"cmp"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Only compare fields the inspector can apply to the entire selection. Work
// from resolved objects at this step, not the possibly different base state.
type objectSelection []Object

func (p panel) selectedObjects() objectSelection {
	ids := make(map[string]bool, len(p.Selected))
	for _, id := range p.Selected {
		ids[id] = true
	}
	out := make(objectSelection, 0, len(ids))
	for _, o := range p.Objects {
		if ids[str(o["id"])] {
			out = append(out, o)
		}
	}
	return out
}

func (sel objectSelection) mixed(field string) bool {
	if len(sel) < 2 {
		return false
	}
	first := selectionValue(sel[0], field)
	for _, o := range sel[1:] {
		if selectionValue(o, field) != first {
			return true
		}
	}
	return false
}

// Explicit defaults and inherited defaults should not be reported as different.
func selectionValue(o Object, key string) string {
	style := store.Obj(o["style"])
	switch key {
	case "fontFamily":
		return cmp.Or(str(style[key]), "Segoe UI")
	case "fontWeight":
		return str(store.Num(style[key], 400) >= 600 || style[key] == "bold")
	case "textAlign":
		fallback := "left"
		if o["type"] == "shape" {
			fallback = "center"
		}
		return cmp.Or(str(style[key]), fallback)
	case "shape":
		return cmp.Or(str(o[key]), "rect")
	case "bg", "border", "color":
		return strings.ToLower(str(style[key]))
	case "visible":
		return str(o[key] != false)
	case "lockedLayout":
		return str(store.Obj(o["meta"])[key] == true)
	case "scale", "opacity":
		return str(store.Num(o[key], 1))
	default:
		return str(store.Num(o[key], 0))
	}
}
