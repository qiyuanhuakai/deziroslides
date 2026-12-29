package app

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (p *seqPose) pendingChanges() bool {
	return len(p.finish) > 0 || p.next != nil && len(p.next.added) > 0
}

func (t *motionTimeline) includePoseObjects(opts O) {
	if !t.isNextPose() || t.pose.next.compare || len(t.pose.next.added) == 0 {
		return
	}
	objects := make([]any, 0, len(t.pose.next.added))
	for _, id := range t.pose.next.added {
		objects = append(objects, t.pose.start[id])
	}
	opts["poseAdds"] = objects
}

// Keep the inspector, canvas hit testing and the inline editor on the same
// end pose. The source Plan and the document are immutable until Apply.
func (t *motionTimeline) poseState(base store.State) store.State {
	p := t.pose
	if p.next.compare || p.rev != t.cv.Revision {
		return base
	}
	base.Elements = maps.Clone(base.Elements)
	if len(p.next.added) > 0 {
		base.Order = append(slices.Clone(base.Order), p.next.added...)
		for _, id := range p.next.added {
			base.Elements[id] = p.start[id]
		}
	}
	for id, patch := range p.finish {
		base.Elements[id] = store.With(p.start[id], patch)
	}
	return base
}
func (t *motionTimeline) addPoseObject(o O) error {
	p := t.pose
	if !t.isNextPose() || p.rev != t.cv.Revision || p.start[recID(o)] != nil || recID(o) == "" {
		return errors.New("CONFLICT")
	}
	n := p.next
	n.stopPreview()
	n.compare = false
	id := recID(o)
	// Shape coordinates from a pointer can be float32. Match the number
	// representation the command decoder will later see.
	raw := normalizeData[O](o)
	view := store.Copy(raw)
	if view["role"] != nil {
		view["style"] = t.boxStyle(view)
	}
	store.LowerObject(view)
	p.start[id] = view
	n.added = append(n.added, id)
	n.pending[id] = raw
	t.sampleAt(t.head, nil)
	t.touch()
	return nil
}
func (t *motionTimeline) removePoseObjects() error {
	p := t.pose
	if p.rev != t.cv.Revision {
		return errors.New("CONFLICT")
	}
	n := p.next
	for _, id := range t.selection {
		if p.start[id] == nil || p.start[id]["x-locked"] == true {
			return errors.New(t.msg("unlockFirst"))
		}
		if driver, ok := t.controlFor(id, "visible"); ok {
			return fmt.Errorf(t.msg("poseBlock"), t.label(id), "visible", t.driverName(driver))
		}
	}
	n.stopPreview()
	n.compare = false
	for _, id := range t.selection {
		if n.pending[id] != nil {
			n.added = slices.DeleteFunc(n.added, func(v string) bool { return v == id })
			delete(n.pending, id)
			delete(p.finish, id)
			delete(p.start, id)
		} else {
			p.finish[id] = store.With(p.finish[id], O{"visible": false})
		}
	}
	t.choose(nil)
	t.sampleAt(t.head, nil)
	t.touch()
	return nil
}

func (t *motionTimeline) poseDiscrete(id string) (O, error) {
	from, p := t.pose.start[id], t.pose.finish[id]
	out := O{}
	for _, field := range []string{"content", "text"} {
		if v, ok := p[field]; ok && !reflect.DeepEqual(from[field], v) {
			if _, ok := t.controlFor(id, field); ok || from["x-kind"] != nil || from["x-timeFields"] == true {
				return nil, errors.New(t.msg("poseContentBlocked"))
			}
			out[field] = v
		}
	}
	for key, value := range store.Obj(p["style"]) {
		prop := "style." + key
		if (slices.Contains(poseKeys, prop) && store.PropertyAvailable(prop, from) && value != nil && currentKeyValue(prop, from, nil) != nil) || reflect.DeepEqual(store.Obj(from["style"])[key], value) {
			continue
		}
		if driver, ok := t.controlFor(id, prop); ok {
			return nil, fmt.Errorf(t.msg("poseBlock"), objectName(from), prop, t.driverName(driver))
		}
		store.Ensure(out, "style")[key] = value
	}
	return out, nil
}

// Existing IDs exit with hide, not delete. Later steps, branches and
// references remain independently editable. Content changes are zero-length
// updates so a seek just before the switch still sees the original wording.
func (t *motionTimeline) nextPoseOps(dest string, changes []poseChange, duration int) ([]any, error) {
	p, n := t.pose, t.pose.next
	var commands []any
	var after any
	if n.split {
		scene := store.Find(t.h.doc.Read().Doc, "scenes", t.scene)
		ops := store.List(store.Find(scene, "steps", dest)["ops"])
		if len(ops) > 0 {
			after = store.Obj(ops[len(ops)-1])["op_id"]
		}
	}
	switchTime := n.ms + (duration*n.switchAt+50)/100
	add := func(op O, mode string) {
		op["op_id"] = store.Unique("pose")
		op["at"] = n.ms
		anim := O{"type": mode, "duration": duration}
		switch mode {
		case "cut", "morph":
			op["at"] = switchTime
			anim["duration"] = 0
			if mode == "cut" {
				anim["type"] = "fade"
			}
		case "slide":
			anim["direction"] = "left"
		}
		op["anim"] = anim
		commands = append(commands, O{"type": "insert_op", "scene_id": t.scene, "step_id": dest, "after_op_id": after, "op": op})
		after = op["op_id"]
	}
	for _, id := range n.added {
		item := store.With(n.pending[id], p.finish[id])
		if item["visible"] == false {
			continue
		}
		add(O{"action": "create", "element": item}, n.entrance)
	}
	for _, c := range changes {
		if c.prop != "visible" {
			continue
		}
		if c.to == false {
			add(O{"action": "hide", "targetId": c.id}, n.exit)
		} else {
			add(O{"action": "show", "targetId": c.id}, n.entrance)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(p.finish)) {
		if n.pending[id] != nil {
			continue
		}
		discrete, err := t.poseDiscrete(id)
		if err != nil {
			return nil, err
		}
		if len(discrete) > 0 {
			add(O{"action": "update", "targetId": id, "set": discrete}, "morph")
		}
	}
	return commands, nil
}

var poseEffects = [][2]string{{"fade", "poseFade"}, {"scale", "poseScale"}, {"slide", "poseSlide"}, {"cut", "poseNow"}}

func (t *motionTimeline) poseTransitionOptions() {
	p, n := t.h.prefs, t.pose.next
	var added, removed, discrete []string
	added = append(added, n.added...)
	for _, id := range slices.Sorted(maps.Keys(t.pose.finish)) {
		if n.pending[id] != nil {
			continue
		}
		patch := t.pose.finish[id]
		if v, ok := patch["visible"]; ok {
			if v == false && t.pose.start[id]["visible"] != false {
				removed = append(removed, id)
			}
			if v == true && t.pose.start[id]["visible"] == false {
				added = append(added, id)
			}
		}
		text, err := t.poseDiscrete(id)
		if err != nil {
			t.navHint(err.Error())
		} else if len(text) > 0 {
			discrete = append(discrete, id)
		}
	}
	effect := func(label string, name *string) {
		var opts []desktop.Choice
		for _, item := range poseEffects {
			opts = append(opts, desktop.Choice{ID: item[0], Label: t.msg(item[1])})
		}
		row := t.msg(label)
		ui.Row().Style(centeredRow, s.Gap(6), s.NoShrink(true)).Children(func() {
			ui.Text(row).Style(s.FontSize(12))
			p.Select(row, *name, opts, func(k string) { *name = k; t.touch() }).Style(fillRest)
		})
	}
	if len(added) > 0 {
		effect("poseEnter", &n.entrance)
	}
	if len(removed) > 0 {
		effect("poseExit", &n.exit)
	}
	if len(discrete) > 0 || len(added) > 0 && n.entrance == "cut" || len(removed) > 0 && n.exit == "cut" {
		var choices []desktop.Choice
		for _, v := range []string{"0", "25", "50", "75", "100"} {
			choices = append(choices, desktop.Choice{ID: v, Label: v + "%"})
		}
		label := t.msg("poseSwitch")
		ui.Row().Style(centeredRow, s.Gap(6), s.NoShrink(true)).Children(func() {
			ui.Text(label).Style(s.FontSize(12))
			p.Select(label, strconv.Itoa(n.switchAt), choices, func(k string) { n.switchAt, _ = strconv.Atoi(k); t.touch() }).Style(fillRest)
		})
	}
	for _, group := range []struct {
		label string
		ids   []string
	}{{"poseAdded", added}, {"poseTextChanged", discrete}, {"poseRestore", removed}} {
		for _, id := range group.ids {
			detail := t.msg(group.label)
			name := t.label(id)
			t.navRow(name+" · "+detail, name, detail, func() {
				if group.label == "poseRestore" {
					delete(t.pose.finish[id], "visible")
					if len(t.pose.finish[id]) == 0 {
						delete(t.pose.finish, id)
					}
					n.compare = false
					t.sampleAt(t.head, nil)
					t.touch()
				}
				t.choose([]string{id})
			})
		}
	}
}

func (t *motionTimeline) togglePoseVisibility(id string) {
	if !t.isNextPose() || t.pose.start[id] == nil || t.pose.start[id]["x-locked"] == true {
		return
	}
	p := t.pose
	v := t.stateAt().Elements[id]["visible"] == false
	_, err := t.input("patch", jsonText(O{"revision": p.rev, "patches": O{id: O{"visible": v}}}))
	if err != nil {
		t.report(err)
		return
	}
	if v {
		t.choose([]string{id})
	}
}
