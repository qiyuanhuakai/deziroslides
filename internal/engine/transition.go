package engine

import (
	"maps"
	"math"
	"reflect"
	"slices"
)

type Mix struct {
	fixed            *boundary
	liveFrom, liveTo bool
	Misses           [][2]string       `json:"misses"`
	Mode             string            `json:"mode"`
	Width            float64           `json:"width"`
	Height           float64           `json:"height"`
	From             State             `json:"from"`
	To               State             `json:"to"`
	Source           *Frame            `json:"sourceFrame"`
	Target           *Frame            `json:"targetFrame"`
	Prev             map[string]string `json:"prev"`
	Pairs            map[string]string `json:"pairs"`
	Ratio            float64           `json:"ratio"`
	DX               float64           `json:"dx"`
	DY               float64           `json:"dy"`
}

type boundary struct {
	source, target Frame
	pairs          map[string]string
	misses         [][2]string
}

func continuity(s State) map[string]string {
	out := map[string]string{}
	for _, id := range s.Order {
		key := str(s.Elements[id]["x-continuityId"])
		if key == "" {
			continue
		}
		if _, ok := out[key]; ok {
			out[key] = ""
		} else {
			out[key] = id
		}
	}
	return out
}
func canMorph(a, b Object) bool {
	kind := a["x-kind"]
	if a["type"] == "edge" || a["type"] != b["type"] || a["shape"] != b["shape"] || kind != b["x-kind"] {
		return false
	}
	if kind != "svg" && a["x-assetId"] != b["x-assetId"] {
		return false
	}
	for _, k := range []string{"x-cells", "x-dataset", "backContent"} {
		if !reflect.DeepEqual(a[k], b[k]) {
			return false
		}
	}
	if truth(kind) && kind != "svg" && kind != "image" && !reflect.DeepEqual(a["x-source"], b["x-source"]) {
		return false
	}
	return a["type"] == "text" || a["text"] == b["text"] && a["content"] == b["content"]
}

// PrepareBoundary computes the ordinary end and start poses without
// running controls, simulations, layouts or other live page content. The
// active side is still evaluated against the caller's inputs on every frame.
func (d *Deck) PrepareBoundary(i int) {
	if i > 0 && i < len(d.lines) && d.expanded == nil && d.step(i).Transition != nil {
		d.boundary(i)
	}
}

func (d *Deck) boundary(i int) *boundary {
	if b := d.boundaries[i]; b != nil {
		return b
	}
	tr := d.step(i).Transition
	b := &boundary{source: d.Sample(i-1, math.Inf(1)), target: d.pose(i, 0, Empty(tr.Base)), pairs: map[string]string{}, misses: [][2]string{}}
	b.target.Clock = Object{"sceneMs": 0., "stepMs": 0., "localMs": 0., "progress": 0., "stepProgress": 0.}
	if tr.Type == "morph" {
		left, right := b.source.State, b.target.State
		explicit := map[string]string{}
		reserved := map[string]bool{}
		for _, v := range tr.Matches {
			m := obj(v)
			to := str(m["to"])
			if truth(m["disabled"]) {
				to = ""
			}
			explicit[str(m["from"])] = to
		}
		for _, id := range explicit {
			reserved[id] = true
		}
		from, to := continuity(left), continuity(right)
		for _, id := range left.Order {
			o := left.Elements[id]
			dest, manual := explicit[id]
			if !manual {
				key := str(o["x-continuityId"])
				if from[key] != id || o["type"] == "edge" {
					continue
				}
				dest = to[key]
				if reserved[dest] {
					continue
				}
			}
			if dest == "" || right.Elements[dest] == nil || b.pairs[dest] != "" {
				continue
			}
			if canMorph(o, right.Elements[dest]) {
				b.pairs[dest] = id
			} else {
				b.misses = append(b.misses, [2]string{id, dest})
			}
		}
	}
	d.boundaries[i] = b
	return b
}
func (d *Deck) background(i int) string {
	if i >= 0 && i < len(d.Plan.Stops) && d.Plan.Stops[i].Background != "" {
		return d.Plan.Stops[i].Background
	}
	return "#ffffff"
}

var cropDefaults = Object{"x": 0., "y": 0., "width": 1., "height": 1.}

// Keep just the current transition's static ID mapping. Live input can
// replace either endpoint, in which case its layout is rebuilt in full.
type transitionBase struct {
	ends        *boundary
	state       State
	prev, remap map[string]string
}

// Preserve scene-local identity by assigning fresh temporary keys to every
// outgoing node, including its parents, anchors and edge endpoints.
func buildTransition(ends *boundary, a, b State) *transitionBase {
	state := fork(b)
	state.Order = make([]string, 0, len(a.Order)+len(b.Order))
	prev, remap := map[string]string{}, map[string]string{}
	for to, from := range ends.pairs {
		remap[from] = to
	}
	for _, id := range a.Order {
		if remap[id] != "" {
			continue
		}
		tmp := "@" + id
		for state.Elements[tmp] != nil || prev[tmp] != "" {
			tmp = "@" + tmp
		}
		prev[tmp], remap[id] = id, tmp
		state.Order = append(state.Order, tmp)
	}
	for _, key := range state.Order {
		row := merge(a.Elements[prev[key]], Object{"id": key})
		for _, k := range []string{"parentId", "from", "to"} {
			if v := str(row[k]); v != "" {
				row[k] = remap[v]
			}
		}
		if anchor := obj(row["x-anchor"]); truth(anchor["targetId"]) {
			row["x-anchor"] = merge(anchor, Object{"targetId": remap[str(anchor["targetId"])]})
		}
		state.Elements[key] = row
	}
	state.Order = append(state.Order, b.Order...)
	return &transitionBase{ends, state, prev, remap}
}

func (d *Deck) crossPage(i int, ms float64, project func(Frame, int) Frame) Frame {
	ends := d.boundary(i)
	s, t := ends.source, ends.target
	if project != nil {
		s = project(s, i-1)
		t = project(t, i)
	}
	if ms <= 0 {
		s.Background = d.background(i - 1)
		return s
	}
	st := d.step(i)
	tr := st.Transition
	r := Ease("inOutQuad", ms/max(1, float64(st.Duration)))
	a, b := s.State, t.State
	base := d.crossing
	if project != nil || base == nil || base.ends != ends {
		base = buildTransition(ends, a, b)
		if project == nil {
			d.crossing = base
		}
	}
	state, prev, remap := base.state, base.prev, base.remap
	if len(ends.pairs) != 0 {
		state.Elements = maps.Clone(state.Elements)
	}
	for to, from := range ends.pairs {
		el, dest := a.Elements[from], b.Elements[to]
		out := merge(dest, interpolate(el, dest, r, false))
		if truth(el["x-crop"]) || truth(dest["x-crop"]) {
			out["x-crop"] = interpolate(merge(cropDefaults, obj(el["x-crop"])), merge(cropDefaults, obj(dest["x-crop"])), r, false)
		}
		out["style"] = merge(obj(dest["style"]), interpolate(obj(el["style"]), obj(dest["style"]), r, true))
		state.Elements[to] = out
	}
	slide := tr.Type == "slide" || tr.Type == "cover"
	result := Empty(state)
	mix := &Mix{Misses: ends.misses, Mode: tr.Type, Width: d.Width, Height: d.Height, From: a, To: b, Source: &s, Target: &t, Prev: prev, Pairs: ends.pairs, Ratio: r}
	if project == nil {
		mix.fixed = ends
	}
	if slide {
		switch tr.Direction {
		case "right":
			mix.DX = d.Width
		case "up":
			mix.DY = -d.Height
		case "down":
			mix.DY = d.Height
		default:
			mix.DX = -d.Width
		}
	}
	result.Mix = mix
	motion := maps.Clone(t.Motion)
	if motion == nil {
		motion = map[string][]Object{}
	}
	for id, items := range s.Motion {
		if tmp := remap[id]; tmp != "" && ends.pairs[tmp] == "" {
			motion[tmp] = items
		}
	}
	for to, from := range ends.pairs {
		el, dest := a.Elements[from], b.Elements[to]
		word := el["type"] == "text" && !truth(el["x-kind"]) && (el["text"] != dest["text"] || el["content"] != dest["content"])
		svg := el["x-kind"] == "svg" && el["x-assetId"] != dest["x-assetId"]
		if !word && !svg {
			continue
		}
		copyFields(state.Elements[to], el, "x-assetId", "content", "text")
		kind := "word"
		if svg {
			kind = "path"
		}
		action := Object{"version": 1., "id": "match-" + to, "kind": "match", "match": kind, "targets": []any{to}, "destination": dest}
		motion[to] = append(slices.Clone(motion[to]), Object{"a": action, "duration": float64(st.Duration), "active": true, "raw": r, "r": r, "t": ms, "past": false, "future": false})
	}
	result.Motion = motion
	for _, id := range state.Order {
		if state.Elements[id]["type"] == "edge" {
			alpha := r
			if slide {
				alpha = 1
			} else if prev[id] != "" {
				alpha = 1 - r
			}
			result.FX[id] = Object{"alpha": alpha}
		}
	}
	result.Background = ColorMix(d.background(i-1), d.background(i), r)
	return result
}
