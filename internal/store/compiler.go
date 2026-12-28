package store

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

var durations = map[string]int{"fade": 400, "slide": 400, "scale": 400, "spawnFrom": 600, "flip3d": 600, "tilt3d": 600, "camera3d": 800, "": 0}

func Duration(a O) int {
	v, ok := durations[Str(a["type"])]
	if !ok {
		v = 500
	}
	return int(Num(a["duration"], float64(v)))
}

var Geometry = strings.Fields("x y z w h scale pivotX pivotY rotateX rotateY rotateZ")

func Geometric(k string) bool { return slices.Contains(Geometry, k) }
func Editable(typ, k string) bool {
	if k == "visible" || k == "opacity" || strings.HasPrefix(k, "x-") {
		return true
	}
	if k == "style" {
		return typ != "group"
	}
	if typ == "edge" {
		return k == "curve" || k == "label" || k == "from" || k == "to"
	}
	if Geometric(k) {
		if k == "w" || k == "h" {
			return typ != "group"
		}
		if strings.HasPrefix(k, "pivot") {
			return typ == "group"
		}
		return true
	}
	return k == "backContent" && typ != "group" || typ == "text" && k == "content" || typ == "shape" && (k == "text" || k == "shape")
}
func Compile(d O) (*Plan, error) { return recompile(d, nil) }

func recompile(d O, old *Plan) (*Plan, error) {
	if err := validateRevision(d, old); err != nil {
		return nil, err
	}
	// The numeric program is generated after validation. Never execute an
	// untrusted extension of the same name from an input document.
	sites := List(d["scenes"])
	if d["schemaVersion"] != PresentationVersion {
		sites = []any{d}
	}
	for _, v := range sites {
		sc := Obj(v)
		if old != nil && old.Book != nil && d["schemaVersion"] == PresentationVersion && sc != nil && sameMap(sc, old.Book.Get("scenes", Str(sc["id"]))) {
			continue
		}
		if Has(Obj(Obj(sc["base"])["camera"]), "x-constraints") {
			return nil, issue("RESERVED_EXTENSION", "/base/camera/x-constraints")
		}
		for _, step := range List(sc["steps"]) {
			for _, item := range List(Obj(step)["ops"]) {
				if Has(Obj(Obj(item)["set"]), "x-constraints") {
					return nil, issue("RESERVED_EXTENSION", "/steps/ops/set/x-constraints")
				}
			}
		}
	}
	if d["schemaVersion"] == PresentationVersion {
		return compileBook(d, old)
	}
	return compileScene(d, old)
}
func compileProjection(d O, old *Plan) (*Plan, error) {
	if err := validateProjection(d, old); err != nil {
		return nil, err
	}
	plan, err := compileScene(d, old)
	if err != nil {
		return nil, err
	}
	for i, item := range List(d["steps"]) {
		duration := int(Num(Obj(item)["x-stageDurationMs"], 0))
		plan.Steps[i].Duration = max(plan.Steps[i].Duration, duration)
	}
	return plan, compileMotion(plan)
}
func compileScene(d O, old *Plan) (*Plan, error) {
	w, h := Viewport(d)
	base := Obj(d["base"])
	c := O{"x": w / 2, "y": h / 2, "perspective": 1200., "zoom": 1., "tiltX": 0., "tiltY": 0., "roll": 0.}
	maps.Copy(c, Obj(base["camera"]))
	b := State{c, map[string]O{}, []string{}}
	seen := map[string]bool{}
	for i, v := range List(base["elements"]) {
		o := Obj(v)
		id := Str(o["id"])
		if seen[id] {
			return nil, issue("DUPLICATE_ID", fmt.Sprintf("/base/elements/%d/id", i), id)
		}
		seen[id] = true
		b.Elements[id] = o
		b.Order = append(b.Order, id)
	}
	for i, id := range b.Order {
		if err := references(b, b.Elements[id], fmt.Sprintf("/base/elements/%d", i)); err != nil {
			return nil, err
		}
	}
	plan := &Plan{Doc: d, Base: b, Steps: []Step{}}
	stepIDs, ops := map[string]bool{}, map[string]bool{}
	reuse := old != nil && sameBase(b, old.Base)
	for i, v := range List(d["steps"]) {
		o := Obj(v)
		id := Str(o["id"])
		path := fmt.Sprintf("/steps/%d", i)
		if stepIDs[id] {
			return nil, issue("DUPLICATE_ID", path+"/id", id)
		}
		stepIDs[id] = true
		for j, u := range List(o["ops"]) {
			id := Str(Obj(u)["op_id"])
			if ops[id] {
				return nil, issue("DUPLICATE_ID", fmt.Sprintf("%s/ops/%d/op_id", path, j), id)
			}
			ops[id] = true
		}
		reuse = reuse && i < len(old.Steps) && sameJSON(v, List(old.Doc["steps"])[i])
		if reuse && old.Steps[i].Window != nil {
			reuse = false
		}
		if Has(o, "x-stopBefore") && len(List(o["ops"])) == 0 {
			prev := plan.At(i)
			plan.Steps = append(plan.Steps, Step{P: prev.P, S: prev.S, Tracks: []*Track{}})
			continue
		}
		if reuse {
			plan.Steps = append(plan.Steps, old.Steps[i])
			for _, tr := range old.Steps[i].Tracks {
				if tr.Action == "create" {
					seen[tr.ID] = true
				}
			}
			continue
		}
		step, err := compileStep(plan.At(i), List(o["ops"]), path, seen)
		if err != nil {
			return nil, err
		}
		plan.Steps = append(plan.Steps, step)
	}
	return plan, nil
}
func references(s State, o O, path string) error {
	id := Str(o["id"])
	if o["type"] == "edge" {
		for _, key := range []string{"from", "to"} {
			n := Str(o[key])
			if n == "" {
				a := Obj(Obj(o["x-anchor"])[key])
				if math.Abs(Num(a["x"], 1e15)) <= 1e12 && math.Abs(Num(a["y"], 1e15)) <= 1e12 {
					continue
				}
			}
			t := s.Elements[n]["type"]
			if t != "shape" && t != "text" {
				return issue("DANGLING_REFERENCE", path+"/"+key, id, n)
			}
		}
	}
	for p, n := Str(o["parentId"]), 0; p != ""; p, n = Str(s.Elements[p]["parentId"]), n+1 {
		if p == id || n >= len(s.Elements)+1 {
			return issue("CYCLE", path+"/parentId", id, p)
		}
		if s.Elements[p]["type"] != "group" {
			return issue("DANGLING_REFERENCE", path+"/parentId", id, p)
		}
	}
	return nil
}

type leaf struct{ id, key string }

func fields(o O) O {
	p := O{}
	for k, v := range o {
		if k == "style" {
			for a, b := range Obj(v) {
				p["style."+a] = b
			}
		} else {
			p[k] = v
		}
	}
	return p
}
func paths(t *Track) O {
	if t.Action == "create" || t.Action == "reparent" {
		return nil
	}
	return fields(t.Patch)
}
func position(at any, prev *Track, end int) (int, bool) {
	if at == nil {
		return end, true
	}
	if str, ok := at.(string); ok {
		if strings.HasPrefix(str, "<") && prev == nil {
			return 0, false
		}
		switch str {
		case "<<":
			return prev.Start, true
		case "<":
			return prev.End, true
		}
		prefix, n, _ := strings.Cut(str, "+=")
		v, e := strconv.Atoi(n)
		if prefix == "<<" {
			end = prev.Start
		} else if prefix == "<" {
			end = prev.End
		}
		return end + v, e == nil && v >= 0 && end+v >= end
	}
	n := Num(at, -1)
	return int(n), n >= 0 && n <= 1<<53-1
}
func overlaps(a, b *Track) bool {
	if a.Start > b.Start {
		a, b = b, a
	}
	return b.Start < a.End
}
func compileStep(prev Step, ops []any, path string, seen map[string]bool) (Step, error) {
	st := Step{P: prev.P.fork(), S: prev.S.fork(), Tracks: []*Track{}}
	fail := func(err error) (Step, error) { return Step{}, err }
	writes := map[leaf][]*Track{}
	deleting := map[string]bool{}
	var prevOp *Track
	for i, v := range ops {
		o := Obj(v)
		tr := &Track{Action: Str(o["action"]), ID: Str(o["targetId"]), OpID: Str(o["op_id"]), Anim: Obj(o["anim"]), Temp: o["scope"] == "step-only", index: i, path: fmt.Sprintf("%s/ops/%d", path, i)}
		start, ok := position(o["at"], prevOp, st.Duration)
		dur := Duration(tr.Anim)
		if !ok || dur < 0 || start > 1<<53-1-dur {
			return fail(issue("INVALID_AT", tr.path+"/at", tr.OpID))
		}
		tr.Start, tr.End = start, start+dur
		prevOp = tr
		st.Duration = max(st.Duration, tr.End)
		switch tr.Action {
		case "create":
			tr.Patch = Obj(o["element"])
			tr.ID = Str(tr.Patch["id"])
		case "camera":
			tr.Patch = Obj(o["to"])
		case "update":
			tr.Patch = Obj(o["set"])
		case "hide", "show":
			tr.Patch = O{"visible": tr.Action == "show"}
		case "delete":
			deleting[tr.ID] = true
		case "reparent":
			tr.Patch = O{"parentId": o["parentId"]}
		}
		for k := range paths(tr) {
			l := leaf{tr.ID, k}
			for _, a := range writes[l] {
				if tr.Temp != a.Temp {
					return fail(issue("SCOPE_CONFLICT", tr.path, tr.ID, a.OpID, tr.OpID, k))
				}
				if overlaps(a, tr) {
					return fail(issue("OVERLAP", tr.path, tr.ID, a.OpID, tr.OpID, k))
				}
			}
			writes[l] = append(writes[l], tr)
		}
		st.Tracks = append(st.Tracks, tr)
	}
	for _, tr := range st.Tracks {
		if tr.Temp && deleting[tr.ID] {
			return fail(issue("TEMP_ON_DELETE", tr.path, tr.ID, tr.OpID))
		}
	}
	// Recovery tracks are outside user relative positioning. Recover absent keys
	// with a null sentinel, including the absence of a complete style object.
	var restores []*Track
	for _, id := range append([]string{""}, prev.P.Order...) {
		if deleting[id] {
			continue
		}
		from, to := prev.S.get(id), prev.P.get(id)
		if sameJSON(from, to) {
			continue
		}
		a, b := fields(from), fields(to)
		includeMissingKeys(a, b)
		patch := O{}
		for key := range a {
			// Source labels are derived, not animatable values. A temporary
			// style reverts to its prior owner in the same restore as the value.
			if key == "x-styleSources" && Has(from, "x-role") {
				continue
			}
			name, isStyle := strings.CutPrefix(key, "style.")
			ownerChange := isStyle && Has(from, "x-role") && !sameJSON(Obj(from["x-styleSources"])[name], Obj(to["x-styleSources"])[name])
			if (!ownerChange && sameJSON(a[key], b[key])) || len(writes[leaf{id, key}]) > 0 {
				continue
			}
			if sub, ok := strings.CutPrefix(key, "style."); ok {
				Ensure(patch, "style")[sub] = b[key]
			} else {
				patch[key] = b[key]
			}
		}
		if len(patch) > 0 {
			restores = append(restores, &Track{ID: id, Action: "restore", Patch: patch, End: 200, index: -1, Anim: O{"type": "morph", "ease": "inOutQuad"}})
			st.Duration = max(st.Duration, 200)
		}
	}
	if len(restores) > 0 {
		st.Tracks = append(restores, st.Tracks...)
	}
	type event struct {
		ms     int
		finish bool
		t      *Track
	}
	events := []event{}
	for _, t := range st.Tracks {
		events = append(events, event{t.Start, false, t})
		if t.End > t.Start {
			events = append(events, event{t.End, true, t})
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.ms != b.ms {
			return a.ms < b.ms
		}
		return a.finish && !b.finish
	})
	active := map[string]int{}
	leaving := map[string]bool{}
	for _, e := range events {
		t := e.t
		id := t.ID
		if !e.finish {
			if t.Action != "create" && (st.S.get(id) == nil || leaving[id]) {
				return fail(issue("DANGLING_REFERENCE", t.path, id, t.OpID))
			}
			if t.Action == "delete" {
				if active[id] > 0 {
					return fail(issue("OVERLAP", t.path, id, t.OpID))
				}
				leaving[id] = true
			}
			if err := st.start(t, seen); err != nil {
				return fail(err)
			}
			active[id]++
		}
		if e.finish || t.Start == t.End {
			if err := st.finish(t); err != nil {
				return fail(err)
			}
			active[id]--
		}
	}
	return st, nil
}
func includeMissingKeys(a, b O) {
	for k := range b {
		if !Has(a, k) {
			a[k] = nil
		}
	}
}
func (st *Step) start(t *Track, seen map[string]bool) error {
	id := t.ID
	o := st.S.get(id)
	if t.Action == "create" {
		if seen[id] {
			return issue("DUPLICATE_ID", t.path+"/element/id", id, t.OpID)
		}
		if err := references(st.S, t.Patch, t.path+"/element"); err != nil {
			return err
		}
		o = t.Patch
	}
	if t.Action == "update" {
		for k := range t.Patch {
			if !Editable(Str(o["type"]), k) {
				return issue("INVALID_PROPERTY", t.path+"/set/"+pointer(k), id, t.OpID)
			}
		}
	}
	if err := animation(st.S, t, o); err != nil {
		return err
	}
	switch t.Action {
	case "create":
		seen[id] = true
		for _, s := range []*State{&st.P, &st.S} {
			s.set(id, t.Patch)
			s.Order = append(s.Order, id)
		}
	case "show":
		st.S.set(id, With(o, t.Patch))
		if !t.Temp {
			st.P.set(id, With(st.P.get(id), t.Patch))
		}
	case "reparent":
		if o["type"] == "edge" {
			return issue("INVALID_PROPERTY", t.path, id)
		}
		if err := references(st.S, With(o, t.Patch), t.path); err != nil {
			return err
		}
		chain := map[string]bool{id: true}
		for _, root := range []string{Str(o["parentId"]), Str(t.Patch["parentId"])} {
			for a := root; a != ""; a = Str(st.S.Elements[a]["parentId"]) {
				chain[a] = true
			}
		}
		for _, other := range st.Tracks {
			if other == t || !chain[other.ID] || other.Action == "restore" && other.End <= t.Start {
				continue
			}
			if other.Action == "reparent" {
				return issue("REPARENT_CONFLICT", t.path, id, other.ID)
			}
			for k := range paths(other) {
				if Geometric(k) {
					return issue("REPARENT_CONFLICT", t.path, id, other.ID, k)
				}
			}
		}
		patch, ok := st.P.reparent(id, t.Patch["parentId"])
		if !ok {
			return issue("INVALID_TRANSFORM", t.path, id)
		}
		t.Patch = patch
		st.P.set(id, With(st.P.get(id), patch))
		st.S.set(id, With(o, patch))
	}
	return nil
}
func (st *Step) finish(t *Track) error {
	id := t.ID
	withStyle := func(current O) O {
		out := With(current, t.Patch)
		sources := Obj(current["x-styleSources"])
		if sources == nil || !Has(current, "x-role") || len(Obj(t.Patch["style"])) == 0 {
			return out
		}
		origins := maps.Clone(sources)
		for key := range Obj(t.Patch["style"]) {
			origins[key] = "step"
			if t.Action == "restore" {
				if v, ok := Obj(st.P.get(id)["x-styleSources"])[key]; ok {
					origins[key] = v
				} else {
					delete(origins, key)
				}
			}
		}
		out["x-styleSources"] = origins
		return out
	}
	switch t.Action {
	case "restore":
		v := withStyle(st.S.get(id))
		for k, x := range t.Patch {
			if x == nil {
				delete(v, k)
			}
		}
		if !Has(st.P.get(id), "style") && len(Obj(v["style"])) == 0 {
			delete(v, "style")
		}
		st.S.set(id, v)
	case "delete":
		for _, dep := range st.S.Order {
			e := st.S.get(dep)
			if e["from"] == id || e["to"] == id || e["parentId"] == id {
				return issue("DANGLING_REFERENCE", t.path, id, dep, t.OpID)
			}
		}
		for _, s := range []*State{&st.P, &st.S} {
			delete(s.Elements, id)
			i := slices.Index(s.Order, id)
			s.Order = slices.Delete(s.Order, i, i+1)
		}
	case "update", "camera", "hide":
		current := st.S.get(id)
		next := withStyle(current)
		if next["type"] == "edge" {
			if err := references(st.S, next, t.path+"/set"); err != nil {
				return err
			}
		}
		st.S.set(id, next)
		if !t.Temp {
			// P and S fork on write. Unless a step-only override has
			// diverged, a permanent update produces the very same object.
			if prior := st.P.get(id); sameMap(prior, current) {
				st.P.set(id, next)
			} else {
				st.P.set(id, withStyle(prior))
			}
		}
	}
	return nil
}
func animation(s State, t *Track, o O) error {
	a := t.Anim
	typ := o["type"]
	bad := false
	switch a["type"] {
	case "draw":
		bad = typ != "edge"
	case "spawnFrom":
		src := Obj(a["source"])
		id := Str(src["elementId"])
		el := s.Elements[id]
		if el == nil {
			return issue("DANGLING_REFERENCE", t.path+"/anim/source/elementId", t.ID, id)
		}
		bad = typ == "edge"
		if r := List(src["range"]); len(r) == 2 {
			bad = bad || el["type"] != "shape" && el["type"] != "text" || Num(r[0], 0) >= Num(r[1], 0)
		}
	case "slide", "scale":
		bad = typ == "edge"
	case "elevate":
		bad = typ == "edge" || !Has(t.Patch, "z")
	case "tilt3d":
		bad = typ == "edge" || !Has(t.Patch, "rotateX") && !Has(t.Patch, "rotateY")
	case "highlight":
		bad = typ == "group" || !Has(t.Patch, "style")
	case "flip3d":
		key := "rotateY"
		if a["axis"] == "X" {
			key = "rotateX"
		}
		bad = typ != "text" && typ != "shape" || !Has(t.Patch, key) || math.Abs(Num(t.Patch[key], 0)-Num(o[key], 0)) != 180
	}
	if bad {
		return issue("INVALID_ANIMATION", t.path+"/anim", t.ID, t.OpID)
	}
	return nil
}
