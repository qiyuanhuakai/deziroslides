package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func Unique(kind string) string {
	b := make([]byte, 5)
	rand.Read(b)
	return kind + "_" + hex.EncodeToString(b)
}

type Edit struct {
	Doc   O
	Plan  *Plan
	I     int
	Scope string
	IDs   []string
}

func (e Edit) Step() O {
	if e.I == 0 {
		return nil
	}
	return Obj(List(e.Doc["steps"])[e.I-1])
}
func (e Edit) AddOp(o O) {
	if !Has(o, "op_id") {
		o["op_id"] = Unique("op")
	}
	step := e.Step()
	step["ops"] = append(List(step["ops"]), o)
}
func (e Edit) Global() bool { return e.Scope == "global" || e.I == 0 }
func (e Edit) Add(o O) {
	if e.Global() {
		b := Obj(e.Doc["base"])
		b["elements"] = append(List(b["elements"]), o)
		return
	}
	e.AddOp(O{"action": "create", "element": o, "anim": O{"type": "fade"}})
}
func (e Edit) Patch(id string, patch O, lock bool) error {
	def := Definition(e.Doc, id)
	if def == nil {
		return issue("NOT_FOUND", "/elements", id)
	}
	if lock {
		Ensure(def, "meta")["lockedLayout"] = true
	}
	if e.Global() {
		Apply(def, localOverride(e.Doc, id, patch))
		return nil
	}
	// Refine the existing keyframe. Edits to a newly inserted object belong
	// in its initial definition, including when its entrance starts late.
	ops := List(e.Step()["ops"])
	start := 0
	canMerge := true
	for i := len(ops) - 1; i >= 0; i-- {
		o := Obj(ops[i])
		if Obj(o["element"])["id"] == id {
			if canMerge && e.Scope == "from-step" {
				Apply(def, patch)
				return nil
			}
			for _, tr := range e.Plan.At(e.I).Tracks {
				if tr.OpID == o["op_id"] {
					start = tr.Start
					break
				}
			}
			break
		}
		if o["targetId"] != id {
			continue
		}
		if !canMerge {
			continue
		}
		if o["action"] == "update" && (o["scope"] == e.Scope || o["scope"] == nil && e.Scope == "from-step") {
			set := Obj(o["set"])
			kind := Str(Obj(o["anim"])["type"])
			if kind != "morph" && kind != "" {
				for k := range patch {
					if !Has(set, k) {
						canMerge = false
					}
				}
				if !canMerge {
					continue
				}
			}
			for k, v := range patch {
				if k == "style" {
					for key, val := range Obj(v) {
						Ensure(set, "style")[key] = val
					}
				} else {
					set[k] = v
				}
			}
			return nil
		}
		canMerge = false
	}
	e.AddOp(O{"action": "update", "scope": e.Scope, "targetId": id, "set": patch, "anim": O{"type": "morph"}, "at": start})
	return nil
}
func (e Edit) Camera(patch O) {
	if e.Global() {
		Apply(Ensure(Obj(e.Doc["base"]), "camera"), patch)
		return
	}
	for _, v := range slices.Backward(List(e.Step()["ops"])) {
		o := Obj(v)
		if o["action"] == "camera" && (o["scope"] == e.Scope || o["scope"] == nil && e.Scope == "from-step") {
			Apply(Obj(o["to"]), patch)
			return
		}
	}
	e.AddOp(O{"action": "camera", "to": patch, "scope": e.Scope, "anim": O{"type": "camera3d"}, "at": 0})
}
func (e Edit) Delete() {
	ids := e.IDs
	if e.Global() {
		base := Obj(e.Doc["base"])
		base["elements"] = slices.DeleteFunc(List(base["elements"]), func(v any) bool { return slices.Contains(ids, Str(Obj(v)["id"])) })
		for _, item := range List(e.Doc["containers"]) {
			c := Obj(item)
			c["children"] = slices.DeleteFunc(List(c["children"]), func(v any) bool { return slices.Contains(ids, Str(v)) })
		}
		for _, v := range List(e.Doc["steps"]) {
			s := Obj(v)
			s["ops"] = slices.DeleteFunc(List(s["ops"]), func(v any) bool {
				o := Obj(v)
				return slices.Contains(ids, Str(Obj(o["element"])["id"])) || slices.Contains(ids, Str(o["targetId"]))
			})
		}
		return
	}
	for _, id := range ids {
		a := "delete"
		if e.Scope == "step-only" {
			a = "hide"
		}
		e.AddOp(O{"action": a, "scope": e.Scope, "targetId": id, "anim": O{"type": "fade"}})
	}
}
func (e Edit) Group(ungroup bool) ([]string, error) {
	if len(e.IDs) == 0 {
		return nil, issue("NOT_FOUND", "/selection")
	}
	s := e.Plan.At(e.I).S
	if ungroup && (len(e.IDs) != 1 || s.Elements[e.IDs[0]]["type"] != "group") {
		return nil, issue("NOT_A_GROUP", "/selection")
	}
	for _, k := range e.IDs {
		if s.Elements[k] == nil {
			return nil, issue("NOT_FOUND", "/selection", k)
		}
		if s.Elements[k]["x-locked"] == true {
			return nil, issue("LOCKED", "/selection", k)
		}
		if s.Elements[k]["x-plane"] == true {
			return nil, issue("INVALID_PLANE_MEMBER", "/selection", k)
		}
	}
	id := Unique("group")
	var parent any = id
	ids := e.IDs
	shared := !slices.ContainsFunc(ids, func(k string) bool { return s.Elements[k]["parentId"] != s.Elements[ids[0]]["parentId"] })
	if ungroup {
		id = ids[0]
		parent = s.Elements[id]["parentId"]
		ids = nil
		for _, k := range s.Order {
			if s.Elements[k]["parentId"] == id {
				if s.Elements[k]["x-locked"] == true {
					return nil, issue("LOCKED", "/selection", k)
				}
				ids = append(ids, k)
			}
		}
	} else {
		g := O{"id": id, "type": "group", "x": 0., "y": 0.}
		// When grouping siblings on the same plane keep the group's origin
		// in that plane. Their local keys remain valid at every stop.
		if common := Str(s.Elements[ids[0]]["parentId"]); common != "" && shared {
			g["parentId"] = common
		}
		if e.Global() {
			e.Add(g)
		} else {
			e.AddOp(O{"action": "create", "element": g})
		}
	}
	for _, key := range ids {
		if s.Elements[key]["type"] == "edge" {
			return nil, issue("INVALID_PROPERTY", "/parentId", key)
		}
		if e.Global() {
			origin := Definition(e.Doc, key)
			if origin == nil {
				return nil, issue("NOT_FOUND", "/elements", key)
			}
			if ungroup {
				patch, ok := s.reparent(key, parent)
				if !ok {
					return nil, issue("INVALID_TRANSFORM", "/parentId", key)
				}
				Apply(origin, patch)
			} else if s.Elements[key]["parentId"] == nil || shared {
				origin["parentId"] = parent
			} else {
				patch, ok := s.reparent(key, nil)
				if !ok {
					return nil, issue("INVALID_TRANSFORM", "/parentId", key)
				}
				patch["parentId"] = parent
				Apply(origin, patch)
			}
			delete(origin, "planeId")
		} else {
			e.AddOp(O{"action": "reparent", "targetId": key, "parentId": parent})
		}
	}
	if ungroup {
		e.Delete()
		return ids, nil
	}
	return []string{id}, nil
}
func (e Edit) Effect(typ string) {
	s := e.Plan.At(e.I).S
	if typ == "camera3d" {
		e.Camera(O{"zoom": Num(s.Camera["zoom"], 1) * 1.2})
		return
	}
	for _, id := range e.IDs {
		o := s.Elements[id]
		a := "update"
		set := O{}
		switch typ {
		case "flip3d":
			set["rotateY"] = Num(o["rotateY"], 0) + 180
		case "elevate":
			set["z"] = Num(o["z"], 0) + 100
		case "tilt3d":
			set["rotateX"] = Num(o["rotateX"], 0) + 25
		case "highlight":
			set["style"] = O{"color": "#ee6635"}
		case "hide", "show":
			a = typ
		default:
			set["x"] = Num(o["x"], 0) + 60
		}
		op := O{"targetId": id, "action": a, "scope": e.Scope}
		if a == "update" {
			op["set"] = set
			op["anim"] = O{"type": typ}
		} else {
			op["anim"] = O{"type": "fade"}
		}
		e.AddOp(op)
	}
}
func (e Edit) EditOp(index int, k, val string) error {
	step := e.Step()
	ops := List(step["ops"])
	if index < 0 || index >= len(ops) {
		return issue("NOT_FOUND", "/ops")
	}
	o := Obj(ops[index])
	if k == "remove" {
		step["ops"] = slices.Delete(ops, index, index+1)
		return nil
	}
	if k == "at" {
		if val == "" {
			delete(o, "at")
			return nil
		}
		var n int
		if _, err := fmt.Sscan(val, &n); err == nil && fmt.Sprint(n) == val {
			o["at"] = n
		} else {
			o["at"] = val
		}
		return nil
	}
	anim := Ensure(o, "anim")
	// Calculate defaults from the state before this operation, not from
	// the final displayed pose which already includes the animation.
	before := func() O {
		id := Str(o["targetId"])
		base := e.Plan.At(e.I - 1).S.Elements[id]
		step := e.Plan.At(e.I)
		at := 0
		for _, tr := range step.Tracks {
			if tr.OpID == o["op_id"] {
				at = tr.Start
				break
			}
		}
		for _, tr := range step.Tracks {
			if tr.ID != id || tr.End > at || tr.OpID == o["op_id"] || (tr.Start == at && tr.index >= index) {
				continue
			}
			if tr.Action == "create" {
				base = tr.Patch
			} else if base != nil {
				base = With(base, tr.Patch)
			}
		}
		return base
	}
	switch k {
	case "axis":
		if anim["type"] != "flip3d" || (val != "X" && val != "Y") {
			return issue("INVALID_ANIMATION", "/anim/axis")
		}
		from := "rotateY"
		if anim["axis"] == "X" {
			from = "rotateX"
		}
		to := "rotate" + val
		set := Obj(o["set"])
		base := before()
		delta := Num(set[from], 0) - Num(base[from], 0)
		delete(set, from)
		set[to] = Num(base[to], 0) + delta
		anim["axis"] = val
	case "type":
		if val == "none" {
			delete(o, "anim")
			return nil
		}
		fresh := O{"type": val}
		if o["action"] == "update" {
			set, base := Obj(o["set"]), before()
			switch val {
			case "flip3d":
				set["rotateY"] = Num(base["rotateY"], 0) + 180
			case "elevate":
				if !Has(set, "z") {
					set["z"] = Num(base["z"], 0) + 100
				}
			case "tilt3d":
				if !Has(set, "rotateX") && !Has(set, "rotateY") {
					set["rotateX"] = Num(base["rotateX"], 0) + 25
				}
			case "highlight":
				if !Has(set, "style") {
					set["style"] = O{"color": "#ee6635"}
				}
			}
		}
		for _, f := range []string{"duration", "ease"} {
			if Has(anim, f) {
				fresh[f] = anim[f]
			}
		}
		if val == "spawnFrom" {
			for _, id := range e.Plan.At(e.I - 1).S.Order {
				if e.Plan.At(e.I - 1).S.Elements[id]["type"] != "edge" {
					fresh["source"] = O{"elementId": id}
					break
				}
			}
		}
		o["anim"] = fresh
	case "source":
		Ensure(anim, "source")["elementId"] = val
	case "range":
		if val == "" {
			delete(Obj(anim["source"]), "range")
			return nil
		}
		var l, r int
		if _, err := fmt.Sscan(strings.ReplaceAll(val, ",", " "), &l, &r); err != nil {
			return err
		}
		Ensure(anim, "source")["range"] = []any{l, r}
	case "duration":
		if val == "" {
			delete(anim, k)
			return nil
		}
		n, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil {
			return err
		}
		anim[k] = n
	default:
		if val == "" {
			delete(anim, k)
		} else {
			anim[k] = val
		}
	}
	return nil
}
