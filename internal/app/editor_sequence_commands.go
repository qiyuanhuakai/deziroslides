package app

import (
	"cmp"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"slices"
	"strconv"
	"strings"
)

func (t *motionTimeline) catalog(replace bool) []desktop.Choice {
	prefix := "add="
	if replace {
		prefix = "replace="
	}
	var items []desktop.Choice
	for _, section := range []struct{ name, kinds string }{
		{"seqEnter", "fade float wipe reveal paragraphs levels rows columns grow line count"},
		{"seqEmphasis", "pulse indicate surround color glow underline magnify spotlight dim rowHighlight"},
		{"seqExit", "fadeOut collapse"},
		{"seqPath", "path shapePath follow trace write"},
		{"seqTransform", "keyframes transform match copyTransform split merge unfold reflow dataMorph"},
		{"seqSpace", "flip tilt3d flip3d elevate orbit rotate3d"},
		{"seqExtra", "particles compare max flow layout"},
		{"camera", "camera.focus camera.move camera.track camera.orbit camera.depth camera.front camera.restore"},
	} {
		item := desktop.Choice{ID: section.name, Label: t.msg(section.name)}
		for _, id := range strings.Fields(section.kinds) {
			if rec := store.Obj(seqCatalog[id]); rec != nil {
				name := cmp.Or(store.Str(rec[t.h.prefs.Language]), store.Str(rec["zh"]), id)
				item.Children = append(item.Children, desktop.Choice{ID: prefix + id, Label: name, Disabled: len(t.selection) == 0 && section.name != "camera" && id != "keyframes"})
			}
		}
		items = append(items, item)
	}
	if !replace {
		items = append(items, t.choices("seqData eventsEditor motionArrange motionTransition")...)
	}
	return items
}
func (t *motionTimeline) stopChoices() []desktop.Choice {
	items := t.choices("inheritPose seqNew seqDuplicate seqSplit seqJoin seqUnjoin moveBefore moveAfter rename delStep")
	for i, opt := range items {
		disabled := t.idx == 0 && i != 0
		switch opt.ID {
		case "moveBefore":
			disabled = t.idx <= 1
		case "moveAfter", "seqJoin":
			disabled = disabled || t.idx == len(t.cv.Plan.Steps)
		case "seqUnjoin":
			disabled = disabled || t.cv.Plan.At(t.idx).Join == nil
		}
		items[i].Disabled = disabled
	}
	return items
}
func (t *motionTimeline) laneChoices(l *seqLane) []desktop.Choice {
	list := "seqTiming seqEarlier seqLater seqMoveStep seqAlignStart seqAlignEnd seqStagger seqScale seqDuration"
	if l.legacy && len(store.OperationValues(l.raw)) > 0 {
		list = "seqValues " + list
	}
	if !l.legacy {
		list += " copy seqPaste seqRetarget seqReverse seqDisable"
	}
	list += " seqRemove"
	items := t.choices(list)
	for i := range items {
		if items[i].ID == "seqEarlier" {
			items[i].Disabled = l.order == 0
		}
		if items[i].ID == "seqLater" {
			items[i].Disabled = !slices.ContainsFunc(t.lanes, func(o *seqLane) bool { return o.legacy == l.legacy && o.order > l.order })
		}
		if items[i].ID == "seqDisable" {
			items[i].Selected = l.disabled
		}
	}
	if l.raw["locked"] == true {
		items = append(items, t.choices("seqUnlock")...)
	}
	return items
}
func (t *motionTimeline) specific(l *seqLane) []desktop.Choice {
	base := "seqRecord seqEnd seqPrevious seqOnion"
	switch {
	case l.kind == "path":
		base = "seqRelative seqSmooth seqStraight seqDraw seqReuse seqDeletePoint seqResetPath seqReverse " + base
	case l.kind == "keyframes":
		base = "seqKey seqKeyValue seqPrevKey seqNextKey seqCopyKeys seqPasteKeys seqSpreadKeys seqOffsetKeys seqDeleteKey seqAuto seqOnion"
	case strings.HasPrefix(l.kind, "camera."):
		base = "seqView seqViewReset seqCameraTarget seqCameraSave seqViewRoute " + base
	case slices.Contains([]string{"merge", "match", "split", "copyTransform", "transform"}, l.kind):
		base = "seqPair seqPairs motionTransition " + base
	}
	if t.dataTarget(l) != nil {
		base = "seqData " + base
	}
	return t.choices(base + " motionAdvanced")
}
func (t *motionTimeline) addEffects(kind string, repl bool) {
	actions, err := t.effectActions(kind, repl)
	if err != nil {
		t.report(err)
		return
	}
	t.insert(actions, repl)
}
func (t *motionTimeline) effectActions(kind string, repl bool) ([]O, error) {
	d := t.newDialog("motionEditor", 400)
	raw := d.local()
	meta := d.deck()["meta"]
	doc := O{"scene": raw, "meta": meta, "datasets": d.deck()["datasets"]}
	objects := d.objectChoices()
	targets := t.selection
	if repl {
		l := t.current()
		if l == nil || l.legacy || t.locked(l) {
			return nil, errors.New("seqLocked")
		}
		targets = l.targets
	}
	if kind == "shapePath" && (len(targets) != 1 || t.generatedPath(targets[0])) {
		return nil, errors.New("fx.unavailable")
	}
	for _, id := range targets {
		if obj := lookup(objects, id); obj != nil {
			valid, err := stage.AuthorMotion("suitable", O{"objects": []any{obj}})
			if err != nil {
				return nil, err
			}
			if !slices.Contains(vals(store.List(valid["ids"])), kind) {
				return nil, errors.New("fx.unavailable")
			}
		}
	}
	for i, raw := range objects {
		o := store.Obj(raw)
		if (kind == "paragraphs" || kind == "levels") && slices.Contains(targets, recID(o)) {
			ids, levels := stage.ParagraphIDs(cmp.Or(store.Str(o["content"]), store.Str(o["text"]), store.Str(o["source"])), store.Str(o["type"]))
			objects[i] = store.With(o, O{"nativeParagraphs": ids, "nativeLevels": levels})
		}
	}
	result, err := stage.AuthorMotion("new", O{"kind": kind, "ids": append([]string{}, targets...), "objects": objects, "lang": d.Language, "auto": true, "list": []any{}, "doc": doc, "namespace": store.Unique("seq")})
	if err != nil {
		return nil, err
	}
	rows := store.List(result["rows"])
	var actions []O
	for _, row := range rows {
		a := store.Obj(store.Obj(row)["action"])
		if a == nil {
			continue
		}
		if kind == "path" {
			pts := store.List(a["path"])
			x, y := store.Num(recAt(pts, 0)["x"], 0), store.Num(recAt(pts, 0)["y"], 0)
			for _, v := range pts {
				pt := store.Obj(v)
				pt["x"] = store.Num(pt["x"], 0) - x
				pt["y"] = store.Num(pt["y"], 0) - y
			}
			a["relativePath"] = true
		}
		actions = append(actions, a)
	}
	if len(actions) == 0 {
		return nil, errors.New("fx.empty")
	}
	return actions, nil
}
func (t *motionTimeline) insert(actions []O, replace bool) {
	if len(actions) == 0 {
		t.warn("fx.empty")
		return
	}
	cmds, step, id := t.effectCommands(actions, replace)
	if err := t.apply(cmds, step, t.cv.Revision); err != nil {
		t.report(err)
		return
	}
	if t.lookup == nil {
		t.readLanes()
	}
	t.selectLane(t.lookup["m"+id], false, true)
}
func (t *motionTimeline) effectCommands(actions []O, replace bool) ([]any, string, string) {
	var cmds []any
	step := t.step
	if t.source == 0 {
		step = store.Unique("step")
		cmds = append(cmds, O{"type": "insert_step", "after_step_id": nil, "step": O{"id": step, "title": t.msg("step") + " 1", "ops": []any{}}})
	}
	for i, a := range actions {
		a = store.Copy(a)
		if l := t.current(); i == 0 && replace && l != nil {
			a["id"] = l.id
			for _, k := range []string{"at", "trigger", "delayMs", "durationMs", "speed", "durationLock", "targets", "staggerMs", "ease", "reverse", "muted", "solo"} {
				if v, ok := l.raw[k]; ok {
					a[k] = v
				} else if k != "durationMs" {
					delete(a, k)
				}
			}
			c := l.cmd("replace")
			c["action"] = a
			cmds = append(cmds, c)
		} else {
			a["id"] = store.Unique("fx")
			a["trigger"] = "after"
			delete(a, "at")
			delete(a, "locked")
			if i == 0 && t.mode == "seqAction" && t.head > 0 {
				a["at"] = t.offset + t.head
			}
			cmds = append(cmds, O{"type": "edit_timeline", "operation": "insert", "action": a, "step_id": step})
		}
	}
	id := recID(store.Obj(store.Obj(cmds[len(cmds)-1])["action"]))
	for _, raw := range cmds {
		c := store.Obj(raw)
		c["scene_id"] = t.scene
		if c["type"] == "edit_timeline" {
			c["step_id"] = step
		}
	}
	return cmds, step, id
}
func (t *motionTimeline) run(op string) {
	if t.pose != nil && op != "seqEnd" {
		t.warn("seqPoseFinish")
		return
	}
	if t.playIndex != 0 && op != "seqLoop" {
		t.stopPlayback()
	}
	t.notice.Set("")
	task, v, _ := strings.Cut(op, "=")
	l := t.current()
	switch task {
	case "add", "replace":
		t.addEffects(v, task == "replace")
	case "goto":
		i, _ := strconv.Atoi(v)
		t.seek(i)
	case "speed":
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			t.speed = f
		}
		t.touch()
	case "seqStep", "seqSelected", "seqAcross", "seqRegion":
		t.playRange = op
		t.touch()
	case "seqIn":
		t.loopA = t.head
		t.playRange = "seqRegion"
		t.touch()
	case "seqOut":
		t.loopB = t.head
		t.playRange = "seqRegion"
		t.touch()
	case "seqLoop":
		t.loop = !t.loop
		t.touch()
	case "seqPrevFrame", "seqNextFrame":
		dir := 1
		if op == "seqPrevFrame" {
			dir = -1
		}
		t.moveHead(frameTime(t.head, dir, store.Num(store.Obj(t.cv.Plan.Doc["meta"])["fps"], 60)))
	case "seqFilter":
		t.filter = !t.filter
		t.top = 0
		t.rowsForSelection()
		t.touch()
	case "seqNew", "seqDuplicate", "seqSplit", "seqJoin", "seqUnjoin", "moveBefore", "moveAfter", "rename", "delStep", "seqClick":
		t.stepCommand(op)
	case "motionArrange", "motionTransition", "eventsEditor", "timeEditor", "motionAdvanced":
		req := O{"kind": op}
		if l != nil {
			req["target"] = l.id
		}
		t.report(t.openAuthor(req))
	case "motionBrush":
		t.leave()
		t.report(t.startBrush("motionBrush", false))
	case "seqAlignStart", "seqAlignEnd":
		_, cmds, _, err := t.retime(op, 0, false)
		if err != nil {
			t.report(err)
			return
		}
		t.commit(cmds)
	case "seqValues":
		t.editValues(l)
	case "seqStagger", "seqScale", "seqDuration", "seqTiming", "seqRetarget", "seqMoveStep":
		if l != nil {
			t.timingDialog(op, l)
		}
	case "withPrev", "afterPrev", "atEnd", "seqAbsolute":
		if l == nil || t.locked(l) {
			t.warn("seqLocked")
			return
		}
		data := O{}
		var unset []string
		if op == "seqAbsolute" {
			data["at"] = l.start
		} else {
			applyTiming(op, 0, data)
		}
		if !l.legacy {
			unset = []string{"trigger", "delayMs"}
		}
		if op == "atEnd" {
			unset = append(unset, "at")
		}
		t.commit([]any{l.patch(data, unset...)})
	case "seqEarlier", "seqLater":
		if l == nil || t.locked(l) {
			return
		}
		c := l.cmd("move")
		n := l.order - 1
		if op == "seqLater" {
			n = l.order + 1
		}
		c["index"] = n
		t.editOrder([]any{c}, "")
	case "copy":
		t.copied = nil
		for _, uid := range t.selected {
			if item := t.lookup[uid]; item != nil && !item.legacy {
				t.copied = append(t.copied, store.Copy(item.raw))
			}
		}
		t.notice.Set(fmt.Sprintf(t.msg("seqCopied"), len(t.copied)))
	case "seqPaste":
		var list []O
		for _, original := range t.copied {
			a := store.Copy(original)
			if len(t.selection) > 0 && len(store.List(a["targets"])) > 0 {
				a["targets"] = t.selection
			}
			list = append(list, a)
		}
		t.insert(list, false)
	case "seqDisable", "seqUnlock", "seqRemove", "seqReverse":
		var cmds []any
		skipped := 0
		for _, uid := range t.selected {
			item := t.lookup[uid]
			if item == nil || op != "seqUnlock" && t.locked(item) {
				skipped++
				continue
			}
			switch op {
			case "seqDisable":
				if !item.legacy {
					cmds = append(cmds, item.patch(O{"muted": item.raw["muted"] != true}))
				}
			case "seqUnlock":
				if !item.legacy {
					cmds = append(cmds, item.cmd("unlock"))
				}
			case "seqRemove":
				cmds = append(cmds, item.cmd("remove"))
			case "seqReverse":
				if cmd := t.reverse(item); cmd != nil {
					cmds = append(cmds, cmd)
				} else {
					skipped++
				}
			}
		}
		if op == "seqRemove" || op == "seqDisable" {
			t.editOrder(cmds, "")
			return
		}
		if t.commit(cmds) && skipped > 0 {
			t.notice.Set(fmt.Sprintf(t.msg("seqSkipped"), skipped))
		}
	case "inheritPose":
		t.requestNextPose()
	case "seqAuto", "autoKeyframe":
		t.auto = !t.auto
		t.recordFrom = t.head + t.offset
		t.touch()
	case "seqOnion":
		t.onion = !t.onion
		t.touch()
		t.repaint()
	case "seqKey", "seqKeyValue", "seqCopyKeys", "seqPasteKeys", "seqSpreadKeys", "seqOffsetKeys", "seqPrevKey", "seqNextKey", "seqDeleteKey":
		t.keyCommand(op, l)
	default:
		t.sceneCommand(op, l)
	}
}
func (t *motionTimeline) timingDialog(op string, l *seqLane) {
	if t.locked(l) {
		t.warn("seqLocked")
		return
	}
	d := t.newDialog(op, 465)
	if op == "seqMoveStep" {
		d.previewStop = ui.NewSignal(t.step)
	}
	d.build = func() {
		d.hint(fmt.Sprintf("%s   ·   %s   ·   %d – %d ms", t.label(l.owner), l.visualName(t), l.start, l.end))
		switch op {
		case "seqTiming":
			getTime := d.timingFields(l.timing(), l.order == 0)
			delay := d.num("seqDelay", store.Num(l.raw["delayMs"], 0))
			duration := d.num("duration", float64(l.end-l.start))
			d.single(func() (O, error) {
				p := O{}
				if err := getTime(p); err != nil {
					return nil, err
				}
				n, err := d.integer(duration, 0, 600000)
				if err != nil {
					return nil, err
				}
				if n != l.end-l.start {
					if l.raw["durationLock"] == true {
						return nil, errors.New(t.msg("seqLocked"))
					}
					if l.legacy && store.Obj(l.raw["anim"]) == nil {
						return nil, errors.New(t.msg("seqNoAnim"))
					}
					l.duration(n, p)
				}
				var un []string
				if !store.Has(p, "at") {
					un = append(un, "at")
				}
				if !l.legacy {
					offset, err := d.integer(delay, 0, 600000)
					if err != nil {
						return nil, err
					}
					un = append(un, "trigger")
					p["delayMs"] = offset
				}
				c := l.patch(p, un...)
				c["scene_id"] = t.scene
				c["step_id"] = t.step
				return c, nil
			})
		case "seqRetarget":
			chosen := d.listSelect("seqRetarget", l.owner, d.objectChoices(), "")
			d.single(func() (O, error) {
				c := l.patch(O{"targets": []string{chosen.Peek()}})
				c["scene_id"] = t.scene
				c["step_id"] = t.step
				return c, nil
			})
		case "seqMoveStep":
			items := []desktop.Choice{}
			for i := 1; i <= len(t.cv.Plan.Steps); i++ {
				if i != t.source {
					if w := t.cv.Plan.At(i).Window; w != nil && w.Ahead > 0 {
						continue
					}
					items = append(items, desktop.Choice{ID: t.cv.Plan.ID(i), Label: fmt.Sprintf("%02d   %s", i, store.Str(recAt(store.List(t.cv.Plan.Doc["steps"]), i-1)["title"]))})
				}
			}
			if len(items) == 0 {
				d.hint(t.msg("seqNoStep"))
				return
			}
			to := d.pick("seqMoveStep", items[0].ID, items)
			d.hint(t.msg("seqMoveHint"))
			// Keep the original order of actions even if the selection was
			// assembled backwards with Ctrl/Shift clicks.
			names, followers := []string{}, []string{}
			for _, legacy := range []bool{true, false} {
				changed := false
				for _, item := range t.lanes {
					if item.legacy != legacy {
						continue
					}
					text := fmt.Sprintf("%s · %s · %d ms", t.label(item.owner), item.visualName(t), item.start)
					if slices.Contains(t.selected, item.uid) && !t.locked(item) {
						names = append(names, text)
						changed = true
					} else if kind, _ := timeMode(item.timing()); changed && kind != "at" {
						followers = append(followers, text)
					}
				}
			}
			d.hint(t.msg("seqWillMove") + "   " + strings.Join(names, " / "))
			if len(followers) > 0 {
				d.hint(t.msg("seqFollowers") + "   " + strings.Join(followers, " / "))
			}
			pin := d.flag("seqFixStart", false)
			ui.Row().Style(centeredRow).Children(func() {
				d.Button(d.T("seqOrigin"), false, false, func() { d.previewStop.Set(t.step) })
				d.Button(d.T("seqDest"), false, false, func() { d.previewStop.Set(to.Peek()) })
			})
			d.transaction(func() ([]any, O, error) {
				var cmds []any
				for _, item := range t.lanes {
					if slices.Contains(t.selected, item.uid) && !t.locked(item) {
						c := item.cmd("move")
						c["to_step_id"] = to.Peek()
						cmds = append(cmds, c)
					}
				}
				list, err := t.orderCommands(cmds, pin.Peek())
				if err != nil {
					return nil, nil, err
				}
				d.previewStop.Set(to.Peek())
				return list, O{"step": to.Peek(), "previewStep": to.Peek()}, nil
			})
		default:
			mode, initial := map[string]string{"seqScale": "scale", "seqDuration": "duration", "seqStagger": op}[op], 100.
			if mode == "duration" {
				initial = float64(l.end - l.start)
			}
			value := d.num(op, initial)
			abs := d.flag("seqAbsolute", false)
			d.transaction(func() ([]any, O, error) {
				n, err := d.integer(value, 0, 600000)
				if err != nil {
					return nil, nil, err
				}
				_, cmds, _, err := t.retime(mode, n, abs.Peek())
				for _, c := range cmds {
					store.Obj(c)["scene_id"] = t.scene
					store.Obj(c)["step_id"] = t.step
				}
				return cmds, nil, err
			})
		}
	}
	d.show()
}

func (t *motionTimeline) stepCommand(task string) {
	item := t.cv.Plan.ID(t.idx)
	if item == "" && task != "seqNew" {
		t.warn("needStep")
		return
	}
	row := recAt(store.List(t.cv.Plan.Doc["steps"]), t.idx-1)
	execute := func(c O, focus string) { t.report(t.apply([]any{c}, focus, t.cv.Revision)) }
	action := func(name string) O {
		return O{"type": "edit_timeline", "operation": name, "step_id": item, "scene_id": t.scene}
	}
	name := store.Unique("step")
	switch task {
	case "seqNew":
		c := O{"type": "insert_step", "step": O{"id": name, "ops": []any{}, "title": t.msg("step") + " " + strconv.Itoa(t.idx+1)}, "after_step_id": nil}
		if item != "" {
			c["after_step_id"] = item
		}
		execute(c, name)
	case "seqDuplicate":
		c := action("duplicate")
		c["new_step_id"] = name
		execute(c, name)
	case "seqSplit":
		if t.head <= 0 || t.head >= t.duration {
			t.warn("seqSplitHint")
			return
		}
		c := action("split")
		c["new_step_id"] = name
		c["at_ms"] = t.offset + t.head
		c["title"] = t.msg("seqSplit")
		execute(c, name)
	case "seqUnjoin":
		execute(action("unjoin"), item)
	case "moveBefore", "moveAfter":
		dest := t.idx + 1
		if task == "moveBefore" {
			dest -= 2
		}
		if dest <= 0 || dest > len(t.cv.Plan.Steps) {
			return
		}
		t.report(t.h.act("reorder", fmt.Sprintf("%d,%d", t.idx, dest)))
	case "rename":
		d := t.newDialog(task, 435)
		d.build = func() {
			title := d.field("stepTitle", store.Str(row["title"]))
			d.single(func() (O, error) {
				return O{"type": "update_step_meta", "scene_id": t.scene, "step_id": item, "patch": O{"title": title.Peek()}}, nil
			})
		}
		d.show()
	case "seqClick":
		l := t.current()
		if l == nil || t.locked(l) {
			t.warn("seqLocked")
			return
		}
		c := l.cmd("move")
		c["to_step_id"] = name
		patch := l.patch(O{"at": 0})
		patch["step_id"] = name
		if !l.legacy {
			patch["patch"] = O{"at": 0, "trigger": "click", "delayMs": 0}
		}
		add := O{"type": "insert_step", "step": O{"id": name, "ops": []any{}, "title": l.visualName(t)}, "after_step_id": t.step}
		t.editOrder([]any{add, c, patch}, name)
	case "seqJoin", "delStep":
		d := t.newDialog(task, 510)
		d.build = func() {
			d.hint(fmt.Sprintf("%02d   %s", t.idx, store.Str(row["title"])))
			items := t.stepMenu()
			var target []desktop.Choice
			for i, m := range items {
				if i > 0 && i != t.idx && (task == "delStep" || i == t.idx+1) {
					target = append(target, desktop.Choice{ID: t.cv.Plan.ID(i), Label: m.Label})
				}
			}
			var rebind, hold *inputValue
			if task == "seqJoin" {
				d.hint(t.msg("seqJoinHint"))
				hold = d.num("seqHold", store.Num(row["x-advanceMs"], 0))
			} else {
				d.hint(t.msg("seqDeleteHint"))
			}
			if note := store.Str(row["note"]); note != "" {
				d.hint(note)
			}
			if len(target) > 0 {
				target = append([]desktop.Choice{{ID: "_", Label: t.msg("seqNoRebind")}}, target...)
				rebind = d.pick("seqRebind", "_", target)
			}
			confirm := d.flag("seqConfirm", false)
			d.transaction(func() ([]any, O, error) {
				if !confirm.Peek() {
					return nil, nil, errors.New(t.msg("seqConfirm"))
				}
				c := action("delete_stop")
				focus := t.cv.Plan.ID(t.idx - 1)
				c["confirm"] = true
				if task == "seqJoin" {
					n, err := d.integer(hold, 0, 600000)
					if err != nil {
						return nil, nil, err
					}
					c["hold_ms"] = n
					c["operation"] = "join"
					focus = t.cv.Plan.ID(t.idx + 1)
				}
				if rebind != nil && rebind.Peek() != "_" {
					c["rebind"] = rebind.Peek()
					focus = rebind.Peek()
				}
				return []any{c}, O{"step": focus, "previewStep": focus}, nil
			})
		}
		d.show()
	}
}
func (t *motionTimeline) reverse(l *seqLane) O {
	if l.legacy {
		return nil
	}
	a := l.raw
	p := O{}
	switch l.kind {
	case "keyframes":
		keys := store.List(a["keys"])
		list := make([]any, len(keys))
		for i, v := range keys {
			j := len(keys) - 1 - i
			k := store.Copy(store.Obj(v))
			k["t"] = 1 - store.Num(k["t"], 0)
			delete(k, "ease")
			delete(k, "bezier")
			for _, k1 := range []string{"stiffness", "damping", "inertia"} {
				delete(k, k1)
			}
			if i > 0 {
				prev := recAt(keys, i-1)
				ease := store.Str(prev["ease"])
				switch ease {
				case "spring", "inertia":
					for _, name := range []string{"stiffness", "damping", "inertia"} {
						if v, ok := prev[name]; ok {
							k[name] = v
						}
					}
				case "in":
					ease = "out"
				case "out":
					ease = "in"
				case "bezier":
					if c := store.List(prev["bezier"]); len(c) == 4 {
						k["bezier"] = []any{1 - store.Num(c[2], 1), 1 - store.Num(c[3], 1), 1 - store.Num(c[0], 0), 1 - store.Num(c[1], 0)}
					}
				}
				if ease != "" {
					k["ease"] = ease
				}
			}
			list[j] = k
		}
		return l.patch(O{"keys": list}, "preset")
	case "path", "camera.move", "camera.track":
		for _, key := range []string{"path", "lookPath"} {
			points := store.List(a[key])
			if len(points) < 2 {
				continue
			}
			rev := make([]any, len(points))
			for i, v := range points {
				pt := store.Copy(store.Obj(v))
				if store.Has(pt, "t") {
					pt["t"] = 1 - store.Num(pt["t"], 0)
				}
				rev[len(points)-1-i] = pt
			}
			p[key] = rev
		}
		if len(p) == 0 {
			return nil
		}
	case "fade":
		p["kind"] = "fadeOut"
	case "fadeOut":
		p["kind"] = "fade"
	case "shapePath", "trace", "write", "line":
		p["reverse"] = a["reverse"] != true
	case "transform", "match":
		dest := vals(store.List(a["to"]))
		if id := store.Str(a["to"]); id != "" {
			dest = []string{id}
		}
		if len(dest) == 0 {
			return nil
		}
		p["targets"] = dest
		p["to"] = l.targets
		if pairs := store.List(a["pairs"]); len(pairs) > 0 {
			q := []any{}
			for _, v := range pairs {
				pair := store.Obj(v)
				q = append(q, store.With(pair, O{"from": pair["to"], "to": pair["from"]}))
			}
			p["pairs"] = q
		}
	default:
		return nil
	}
	return l.patch(p)
}
