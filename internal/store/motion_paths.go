package store

import (
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

var coordinateFields = [...]string{"path", "lookPath", "controlPoints"}

func pointCount(v any) int {
	if p, ok := v.(*trajectory.Path); ok {
		return p.Len()
	}
	return len(List(v))
}

// CompactMotionPaths packs only a private, newly decoded or edited record.
// Callers editing a snapshot receive mutable JSON via Copy. Browser sessions
// mounting an exported plan use the same representation as archive playback.
func CompactMotionPaths(action O) {
	for _, k := range coordinateFields {
		if rows, ok := action[k].([]any); ok {
			if packed := trajectory.Pack(rows); packed != nil {
				action[k] = packed
			}
		}
	}
}

func compactScene(scene O) {
	for _, v := range List(scene["steps"]) {
		for _, raw := range List(Obj(v)["motion"]) {
			CompactMotionPaths(Obj(raw))
		}
	}
}
func compactPaths(d O, only string) {
	if d["schemaVersion"] != PresentationVersion {
		return
	}
	for _, v := range List(d["scenes"]) {
		if sc := Obj(v); only == "" || sc["id"] == only {
			compactScene(sc)
		}
	}
}

// A packed array consists entirely of numeric rows checked by trajectory.Pack.
// Only omit the item checks in that case. Present original values on errors
// (including array length violations). Timing is checked on the original path
// in validateKeyTimes. Never replace coordinates in the authored scene.
func pathSchemaView(d O) O {
	scenes, ok := d["scenes"].([]any)
	if !ok {
		return d
	}
	var view []any
	for i, v := range scenes {
		sc := Obj(v)
		steps, _ := sc["steps"].([]any)
		var nextSteps []any
		for j, s := range steps {
			step := Obj(s)
			actions, _ := step["motion"].([]any)
			var nextActions []any
			for m, item := range actions {
				action := Obj(item)
				var next O
				for _, k := range coordinateFields {
					p, packed := action[k].(*trajectory.Path)
					if !packed {
						continue
					}
					if next == nil {
						next = maps.Clone(action)
					}
					if p.Len() > 256 && k != "controlPoints" {
						next[k] = p.JSONList()
					} else {
						next[k] = []any{}
					}
				}
				if next != nil {
					if nextActions == nil {
						nextActions = slices.Clone(actions)
					}
					nextActions[m] = next
				}
			}
			if nextActions != nil {
				if nextSteps == nil {
					nextSteps = slices.Clone(steps)
				}
				next := maps.Clone(step)
				next["motion"] = nextActions
				nextSteps[j] = next
			}
		}
		if nextSteps != nil {
			if view == nil {
				view = slices.Clone(scenes)
			}
			next := maps.Clone(sc)
			next["steps"] = nextSteps
			view[i] = next
		}
	}
	if view != nil {
		d = maps.Clone(d)
		d["scenes"] = view
	}
	return d
}

func packedTimeIndex(v any) (int, bool) {
	p, ok := v.(*trajectory.Path)
	if !ok {
		return -1, false
	}
	return p.InvalidTimeIndex(), true
}
