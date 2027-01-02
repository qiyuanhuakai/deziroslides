package inspection

import (
	"math"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func covered(a, b stage.Box) float64 {
	if a[2]*a[3] <= 0 {
		return 0
	}
	w := max(0, min(a[0]+a[2], b[0]+b[2])-max(a[0], b[0]))
	h := max(0, min(a[1]+a[3], b[1]+b[3])-max(a[1], b[1]))
	return min(1, w*h/(a[2]*a[3]))
}
func (r *report) visuals() {
	last := map[string]map[string]stage.Measurement{}
	lastTime := map[string]float64{}
	lastStep := map[string]int{}
	notified := map[[4]string]bool{}
	minimum := r.d.Options.MinProjected
	width, height := store.Viewport(r.plan.Doc)
	viewportScale := min(float64(r.d.Width)/width, float64(r.d.Height)/height)
	for i, s := range r.d.States {
		for _, v := range r.samples[i] {
			if v.Scene == "" {
				v.Scene = s.Scene
			}
			key := v.Scene + "/" + v.View
			info := store.Obj(store.Obj(store.Obj(r.d.Plan.Doc["meta"])["x-scenes"])[v.Scene])
			active := map[string]bool{}
			keyboard := map[string]bool{}
			for _, control := range store.List(info["controls"]) {
				widget := store.Obj(control)
				if id := store.Str(widget["elementId"]); widget["kind"] == "handle" && id != "" {
					active[id], keyboard[id] = true, true
				}
			}
			for _, event := range store.List(info["events"]) {
				on := store.Obj(store.Obj(event)["on"])
				if store.Has(on, "stepId") && s.Index < len(r.d.Plan.Stops) && on["stepId"] != r.d.Plan.Stops[s.Index].StepID {
					continue
				}
				if id := store.Str(on["elementId"]); id != "" {
					switch on["type"] {
					case "activate", "click", "key", "hover", "selection":
						active[id], keyboard[id] = true, true
					case "drag":
						active[id] = true
					}
				}
			}
			items := map[string]stage.Measurement{}
			var prev *stage.Measurement
			for _, m := range v.Items {
				items[m.ID] = m
				if m.Alpha < .12 {
					continue
				}
				add := func(code, level string, probability float64, ev O) {
					ev["scene"] = v.Scene
					if v.View != "" {
						ev["view_id"] = v.View
					}
					r.add(i, code, m.ID, level, probability, ev)
				}
				// Authored CSS font size stays independent of the device. The
				// projected threshold includes both camera scale and letterboxing.
				projected := m.Projected * viewportScale
				// A float32 projection can turn an exact 16px glyph into
				// 15.999999px. Keep the check finer than the reported 0.01px.
				if m.Size > 0 && projected+1e-5 < minimum {
					add("PROJECTED_SMALL", "review", .91, O{"projectedPx": round(projected), "minProjectedPx": minimum, "sizePx": m.Size})
				}
				if m.Contrast > 0 && m.Contrast < 3 && m.Projected > 0 {
					add("LOW_CONTRAST", "review", .74, O{"ratio": round(m.Contrast), "localBackground": true})
				}
				if active[m.ID] && (!keyboard[m.ID] || m.Interactive && !m.Keyboard) {
					add("KEYBOARD_TARGET", "review", .8, O{})
				}
				interactive := active[m.ID] || m.Interactive
				if len(m.Lines) > 0 || interactive {
					best, over := 0., ""
					areas := m.Lines
					if interactive {
						areas = []stage.Box{m.Box}
					}
					for _, q := range v.Items {
						if !q.Opaque || q.ID == m.ID || q.Z <= m.Z {
							continue
						}
						for _, a := range areas {
							if n := covered(a, q.Box); n > best {
								best, over = n, q.ID
							}
						}
					}
					if interactive && best > .8 {
						add("BLOCKED_CONTROL", "review", .94, O{"coverage": round(best), "other": over})
					} else if best > .2 {
						add("PARTIAL_OCCLUSION", "review", .78, O{"coverage": round(best), "other": over})
					}
				}
				// Geometric order is only a review cue. The author's order may be deliberate.
				if m.Kind == "text" && m.Size > 0 && s.Variant == "" && s.Position == nil {
					if prev != nil && prev.Box[1]-m.Box[1] > v.Height*.48 && math.Abs(m.Box[0]-prev.Box[0]) < v.Width*.1 {
						add("READING_ORDER", "advice", .56, O{"other": prev.ID})
					}
					prev = &m
				}
				if old, ok := last[key][m.ID]; ok && lastStep[key] == s.Index && m.Kind == "text" && s.Variant == "" && !v.Camera {
					t := milliseconds(r.d, s)
					delta := math.Hypot(old.Box[0]-m.Box[0], old.Box[1]-m.Box[1])
					dt := t - lastTime[key]
					if dt > 0 && dt < 90 && delta > math.Max(80, v.Width*.2) {
						add("LABEL_JUMP", "review", .73, O{"distance": round(delta), "from_ms": lastTime[key], "to_ms": t})
					}
				}
			}
			if s.Variant == "" {
				last[key] = items
				lastTime[key] = milliseconds(r.d, s)
				lastStep[key] = s.Index
			}
			for _, link := range v.Links {
				// A partially drawn wire or a hidden endpoint intentionally has
				// no visible contact. Account for the arrow padding at both ends.
				if items[link.From].Alpha < .12 || items[link.To].Alpha < .12 {
					continue
				}
				for k, other := range []string{link.From, link.To} {
					box := items[other].Box
					x, y := link.Ends[2*k], link.Ends[2*k+1]
					gap := math.Hypot(max(0, box[0]-x, x-box[0]-box[2]), max(0, box[1]-y, y-box[1]-box[3]))
					if gap > math.Max(20, math.Min(v.Width, v.Height)*.025) {
						r.add(i, "CONNECTOR_GAP", link.ID, "review", .85, O{"scene": v.Scene, "view_id": v.View, "other": other, "gap": round(gap), "endpoint": []float64{round(x), round(y)}})
					}
				}
			}
			for _, m := range v.Misses {
				var fromScene string
				if s.Index > 0 && s.Index <= len(r.d.Plan.Stops) {
					fromScene = r.d.Plan.Stops[s.Index-1].SceneID
				}
				key := [4]string{fromScene, v.Scene, m[0], m[1]}
				if notified[key] {
					continue
				}
				notified[key] = true
				r.add(i, "MORPH_MISMATCH", m[1], "review", .99, O{"scene": v.Scene, "view_id": v.View, "fromScene": fromScene, "other": m[0], "fallback": "crossfade"})
			}
			if r.plan.Book != nil {
				local := r.plan.Book.Scenes[v.Scene]
				if local == nil || s.Step < 0 || s.Step > len(local.Steps) {
					continue
				}
				// Use the compiled intervals, including soft-constraint resolution,
				// not the entire scene's unfiltered declaration list.
				for _, row := range store.List(local.At(s.Step).S.Camera["x-constraints"]) {
					relation := store.Obj(row)
					if relation["type"] != "follow" && relation["type"] != "anchor" || s.Step < int(store.Num(relation["first"], 0)) || s.Step > int(store.Num(relation["last"], 0)) {
						continue
					}
					sources := store.List(relation["sourceIds"])
					if len(sources) == 0 {
						continue
					}
					id, source := store.Str(relation["targetId"]), store.Str(sources[0])
					a, b := items[id], items[source]
					if a.Alpha < .12 || b.Alpha < .12 || a.Kind != "text" || v.Camera {
						continue
					}
					dx := math.Max(a.Box[0]-b.Box[0]-b.Box[2], b.Box[0]-a.Box[0]-a.Box[2])
					dy := math.Max(a.Box[1]-b.Box[1]-b.Box[3], b.Box[1]-a.Box[1]-a.Box[3])
					gap := math.Hypot(math.Max(0, dx), math.Max(0, dy))
					if gap > math.Min(v.Width, v.Height)*.45 {
						r.add(i, "CAPTION_GAP", id, "review", .68, O{"other": source, "gap": round(gap), "scene": v.Scene, "view_id": v.View})
					}
				}
			}
		}
	}
}
