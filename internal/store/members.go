package store

import (
	"crypto/sha256"
	"fmt"
	"math"
	"slices"
)

// Member keys are ordinary element IDs. A collection is keyed by its current
// first element, so no separate registry needs reconciling on paste or undo.
func syncMembers(sc, c O) error {
	base := Obj(sc["base"])
	rows := List(c["members"])
	if len(rows) == 0 || len(rows) > 512 {
		return issue("INVALID_RANGE", "/members")
	}
	first := Str(Obj(rows[0])["id"])
	prev := Str(c["anchor_id"])
	if prev == "" {
		prev = first
	}
	anchor := Find(base, "elements", prev)
	if anchor == nil {
		return issue("NOT_FOUND", "/anchor_id", prev)
	}
	old := map[string]O{prev: nil}
	busy := map[string]bool{}
	for _, v := range List(sc["relations"]) {
		r := Obj(v)
		if r["type"] != "arrange" || Obj(r["params"])["memberLayout"] != true {
			continue
		}
		id := Str(r["targetId"])
		if r["sourceId"] == prev {
			old[id] = r
		} else {
			busy[id] = true
			busy[Str(r["sourceId"])] = true
		}
	}
	ids := make([]any, 0, len(rows))
	var w, h float64
	used := map[string]bool{}
	for _, v := range rows {
		m := Obj(v)
		id := Str(m["id"])
		if id == "" || used[id] {
			return issue("INVALID_ID", "/members", id)
		}
		if busy[id] {
			return issue("CONSTRAINT_CONFLICT", "/members", id)
		}
		used[id] = true
		obj := Find(base, "elements", id)
		if src := Str(m["copy_from"]); src != "" {
			if Definition(sc, id) != nil {
				return issue("INVALID_ID", "/members", id)
			}
			obj = Find(base, "elements", src)
			if obj == nil {
				return issue("NOT_FOUND", "/members/copy_from", src)
			}
			obj = Copy(obj)
			obj["id"] = id
			delete(obj, "continuityId")
			delete(obj, "origins")
			base["elements"] = append(List(base["elements"]), obj)
		}
		if obj == nil {
			return issue("NOT_FOUND", "/members", id)
		}
		if obj["type"] == "group" || obj["type"] == "edge" || obj["parentId"] != anchor["parentId"] {
			return issue("INCOMPLETE_SELECTION", "/members", prev, id)
		}
		w = max(w, Num(obj["w"], 0))
		h = max(h, Num(obj["h"], 0))
		ids = append(ids, id)
	}
	cols, gap, dy := Num(c["columns"], float64(len(rows))), Num(c["gap"], 16), Num(c["row_gap"], Num(c["gap"], 16))
	if cols < 1 || cols > 512 || math.Trunc(cols) != cols || gap < 0 || dy < 0 {
		return issue("INVALID_RANGE", "/columns")
	}
	// Bake detached members at their previous positions. Only an explicit
	// removal deletes a source object. Remaining references fail compilation.
	x, y := Num(anchor["x"], 0), Num(anchor["y"], 0)
	deleted := map[string]bool{}
	for _, v := range List(c["remove_ids"]) {
		id := Str(v)
		if _, ok := old[id]; !ok || used[id] || deleted[id] {
			return issue("INVALID_ID", "/remove_ids", id)
		}
		deleted[id] = true
		if e := removeRecord(base, "elements", id); e != nil {
			return e
		}
	}
	for k, r := range old {
		if r == nil {
			continue
		}
		if !used[k] || k == first {
			if e := removeRecord(sc, "relations", Str(r["id"])); e != nil {
				return e
			}
			if !deleted[k] && !used[k] && r["disabled"] != true {
				p := Obj(r["params"])
				i := Num(p["index"], 1)
				n := max(1, Num(p["columns"], 1))
				item := Find(base, "elements", k)
				if item == nil {
					return issue("NOT_FOUND", "/members", k)
				}
				item["x"] = x + math.Mod(i, n)*(Num(p["width"], w)+Num(p["gap"], 16)) + Num(p["dx"], 0)
				item["y"] = y + math.Floor(i/n)*(Num(p["height"], h)+Num(p["rowGap"], 16)) + Num(p["dy"], 0)
			}
		}
	}
	if first != prev {
		next := Find(base, "elements", first)
		next["x"] = x
		next["y"] = y
	}
	for i, v := range ids[1:] {
		id := Str(v)
		r := old[id]
		if r == nil {
			key := fmt.Sprintf("member_%x", sha256.Sum256([]byte(id)))[:25]
			if Find(sc, "relations", key) != nil {
				return issue("INVALID_ID", "/relations", key)
			}
			r = O{"id": key, "type": "arrange", "targetId": id}
		}
		r["sourceId"] = first
		p := Ensure(r, "params")
		p["memberLayout"] = true
		p["axis"] = "both"
		p["index"] = float64(i + 1)
		p["columns"] = cols
		p["gap"] = gap
		p["rowGap"] = dy
		p["width"] = w
		p["height"] = h
		if e := putRecord(sc, "relations", r); e != nil {
			return e
		}
	}
	return memberMotion(sc, c, old, ids)
}

func memberMotion(sc, c O, old map[string]O, ids []any) error {
	sid := Str(c["step_id"])
	stagger := Num(c["stagger_ms"], 60)
	if stagger < 0 || stagger > 1000 || math.Trunc(stagger) != stagger {
		return issue("INVALID_RANGE", "/stagger_ms")
	}
	exists := false
	for _, item := range List(sc["steps"]) {
		st := Obj(item)
		for _, op := range List(st["motion"]) {
			a := Obj(op)
			if !Has(a, "staggerMs") || !slices.Contains([]string{"fade", "float", "wipe", "zoom", "pop", "draw", "pulse"}, Str(a["kind"])) {
				continue
			}
			targets := List(a["targets"])
			if len(old) < 2 || len(targets) != len(old) {
				continue
			}
			ok := true
			for _, v := range targets {
				if _, found := old[Str(v)]; !found {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			a["targets"] = slices.Clone(ids)
			if sid == Str(st["id"]) {
				exists = true
				if Has(c, "stagger_ms") {
					a["staggerMs"] = stagger
				}
			}
			if len(Str(a["id"])) == 26 && Str(a["id"])[:8] == "arrival_" {
				a["durationMs"] = 280. + float64(len(ids)-1)*Num(a["staggerMs"], 60)
			}
		}
	}
	if sid != "" && !exists {
		st := Find(sc, "steps", sid)
		if st == nil {
			return issue("NOT_FOUND", "/step_id", sid)
		}
		key := fmt.Sprintf("arrival_%x", sha256.Sum256([]byte(Str(ids[0]))))[:26]
		if Find(st, "motion", key) != nil {
			return issue("INVALID_ID", "/motion", key)
		}
		st["motion"] = append(List(st["motion"]), O{"version": 1., "kind": "float", "id": key, "targets": ids, "at": 0., "amount": 14., "ease": "smoother", "durationMs": 280. + float64(len(ids)-1)*stagger, "staggerMs": stagger})
	}
	return nil
}
