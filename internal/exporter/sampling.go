package exporter

import (
	"maps"
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (d *Delivery) StepAt(s Still) store.Step {
	p := d.Plan
	if s.Subplan {
		p, _ = store.Obj(store.Obj(p.Doc["meta"])["x-subplans"])[s.Scene].(*store.Plan)
	}
	if p == nil || s.Index < 0 || s.Index > len(p.Steps) {
		return store.Step{}
	}
	return p.At(s.Index)
}

// Additional candidate times for keyframes, trigger boundaries, eased
// extrema and closest approaches. Mandatory quartiles are never culled.
func sampling(step store.Step, prior store.State) ([]float64, bool) {
	duration := float64(step.Duration)
	if duration <= 0 {
		return nil, false
	}
	samples := map[float64]bool{}
	limited := false
	add := func(v float64) {
		if v <= 0 || v >= duration || math.IsNaN(v) {
			return
		}
		if len(samples) >= 128 {
			limited = true
			return
		}
		samples[math.Round(v*1000)/1000] = true
	}
	for _, fraction := range []float64{.25, .5, .75} {
		add(duration * fraction)
	}
	segment := func(start, end int) {
		a, b := float64(start), float64(end)
		add(a)
		add(b)
		if end-start > 1 {
			add((a + b) / 2)
		}
		if a > 0 {
			add(a - 1)
		}
		if b < duration {
			add(b + 1)
		}
	}
	var walk func(store.Step, int)
	walk = func(st store.Step, offset int) {
		for _, part := range st.Span {
			walk(part, offset)
			offset += part.Duration
			add(float64(offset))
		}
		for _, t := range st.Tracks {
			segment(offset+t.Start, offset+t.End)
			if t.Anim["ease"] == "outBack" || t.Anim["ease"] == "outElastic" {
				add(float64(offset+t.Start) + .6*float64(t.End-t.Start))
			}
		}
		for _, m := range st.Motion {
			segment(offset+m.Start, offset+m.End)
			for _, key := range []string{"path", "lookPath", "keyframes"} {
				path := store.List(m.Spec[key])
				for i, raw := range path {
					if i == 0 || i+1 >= len(path) {
						continue
					}
					ratio := float64(i) / float64(len(path)-1)
					if r := store.Num(store.Obj(raw)["t"], -1); r >= 0 && r <= 1 {
						ratio = r
					}
					add(float64(offset+m.Start) + ratio*float64(m.End-m.Start))
					if len(samples) >= 128 {
						limited = true
						break
					}
				}
			}
		}
	}
	walk(step, 0)
	// A bounding-box trajectory is a candidate generator only. The actual
	// sampled glyph boxes, never this linear prediction, decide collisions.
	if step.Transition == nil && len(prior.Order) <= 400 {
		pos := func(el store.O) (float64, float64) {
			return store.Num(el["x"], 0) + store.Num(el["w"], 0)/2, store.Num(el["y"], 0) + store.Num(el["h"], 0)/2
		}
		for i, id := range prior.Order {
			a, b := prior.Elements[id], step.S.Elements[id]
			if b == nil || a["type"] == "group" || a["type"] == "edge" {
				continue
			}
			ax, ay := pos(a)
			bx, by := pos(b)
			for _, other := range prior.Order[i+1:] {
				c, d := prior.Elements[other], step.S.Elements[other]
				if d == nil || c["type"] == "group" || c["type"] == "edge" {
					continue
				}
				cx, cy := pos(c)
				dx, dy := pos(d)
				vx, vy := bx-ax-(dx-cx), by-ay-(dy-cy)
				speed := vx*vx + vy*vy
				if speed < 4 {
					continue
				}
				t := ((cx-ax)*vx + (cy-ay)*vy) / speed
				if t <= .02 || t >= .98 {
					continue
				}
				if math.Abs(ax-cx+vx*t) < (store.Num(a["w"], 0)+store.Num(c["w"], 0))/2 && math.Abs(ay-cy+vy*t) < (store.Num(a["h"], 0)+store.Num(c["h"], 0))/2 {
					for _, f := range []float64{t - .02, t, t + .02} {
						add(f * duration)
					}
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(samples)), limited
}

func (d *Delivery) VisualSamples() (stops int, limited bool) {
	orig := d.States
	if d.Options.Position != nil || !d.Options.Visual {
		return len(orig), false
	}
	var out []Still
	seen := map[string]bool{}
	for _, v := range orig {
		step := d.StepAt(v)
		if step.Duration > 0 {
			prior := store.State{}
			if !v.Subplan && v.Index > 0 {
				prior = d.Plan.At(v.Index - 1).S
			}
			candidates, capped := sampling(step, prior)
			limited = limited || capped
			for _, ms := range candidates {
				sample := v
				sample.Position = &ms
				out = append(out, sample)
			}
		}
		out = append(out, v)
		if seen[v.Scene] || d.Options.Mode != "" || d.Options.Stage != "" {
			continue
		}
		seen[v.Scene] = true
		info := store.Obj(store.Obj(store.Obj(d.Plan.Doc["meta"])["x-scenes"])[v.Scene])
		views := store.List(info["views"])
		if len(views) > 1 {
			ids := make([]string, 0, 2)
			for _, v := range store.List(info["initialViewIds"]) {
				if id := store.Str(v); id != "" && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
				if len(ids) == 2 {
					break
				}
			}
			for _, v := range views {
				if len(ids) == 2 {
					break
				}
				if id := store.Str(store.Obj(v)["id"]); id != "" && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
			if len(ids) < 2 {
				continue
			}
			for _, mode := range []string{"overview", "single", "pair"} {
				sample := v
				sample.Variant = mode
				if mode == "single" {
					sample.ViewIDs = ids[:1]
				} else if mode == "pair" {
					sample.ViewIDs = ids
				}
				out = append(out, sample)
			}
		}
	}
	d.States = out
	return len(orig), limited
}
