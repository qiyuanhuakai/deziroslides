package store

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/schema"
)

var motionContract = sync.OnceValue(func() O {
	var v O
	if err := json.Unmarshal(schema.Motion, &v); err != nil {
		panic(err)
	}
	return v
})

func MotionCatalog() O { return Copy(motionContract()) }

func motionCascade(sources ...O) O {
	result := O{}
	for _, source := range sources {
		for _, field := range []string{"motionStyle", "x-motionStyle"} {
			if s := Obj(source[field]); s != nil {
				if s["locked"] == true {
					clear(result)
				}
				maps.Copy(result, s)
			}
		}
	}
	return result
}

func MotionDefaults(style string) O {
	return Copy(Obj(Obj(motionContract()["x-styles"])[style]))
}
func motionSpec(doc, object, a O) O {
	style := motionCascade(Obj(doc["meta"]), object)
	if a["locked"] == true {
		style = O{}
	}
	maps.Copy(style, a)
	name := cmp.Or(Str(style["style"]), "Academic")
	d := MotionDefaults(name)
	d["style"] = name
	maps.Copy(d, style)
	// Key times are clock fractions by default. A track can still opt in to
	// a global ease. An expanded path keeps its original inherited clock.
	if a["kind"] == "keyframes" && !Has(a, "ease") && !Has(a, "preset") {
		d["ease"] = "linear"
	}
	if d["ease"] == "bezier" && len(List(d["bezier"])) == 0 {
		d["bezier"] = []any{0.33, 0., 0.67, 1.}
	}
	return d
}

func motionIDs(a O, key string) []string {
	if id := Str(a[key]); id != "" {
		return []string{id}
	}
	out := []string{}
	for _, v := range List(a[key]) {
		out = append(out, Str(v))
	}
	return out
}

// Detect cycles in the dependencies that are actually simultaneous. Sequential
// moves may legitimately retrace a dependency from an earlier beat.
func motionCycle(edges map[string][]string) []string {
	done := map[string]bool{}
	active := map[string]int{}
	stack := []string{}
	var visit func(string) []string
	visit = func(id string) []string {
		if n, found := active[id]; found {
			return append(slices.Clone(stack[n:]), id)
		}
		if done[id] {
			return nil
		}
		active[id] = len(stack)
		stack = append(stack, id)
		for _, n := range edges[id] {
			if c := visit(n); c != nil {
				return c
			}
		}
		delete(active, id)
		done[id] = true
		stack = stack[:len(stack)-1]
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(edges)) {
		if c := visit(id); c != nil {
			return c
		}
	}
	return nil
}

func validateKeyTimes(o O, path string) error {
	for _, key := range []string{"path", "lookPath"} {
		if i, ok := packedTimeIndex(o[key]); ok {
			if i >= 0 {
				return issue("MOTION_KEY_TIME", fmt.Sprintf("%s/%s/%d/t", path, key, i), Str(o["id"]))
			}
			continue
		}
		points := List(o[key])
		if len(points) == 0 {
			continue
		}
		if len(points) < 2 {
			return issue("MOTION_PATH", path+"/"+key, Str(o["id"]))
		}
		timed := slices.ContainsFunc(points, func(v any) bool { return Has(Obj(v), "t") })
		if !timed {
			continue
		}
		last := -1.
		for i, v := range points {
			t := Num(Obj(v)["t"], -1)
			if t <= last || i == 0 && t != 0 || i == len(points)-1 && t != 1 {
				return issue("MOTION_KEY_TIME", fmt.Sprintf("%s/%s/%d/t", path, key, i), Str(o["id"]))
			}
			last = t
		}
	}
	return nil
}

func validateMotionTargets(a O, st Step, prev Step, named map[string]O, path string) error {
	if err := validateKeyTimes(a, path); err != nil {
		return err
	}
	ids := motionIDs(a, "targets")
	to := motionIDs(a, "to")
	id, k := Str(a["id"]), Str(a["kind"])
	if len(ids) == 0 && !strings.HasPrefix(k, "camera.") && k != "layout" && k != "keyframes" {
		return issue("MOTION_TARGET", path+"/targets", id)
	}
	for _, key := range append(append(slices.Clone(ids), to...), motionIDs(a, "followId")...) {
		if st.S.Elements[key] == nil && prev.S.Elements[key] == nil {
			return issue("MOTION_TARGET", path+"/targets", id, key)
		}
	}
	if order := List(a["dataOrder"]); len(order) > 0 {
		if !slices.Contains([]string{"rows", "columns", "grow", "line", "dataMorph"}, k) {
			return issue("MOTION_TARGET", path+"/dataOrder", id, k)
		}
		for _, target := range ids {
			data := Obj(st.S.Elements[target]["x-dataset"])
			if data == nil {
				data = Obj(prev.S.Elements[target]["x-dataset"])
			}
			axis := "rows"
			if k == "columns" {
				axis = "columns"
			}
			members := map[string]bool{}
			for _, v := range List(data[axis]) {
				members[Str(Obj(v)["id"])] = true
			}
			for _, key := range order {
				if !members[Str(key)] {
					return issue("MOTION_TARGET", path+"/dataOrder", id, target, Str(key))
				}
			}
			if col := Str(a["columnId"]); col != "" && indexOf(List(data["columns"]), "id", col) < 0 {
				return issue("MOTION_TARGET", path+"/columnId", id, target, col)
			}
		}
	}
	switch k {
	case "keyframes":
		return validateProperty(a, st, prev, path)
	case "transform", "match", "merge", "copyTransform", "split":
		if len(to) == 0 && Obj(a["rect"]) == nil && pointCount(a["controlPoints"]) == 0 || k == "merge" && len(ids) < 2 || k == "split" && len(to) < 2 {
			return issue("MOTION_PAIR", path+"/to", id)
		}
		for _, t := range to {
			if slices.Contains(ids, t) {
				return issue("MOTION_PAIR", path+"/to", id, t)
			}
		}
	case "follow":
		if Str(a["followId"]) == "" && len(to) == 0 {
			return issue("MOTION_TARGET", path+"/followId", id)
		}
	case "path":
		if pointCount(a["path"]) < 2 {
			return issue("MOTION_PATH", path+"/path", id)
		}
	case "layout":
		if Str(a["layout"]) == "" {
			return issue("MOTION_TARGET", path+"/layout", id)
		}
	case "dataMorph":
		if Str(a["form"]) == "" {
			return issue("MOTION_TARGET", path+"/form", id)
		}
	case "camera.move", "camera.track", "camera.focus", "camera.orbit":
		if name := Str(a["viewId"]); name != "" && named[name] == nil {
			return issue("MOTION_TARGET", path+"/viewId", id, name)
		}
		if len(ids) == 0 && k != "camera.orbit" && Obj(a["rect"]) == nil && Str(a["viewId"]) == "" && Obj(a["camera"]) == nil && pointCount(a["path"]) == 0 {
			return issue("MOTION_TARGET", path, id)
		}
	}
	if b := List(a["bezier"]); len(b) > 0 && (Num(b[0], -1) < 0 || Num(b[0], -1) > 1 || Num(b[2], -1) < 0 || Num(b[2], -1) > 1) {
		return issue("MOTION_CURVE", path+"/bezier", id)
	}
	if a["additive"] == true && !slices.Contains([]string{"glow", "particles", "pulse", "indicate", "surround"}, k) {
		return issue("MOTION_CONFLICT", path+"/additive", id)
	}
	return nil
}

// Motion cues share the enclosing step and clock with ordinary operations.
// Go calculates all boundaries once. Display samplers need no wall clock.
func compileMotion(p *Plan) error {
	meta := Obj(p.Doc["meta"])
	named, err := indexCollection(List(meta["x-namedViews"]), "/namedViews")
	if err != nil {
		return err
	}
	for i, raw := range List(meta["x-namedViews"]) {
		if err := validateKeyTimes(Obj(raw), fmt.Sprintf("/namedViews/%d", i)); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	cats := Obj(motionContract()["x-catalog"])
	for i, raw := range List(p.Doc["steps"]) {
		s := Obj(raw)
		st := &p.Steps[i]
		st.Enter = s["x-enter"] == true
		if Has(s, "x-joinNext") {
			hold := int(Num(s["x-joinNext"], -1))
			if hold < 0 || hold > 600000 || i+1 >= len(p.Steps) {
				return issue("MOTION_TIME", fmt.Sprintf("/steps/%d/joinNext", i))
			}
			st.Join = &hold
		}
		st.Duration = max(st.Duration, int(Num(s["x-minDurationMs"], 0)))
		if st.Enter && i > 0 && !Has(Obj(List(p.Doc["steps"])[i-1]), "x-stopBefore") {
			return issue("MOTION_ENTRY", fmt.Sprintf("/steps/%d/enter", i))
		}
		list := List(s["x-motion"])
		if len(list) == 0 {
			continue
		}
		st.Motion = nil
		prevState := p.At(i)
		var last *Track
		lanes := map[leaf][]*Track{}
		solo := slices.ContainsFunc(list, func(v any) bool { return Obj(v)["solo"] == true })
		type dep struct {
			track    *Track
			from, to string
		}
		var deps []dep
		var stop int
		var propertyPaths map[string]string
		if slices.ContainsFunc(list, func(v any) bool { return Obj(v)["kind"] == "keyframes" }) {
			propertyPaths = map[string]string{}
		}
		for j, raw := range list {
			a := Obj(raw)
			id, kind := Str(a["id"]), Str(a["kind"])
			path := fmt.Sprintf("/steps/%d/motion/%d", i, j)
			if seen[id] {
				return issue("DUPLICATE_ID", path+"/id", id)
			}
			seen[id] = true
			if propertyPaths != nil {
				propertyPaths[id] = path
			}
			if kind == "shapePath" || Has(a, "shapeKeys") {
				if err := checkShapePath(a, st.S, prevState.S, path); err != nil {
					return err
				}
			}
			if a["muted"] == true || solo && a["solo"] != true {
				if kind == "keyframes" {
					if err := validateProperty(a, *st, prevState, path); err != nil {
						return err
					}
				}
				continue
			}
			if err := validateMotionTargets(a, *st, prevState, named, path); err != nil {
				return err
			}
			ids := motionIDs(a, "targets")
			var primary O
			if len(ids) > 0 {
				primary = st.S.Elements[ids[0]]
			}
			spec := motionSpec(p.Doc, primary, a)
			if key := Str(a["viewId"]); key != "" && named[key] != nil {
				view := named[key]
				for _, field := range []string{"camera", "path", "lookPath", "targets", "rect", "padding", "curve"} {
					if Has(view, field) && (!Has(spec, field) || field == "targets" && len(ids) == 0) {
						spec[field] = view[field]
					}
				}
				ids = motionIDs(spec, "targets")
				if err := validateMotionTargets(spec, *st, prevState, named, path); err != nil {
					return err
				}
			}
			start, ok := MotionPosition(a, last, stop)
			if !ok || start < 0 || start > 600000 {
				return issue("MOTION_TIME", path+"/at", id)
			}
			duration := int(math.Round(Num(spec["durationMs"], 280) / Num(spec["speed"], 1)))
			end := start + duration
			if end > 600000 || duration < 0 {
				return issue("MOTION_TIME", path+"/durationMs", id)
			}
			last = &Track{Start: start, End: end, OpID: id}
			channel := Str(Obj(cats[kind])["channel"])
			if kind == "keyframes" {
				// These lanes are checked in chronological order after stable sorting.
				ids = nil
			} else if channel == "camera" || channel == "depth" || channel == "layout" {
				ids = []string{""}
			}
			for _, target := range ids {
				prop := leaf{target, channel}
				for _, prior := range lanes[prop] {
					if overlaps(last, prior) && a["additive"] != true {
						return issue("MOTION_CONFLICT", path, prior.OpID, id, target, channel)
					}
				}
				lanes[prop] = append(lanes[prop], last)
				for _, op := range st.Tracks {
					if op.ID != target || !overlaps(last, op) {
						continue
					}
					if channel == "camera" && op.Action == "camera" || channel == "position" && (Has(op.Patch, "x") || Has(op.Patch, "y") || Has(op.Patch, "z")) || channel == "visibility" && (op.Action == "show" || op.Action == "hide") {
						return issue("MOTION_CONFLICT", path, op.OpID, id, target, channel)
					}
				}
				if target != "" {
					for _, key := range []string{"to", "followId"} {
						for _, to := range motionIDs(a, key) {
							deps = append(deps, dep{last, target, to})
						}
					}
				}
			}
			stop = max(stop, end)
			st.Motion = append(st.Motion, MotionTrack{start, end, spec})
		}
		if len(deps) > 0 {
			checked := map[int]bool{}
			for _, dep := range deps {
				t := dep.track.Start
				if checked[t] {
					continue
				}
				checked[t] = true
				graph := map[string][]string{}
				for _, d := range deps {
					if d.track.Start <= t && (d.track.End > t || d.track.Start == t) {
						graph[d.from] = append(graph[d.from], d.to)
					}
				}
				if loop := motionCycle(graph); loop != nil {
					return issue("MOTION_CYCLE", fmt.Sprintf("/steps/%d/motion", i), loop...)
				}
			}
		}
		slices.SortStableFunc(st.Motion, func(a, b MotionTrack) int { return a.Start - b.Start })
		if propertyPaths != nil {
			if err := checkPropertyLanes(st, propertyPaths); err != nil {
				return err
			}
		}
		st.Duration = max(st.Duration, stop)
	}
	return resolveWindows(p)
}

// Step references can come from a different scene. Keep named stops intact
// and translate old numeric comparison addresses when a stop moves.
func reservedStops(doc, scene O) (map[string]bool, func([]any)) {
	keep := map[string]bool{}
	sid := Str(scene["id"])
	old := List(scene["steps"])
	for i, v := range List(scene["stages"]) {
		stage := Obj(v)
		if Has(stage, "stepId") {
			keep[Str(stage["stepId"])] = true
		} else if i > 0 && i <= len(old) {
			keep[Str(Obj(old[i-1])["id"])] = true
		}
	}
	var writes []func(map[string]int)
	for _, raw := range List(doc["scenes"]) {
		src := Obj(raw)
		for _, v := range List(src["events"]) {
			event := Obj(v)
			if src["id"] == sid {
				keep[Str(Obj(event["on"])["stepId"])] = true
			}
			for _, action := range List(event["actions"]) {
				a := Obj(action)
				if a["type"] == "jump" && SlideScene(doc, Str(a["slideId"])) == sid {
					keep[Str(a["stepId"])] = true
				}
			}
		}
		for _, v := range List(src["views"]) {
			view := Obj(v)
			if view["sceneId"] != sid {
				continue
			}
			stages := Obj(view["stages"])
			for stage, value := range stages {
				bounds := List(value)
				scalar := bounds == nil
				if scalar {
					bounds = []any{value}
				}
				for j, x := range bounds {
					if id := Str(x); id != "" {
						keep[id] = true
						continue
					}
					n := int(Num(x, 0))
					if n <= 0 || n > len(old) {
						continue
					}
					id := Str(Obj(old[n-1])["id"])
					keep[id] = true
					writes = append(writes, func(pos map[string]int) {
						if pos[id] == n {
							return
						}
						if scalar {
							stages[stage] = float64(pos[id])
						} else {
							bounds[j] = float64(pos[id])
						}
					})
				}
			}
		}
	}
	return keep, func(steps []any) {
		if len(writes) == 0 {
			return
		}
		pos := map[string]int{}
		for i, s := range steps {
			pos[Str(Obj(s)["id"])] = i + 1
		}
		for _, write := range writes {
			write(pos)
		}
	}
}

func setMotion(doc, scene O, steps []any, replace bool) error {
	if scene == nil || steps == nil {
		return issue("INVALID_COMMAND", "/motion/steps")
	}
	current, err := indexCollection(List(scene["steps"]), "/steps")
	if err != nil {
		return err
	}
	update, err := indexCollection(steps, "/motion/steps")
	if err != nil {
		return err
	}
	for i, v := range steps {
		if List(Obj(v)["actions"]) == nil {
			return issue("INVALID_COMMAND", fmt.Sprintf("/motion/steps/%d/actions", i))
		}
	}
	protected, renumber := reservedStops(doc, scene)
	movable := func(s O) bool {
		if s["autoMotion"] != true || len(List(s["ops"])) > 0 || Str(s["note"]) != "" || protected[Str(s["id"])] {
			return false
		}
		// A generated stop acquires its own identity once it carries a timing,
		// marker or extension the motion editor does not own.
		for k := range s {
			switch k {
			case "id", "ops", "title", "note", "autoMotion", "enter", "motion":
			default:
				return false
			}
		}
		return true
	}
	set := func(s, r O) {
		if r == nil {
			if replace {
				delete(s, "motion")
			}
			return
		}
		if replace {
			s["motion"] = r["actions"]
		} else {
			s["motion"] = append(List(s["motion"]), List(r["actions"])...)
		}
		for _, k := range []string{"minDurationMs", "enter"} {
			if Has(r, k) {
				s[k] = r[k]
			}
		}
		if len(List(s["motion"])) == 0 {
			delete(s, "motion")
		}
	}
	// Reorder only ordinary generated cues. Preserve the original position of
	// manual steps and retain the gaps on either side of them on an edit.
	var fixed []O
	gaps := map[string]int{}
	for _, v := range List(scene["steps"]) {
		s := Obj(v)
		id := Str(s["id"])
		if replace && movable(s) {
			gaps[id] = len(fixed)
			continue
		}
		set(s, update[id])
		fixed = append(fixed, s)
	}
	groups := make([][]any, len(fixed)+1)
	var entry []any
	for _, v := range steps {
		r := Obj(v)
		id := Str(r["id"])
		s := current[id]
		slot, move := gaps[id]
		if s != nil && !move {
			continue
		}
		if s == nil {
			s = O{"id": id, "ops": []any{}, "autoMotion": true, "title": Str(r["title"])}
			slot = len(fixed)
		}
		set(s, r)
		if len(List(s["motion"])) == 0 && movable(s) {
			continue
		}
		if s["enter"] == true {
			entry = append(entry, s)
		} else {
			groups[slot] = append(groups[slot], s)
		}
	}
	out := append([]any{}, entry...)
	for j, g := range groups {
		out = append(out, g...)
		if j < len(fixed) {
			out = append(out, fixed[j])
		}
	}
	renumber(out)
	scene["steps"] = out
	return nil
}
