package inspection

import (
	"math"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Construct only reversible geometry edits, never a replacement for text,
// fonts or source data. All suggestions must pass the usual task/lock checks
// and a fresh detached render before being offered for acceptance.
func repair(p *store.Plan, s exporter.Still, code, id string, ev O, frames []stage.Observation) O {
	if p.Book == nil || ev["cameraCrop"] == true || code != "CONTENT_OVERFLOW" && code != "OUTSIDE_PAGE" && code != "TEXT_OVERLAP" {
		return nil
	}
	local := p.Book.Scenes[s.Scene]
	if local == nil || s.Step > len(local.Steps) {
		return nil
	}
	obj := local.At(s.Step).S.Elements[id]
	base := store.Definition(p.Book.Get("scenes", s.Scene), id)
	if base == nil || obj == nil || obj["x-master"] != nil || obj["parentId"] != nil || obj["x-containerId"] != nil || obj["x-locked"] == true || obj["type"] == "edge" || obj["type"] == "group" || store.Num(obj["z"], 0) != 0 {
		return nil
	}
	w, h := store.Viewport(p.Doc)
	width, height := store.Num(obj["w"], 0), store.Num(obj["h"], 0)
	x, y := store.Num(obj["x"], 0), store.Num(obj["y"], 0)
	var box, other stage.Box
	for _, f := range frames {
		if f.Scene != s.Scene || f.Camera || f.View != "" {
			continue
		}
		for _, m := range f.Items {
			if m.ID == id {
				box = m.Box
			}
			if m.ID == ev["other"] {
				other = m.Box
			}
		}
	}
	if box[2] <= 0 || box[3] <= 0 || box[2] > w || box[3] > h {
		return nil
	}
	patch := O{}
	switch code {
	case "CONTENT_OVERFLOW":
		bounds := store.List(ev["box"])
		if len(bounds) != 2 {
			return nil
		}
		gapW := store.Num(ev["width"], 0) - store.Num(bounds[0], width)
		gapH := store.Num(ev["height"], 0) - store.Num(bounds[1], height)
		if gapW > 0 {
			patch["w"] = math.Ceil(width + gapW + 2)
		}
		if gapH > 0 {
			patch["h"] = math.Ceil(height + gapH + 2)
		}
		if x+store.Num(patch["w"], width) > w || y+store.Num(patch["h"], height) > h {
			return nil
		}
	case "OUTSIDE_PAGE":
		dx := max(0, min(box[0], w-box[2])) - box[0]
		dy := max(0, min(box[1], h-box[3])) - box[1]
		if dx != 0 {
			patch["x"] = round(x + dx)
		}
		if dy != 0 {
			patch["y"] = round(y + dy)
		}
	case "TEXT_OVERLAP":
		if other[2] <= 0 || other[3] <= 0 {
			return nil
		}
		gap := math.Inf(1)
		for _, newY := range []float64{other[1] + other[3] + 8, other[1] - 8 - box[3]} {
			if newY >= 0 && newY+box[3] <= h && math.Abs(newY-box[1]) < math.Abs(gap) {
				gap = newY - box[1]
			}
		}
		if math.Abs(gap) > h*.22 {
			return nil
		}
		patch["y"] = round(y + gap)
	}
	if len(patch) == 0 {
		return nil
	}
	for key := range patch {
		if store.Num(obj[key], 0) != store.Num(base[key], 0) {
			return nil
		}
	}
	return O{"type": "update_content", "scene_id": s.Scene, "element_id": id, "patch": patch, "required": true}
}
