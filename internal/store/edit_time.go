package store

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// TimedField describes one logical property, in compiled local time.
// Operation IDs are resolved inside the owning authored step. When a
// transition is running there are two sources and no implicit write target.
type TimedField struct {
	Kind, StepID, OpID, Scope string
	Start, End, Next          int
	Interpolating             bool
	Origin                    *TimedField
}

// ObjectSources is a revision-local time index. It contains just this
// object's operations. Scrubbing an inspector never scans unrelated tracks.
type ObjectSources struct {
	initial     O
	end, offset int
	rows        []sourceOp
}
type sourceOp struct {
	track    *Track
	authored string
	prior    bool
}

func (p *Plan) ObjectSources(index int, id string) *ObjectSources {
	table := &ObjectSources{initial: p.Base.get(id)}
	if index < 1 || index > len(p.Steps) {
		return table
	}
	st := p.At(index)
	table.end = max(0, st.Duration-st.Hold)
	if w := st.Window; w != nil {
		table.offset = w.Offset
		index += w.Ahead
	}
	for cursor := 1; cursor <= index; cursor++ {
		step := p.At(cursor)
		if step.Window != nil && step.Window.Ahead > 0 {
			continue
		}
		from := len(table.rows)
		for _, t := range step.Tracks {
			if t.ID == id && (!t.Temp || cursor == index) {
				table.rows = append(table.rows, sourceOp{t, p.ID(cursor), cursor < index})
			}
		}
		// Keep compiler order at ties, matching the playback evaluator.
		slices.SortStableFunc(table.rows[from:], func(a, b sourceOp) int { return cmp.Compare(a.track.Start, b.track.Start) })
	}
	return table
}
func (p *Plan) SourceAt(index, ms int, id, property string) TimedField {
	return p.ObjectSources(index, id).At(ms, property)
}

// The compiler keeps the authored keys in the document but lowers extended
// fields on element and update tracks. Translate only for source lookup so
// a write still uses the document spelling, including on a creation action.
func projectedProperty(key string) string {
	if key == "private" || slices.Contains(extendedFields, key) {
		return "x-" + key
	}
	return key
}

// OverrideBlock mirrors the compiler's field-level inheritance rules. It is
// also used before the first drag sample so an unsupported edit never jumps.
func (table *ObjectSources) OverrideBlock(property, scope string) string {
	property = projectedProperty(property)
	if scope == "global" {
		return "TIME_SCOPE"
	}
	for _, row := range table.rows {
		t := row.track
		if row.prior {
			continue
		}
		if scope == "step-only" && t.Action == "delete" {
			return "TEMP_ON_DELETE"
		}
		if _, ok := paths(t)[property]; !ok {
			continue
		}
		if t.Action == "restore" {
			return "TIME_RESTORE"
		}
		if (scope == "step-only") != t.Temp {
			return "SCOPE_CONFLICT"
		}
	}
	return ""
}
func (table *ObjectSources) At(ms int, property string) TimedField {
	property = projectedProperty(property)
	source := TimedField{Kind: "base", Scope: "global", Next: -1}
	ms = min(max(0, ms), table.end) + table.offset
	value := fieldValue(table.initial, property)
	key, style := strings.CutPrefix(property, "style.")
	for _, w := range table.rows {
		t := w.track
		if t.Action != "create" {
			if style && !Has(Obj(t.Patch["style"]), key) || !style && !Has(t.Patch, key) {
				continue
			}
		}
		if !w.prior && t.Start > ms {
			if source.Next < 0 || t.Start < source.Next {
				source.Next = t.Start
			}
			break
		}
		dest := fieldValue(t.Patch, property)
		if t.Action == "restore" {
			if !w.prior && ms < t.End {
				source = TimedField{Kind: "restore", Start: t.Start, End: t.End, Next: -1, Interpolating: true}
			}
			continue
		}
		f := TimedField{Kind: t.Action, StepID: w.authored, OpID: t.OpID, Scope: "from-step", Start: t.Start, End: t.End, Next: -1}
		if t.Temp {
			f.Scope = "step-only"
		}
		if !w.prior && ms < t.End {
			switch t.Action {
			case "hide":
				source.Next = t.End
				continue
			case "update", "camera":
				if !continuous(property, value, dest) {
					source.Next = t.End
					continue
				}
				prior := source
				f.Interpolating = true
				f.Origin = &prior
			}
		}
		value = dest
		source = f
	}
	return source
}

// Match plan.ts interpolate, including absent style fields (no defaults).
func continuous(key string, from, to any) bool {
	numeric := func(v any) bool {
		switch v.(type) {
		case float64, int:
			return true
		}
		if v == nil {
			switch key {
			case "z", "rotateX", "rotateY", "rotateZ", "pivotX", "pivotY", "opacity", "scale":
				return true
			}
		}
		return false
	}
	return numeric(from) && numeric(to) || strings.HasPrefix(key, "style.") && strings.HasPrefix(Str(from), "#") && strings.HasPrefix(Str(to), "#")
}

// PatchSource changes only leaves actually provided. It never copies
// materialized defaults, constrained geometry or reveal masks into the file.
func (e Edit) PatchSource(ms int, id string, patch O, mode string) error {
	if e.I <= 0 || e.I > len(e.Plan.Steps) {
		return issue("CONFLICT", "/steps")
	}
	step := e.I
	at := ms
	if w := e.Plan.At(step).Window; w != nil {
		step += w.Ahead
		at += w.Offset
	}
	if mode == "timeFrom" {
		if e.Global() {
			return issue("TIME_SCOPE", "/steps", id)
		}
		op := O{"action": "update", "targetId": id, "set": Copy(patch), "scope": e.Scope, "at": at, "anim": O{"type": "morph", "duration": 0}}
		if id == "" {
			delete(op, "targetId")
			delete(op, "set")
			op["action"] = "camera"
			op["to"] = Copy(patch)
		}
		tab := e.Plan.ObjectSources(e.I, id)
		for _, field := range slices.Sorted(maps.Keys(fields(patch))) {
			if code := tab.OverrideBlock(field, e.Scope); code != "" {
				return issue(code, "/steps", id, field)
			}
			f := tab.At(ms, field)
			if f.Interpolating {
				return issue("TIME_INTERPOLATION", "/steps", id, field)
			}
		}
		return e.insertAt(step, op)
	}
	values := fields(patch)
	for _, key := range slices.Sorted(maps.Keys(values)) {
		f := e.Plan.SourceAt(e.I, ms, id, key)
		if f.Interpolating {
			switch {
			case mode == "timeOrigin" && f.Origin != nil:
				f = *f.Origin
			case mode == "timeTarget" && f.Origin != nil:
			default:
				return issue("TIME_INTERPOLATION", "/steps", id, key)
			}
		}
		part := O{key: values[key]}
		if k, ok := strings.CutPrefix(key, "style."); ok {
			part = O{"style": O{k: values[key]}}
		}
		if f.Kind == "base" {
			if id == "" {
				Apply(Ensure(Ensure(e.Doc, "base"), "camera"), part)
				continue
			}
			def := Definition(e.Doc, id)
			if def == nil {
				return issue("TIME_DERIVED", "/elements", id)
			}
			Apply(def, localOverride(e.Doc, id, part))
			continue
		}
		def := Find(e.Doc, "steps", f.StepID)
		var op O
		for _, v := range List(def["ops"]) {
			if o := Obj(v); f.OpID != "" && Str(o["op_id"]) == f.OpID {
				op = o
				break
			}
		}
		if op == nil {
			if row := TimedOverride(e.Doc, f, id, key); row != nil {
				if row["locked"] == true {
					return issue("TIME_DERIVED", "/overrides", id, key)
				}
				row["value"] = clone(values[key])
				continue
			}
		}
		if op == nil || op["action"] != f.Kind || op["locked"] == true {
			return issue("TIME_DERIVED", "/steps", id, key)
		}
		switch f.Kind {
		case "create":
			if Obj(op["element"])["id"] != id {
				return issue("CONFLICT", "/steps", id)
			}
			Apply(Obj(op["element"]), localOverride(e.Doc, id, part))
		case "update":
			if op["targetId"] != id {
				return issue("CONFLICT", "/steps", id)
			}
			set := Ensure(op, "set")
			// Explicit style removal is a null in an update, unlike a definition.
			if k, ok := strings.CutPrefix(key, "style."); ok {
				Ensure(set, "style")[k] = values[key]
			} else {
				set[key] = values[key]
			}
		case "show", "hide":
			visible, ok := values[key].(bool)
			if key != "visible" || !ok || op["targetId"] != id {
				return issue("TIME_DERIVED", "/steps", id, key)
			}
			if visible {
				op["action"] = "show"
			} else {
				op["action"] = "hide"
			}
		case "camera":
			Apply(Ensure(op, "to"), part)
		default:
			return issue("TIME_DERIVED", "/steps", id, key)
		}
	}
	return nil
}

// Append with explicit absolute time so relative predecessors never change.
// Re-resolve timings and reject any drift, including begin and end markers.
func (e Edit) insertAt(i int, op O) error {
	if e.Plan.ID(i) == "" {
		return issue("CONFLICT", "/steps")
	}
	step := Find(e.Doc, "steps", e.Plan.ID(i))
	if step == nil {
		return issue("CONFLICT", "/steps")
	}
	op["op_id"] = Unique("op")
	prior := step["ops"]
	step["ops"] = append(List(prior), op)
	ops := List(step["ops"])
	ops = ops[:len(ops):len(ops)]
	for _, raw := range List(e.Doc["overrides"]) {
		row := Obj(raw)
		if row["stepId"] == step["id"] && row["scope"] != "global" {
			extra, err := stepOverrideOperation(row)
			if err != nil {
				step["ops"] = prior
				return err
			}
			ops = append(ops, extra)
		}
	}
	// The preceding state is already projected. Lower the draft in a
	// separate slice, just as the book compiler does for extended fields.
	// Otherwise an earlier formula source or image crop fails validation
	// when appending an unrelated update to the same step.
	projected := slices.Clone(ops)
	for j, v := range ops {
		row := Obj(v)
		for _, key := range []string{"set", "element"} {
			if src := Obj(row[key]); src != nil {
				sub := maps.Clone(src)
				LowerObject(sub)
				projected[j] = With(Obj(projected[j]), O{key: sub})
			}
		}
	}
	next, err := compileStep(e.Plan.At(i-1), projected, "/steps", map[string]bool{})
	if err != nil {
		step["ops"] = prior
		return err
	}
	before := e.Plan.At(i)
	byID := map[string]*Track{}
	for _, t := range next.Tracks {
		if t.OpID != "" {
			byID[t.OpID] = t
		}
	}
	for _, t := range before.Tracks {
		if t.OpID == "" {
			continue
		}
		if u := byID[t.OpID]; u == nil || t.Start != u.Start || t.End != u.End {
			step["ops"] = prior
			return issue("TIME_DRIFT", "/steps", t.OpID)
		}
	}
	limit := before.Duration
	if before.Window != nil {
		limit = before.Window.Total
	}
	if next.Duration > limit {
		step["ops"] = prior
		return issue("TIME_DRIFT", "/steps")
	}
	return nil
}

// TimedOverride returns a scoped override only if the generated operation,
// scene, target, property, authored step and scope all match. A handwritten
// operation may use the same naming convention and must win in that case.
func TimedOverride(scene O, f TimedField, id, property string) O {
	key, ok := strings.CutPrefix(f.OpID, "override_")
	if !ok || key == "" || id == "" || f.StepID == "" || f.Kind != "update" {
		return nil
	}
	row := Find(scene, "overrides", key)
	if row == nil || row["targetId"] != id || row["stepId"] != f.StepID || row["property"] != property || cmp.Or(Str(row["scope"]), "step-only") != f.Scope || row["scope"] == "global" {
		return nil
	}
	step := Find(scene, "steps", f.StepID)
	if step == nil {
		return nil
	}
	for _, v := range List(step["ops"]) {
		if Obj(v)["op_id"] == f.OpID {
			return nil
		}
	}
	return row
}
