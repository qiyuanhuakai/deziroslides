package recording

import (
	"maps"
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Repairs are scoped to one visit, source clock and route occurrence. A
// repeated slide or a matching element ID in another scene is not a match.
type repairSlot struct {
	sourceAddress
	occurrence int
	parent     string
}

func slot(p *Pose) repairSlot {
	return repairSlot{activeAddress(p), p.Occurrence, p.StepID}
}

func (a repairSlot) targets(plan *store.Plan, p *Pose) []O {
	var out []O
	if a.nested {
		key := a.key(plan, -1)
		if key.plan == nil {
			return nil
		}
		for i := 0; i <= len(key.plan.Steps); i++ {
			out = append(out, O{"index": i, "stepId": key.plan.ID(i), "step": i, "durationMs": key.plan.At(i).Duration})
		}
		return out
	}
	for i, st := range plan.Stops {
		if st.SlideID != p.SlideID || st.SceneID != p.SceneID {
			continue
		}
		// This also permits a deliberate choice of a new occurrence when
		// one instance of the page has disappeared from the route.
		out = append(out, O{"index": i, "stepId": st.StepID, "step": st.Index, "route": st.Route + 1, "durationMs": plan.At(i).Duration})
	}
	return out
}

func repairable(code string) bool {
	switch code {
	case "RECORDING_MOTION_LONGER", "RECORDING_MOTION_SHORTER", "RECORDING_TARGET_CHANGED", "RECORDING_STOP_MISSING", "RECORDING_JUMP_MISSING":
		return true
	}
	return false
}

func (s *Segment) describeFaults(plan *store.Plan, row O, start float64) {
	if len(s.Faults) == 0 {
		return
	}
	rows := make([]O, 0, len(s.Faults))
	// Keep one target list per source scene, even if a paused visit has
	// hundreds of affected positions.
	groups := []O{}
	type scope struct {
		scene  string
		nested bool
	}
	group := map[scope]int{}
	counts := map[repairSlot]int{}
	for _, f := range s.Faults {
		if repairable(f.Code) {
			counts[slot(s.Visit.Events[f.Event].Pose)]++
		}
	}
	for _, f := range s.Faults {
		e := s.Visit.Events[f.Event]
		pose := e.Pose
		a := slot(pose)
		index := -1
		if repairable(f.Code) {
			key := scope{a.scene, a.nested}
			var found bool
			index, found = group[key]
			if !found {
				index = len(groups)
				group[key] = index
				groups = append(groups, O{"sceneId": a.scene, "targets": a.targets(plan, pose)})
			}
		}
		rows = append(rows, O{"event": f.Event, "code": f.Code, "stepId": a.step, "sceneId": a.scene, "viewId": a.view, "occurrence": a.occurrence, "group": index, "count": counts[a],
			"startMs": start + e.At, "endMs": start + f.End, "sourceMs": pose.Position, "sourceEndMs": pose.positionAt(f.End - e.At), "durationMs": pose.Duration,
			"direction": pose.Direction, "status": pose.Status})
	}
	row["intervals"], row["groups"] = rows, groups
}

// Repair maps either one affected interval or all broken intervals of
// this source in this visit. Command times, narration, strokes, pauses
// and the boundary before the next visit are never retimed.
func Repair(plan *store.Plan, t Take, visit string, event int, oldStep string, newIndex int, all bool) (Take, error) {
	i := VisitIndex(t, visit)
	if plan == nil || i < 0 || newIndex < 0 {
		return Take{}, problem("INVALID_VISITS", visit)
	}
	v := t.Visits[i]
	if event < 0 || event >= len(v.Events) || v.Events[event].Pose == nil {
		return Take{}, problem("RECORDING_STOP_MISSING", visit)
	}
	a := slot(v.Events[event].Pose)
	if a.step != oldStep {
		return Take{}, problem("RECORDING_CONFLICT", visit)
	}
	single := t
	single.Visits = t.Visits[i : i+1]
	seg := Resolve(plan, single).Segments[0]
	v.Events = slices.Clone(v.Events)
	cache := sourceCache{}
	applied := false
	for _, f := range seg.Faults {
		if !repairable(f.Code) || !all && f.Event != event {
			continue
		}
		original := v.Events[f.Event].Pose
		if slot(original) != a {
			continue
		}
		updated, err := a.move(plan, original, newIndex, cache)
		if err != nil {
			return Take{}, err
		}
		v.Events[f.Event].Pose = updated
		applied = applied || f.Event == event
	}
	if !applied {
		return Take{}, problem("RECORDING_CONFLICT", visit)
	}
	t.Visits = slices.Clone(t.Visits)
	t.Visits[i] = v
	return t, nil
}

func (a repairSlot) move(plan *store.Plan, original *Pose, to int, cache sourceCache) (*Pose, error) {
	p := *original
	dest := a.key(plan, to)
	if dest.plan == nil || to < 0 || to > len(dest.plan.Steps) {
		return nil, problem("RECORDING_STOP_MISSING", a.step)
	}
	dest.index = to
	if a.nested {
		id := dest.plan.ID(to)
		if a.view != "" {
			if _, ok := p.Columns[a.view]; !ok {
				return nil, problem("RECORDING_VIEW_MISSING", a.view)
			}
			p.Columns = maps.Clone(p.Columns)
			p.Columns[a.view] = id
		} else {
			p.LocalStep = id
		}
	} else {
		if to >= len(plan.Stops) || plan.Stops[to].SlideID != p.SlideID || plan.Stops[to].SceneID != p.SceneID {
			return nil, problem("RECORDING_STOP_MISSING", a.step)
		}
		p.StepID, p.Occurrence = plan.Stops[to].StepID, address(plan, to, nil).Occurrence
	}
	p.Source = cache.stamp(dest)
	d := float64(p.Source.Duration)
	old := p.Duration
	if d != old {
		// Map both the interruption and its local velocity. Scaling only
		// the initial position would make later pauses and reversals jump.
		p.PlayRate = 0
		switch {
		case d == 0:
			p.Position = 0
		case old == 0:
			p.Position = d
			if p.Direction == "reverse" {
				p.Position = 0
			}
		default:
			p.Position = math.Min(d, p.Position*d/old)
			if p.Status == "playing" {
				p.PlayRate = original.rate() * d / old
			}
		}
		p.Duration = d
	}
	if _, issue := resolvePose(plan, &p, cache); issue != "" {
		return nil, problem(issue, a.scene, a.step)
	}
	return &p, nil
}
