package mcp

import (
	"reflect"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The first comparison is with an empty frame. Bounds changes are reported
// independently of pixel changes (a path can grow within a fixed enclosure).
func compareImages(before, after O) O {
	old, next := store.Obj(before["bounds"]), store.Obj(after["bounds"])
	diff := O{"visible": len(next), "layout_count": countRows(after["layout"]), "missing_fonts": countRows(after["fonts"])}
	if before == nil {
		return diff
	}
	if h := store.Str(after["content_digest"]); h != "" && store.Str(before["content_digest"]) != "" {
		diff["image_changed"] = h != before["content_digest"]
	}
	record := func(key string, ids []string) {
		diff[key+"_count"] = len(ids)
		if len(ids) > 0 {
			diff[key] = ids[:min(len(ids), 32)]
		}
	}
	var introduced, moved, gone []string
	for _, id := range contract.Sorted(next) {
		if prev, ok := old[id]; !ok {
			introduced = append(introduced, id)
		} else if !reflect.DeepEqual(prev, next[id]) {
			moved = append(moved, id)
		}
	}
	for _, id := range contract.Sorted(old) {
		if !store.Has(next, id) {
			gone = append(gone, id)
		}
	}
	record("appeared", introduced)
	record("bounds_changed", moved)
	record("disappeared", gone)
	return diff
}
func countRows(x any) int {
	if list, ok := x.([]O); ok {
		return len(list)
	}
	return len(store.List(x))
}
func checkedRequest(a O, v any) (O, error) {
	req := keys(a, "scene_id slide_id view_ids interactions target width height timeout_ms min_font_px")
	if !store.Has(req, "width") && !store.Has(req, "height") {
		req["width"] = 640.
	}
	for k, val := range store.Obj(v) {
		if !slices.Contains([]string{"scene_id", "slide_id", "step_id", "step_index", "position_ms", "progress"}, k) {
			return nil, invalid("frames")
		}
		req[k] = val
	}
	if store.Has(req, "step_id") == store.Has(req, "step_index") {
		return nil, invalid("step_id")
	}
	if store.Has(req, "progress") && (store.Num(req["progress"], -1) < 0 || store.Num(req["progress"], -1) > 1) {
		return nil, invalid("progress")
	}
	for _, k := range []string{"width", "height"} {
		if store.Has(req, k) {
			n := store.Num(req[k], 0)
			if n < 1 || n > 4096 || float64(int(n)) != n {
				return nil, invalid(k)
			}
		}
	}
	return req, nil
}
