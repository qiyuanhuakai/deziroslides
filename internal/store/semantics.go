package store

import (
	"cmp"
	"fmt"
	"html"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Authored records are never flattened back into the document. Only their
// public, resolved values and a small ordered constraint program enter a plan.
type SemanticIndex struct {
	recording            *projectionEffects
	Upstream, Downstream map[string][]string
}

func semanticKey(scene, id string) string {
	return "/scenes/@" + pointer(scene) + "/elements/@" + pointer(id)
}
func recordKey(collection, id string) string { return "/" + collection + "/@" + pointer(id) }
func (x *SemanticIndex) link(from, to string) {
	// Record even a duplicate edge: its first producer may change later.
	if r := x.recording; r != nil {
		r.links = append(r.links, semanticLink{from, to})
	}
	if !slices.Contains(x.Downstream[from], to) {
		x.Downstream[from] = append(x.Downstream[from], to)
		x.Upstream[to] = append(x.Upstream[to], from)
	}
}
func (x *SemanticIndex) Trace(start string, upstream bool) []string {
	graph := x.Downstream
	if upstream {
		graph = x.Upstream
	}
	seen := map[string]bool{start: true}
	list := []string{start}
	for i := 0; i < len(list); i++ {
		for _, k := range graph[list[i]] {
			if !seen[k] {
				seen[k] = true
				list = append(list, k)
			}
		}
	}
	return list[1:]
}

func semanticField(k string) bool {
	if Geometric(k) {
		return true
	}
	switch k {
	case "content", "text", "label", "visible", "opacity", "shape", "assetId", "datasetId", "data", "source", "caption", "alt", "fit", "language", "value", "backContent", "from", "to", "curve":
		return true
	}
	a, sub, ok := strings.Cut(k, ".")
	return ok && (a == "style" || a == "data") && sub != "" && !strings.Contains(sub, ".") && sub != "__proto__" && sub != "constructor" && sub != "prototype"
}
func setField(o O, k string, value any) error {
	if !semanticField(k) {
		return issue("INVALID_PROPERTY", "/property", k)
	}
	if a, b, ok := strings.Cut(k, "."); ok {
		o = Ensure(o, a)
		k = b
	}
	o[k] = clone(value)
	return nil
}
func inheritFields(element, fields O) error {
	for key, v := range fields {
		if (key == "style" || key == "data") && Obj(v) != nil {
			for sub, n := range Obj(v) {
				if err := setField(element, key+"."+sub, n); err != nil {
					return err
				}
			}
		} else if err := setField(element, key, v); err != nil {
			return err
		}
	}
	return nil
}

func parameterValue(param O, value any) bool {
	switch param["type"] {
	case "text", "richText", "image", "reference":
		_, ok := value.(string)
		return ok
	case "color":
		s := Str(value)
		if !strings.HasPrefix(s, "#") || len(s) != 4 && len(s) != 7 && len(s) != 9 {
			return false
		}
		_, err := strconv.ParseUint(s[1:], 16, 32)
		return err == nil
	case "number":
		n := Num(value, math.NaN())
		return n >= Num(param["min"], -math.MaxFloat64) && n <= Num(param["max"], math.MaxFloat64)
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "enum":
		s, ok := value.(string)
		return ok && slices.Contains(List(param["options"]), any(s))
	case "table":
		return Str(value) != "" || Obj(value) != nil || List(value) != nil
	case "list":
		return List(value) != nil
	}
	return false
}
func (b *Book) indexSemantics(d O) error {
	b.Semantics = &SemanticIndex{Upstream: map[string][]string{}, Downstream: map[string][]string{}}
	for _, it := range List(d["components"]) {
		def := Obj(it)
		path := recordKey("components", Str(def["id"]))
		if _, e := indexCollection(List(def["parameters"]), path+"/parameters"); e != nil {
			return e
		}
		seen := map[string]bool{}
		for _, slot := range List(def["slots"]) {
			if seen[Str(slot)] {
				return issue("DUPLICATE_ID", path+"/slots", Str(slot))
			}
			seen[Str(slot)] = true
		}
		for _, v := range List(def["parameters"]) {
			p := Obj(v)
			if err := checkParameterDeclaration(p, path+"/parameters/@"+pointer(Str(p["id"]))); err != nil {
				return err
			}
			if !parameterValue(p, p["default"]) {
				return issue("PARAMETER_TYPE", path+"/parameters", Str(p["id"]))
			}
			for _, item := range List(p["bindings"]) {
				a := Obj(item)
				if !parameterProperty(a) || len(seen) > 0 && !seen[Str(a["slot"])] {
					return issue("DANGLING_SLOT", path+"/parameters", Str(p["id"]), Str(a["slot"]))
				}
			}
		}
	}
	if _, e := indexCollection(List(d["protections"]), "/protections"); e != nil {
		return e
	}
	for _, v := range List(d["protections"]) {
		rule := Obj(v)
		sid := Str(rule["sceneId"])
		slide := Str(rule["slideId"])
		if slide != "" {
			from := Str(b.Get("slides", slide)["sceneId"])
			if from == "" || sid != "" && sid != from {
				return issue("DANGLING_PROTECTION", "/protections", Str(rule["id"]), slide)
			}
			sid = from
		}
		sc := b.Get("scenes", sid)
		if sid != "" && sc == nil || Has(rule, "elementId") && Definition(sc, Str(rule["elementId"])) == nil || Has(rule, "stepId") && Find(sc, "steps", Str(rule["stepId"])) == nil || Has(rule, "recordId") && b.Get(Str(rule["collection"]), Str(rule["recordId"])) == nil {
			return issue("DANGLING_PROTECTION", "/protections", Str(rule["id"]))
		}
	}
	return nil
}

func (b *Book) resolveSemantics(flat, scene O, path string) error {
	sid := Str(scene["id"])
	for _, key := range []string{"occurrences", "instances", "overrides", "beats", "relations", "controls"} {
		if len(List(scene[key])) == 0 {
			continue
		}
		if _, e := indexCollection(List(scene[key]), path+"/"+key); e != nil {
			return e
		}
	}
	defs := map[string]O{}
	for _, o := range allObjects(flat) {
		id := Str(o["id"])
		defs[id] = o
		dest := semanticKey(sid, id)
		for _, key := range []string{"parentId", "from", "to", "planeId"} {
			if src := Str(o[key]); src != "" {
				b.Semantics.link(semanticKey(sid, src), dest)
			}
		}
		if src := Str(Obj(o["anchor"])["targetId"]); src != "" {
			b.Semantics.link(semanticKey(sid, src), dest)
		}
		for _, key := range []string{"assetId", "datasetId", "referenceId"} {
			if src := Str(o[key]); src != "" {
				b.Semantics.link(recordKey(dependencyFields[key], src), dest)
			}
		}
		if ref := Obj(o["referenceKey"]); ref != nil {
			b.Semantics.link(semanticKey(cmp.Or(Str(ref["sceneId"]), sid), Str(ref["elementId"])), dest)
		}
	}
	used := map[string]bool{}
	for _, v := range List(scene["occurrences"]) {
		ref := Obj(v)
		eid, id := Str(ref["entityId"]), Str(ref["elementId"])
		ent := b.Get("entities", eid)
		o := defs[id]
		where := path + "/occurrences/@" + pointer(Str(ref["id"]))
		if ent == nil || o == nil {
			return issue("DANGLING_OCCURRENCE", where, sid, eid, id)
		}
		if used[id] {
			return issue("DUPLICATE_OCCURRENCE", where, sid, id)
		}
		used[id] = true
		b.Semantics.link(recordKey("entities", eid), semanticKey(sid, id))
		if IsPrivate(ent) {
			o["private"] = true
		}
		if err := inheritFields(o, Obj(ent["defaults"])); err != nil {
			return err
		}
		if err := inheritFields(o, Obj(ref["overrides"])); err != nil {
			return err
		}
	}
	declaredParams := map[string]string{}
	for _, v := range List(scene["instances"]) {
		ins := Obj(v)
		cid := Str(ins["componentId"])
		def := b.Get("components", cid)
		where := path + "/instances/@" + pointer(Str(ins["id"]))
		if def == nil {
			return issue("DANGLING_COMPONENT", where, cid)
		}
		slots, values := Obj(ins["slots"]), Obj(ins["values"])
		for _, key := range List(def["slots"]) {
			if defs[Str(slots[Str(key)])] == nil {
				return issue("DANGLING_SLOT", where, cid, Str(key))
			}
		}
		for slot, raw := range slots {
			id := Str(raw)
			if defs[id] == nil {
				return issue("DANGLING_SLOT", where, slot, id)
			}
			b.Semantics.link(recordKey("components", cid), semanticKey(sid, id))
			b.Semantics.link(recordKey("scenes", sid)+"/instances/@"+pointer(Str(ins["id"])), semanticKey(sid, id))
			if IsPrivate(def) {
				defs[id]["private"] = true
			}
		}
		for k := range values {
			if Find(def, "parameters", k) == nil {
				return issue("PARAMETER_MIGRATION_REQUIRED", where, cid, k)
			}
		}
		for _, raw := range List(def["parameters"]) {
			p := Obj(raw)
			key := Str(p["id"])
			val, ok := values[key]
			if !ok {
				val = p["default"]
			}
			if !parameterValue(p, val) {
				return issue("PARAMETER_TYPE", where+"/values", key)
			}
			if p["type"] == "reference" && defs[Str(val)] == nil {
				return issue("DANGLING_REFERENCE", where, key, Str(val))
			}
			if p["type"] == "table" && Str(val) != "" && b.Get("datasets", Str(val)) == nil {
				return issue("DANGLING_DATASET", where, key)
			}
			if p["type"] == "image" && b.Get("assets", Str(val)) == nil {
				return issue("MISSING_ASSET", where, key)
			}
			if name := Str(p["variableId"]); name != "" {
				variable := Find(scene, "variables", name)
				if variable == nil || !checkValue(variable, val) {
					return issue("DANGLING_VARIABLE", where, key, name)
				}
				if old := declaredParams["var/"+name]; old != "" {
					return issue("MOTION_CONFLICT", where, old, key, name)
				}
				declaredParams["var/"+name] = key
			} else if p["presenter"] == true {
				if Find(scene, "variables", componentVarID(Str(ins["id"]), key)) != nil {
					return issue("DUPLICATE_ID", where, key)
				}
			}
			for _, pair := range List(p["bindings"]) {
				a := Obj(pair)
				id := Str(slots[Str(a["slot"])])
				field := Str(a["property"])
				if defs[id] == nil {
					return issue("DANGLING_SLOT", where, key, Str(a["slot"]))
				}
				x := mapParameter(val, a)
				if p["type"] == "number" && !finiteParam(Num(x, math.NaN())) {
					return issue("PARAMETER_TYPE", where, key)
				}
				if motionBinding(a) {
					st, act, _, err := parameterAction(flat, a, id)
					if err != nil {
						return err
					}
					if p["presenter"] == true && (act["kind"] != "particles" || len(List(act["targets"])) != 1) {
						return issue("INVALID_PROPERTY", where, key, field)
					}
					source := "motion/" + Str(st["id"]) + "/" + Str(act["id"]) + "/" + field
					if old := declaredParams[source]; old != "" {
						return issue("MOTION_CONFLICT", where, old, key, source)
					}
					declaredParams[source] = key
					if err := applyMotionParameter(flat, a, id, x); err != nil {
						return err
					}
					continue
				}
				fieldSource := "field/" + id + "/" + field
				if old := declaredParams[fieldSource]; old != "" {
					return issue("MOTION_CONFLICT", where, old, key, fieldSource)
				}
				declaredParams[fieldSource] = key
				if p["presenter"] == true {
					for _, v := range List(scene["bindings"]) {
						r := Obj(v)
						if r["targetId"] == id && r["property"] == field {
							return issue("MOTION_CONFLICT", where, key, id, field)
						}
					}
				}
				if p["type"] == "text" && field == "content" {
					x = html.EscapeString(Str(val))
				}
				if e := setField(defs[id], field, x); e != nil {
					return e
				}
			}
		}
	}
	overrideKeys := map[[3]string]string{}
	for _, v := range List(scene["overrides"]) {
		r := Obj(v)
		id, field, step := Str(r["targetId"]), Str(r["property"]), Str(r["stepId"])
		key := [3]string{id, field, step}
		if r["scope"] == "global" {
			key[2] = ""
		}
		if prior := overrideKeys[key]; prior != "" {
			return issue("CONSTRAINT_CONFLICT", path+"/overrides", id, field, prior, Str(r["id"]))
		}
		overrideKeys[key] = Str(r["id"])
		if defs[id] == nil {
			return issue("DANGLING_OVERRIDE", path+"/overrides", id)
		}
		if step == "" || r["scope"] == "global" {
			if e := setField(defs[id], field, r["value"]); e != nil {
				return e
			}
		} else {
			t := Find(flat, "steps", step)
			if t == nil {
				return issue("DANGLING_STEP", path+"/overrides", step)
			}
			op, err := stepOverrideOperation(r)
			if err != nil {
				return err
			}
			t["ops"] = append(List(t["ops"]), op)
		}
	}
	for _, v := range List(scene["beats"]) {
		beat := Obj(v)
		for _, key := range List(beat["stepIds"]) {
			if key != "" && Find(scene, "steps", Str(key)) == nil {
				return issue("DANGLING_STEP", path+"/beats", Str(key))
			}
		}
		for _, key := range List(beat["entityIds"]) {
			if b.Get("entities", Str(key)) == nil {
				return issue("DANGLING_ENTITY", path+"/beats", Str(key))
			}
		}
		if id := Str(beat["routeId"]); id != "" && b.Get("routes", id) == nil {
			return issue("DANGLING_ROUTE", path+"/beats", id)
		}
	}
	handles := map[string]string{}
	for _, v := range List(scene["controls"]) {
		c := Obj(v)
		id := Str(c["id"])
		where := path + "/controls/@" + pointer(id)
		if eid := Str(c["elementId"]); eid != "" && defs[eid] == nil {
			return issue("DANGLING_CONTROL", where, eid)
		}
		if eid := Str(c["elementId"]); eid != "" && c["kind"] == "handle" {
			if other := handles[eid]; other != "" {
				return issue("CONSTRAINT_CONFLICT", where, eid, id, other)
			}
			if kind := defs[eid]["type"]; kind == "edge" || kind == "group" {
				return issue("INVALID_TARGET", where, eid)
			}
			handles[eid] = id
			b.Semantics.link(semanticKey(sid, eid), where)
		}
		vid := Str(c["variableId"])
		ev := Str(c["eventId"])
		variable := Find(scene, "variables", vid)
		if variable == nil {
			variable = b.Get("variables", vid)
		}
		if c["kind"] == "button" && ev == "" || ev != "" && Find(scene, "events", ev) == nil {
			return issue("DANGLING_EVENT", where, ev)
		}
		if c["kind"] != "button" {
			typ := map[string]string{"slider": "number", "handle": "number", "options": "enum", "switch": "boolean"}[Str(c["kind"])]
			if variable == nil || variable["type"] != typ {
				return issue("VARIABLE_TYPE", where, vid)
			}
			if typ == "number" {
				low, high := Num(c["min"], 0), Num(c["max"], 100)
				init := Num(variable["initial"], Num(variable["default"], 0))
				if init < low || init > high {
					return issue("INVALID_RANGE", where, vid)
				}
			}
			if typ == "number" && Num(c["min"], 0) >= Num(c["max"], 100) {
				return issue("INVALID_RANGE", where)
			}
			for _, choice := range List(c["options"]) {
				if !checkValue(variable, choice) {
					return issue("INVALID_ENUM", where, vid)
				}
			}
		}
	}
	return b.compileRelations(flat, scene, defs, path)
}

// A binding is keyed by row and column, never by their display indices.
// Nulls, missing keys and numeric zero are three different inputs.
func (b *Book) dataValue(params O, where string) (any, bool, error) {
	dataset, row, col := Str(params["datasetId"]), Str(params["rowId"]), Str(params["columnId"])
	t := b.Get("datasets", dataset)
	if t == nil || row == "" || col == "" {
		return nil, false, issue("DANGLING_FIELD", where, dataset, row, col)
	}
	for _, k := range []string{"rows", "columns"} {
		if _, err := indexCollection(List(t[k]), recordKey("datasets", dataset)+"/"+k); err != nil {
			return nil, false, err
		}
	}
	r, c := Find(t, "rows", row), Find(t, "columns", col)
	priv := IsPrivate(t) || IsPrivate(r) || IsPrivate(c)
	val, found := Obj(r["values"])[col]
	if !found || c == nil || val == nil {
		code, policy := "DANGLING_FIELD", Str(params["missing"])
		if found && c != nil {
			code = "NULL_FIELD"
			policy = cmp.Or(Str(params["null"]), policy)
		}
		switch policy {
		case "empty":
			return "", priv, nil
		case "fallback":
			if Has(params, "fallback") {
				return params["fallback"], priv, nil
			}
		case "hide":
			return nil, priv, nil
		}
		return nil, priv, issue(code, where, dataset, row, col)
	}
	format := Str(params["format"])
	if format == "number" || format == "percent" {
		n := Num(val, math.NaN())
		if math.IsNaN(n) {
			return nil, priv, issue("INVALID_VALUE", where, row, col)
		}
		n = n*Num(params["scale"], 1) + Num(params["offset"], 0)
		if math.IsInf(n, 0) || math.IsNaN(n) {
			return nil, priv, issue("INVALID_RANGE", where)
		}
		if format == "number" && !Has(params, "digits") {
			return n, priv, nil
		}
		suf := ""
		if format == "percent" {
			n *= 100
			suf = "%"
		}
		val = strconv.FormatFloat(n, 'f', max(0, min(12, int(Num(params["digits"], 0)))), 64) + suf
	} else if format != "" && format != "text" {
		return nil, priv, issue("INVALID_FORMAT", where, format)
	}
	if format == "text" || Has(params, "prefix") || Has(params, "suffix") {
		val = Str(params["prefix"]) + fmt.Sprint(val) + Str(params["suffix"])
	}
	return val, priv, nil
}
func relationFields(r O) []string {
	p := Obj(r["params"])
	switch r["type"] {
	case "connect":
		return []string{"from", "to"}
	case "data":
		return []string{cmp.Or(Str(p["property"]), "content")}
	case "visible":
		return []string{"visible"}
	case "fit":
		return []string{"x", "y", "zoom"}
	}
	if axis := Str(p["axis"]); axis == "x" || axis == "y" {
		return []string{axis}
	}
	return []string{"x", "y"}
}
func relationSources(r O) []string {
	var a []string
	if k := Str(r["sourceId"]); k != "" {
		a = append(a, k)
	}
	for _, v := range List(r["sourceIds"]) {
		a = append(a, Str(v))
	}
	return a
}
func (b *Book) compileRelations(flat, scene O, defs map[string]O, path string) error {
	sid := Str(scene["id"])
	if len(List(scene["relations"])) == 0 {
		return nil
	}
	steps := List(flat["steps"])
	at := map[string]int{"": 0}
	for i, v := range steps {
		at[Str(Obj(v)["id"])] = i + 1
	}
	anchored := map[string]bool{}
	for _, v := range List(scene["relations"]) {
		r := Obj(v)
		if r["type"] == "anchor" && r["disabled"] != true {
			anchored[Str(r["targetId"])] = true
		}
	}
	var program []O
	boundaries := []int{0, len(steps) + 1}
	for _, x := range List(scene["relations"]) {
		rel := Obj(x)
		if rel["disabled"] == true {
			continue
		}
		key := Str(rel["id"])
		kind, target := Str(rel["type"]), Str(rel["targetId"])
		p := Obj(rel["params"])
		where := path + "/relations/@" + pointer(key)
		first, last := 0, len(steps)
		for k, dst := range map[string]*int{"fromStep": &first, "toStep": &last} {
			if Has(rel, k) {
				i, ok := at[Str(rel[k])]
				if !ok {
					return issue("DANGLING_STEP", where+"/"+k, Str(rel[k]))
				}
				*dst = i
			}
		}
		if first > last {
			return issue("INVALID_RANGE", where, key)
		}
		src := relationSources(rel)
		if kind == "fit" && target != "camera" || kind != "fit" && defs[target] == nil || kind != "data" && len(src) == 0 || kind == "connect" && (len(src) != 2 || defs[target]["type"] != "edge") || kind == "distribute" && len(src) != 2 {
			return issue("DANGLING_RELATION", where, sid, key, target)
		}
		dest := semanticKey(sid, target)
		for _, id := range src {
			if defs[id] == nil || kind == "fit" && (defs[id]["screenFixed"] == true || Has(defs[id], "anchor") || anchored[id]) {
				return issue("DANGLING_RELATION", where, sid, key, id)
			}
			if kind == "connect" && defs[id]["type"] == "edge" {
				return issue("DANGLING_RELATION", where, id)
			}
			b.Semantics.link(semanticKey(sid, id), dest)
		}
		// Only the numeric program crosses the editing / playback boundary.
		args := O{}
		for _, k := range strings.Fields("dx dy gap u v targetU targetV padding fraction index columns rowGap width height") {
			if Has(p, k) {
				if math.IsNaN(Num(p[k], math.NaN())) || math.Abs(Num(p[k], 0)) > 1e8 {
					return issue("INVALID_VALUE", where, k)
				}
				args[k] = p[k]
			}
		}
		if Has(p, "port") {
			port := Num(p["port"], -2)
			if (kind != "anchor" && kind != "follow") || port < -1 || port > 4095 || math.Trunc(port) != port {
				return issue("INVALID_VALUE", where, "port")
			}
			args["port"] = port
		}
		if a := Str(p["axis"]); a != "" {
			if a != "x" && a != "y" && a != "both" {
				return issue("INVALID_VALUE", where, a)
			}
			args["axis"] = a
		}
		if p["invert"] == true {
			args["invert"] = true
		}
		if kind == "data" {
			val, private, e := b.dataValue(p, where)
			if e != nil {
				return e
			}
			if private {
				defs[target]["private"] = true
			}
			b.Semantics.link(recordKey("datasets", Str(p["datasetId"])), dest)
			property := relationFields(rel)[0]
			if !semanticField(property) || slices.Contains(strings.Fields("from to source datasetId assetId shape fit data"), property) {
				return issue("INVALID_PROPERTY", where, property)
			}
			if val == nil {
				property = "visible"
				val = false
			}
			if (Geometric(property) || property == "opacity") && (math.IsNaN(Num(val, math.NaN())) || math.Abs(Num(val, 0)) > 1e8) {
				return issue("INVALID_VALUE", where, property)
			}
			if property == "visible" {
				if _, ok := val.(bool); !ok {
					return issue("INVALID_VALUE", where, property)
				}
			}
			if property == "content" {
				val = html.EscapeString(fmt.Sprint(val))
			}
			args["property"], args["value"] = property, val
		}
		sources := []any{}
		for _, s := range src {
			sources = append(sources, s)
		}
		program = append(program, O{"id": key, "type": kind, "sourceIds": sources, "targetId": target, "params": args, "priority": Num(rel["priority"], 0), "soft": rel["strength"] == "soft", "first": first, "last": last})
		boundaries = append(boundaries, first, last+1)
	}
	if len(program) == 0 {
		return nil
	}
	slices.SortFunc(program, func(a, b O) int {
		if a["soft"] != b["soft"] {
			if a["soft"] == true {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(Num(b["priority"], 0), Num(a["priority"], 0)), strings.Compare(Str(a["id"]), Str(b["id"])))
	})
	slices.Sort(boundaries)
	boundaries = slices.Compact(boundaries)
	if len(program)*len(boundaries) > 2_000_000 {
		return issue("EXPRESSION_LIMIT", path+"/relations")
	}
	compiled := []any{}
	for i, start := range boundaries[:len(boundaries)-1] {
		end := boundaries[i+1] - 1
		owners := map[[2]string]string{}
		byTarget := map[string][]O{}
		var targets []string
		edges := map[string][]string{}
		referenced := map[string]bool{}
		link := func(id string, sources ...string) {
			edges[id] = append(edges[id], sources...)
			for _, src := range sources {
				referenced[src] = true
			}
		}
		for id, o := range defs {
			if parent := Str(o["parentId"]); parent != "" {
				link(id, parent)
			}
			if anchor := Str(Obj(o["anchor"])["targetId"]); anchor != "" {
				link(id, anchor)
			}
		}
		for _, r := range program {
			if start < r["first"].(int) || start > r["last"].(int) {
				continue
			}
			key, id := Str(r["id"]), Str(r["targetId"])
			props := relationFields(r)
			clash := ""
			for _, k := range props {
				if owner := owners[[2]string{id, k}]; owner != "" {
					clash = owner
					break
				}
			}
			if clash != "" {
				if r["soft"] != true {
					return issue("CONSTRAINT_CONFLICT", path+"/relations", id, clash, key)
				}
				b.Warnings = append(b.Warnings, Problem{Code: "SOFT_CONSTRAINT_UNSATISFIED", Path: path + "/relations", IDs: []string{sid, id, key, clash}})
				continue
			}
			sources := relationSources(r)
			// Strong relations and higher-priority weak relations already
			// own their fields. A weak cycle must leave its field free for
			// a lower-priority alternative that can actually be satisfied.
			if r["soft"] == true && (referenced[id] || slices.Contains(sources, id)) {
				if trace := closingPath(edges, id, sources, nil, 0); len(trace) > 0 {
					b.Warnings = append(b.Warnings, Problem{Code: "SOFT_CONSTRAINT_UNSATISFIED", Path: path + "/relations/@" + pointer(key), IDs: append([]string{sid, id, key}, trace...)})
					continue
				}
			}
			for _, k := range props {
				owners[[2]string{id, k}] = key
			}
			if byTarget[id] == nil {
				targets = append(targets, id)
			}
			byTarget[id] = append(byTarget[id], r)
			link(id, sources...)
		}
		if e := cycles(edges, targets, "CONSTRAINT_CYCLE", path+"/relations"); e != nil {
			return e
		}
		written := map[string]bool{}
		var emit func(string)
		emit = func(id string) {
			if written[id] {
				return
			}
			written[id] = true
			for _, src := range edges[id] {
				emit(src)
			}
			for _, r := range byTarget[id] {
				instruction := maps.Clone(r)
				delete(instruction, "priority")
				delete(instruction, "soft")
				instruction["first"], instruction["last"] = start, end
				compiled = append(compiled, instruction)
				if start == 0 && end == len(steps) {
					switch r["type"] {
					case "data":
						p := Obj(r["params"])
						_ = setField(defs[id], Str(p["property"]), p["value"])
					case "connect":
						src := relationSources(r)
						defs[id]["from"], defs[id]["to"] = src[0], src[1]
					}
				}
			}
		}
		for _, id := range targets {
			if id != "camera" {
				emit(id)
			}
		}
		emit("camera")
	}
	Ensure(Obj(flat["base"]), "camera")["x-constraints"] = compiled
	return nil
}

// This operation exists only in the compiled plan. Use exactly the same
// construction when checking whether a new operation would shift it.
func stepOverrideOperation(row O) (O, error) {
	patch := O{}
	if err := setField(patch, Str(row["property"]), row["value"]); err != nil {
		return nil, err
	}
	return O{"action": "update", "op_id": "override_" + Str(row["id"]), "targetId": row["targetId"], "set": patch, "scope": cmp.Or(Str(row["scope"]), "step-only")}, nil
}
