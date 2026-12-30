package engine

import (
	"math"
	"strconv"
)

// A span or a clipped window can place the cursor on a different row
// from the track. Always resolve the source on the track's actual row.
type sourceRef struct {
	row int
	key string
}

func (d *Deck) registerSources(row int, tracks []*Track) {
	for i, t := range tracks {
		if t.Anim["type"] != "spawnFrom" {
			continue
		}
		if d.origins == nil {
			d.origins = make(map[*Track]sourceRef)
		}
		scene, _ := Address(d.Plan, row)
		key := strconv.Quote(str(Meta(d.Plan)["x-sceneId"])) + "/" + strconv.Quote(scene) + "/" + strconv.Itoa(row) + "/" + strconv.Itoa(i)
		d.origins[t] = sourceRef{row, key}
	}
}

// The core fixes the pose and text at the start of the track. A host can
// return a glyph measurement in page coordinates via textPoints on a
// second sample. The resolved position then propagates to wires and groups.
func (d *Deck) spawnOrigin(row int, t *Track, flat bool, opts Object) (Point, *PaintNode) {
	if d.expanded != nil {
		d = d.expanded
	}
	ref, ok := d.origins[t]
	if ok {
		row = ref.row
	}
	key := ref.key
	if flat {
		key += "/flat"
	}
	source := obj(t.Anim["source"])
	ranged := len(list(source["range"])) == 2
	if ranged && ok {
		if xy := list(obj(opts["textPoints"])[key]); len(xy) == 2 {
			x, y := num(xy[0], math.NaN()), num(xy[1], math.NaN())
			if finite(x) && finite(y) {
				return Point{x, y}, nil
			}
		}
	}
	initial := d.sample(row, float64(t.Start), t)
	from := str(source["elementId"])
	g := Project(initial, d.Width, d.Height, flat, nil).Objects[from]
	if g == nil {
		return Point{}, nil
	}
	center := g.At(.5, .5)
	if !ranged {
		return center, nil
	}
	o := initial.State.Elements[from]
	text := str(or(o["content"], o["text"]))
	if g.Back {
		text = str(o["backContent"])
	}
	return center, &PaintNode{ID: from, Source: key, Object: o, Kind: str(or(o["x-kind"], o["type"])), Style: obj(o["style"]), Projected: g, Box: g.Box, Width: num(o["w"], 1), Height: num(o["h"], 1), Alpha: 1, Text: text}
}
