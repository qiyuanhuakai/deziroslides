package engine

import (
	"errors"
	"maps"
	"math"
	"slices"
)

func (t *transaction) syncStage() error {
	scene, l := t.scene(), t.local()
	stages := list(scene["stages"])
	id := t.stepID()
	stage := obj(entry(stages, int(num(l["step"], 0))))
	if has(stage, "stepId") {
		stage = nil
	}
	for _, v := range stages {
		if obj(v)["stepId"] == id {
			stage = obj(v)
			break
		}
	}
	if stage == nil {
		delete(l, "followMs")
		delete(l, "beforeSolo")
		return nil
	}
	d := num(t.data["durationMs"], 0)
	timed := num(stage["durationMs"], 0) > 0 && d > 0 && num(l["step"], 0) > 0
	progress := 1.
	if timed {
		progress = t.ms() / d
	}
	if err := SetStage(t.plan, scene, l, str(stage["id"]), progress); err != nil {
		return err
	}
	if timed {
		l["followMs"] = d
	}
	return nil
}

// Direct stage scrubbing moves the host cursor when a corresponding stop
// exists in this occurrence of the route. A named stage wins over the index.
func (t *transaction) scrubStage(id string, progress float64) error {
	scene, l, p := t.scene(), t.local(), t.plan
	if err := SetStage(p, scene, l, id, progress); err != nil {
		return err
	}
	t.pause()
	stages := list(scene["stages"])
	order := slices.IndexFunc(stages, func(x any) bool { return obj(x)["id"] == id })
	stage := obj(entry(stages, order))
	line, sub := t.line(), t.nested()
	route := -1
	if i := int(num(t.x["index"], 0)); !sub && i >= 0 && i < len(p.Stops) {
		route = p.Stops[i].Route
	}
	index := order
	if has(stage, "stepId") {
		key := str(stage["stepId"])
		index = 0
		if key != "" {
			if route >= 0 {
				index = -1
				for _, s := range p.Stops {
					if s.Route == route && s.StepID == key {
						index = s.Index
						break
					}
				}
			} else {
				index = max(0, stepIndex(line, key))
			}
		}
	}
	if index < 0 {
		return nil
	}
	n := index
	if route >= 0 {
		n = -1
		for i, s := range p.Stops {
			if s.Route == route && s.Index == index {
				n = i
				break
			}
		}
	}
	if n < 0 || n > len(line.Steps) {
		return nil
	}
	key := documentStep(line, n)
	if route >= 0 {
		key = p.Stops[n].StepID
	}
	for i, s := range stages {
		if i != order && obj(s)["stepId"] == key {
			return nil
		}
	}
	l["step"] = float64(index)
	if !sub {
		t.setRoot(n)
	}
	d := Duration(line, n)
	ms := d
	if num(stage["durationMs"], 0) > 0 && index > 0 && d > 0 {
		l["followMs"] = d
		ms = d * num(l["progress"], 1)
	}
	t.data["durationMs"], t.data["positionMs"], t.data["direction"], t.data["status"] = d, ms, "forward", "idle"
	if ms < d {
		t.pauseAt(ms)
	}
	return nil
}
func (t *transaction) pauseAt(ms float64) { t.data["positionMs"], t.data["status"] = ms, "paused" }

func (t *transaction) finishColumn() error {
	l := t.local()
	solo := obj(l["soloClock"])
	if solo == nil {
		return nil
	}
	col := obj(obj(l["columns"])[str(solo["viewId"])])
	if col == nil {
		return errors.New("DANGLING_VIEW")
	}
	if t.data["direction"] == "reverse" {
		col["step"] = num(col["step"], 0) - 1
	}
	col["ms"] = Duration(Subplan(t.plan, str(col["sceneId"])), int(num(col["step"], 0)))
	maps.Copy(t.data, obj(solo["parent"]))
	delete(l, "soloClock")
	return nil
}

func copyFields(dst, src Object, keys ...string) {
	for _, k := range keys {
		if has(src, k) {
			dst[k] = src[k]
		} else {
			delete(dst, k)
		}
	}
}
func (t *transaction) rememberStage() {
	l := t.local()
	saved := obj(l["beforeSolo"])
	if saved == nil {
		return
	}
	copyFields(saved, l, "followMs")
	for id, v := range obj(saved["columns"]) {
		if col := obj(v); col != nil {
			copyFields(col, obj(obj(l["columns"])[id]), "step", "ms", "missing")
		}
	}
}
func (t *transaction) detachColumn() {
	l := t.local()
	if saved := obj(l["beforeSolo"]); saved != nil && l["mode"] == "single" {
		if !has(saved, "status") {
			saved["status"] = t.data["status"]
		}
		t.data["status"] = "idle"
	} else {
		t.pause()
	}
	delete(l, "followMs")
}
func (t *transaction) solo(id string) {
	parent := Object{}
	copyFields(parent, t.data, "status", "direction", "durationMs", "positionMs")
	t.local()["soloClock"] = Object{"viewId": id, "parent": parent}
}
func (t *transaction) playColumn(id string, forward bool) error {
	l, d := t.local(), t.data
	col := obj(obj(l["columns"])[id])
	if col == nil {
		return errors.New("DANGLING_VIEW")
	}
	dir := direction(!forward)
	if truth(l["followMs"]) && d["status"] == "playing" && d["direction"] != dir {
		d["direction"] = dir
		return nil
	}
	if truth(l["soloClock"]) {
		if d["status"] == "paused" || d["direction"] != dir {
			d["direction"], d["status"] = dir, "playing"
			return nil
		}
		if err := t.finishColumn(); err != nil {
			return err
		}
	}
	line := Subplan(t.plan, str(col["sceneId"]))
	target := int(num(col["step"], 0))
	if truth(col["missing"]) {
		target = 0
	} else if forward {
		target++
	} else {
		target--
	}
	if target < 0 || target > len(line.Steps) {
		if truth(l["beforeSolo"]) {
			return t.compare(Object{"returnToGroup": true})
		}
		return nil
	}
	t.detachColumn()
	transition := target
	if !forward {
		transition = int(num(col["step"], 0))
	}
	length := Duration(line, transition)
	if length == 0 || truth(col["missing"]) {
		col["step"], col["ms"], col["missing"] = float64(target), Duration(line, target), false
		return nil
	}
	t.solo(id)
	ms := 0.
	if !forward {
		ms = min(num(col["ms"], 0), length)
	}
	d["direction"], d["durationMs"], d["positionMs"], d["status"] = dir, length, ms, "playing"
	col["step"], col["ms"] = float64(transition), ms
	return nil
}
func (t *transaction) columnStep(v, a Object) error {
	if v == nil {
		return errors.New("DANGLING_VIEW")
	}
	l := t.local()
	id := str(a["viewId"])
	solo := l["mode"] == "single" && id == entry(list(l["active"]), 0)
	if a["play"] == true && solo && math.Abs(num(a["step"], math.NaN())-num(v["step"], 0)) == 1 {
		return t.playColumn(id, num(a["step"], 0) > num(v["step"], 0))
	}
	if err := t.finishColumn(); err != nil {
		return err
	}
	t.detachColumn()
	p := Subplan(t.plan, str(v["sceneId"]))
	n, err := checkedIndex(a["step"], len(p.Steps))
	if err != nil {
		return err
	}
	progress := num(or(a["progress"], 1.), math.NaN())
	if !finite(progress) {
		return errors.New("INVALID_POSITION")
	}
	length := Duration(p, n)
	ms := length * clamp(progress, 0, 1)
	v["step"], v["ms"], v["missing"] = float64(n), ms, false
	if solo && ms < length {
		t.solo(id)
		t.data["durationMs"], t.data["direction"] = length, "forward"
		t.pauseAt(ms)
	}
	return nil
}
func (t *transaction) compare(a Object) error {
	l := t.local()
	var back Object
	if truth(a["returnToGroup"]) {
		back = obj(l["beforeSolo"])
	}
	mode := str(or(back["mode"], or(a["mode"], l["mode"])))
	dynamic := truth(t.scene()["viewLayout"]) || mode == "focus" || mode == "summary" || mode == "row" || truth(l["override"])
	if has(a, "linked") && !truth(a["mode"]) {
		l["linked"] = truth(a["linked"])
		return nil
	}
	active := entry(list(l["active"]), 0)
	if back == nil && truth(l["soloClock"]) && mode == "single" && or(entry(list(a["ids"]), 0), or(a["viewId"], active)) == active {
		return nil
	}
	if err := t.finishColumn(); err != nil {
		return err
	}
	if back == nil && (dynamic && !truth(l["beforeSolo"]) || mode == "single" && l["mode"] != "single" && !dynamic) {
		saved := Object{}
		copyFields(saved, l, "mode", "override", "active", "linked", "columns", "followMs")
		l["beforeSolo"] = copyObj(saved)
	} else if back != nil {
		cols := obj(l["columns"])
		for id, v := range obj(back["columns"]) {
			c := obj(v)
			if c == nil || cols == nil {
				return errors.New("DANGLING_VIEW")
			}
			copyFields(c, obj(cols[id]), "vars", "layers")
			cols[id] = c
		}
		copyFields(l, back, "linked", "followMs")
		if truth(back["status"]) {
			t.data["status"] = back["status"]
		}
	}
	if back != nil || !dynamic && mode != "single" {
		if truth(l["beforeSolo"]) && back == nil && !truth(l["followMs"]) && t.data["status"] == "paused" {
			t.data["positionMs"], t.data["status"] = t.data["durationMs"], "idle"
		}
		delete(l, "beforeSolo")
	}
	choice := list(or(back["active"], a["ids"]))
	if choice == nil {
		choice = list(l["active"])
		if truth(a["viewId"]) {
			choice = []any{a["viewId"]}
		}
	}
	ids, err := Modes(t.scene(), mode, choice)
	if err != nil {
		return err
	}
	if back != nil {
		dynamic = truth(back["override"])
	}
	l["active"], l["mode"], l["override"] = ids, mode, dynamic
	if has(a, "linked") {
		l["linked"] = truth(a["linked"])
	}
	return nil
}
