package recording

import (
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// An optional stamp describes the source at capture, not the motion
// rendered by a clock (which can be local to a column). No text, property
// values, curves or assets are copied into the recording.
type sourceStamp struct {
	Duration int    `json:"durationMs"`
	Targets  string `json:"targets,omitempty"`
}

type sourceKey struct {
	plan  *store.Plan
	index int
}

type sourceCache map[sourceKey]*sourceStamp

// Collect animated target identities, independent of edit order, easing,
// keyframe values and static text/style changes.
func (cache sourceCache) stamp(key sourceKey) *sourceStamp {
	if key.plan == nil || key.index < 0 || key.index > len(key.plan.Steps) {
		return nil
	}
	if found := cache[key]; found != nil {
		return found
	}
	st := key.plan.At(key.index)
	ref := &sourceStamp{Duration: st.Duration}
	ids := []string{}
	add := func(op, id string) {
		if id != "" {
			ids = append(ids, op+"\x00"+id)
		}
	}
	var collect func(store.Step)
	collect = func(s store.Step) {
		for _, tr := range s.Tracks {
			if tr != nil && tr.End > tr.Start {
				add("op:"+tr.OpID, tr.ID)
			}
		}
		for _, m := range s.Motion {
			op := "motion:" + store.Str(m.Spec["id"])
			add(op, store.Str(m.Spec["targets"]))
			for _, v := range store.List(m.Spec["targets"]) {
				add(op, store.Str(v))
			}
		}
		for _, part := range s.Span {
			collect(part)
		}
	}
	collect(st)
	if st.Window != nil && st.Window.Ahead > 0 && key.index+st.Window.Ahead <= len(key.plan.Steps) {
		collect(key.plan.At(key.index + st.Window.Ahead))
	}
	if len(ids) > 0 {
		slices.Sort(ids)
		ref.Targets = store.Digest(slices.Compact(ids))
	}
	if cache != nil {
		cache[key] = ref
	}
	return ref
}

type sourceAddress struct {
	scene, step, view string
	nested            bool
}

func activeAddress(p *Pose) sourceAddress {
	local := store.Obj(p.Explore["local"])
	if view := store.Str(store.Obj(local["soloClock"])["viewId"]); view != "" {
		col := store.Obj(store.Obj(local["columns"])[view])
		return sourceAddress{store.Str(col["sceneId"]), p.Columns[view], view, true}
	}
	if p.LocalID != "" {
		return sourceAddress{scene: p.LocalID, step: p.LocalStep, nested: true}
	}
	return sourceAddress{scene: p.SceneID, step: p.StepID}
}
func (a sourceAddress) key(plan *store.Plan, index int) sourceKey {
	if !a.nested {
		return sourceKey{plan, index}
	}
	sub, _ := store.Obj(store.Obj(plan.Doc["meta"])["x-subplans"])[a.scene].(*store.Plan)
	if sub == nil {
		return sourceKey{}
	}
	return sourceKey{sub, sub.Index(a.step)}
}

func (p *Pose) rate() float64 {
	if p.PlayRate > 0 {
		return p.PlayRate
	}
	return 1
}
func (p *Pose) positionAt(dt float64) float64 {
	if p.Status != "playing" {
		return p.Position
	}
	if p.Direction == "reverse" {
		return math.Max(0, p.Position-dt*p.rate())
	}
	return math.Min(p.Duration, p.Position+dt*p.rate())
}

func (p *Pose) checkSource(current *sourceStamp) string {
	if p.PlayRate < 0 || p.PlayRate > 86400000 || math.IsNaN(p.PlayRate) || p.PlayRate != 0 && p.Source == nil {
		return "INVALID_RECORDING"
	}
	if current == nil {
		return "RECORDING_STOP_MISSING"
	}
	before, tolerance := p.Duration, 1.
	if p.Source != nil {
		if p.Source.Targets != current.Targets {
			return "RECORDING_TARGET_CHANGED"
		}
		before, tolerance = float64(p.Source.Duration), 0
	}
	// A resolved final pose follows the end frame, keeping the recorded
	// dwell. A pause or directional interruption needs an explicit choice.
	if p.Status == "idle" && math.Abs(p.Position-p.Duration) < 1 && store.Obj(p.Explore["local"])["soloClock"] == nil {
		return ""
	}
	if float64(current.Duration) > before+tolerance {
		return "RECORDING_MOTION_LONGER"
	}
	// Older captures did not store which clock drove entry or live controls.
	if float64(current.Duration)+tolerance < before && (p.Source != nil || p.StepID != "" && len(p.Columns) == 0) {
		return "RECORDING_MOTION_SHORTER"
	}
	return ""
}
