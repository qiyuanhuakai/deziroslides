package store

import (
	"maps"
	"slices"
	"strings"
)

// Time is local to a stable step, including when the step is a window
// over a longer source operation. Callers specify document field names.
func applyTimedContent(p *Plan, scene, element, cmd O, locked bool) error {
	id := Str(element["id"])
	step := Str(cmd["step_id"])
	i := p.Index(step)
	if i <= 0 || step == "" {
		return issue("NOT_FOUND", "/step_id", step)
	}
	ms := Num(cmd["at_ms"], -1)
	if ms < 0 || ms != float64(int(ms)) || ms > float64(p.At(i).Duration) {
		return issue("INVALID_COMMAND", "/at_ms", step)
	}
	patch := Obj(cmd["patch"])
	leaves := fields(patch)
	if Has(cmd, "unset") || len(leaves) == 0 {
		return issue("INVALID_COMMAND", "/patch", id)
	}
	mode, scope := "timeSource", ""
	switch cmd["time_target"] {
	case "source", nil:
		if Has(cmd, "time_target") && cmd["time_target"] == nil {
			return issue("INVALID_COMMAND", "/time_target")
		}
	case "from-time":
		mode = "timeFrom"
		scope = Str(cmd["scope"])
		if scope != "from-step" && scope != "step-only" {
			return issue("TIME_SCOPE", "/scope", id)
		}
	case "start":
		mode = "timeOrigin"
	case "end":
		mode = "timeTarget"
	default:
		return issue("INVALID_COMMAND", "/time_target")
	}
	if mode != "timeFrom" && Has(cmd, "scope") {
		return issue("TIME_SCOPE", "/scope", id)
	}
	if element["locked"] == true || element["x-locked"] == true {
		return issue("USER_LAYOUT_LOCKED", "/element_id", id)
	}
	sources := p.ObjectSources(i, id)
	if !sources.present(int(ms)) {
		return issue("NOT_FOUND", "/element_id", id)
	}
	projected := maps.Clone(element)
	LowerObject(projected)
	for k := range patch {
		badStyle := k == "style" && Obj(patch[k]) == nil
		reserved := strings.HasPrefix(k, "x-") && k != "x-timeFields"
		synthetic := k == "content" && projected["x-kind"] != nil
		if badStyle || reserved || synthetic || !DirectEditable(projected, k) {
			return issue("INVALID_PROPERTY", "/patch/"+k, id)
		}
		if locked && Geometric(k) {
			return issue("USER_LAYOUT_LOCKED", "/patch/"+k, id)
		}
	}
	for _, d := range p.FieldDrivers(i)[id] {
		for key := range leaves {
			if slices.Contains(d.Fields, key) {
				return issue("TIME_DERIVED", "/patch/"+key, id)
			}
		}
	}
	if mode == "timeOrigin" || mode == "timeTarget" {
		for key := range leaves {
			f := sources.At(int(ms), key)
			if !f.Interpolating || f.Origin == nil {
				return issue("TIME_INTERPOLATION", "/patch/"+key, id)
			}
		}
	}
	// A content operation cannot update the keys or a path of an
	// independent motion channel. Leave those to edit_timeline.
	last := i
	if w := p.At(i).Window; w != nil {
		last += w.Ahead
	}
	for cursor := last; cursor > 0; cursor-- {
		st := p.At(cursor)
		if st.Window != nil && st.Window.Ahead > 0 {
			continue
		}
		for _, m := range st.Motion {
			a := m.Spec
			if cursor == last && m.Start > int(ms)+sources.offset || a["disabled"] == true || a["muted"] == true {
				continue
			}
			if a["targets"] != id && !slices.Contains(List(a["targets"]), any(id)) {
				continue
			}
			switch a["kind"] {
			case "keyframes", "path", "follow":
				for _, key := range MotionProperties(a) {
					if Has(leaves, key) {
						return issue("TIME_DERIVED", "/patch/"+key, id)
					}
				}
			}
		}
		if st.Transition != nil {
			break
		}
	}
	return (Edit{Doc: scene, Plan: p, I: i, Scope: scope, IDs: []string{id}}).PatchSource(int(ms), id, patch, mode)
}

func (s *ObjectSources) present(ms int) bool {
	live := s.initial != nil
	at := min(ms, s.end) + s.offset
	for _, row := range s.rows {
		if !row.prior && row.track.Start > at {
			break
		}
		switch row.track.Action {
		case "create":
			live = true
		case "delete":
			if row.prior || row.track.End <= at {
				live = false
			}
		}
	}
	return live
}
