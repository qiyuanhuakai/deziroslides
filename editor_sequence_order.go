package main

import (
	"errors"
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"slices"
	"strings"
)

// Compute the successor lists without touching the document. If an explicit
// "with/after previous" would become the first cue, require a deliberate
// choice before replacing it with a time. Absolute cues always stay put.
type orphanCue struct{ message string }

func (e *orphanCue) Error() string { return e.message }
func (t *motionTimeline) orderCommands(commands []any, pin bool) ([]any, error) {
	var fixed []any
	for _, legacy := range []bool{true, false} {
		lanes := []*seqLane{}
		for _, l := range t.lanes {
			if l.legacy == legacy {
				lanes = append(lanes, l)
			}
		}
		changed := map[string]bool{}
		field, prefix := "action_id", "m"
		if legacy {
			field, prefix = "op_id", "o"
		}
		firstChanged := len(lanes)
		masked := map[string]bool{}
		var moved []*seqLane
		for _, raw := range commands {
			cmd := store.Obj(raw)
			cmd["scene_id"] = t.scene
			if cmd["type"] != "edit_timeline" {
				continue
			}
			if !store.Has(cmd, "step_id") {
				cmd["step_id"] = t.step
			}
			if cmd["step_id"] != t.step || !store.Has(cmd, field) {
				continue
			}
			l := t.lookup[prefix+store.Str(cmd[field])]
			if l == nil {
				continue
			}
			idx := slices.Index(lanes, l)
			if idx < 0 {
				continue
			}
			switch cmd["operation"] {
			case "remove":
				if legacy {
					continue
				}
				lanes = slices.Delete(lanes, idx, idx+1)
			case "move":
				lanes = slices.Delete(lanes, idx, idx+1)
				if to := store.Str(cmd["to_step_id"]); to != "" && to != t.step {
					moved = append(moved, l)
				} else {
					pos := int(store.Num(cmd["index"], float64(len(lanes))))
					if pos < 0 || pos > len(lanes) {
						return nil, errors.New(t.msg("MOTION_TIME"))
					}
					lanes = slices.Insert(lanes, pos, l)
					idx = min(pos, idx)
				}
			case "patch":
				patch := store.Obj(cmd["patch"])
				if !store.Has(patch, "muted") {
					continue
				}
				masked[l.uid] = patch["muted"] == true
			default:
				continue
			}
			firstChanged = min(firstChanged, idx)
		}
		for _, l := range moved {
			changed[l.uid] = true
		}
		first := true
		for j, l := range lanes {
			muted, ok := masked[l.uid]
			if !ok {
				muted = l.disabled
			}
			if muted {
				continue
			}
			if j >= firstChanged {
				if first && strings.HasPrefix(store.Str(l.raw["at"]), "<") && !pin {
					return nil, &orphanCue{fmt.Sprintf(t.msg("seqNoLeader"), t.label(l.owner)+" · "+l.visualName(t))}
				}
				changed[l.uid] = true
			}
			first = false
		}
		if !pin {
			continue
		}
		for _, l := range t.lanes {
			if !changed[l.uid] || l.disabled {
				continue
			}
			if mode, _ := timeMode(l.timing()); mode == "at" {
				continue
			}
			if t.locked(l) {
				return nil, errors.New(t.msg("seqLocked"))
			}
			var un []string
			if !legacy {
				un = []string{"trigger", "delayMs"}
			}
			c := l.patch(O{"at": l.start}, un...)
			c["scene_id"] = t.scene
			c["step_id"] = t.step
			fixed = append(fixed, c)
		}
	}
	return append(fixed, commands...), nil
}

func (t *motionTimeline) editOrder(commands []any, focus string) {
	list, err := t.orderCommands(commands, false)
	if err == nil {
		t.report(t.apply(list, focus, t.cv.Revision))
		return
	}
	var orphan *orphanCue
	if !errors.As(err, &orphan) {
		t.report(err)
		return
	}
	d := t.newDialog("seqReanchor", 500)
	d.build = func() {
		d.hint(err.Error())
		ok := d.flag("seqFixStart", false)
		d.transaction(func() ([]any, O, error) {
			if !ok.Peek() {
				return nil, nil, err
			}
			list, e := t.orderCommands(commands, true)
			args := O{}
			if focus != "" {
				args["step"] = focus
			}
			return list, args, e
		})
	}
	d.show()
}
