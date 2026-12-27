package recording

import (
	"math"
	"reflect"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func VisitIndex(t Take, id string) int {
	return slices.IndexFunc(t.Visits, func(v Visit) bool { return v.ID == id })
}

// Entry resolves only the entrance, so a deleted step later in a visit can
// be repaired by recording again. Never fall back to the same ordinal.
func Entry(plan *store.Plan, t Take, visit string) (Stop, error) {
	i := VisitIndex(t, visit)
	if i < 0 {
		return Stop{}, problem("INVALID_VISITS", visit)
	}
	v := t.Visits[i]
	if len(v.Events) == 0 || v.Events[0].Pose == nil {
		return Stop{}, problem("INVALID_RECORDING", visit)
	}
	v.Events = v.Events[:1]
	t.Visits = []Visit{v}
	r := Resolve(plan, t)
	if len(r.Issues) > 0 {
		return Stop{}, &r.Issues[0]
	}
	var c Cursor
	return r.Frame(&c, 0), nil
}

func endPose(v Visit) *Pose {
	for i := len(v.Events) - 1; i >= 0; i-- {
		if p := v.Events[i].Pose; p != nil {
			return p
		}
	}
	return nil
}

func compatible(a, b Visit) bool {
	x, y := endPose(a), endPose(b)
	if x == nil || y == nil || !reflect.DeepEqual(x.Address, y.Address) || !reflect.DeepEqual(x.Stack, y.Stack) ||
		x.Status != y.Status || x.View != y.View || x.Clip != y.Clip || x.Blackout != y.Blackout ||
		x.Status != "idle" && (x.Direction != y.Direction || math.Abs(x.Position-y.Position) > 1) {
		return false
	}
	for _, k := range []string{"local", "variables", "shared", "focus", "compare", "stack"} {
		if store.Digest(x.Explore[k]) != store.Digest(y.Explore[k]) {
			return false
		}
	}
	return true
}

// Replace only the specifically selected visit; replay starts are derived
// from durations. At a cut the following visit restores its own full entry.
func Replace(t Take, visit string, fresh Take, allowCut bool) (Take, error) {
	i := VisitIndex(t, visit)
	if i < 0 || len(fresh.Visits) != 1 || t.RouteID != fresh.RouteID || fresh.DocumentID != t.DocumentID {
		return Take{}, problem("RECORDING_CONFLICT", visit)
	}
	original, v := t.Visits[i], fresh.Visits[0]
	if v.SlideID != original.SlideID || v.SceneID != original.SceneID {
		return Take{}, problem("RECORDING_CONFLICT", visit)
	}
	if i+1 < len(t.Visits) && !compatible(original, v) && !allowCut {
		return Take{}, problem("RECORDING_EXIT_MISMATCH", visit, t.Visits[i+1].ID)
	}
	v.ID = visit
	t.Visits = slices.Clone(t.Visits)
	t.Visits[i] = v
	t.Revision = fresh.Revision
	return t, nil
}

// Rebind explicitly selected stop identities. A changed branch, a longer
// motion or a missing nested target still has to pass the normal resolver.
func Rebind(plan *store.Plan, t Take, visit, oldStep string, newIndex int) (Take, error) {
	i := VisitIndex(t, visit)
	if i < 0 || newIndex < 0 || newIndex >= len(plan.Stops) {
		return Take{}, problem("INVALID_VISITS", visit)
	}
	target := plan.Stops[newIndex]
	v := t.Visits[i]
	if target.SlideID != v.SlideID || target.SceneID != v.SceneID {
		return Take{}, problem("RECORDING_STOP_MISSING", visit)
	}
	v.Events = slices.Clone(v.Events)
	changed := false
	for j, e := range v.Events {
		if e.Pose == nil || e.Pose.StepID != oldStep {
			continue
		}
		p := *e.Pose
		p.StepID = target.StepID
		p.Occurrence = address(plan, newIndex, nil).Occurrence
		if p.LocalID == "" && len(p.Columns) == 0 && p.Status == "idle" {
			p.Position = float64(plan.At(newIndex).Duration)
			p.Duration = p.Position
		}
		v.Events[j].Pose = &p
		changed = true
	}
	if !changed {
		return Take{}, problem("RECORDING_STOP_MISSING", visit)
	}
	t.Visits = slices.Clone(t.Visits)
	t.Visits[i] = v
	return t, nil
}

// Report contains labels and stable references only, never audio or poses.
func Report(plan *store.Plan, t Take) O {
	rows := []O{}
	starts := 0.
	voice := false
	issues := map[string]string{}
	var replay *Replay
	if plan != nil {
		replay = Resolve(plan, t)
		for _, issue := range replay.Issues {
			if len(issue.IDs) > 1 {
				issues[issue.IDs[1]] = issue.Code
			}
		}
	}
	for i, v := range t.Visits {
		row := O{"id": v.ID, "slideId": v.SlideID, "sceneId": v.SceneID, "startMs": starts, "durationMs": v.Duration, "voice": v.Audio != "", "issue": issues[v.ID]}
		if plan == nil {
			row["issue"] = "RECORDING_ROUTE_MISSING"
		}
		if replay != nil && issues[v.ID] == "" {
			rests := []O{}
			for _, h := range replay.Segments[i].Rests() {
				rests = append(rests, O{"event": h.Event, "stepId": h.Step, "startMs": starts + h.Start, "durationMs": h.End - h.Start})
			}
			row["rests"] = rests
		}
		oldIDs := []string{}
		for _, event := range v.Events {
			if p := event.Pose; p != nil && !slices.Contains(oldIDs, p.StepID) {
				oldIDs = append(oldIDs, p.StepID)
			}
		}
		row["oldSteps"] = oldIDs
		targets := []O{}
		if plan != nil {
			_, err := Entry(plan, t, v.ID)
			row["canRetake"] = err == nil
			for index, stop := range plan.Stops {
				if stop.SlideID == v.SlideID && stop.SceneID == v.SceneID {
					row["title"] = stop.Title
					row["page"] = stop.Number
					if issues[v.ID] != "" {
						targets = append(targets, O{"index": index, "stepId": stop.StepID, "step": stop.Index})
					}
				}
			}
		}
		row["targets"] = targets
		starts += v.Duration
		voice = voice || v.Audio != ""
		rows = append(rows, row)
	}
	return O{"id": t.ID, "revision": t.Revision, "visits": rows, "routeId": t.RouteID, "title": t.Title, "durationMs": starts, "voice": voice}
}
