package mcp

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Inspect the isolated candidate at action boundaries and midpoints, plus
// neighboring stops. No file is produced by these native measurement calls.
const maxChecks = 18

type probe struct {
	scene string
	step  int
	at    float64
}
type extent [4]float64
type measurement struct {
	sample        probe
	bounds        map[string]extent
	issues, fonts int
}

func probes(r store.Snapshot, reports []compose.Report) ([]probe, bool) {
	all := []probe{}
	add := func(u probe) {
		if len(all) <= maxChecks && !slices.Contains(all, u) {
			all = append(all, u)
		}
	}
	for _, report := range reports {
		p := r.Book.Scenes[report.Scene]
		if p == nil {
			continue
		}
		for _, v := range report.Samples {
			i := p.Index(v.Step)
			if i > 0 {
				add(probe{v.Scene, i, min(float64(p.At(i).Duration), v.At)})
			}
		}
	}
	for _, report := range reports {
		p := r.Book.Scenes[report.Scene]
		if p == nil {
			continue
		}
		if len(p.Steps) == 0 {
			add(probe{report.Scene, 0, 0})
		}
		for i := 1; i <= len(p.Steps) && len(all) <= maxChecks; i++ {
			end := float64(p.At(i).Duration)
			add(probe{report.Scene, i, end})
			if end > 0 {
				add(probe{report.Scene, i, end * .5})
			}
		}
	}
	return all[:min(len(all), maxChecks)], len(all) > maxChecks
}
func box(v any) (extent, bool) {
	var b extent
	switch x := v.(type) {
	case [4]float32:
		for i := range x {
			b[i] = float64(x[i])
		}
	case []any:
		if len(x) != 4 {
			return b, false
		}
		for i := range x {
			b[i] = store.Num(x[i], math.NaN())
		}
	default:
		return b, false
	}
	for _, x := range b {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return b, false
		}
	}
	return b, b[2] > 0 && b[3] > 0
}
func (s *Service) measureCandidate(ctx context.Context, r store.Snapshot, samples []probe) ([]measurement, error) {
	if s.Preview == nil {
		return nil, problem("LAYOUT_UNAVAILABLE", "checks")
	}
	out := make([]measurement, 0, len(samples))
	for _, u := range samples {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		frame, err := s.call(ctx, "wait_for_render_settle", O{"scene_id": u.scene, "step_index": float64(u.step), "position_ms": u.at, "width": 640., "measure_only": true, "capture_backend": "mygo.offscreen"}, r)
		if err != nil {
			return nil, err
		}
		if id := store.Str(frame["preview_id"]); id != "" && s.Release != nil {
			s.Release(id)
		}
		m := measurement{u, map[string]extent{}, countRows(frame["layout"]), countRows(frame["fonts"])}
		for id, v := range store.Obj(frame["bounds"]) {
			if b, ok := box(v); ok {
				m.bounds[id] = b
			}
		}
		out = append(out, m)
	}
	return out, nil
}
func (b extent) inside(w, h float64) bool {
	return b[0] >= 0 && b[1] >= 0 && b[0]+b[2] <= w && b[1]+b[3] <= h
}
func (b extent) intersects(o extent) bool {
	return b[0]+b[2]+3 > o[0] && o[0]+o[2]+3 > b[0] && b[1]+b[3]+3 > o[1] && o[1]+o[3]+3 > b[1]
}
func (b extent) shift(dx, dy float64) extent { b[0] += dx; b[1] += dy; return b }

// A label must have one fixed placement on every sampled frame. Ignore
// backgrounds only if they cover the entire viewport. Movable is opt-in.
// No rotation, hand placement, data/constraint binding or group adjustment.
func measureCost(w, h float64, id, scene string, shots []measurement, dx, dy float64) (int, bool) {
	count, seen := 0, false
	var last extent
	for _, shot := range shots {
		if shot.sample.scene != scene {
			continue
		}
		b, ok := shot.bounds[id]
		if !ok {
			continue
		}
		if seen && b != last {
			return 0, false
		}
		last, seen = b, true
		b = b.shift(dx, dy)
		if !b.inside(w, h) {
			count++
		}
		for other, a := range shot.bounds {
			if other == id || a[2] >= w && a[3] >= h {
				continue
			}
			if b.intersects(a) {
				count++
			}
		}
	}
	return count, seen
}
func fixLabel(ctx context.Context, r store.Snapshot, reports []compose.Report, shots []measurement) (O, int) {
	w, h := store.Viewport(r.Doc)
	remaining := 4096
	for _, report := range reports {
		sc := store.Find(r.Doc, "scenes", report.Scene)
		if report.Review || len(report.Preserved) != 0 || len(store.List(sc["bindings"])) > 0 || len(store.List(sc["relations"])) > 0 || len(store.List(sc["views"])) > 0 {
			continue
		}
		b, err := compose.Read(sc, report.ID)
		if err != nil {
			continue
		}
		for _, v := range store.List(store.Obj(sc["base"])["elements"]) {
			e := store.Obj(v)
			id := store.Str(e["id"])
			if e["type"] != "text" || e["x-author"] != report.ID || e["x-movable"] != true || e["x-group"] != nil || e["x-component"] != nil || e["groupId"] != nil || e["locked"] == true || store.Obj(e["meta"])["lockedLayout"] == true || store.Num(e["rotation"], 0) != 0 {
				continue
			}
			if !slices.Contains([]string{"", "label", "annotation"}, store.Str(e["role"])) {
				continue
			}
			base := b.Baseline["elements#"+id]
			x, y := store.Num(e["x"], 0), store.Num(e["y"], 0)
			if store.Num(base["x"], math.NaN()) != x || store.Num(base["y"], math.NaN()) != y {
				continue
			}
			if ctx.Err() != nil || remaining < 33 {
				return nil, 0
			}
			remaining -= 33
			before, ok := measureCost(w, h, id, report.Scene, shots, 0, 0)
			if !ok || before == 0 {
				continue
			}
			for d := 8.; d <= 64; d += 8 {
				for _, offset := range [][2]float64{{0, -d}, {0, d}, {d, 0}, {-d, 0}} {
					dx, dy := offset[0], offset[1]
					if score, ok := measureCost(w, h, id, report.Scene, shots, dx, dy); ok && score == 0 {
						return O{"type": "update_base_element", "element_id": id, "scene_id": report.Scene, "patch": O{"x": x + dx, "y": y + dy}, "required": true}, before
					}
				}
			}
		}
	}
	return nil, 0
}
func improves(p *store.Plan, cmd O, old, next []measurement) bool {
	w, h := store.Viewport(p.Doc)
	id, sid := store.Str(cmd["element_id"]), store.Str(cmd["scene_id"])
	if n, ok := measureCost(w, h, id, sid, next, 0, 0); n != 0 || !ok || len(old) != len(next) {
		return false
	}
	for i, b := range old {
		a := next[i]
		if a.issues > b.issues || a.fonts > b.fonts || len(a.bounds) != len(b.bounds) {
			return false
		}
		for k, rect := range b.bounds {
			if k == id && b.sample.scene == sid {
				continue
			}
			if a.bounds[k] != rect {
				return false
			}
		}
	}
	return true
}

// The incoming ticket is only a staging value under the service lock.
// Each improvement is re-preflighted under the same policy and re-measured.
// We retain no new ticket unless its geometry is strictly better. The source
// and all approved corrections stay in a single reversible proposal group.
func (s *Service) audit(ctx context.Context, r store.Snapshot, args, out O, reports []compose.Report, repair bool) (O, error) {
	limited, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cand := r
	cand.Plan = s.author.checked
	samples, truncated := probes(cand, reports)
	measured, err := s.measureCandidate(limited, cand, samples)
	if err != nil {
		return nil, err
	}
	changes := []O{}
	attempts := 0
	if repair {
		for attempts < 3 {
			cmd, old := fixLabel(limited, cand, reports, measured)
			if cmd == nil {
				break
			}
			attempts++
			test := store.With(args, O{"operations": append(slices.Clone(store.List(args["operations"])), cmd)})
			ticket, checked, err := s.prepare(limited, r, test)
			if err != nil || ticket.Task.Mode != s.author.ticket.Task.Mode || slices.ContainsFunc(ticket.Groups, func(g store.ChangeGroup) bool { return len(g.Summary.Skipped) > 0 }) {
				break
			}
			stage := r
			stage.Plan = checked
			next, err := s.measureCandidate(limited, stage, samples)
			if err != nil || !improves(checked, cmd, measured, next) {
				break
			}
			changed := keys(cmd, "scene_id element_id patch")
			changed["prior_conflicts"] = old
			changes = append(changes, changed)
			s.author.ticket, s.author.checked = ticket, checked
			args, measured, cand = test, next, stage
			addSummary(ticket, out)
			delete(out, "proposal_id")
			out["preflight_id"] = ticket.Digest
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	frames := []O{}
	for _, m := range measured {
		frames = append(frames, O{"scene_id": m.sample.scene, "step_index": m.sample.step, "position_ms": m.sample.at, "visible": len(m.bounds), "layout_count": m.issues, "missing_fonts": m.fonts})
	}
	out["sampled_frames"] = frames
	out["sample_limit_reached"] = truncated
	out["repair_summary"] = O{"attempts": attempts, "changes": changes, "limit": 3}
	return out, nil
}
