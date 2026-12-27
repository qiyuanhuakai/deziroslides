package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (m *motionStudio) actionsPanel() {
	d := m.editDialog
	if len(m.list) == 0 {
		d.hint(d.T("motionEmpty"))
		return
	}
	names := []timeTrack{}
	position := 0
	resolved := map[string]store.MotionTrack{}
	plan, _ := d.h.doc.Read().InspectScene(d.scene)
	if d.player.Peek() != nil {
		plan = d.player.Peek().plan
	}
	if plan != nil {
		for _, step := range plan.Steps {
			for _, track := range step.Motion {
				track.Start += position
				track.End += position
				resolved[recID(track.Spec)] = track
			}
			position += step.Duration
		}
	}
	from, to := 0, 0
	for i := range m.list {
		a := actionAt(m.list, i)
		title := m.effectName(store.Str(a["kind"]))
		if a["kind"] == "keyframes" {
			title = m.propertyLabel(store.Str(a["property"]))
		}
		if targets := vals(store.List(a["targets"])); len(targets) > 0 {
			// Extract plain text before the track label is clipped. Rich
			// text may start with a long span of formatting markup.
			name := cmp.Or(objectName(lookup(m.objects, targets[0])), targets[0])
			title += " · " + name
			if name != targets[0] {
				title += " · " + targets[0]
			}
		}
		if a["muted"] == true {
			title = "○ " + title
		}
		if tr, ok := resolved[recID(a)]; ok {
			from, to = tr.Start, tr.End
		} else {
			if a["trigger"] != "with" {
				from = to
			}
			from += int(store.Num(a["delayMs"], 0))
			to = from + int(store.Num(a["durationMs"], 280))
		}
		names = append(names, timeTrack{title, from, to})
	}
	selectItem := func(i int) { m.switchTo("motionList", true, func() { m.index = i }) }
	move := func(i, j int) {
		if i == j || j < 0 || i < 0 || i >= len(m.list) || j >= len(m.list) {
			return
		}
		if actionAt(m.list, i)["locked"] == true {
			m.err.Set(d.T("motionLock"))
			return
		}
		m.switchTo("motionList", true, func() {
			value := m.list[i]
			m.list = slices.Delete(m.list, i, i+1)
			m.list = slices.Insert(m.list, j, value)
			m.index = j
		})
	}
	selected := m.index
	current := recAt(m.list, selected)
	a := store.Obj(current["action"])
	if a["kind"] == "keyframes" {
		property := m.propertyLabel(store.Str(a["property"]))
		label := ui.NewSignal(property)
		m.trackLabel = label
		ui.Dynamic(func() {
			view := slices.Clone(names)
			view[selected].label = strings.Replace(view[selected].label, property, label.Get(), 1)
			d.trackList(view, selected, selectItem, move)
		})
	} else {
		d.trackList(names, selected, selectItem, move)
	}
	locked := a["locked"] == true
	ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
		d.Button("↑", false, locked || selected == 0, func() { move(selected, selected-1) })
		d.Button("↓", false, locked || selected == len(m.list)-1, func() { move(selected, selected+1) })
		d.Button(d.T("motionCopy"), false, false, func() {
			m.switchTo("motionList", true, func() {
				row := store.Copy(recAt(m.list, selected))
				copy := store.Obj(row["action"])
				row["step"] = store.Unique("anim")
				delete(row, "fixed")
				copy["id"] = store.Unique("fx")
				copy["trigger"] = "click"
				delete(copy, "at")
				delete(copy, "locked")
				m.index = selected + 1
				m.list = slices.Insert(m.list, m.index, any(row))
			})
		})
		d.Button(d.T("motionRemove"), false, locked, func() {
			m.switchTo("motionList", false, func() { m.list = slices.Delete(m.list, selected, selected+1) })
		})
		d.Button(d.T("motionPreview"), false, false, d.showDraft)
	})
	initialPane := "fx.time"
	if a["kind"] == "keyframes" || m.advanced && pathAction(a) {
		initialPane = "motionDetails"
	}
	tab := ui.NewSignal(initialPane)
	panes := []string{"fx.time", "fx.targets", "motionDetails", "fx.detail"}
	d.tabs(tab, panes)
	inputs := effectInputs{}
	lock := d.flag("motionLock", locked)
	var step *inputValue
	var targets func() []string
	tabPane(tab, "fx.time", func() {
		initial := ""
		if current["fixed"] == true {
			initial = store.Str(current["step"])
		}
		stops := []any{}
		for _, raw := range store.List(d.local()["steps"]) {
			q := store.Obj(raw)
			if q["autoMotion"] != true || len(store.List(q["ops"])) > 0 || recID(q) == initial {
				stops = append(stops, q)
			}
		}
		step = d.listSelect("fx.step", initial, stops, "fx.newStep")
		if a["kind"] == "keyframes" {
			d.Button(d.T("kf.fit"), false, locked, func() { m.alignKeys(plan) })
			d.hint(d.T("kf.alignHelp"))
			inputs.fields(d, "action", a, "trigger durationMs delayMs staggerMs ease style speed muted solo")
		} else {
			inputs.fields(d, "action", a, "trigger durationMs delayMs staggerMs ease direction style speed muted solo reverse hold")
		}
		d.hint(d.T("fx.keepTiming"))
	})
	tabPane(tab, "fx.targets", func() {
		selectedIDs := vals(store.List(a["targets"]))
		targets = m.targetsPicker(selectedIDs)
		d.Button(d.T("motionBrush"), false, false, func() {
			if slices.Equal(targets(), selectedIDs) || len(targets()) == 0 {
				d.err.Set(d.T("fx.copyTargets"))
				return
			}
			copy := store.Copy(current)
			brush := store.Obj(copy["action"])
			brush["id"] = store.Unique("fx")
			brush["trigger"] = "click"
			brush["targets"] = targets()
			delete(brush, "at")
			delete(brush, "locked")
			copy["step"] = store.Unique("anim")
			delete(copy, "fixed")
			m.switchTo("motionList", false, func() { m.list = slices.Insert(m.list, selected+1, any(copy)); m.index = selected + 1 })
		})
		d.hint(d.T("fx.copyTargets"))
	})
	tabPane(tab, "motionDetails", func() { m.detailFields(a, &inputs) })
	tabPane(tab, "fx.detail", func() {
		d.hint(d.T("fx.advancedHint"))
		inputs.input(d.timingFields(a["at"], m.index == 0))
		inputs.fields(d, "action", a, "bezier stiffness damping inertia lagMs anticipation settle durationLock")
		if slices.Contains([]string{"glow", "particles", "pulse", "indicate", "surround"}, store.Str(a["kind"])) {
			inputs.field(d, "action", "additive", a["additive"])
		}
	})
	m.sync = func() error {
		if locked && lock.Peek() {
			return nil
		}
		next := store.Copy(a)
		if err := inputs.apply(next); err != nil {
			return err
		}
		ids := targets()
		initialIDs := vals(store.List(a["targets"]))
		// Keep the order of existing targets. It controls staggering and morphs.
		kept := slices.DeleteFunc(slices.Clone(initialIDs), func(id string) bool { return !slices.Contains(ids, id) })
		for _, id := range ids {
			if !slices.Contains(kept, id) {
				kept = append(kept, id)
			}
		}
		next["targets"] = append([]any{}, normalizeData[[]any](kept)...)
		if lock.Peek() || locked {
			next["locked"] = lock.Peek()
		}
		row := store.With(current, O{"action": next})
		if step.Peek() != "" {
			row["step"] = step.Peek()
			row["fixed"] = true
			row["name"] = componentName(store.Find(m.local(), "steps", step.Peek()))
		} else if current["fixed"] == true {
			row["fixed"] = false
			row["step"] = "anim_" + recID(a)
			row["name"] = m.effectName(store.Str(a["kind"]))
		}
		m.list[selected] = row
		return nil
	}
}

func (m *motionStudio) detailFields(a O, inputs *effectInputs) {
	d := m.editDialog
	kind := store.Str(a["kind"])
	if kind == "keyframes" {
		m.propertyPanel(a, inputs)
		return
	}
	d.hint(d.effectName(kind))
	key := func(keys string) bool { return slices.Contains(strings.Fields(keys), kind) }
	fields := func(keys string) { inputs.fields(d, "action", a, keys) }
	if key("pulse indicate glow surround color underline dim spotlight fade fadeOut blur shadow rowHighlight float reveal mask write trace flow particles wipe collapse max grow line") {
		fields("intensity amount color endColor effect strength")
	}
	if key("particles flow") {
		fields("seed count rate trail dash")
	}
	if key("particles glow blur shadow reveal spotlight mask wipe magnify") {
		fields("angle feather invert")
	}
	if key("levels paragraphs dim rows columns rowHighlight grow line count max dataMorph") {
		fields("index level partKeys itemIds")
		if key("paragraphs levels dim") {
			d.hint(d.T("fx.paragraphHelp"))
			parts := []any{}
			if ids := vals(store.List(a["targets"])); len(ids) > 0 {
				q := lookup(m.objects, ids[0])
				k := "nativeParagraphs"
				if kind == "levels" {
					k = "nativeLevels"
				}
				for i, id := range normalizeData[[]string](q[k]) {
					parts = append(parts, O{"id": id, "title": fmt.Sprintf("%d   ·   %s", i+1, id)})
				}
			}
			sig := d.listSelect("fx.partKey", store.Str(a["partKey"]), parts, "fx.auto")
			inputs.input(func(v O) error { optString(v, "partKey", sig.Peek()); return nil })
		} else if kind != "count" {
			fields("rowId columnId")
		}
	}
	if kind == "count" {
		fields("fromValue value precision unit label")
	}
	if kind == "dataMorph" {
		fields("fromForm form")
	}
	if key("mask compare magnify spotlight transform match split merge copyTransform") {
		inputs.point(d, a, "rect", "x y w h")
	}
	if key("compare transform match split merge copyTransform follow") {
		key := "to"
		if kind == "follow" {
			key = "followId"
		}
		if kind == "split" || len(store.List(a[key])) > 1 {
			d.header("fx." + key)
			read := m.targetsPicker(vals(store.List(a[key])))
			inputs.input(func(v O) error { v[key] = read(); return nil })
		} else {
			initial := cmp.Or(store.Str(a[key]), store.Str(firstItem(store.List(a[key]))))
			to := d.listSelect("fx."+key, initial, m.objects, "none")
			inputs.input(func(v O) error { optString(v, key, to.Peek()); return nil })
		}
		fields("pivot match")
		inputs.point(d, a, "origin", "x y z u v")
		if kind != "compare" && kind != "follow" {
			inputs.path(d, a, "controlPoints")
			inputs.path(d, a, "pairs")
			d.hint(d.T("fx.pairHelp"))
		}
	}
	if key("unfold reflow") {
		fields("axis spacing")
	}
	if kind == "layout" {
		fields("fromLayout layout viewIds fromViewIds")
		inputs.point(d, a, "region", "x y w h")
		inputs.point(d, a, "fromRegion", "x y w h")
	}
	camera := strings.HasPrefix(kind, "camera.")
	if camera {
		view := d.listSelect("fx.viewId", store.Str(a["viewId"]), m.poses, "none")
		inputs.input(func(v O) error { optString(v, "viewId", view.Peek()); return nil })
		fields("padding spacing tilt angle")
		inputs.point(d, a, "camera", "x y zoom tiltX tiltY roll perspective")
		inputs.point(d, a, "rect", "x y w h")
	}
	if kind == "path" {
		d.Button(d.T("kf.expand"), false, a["locked"] == true, func() { m.convertKeys(false) })
		d.hint(d.T("kf.expandHint"))
	}
	if camera || kind == "path" {
		fields("curve")
		inputs.path(d, a, "path")
		if camera {
			inputs.path(d, a, "lookPath")
		}
	}
	if kind == "write" {
		d.hint(d.T("fx.writeHelp"))
	}
}
func firstItem(items []any) any {
	if len(items) > 0 {
		return items[0]
	}
	return nil
}
func (m *motionStudio) appearancePanel() {
	d := m.editDialog
	ids := m.targetsPicker(m.targets)
	if len(m.objects) == 0 {
		return
	}
	var original O
	if len(m.targets) > 0 {
		id := m.targets[0]
		original = store.Obj(lookup(m.objects, id)["appearance"])
		if v, ok := m.edits[id]; ok {
			original = v
		}
	}
	d.hint(d.T("motionStatic"))
	reset := d.flag("fx.reset", false)
	var read effectInputs
	showWhen(func() bool { return !reset.Get() }, func() {
		tab := ui.NewSignal("fx.stroke")
		d.tabs(tab, []string{"fx.stroke", "fx.shadow", "fx.mask", "fx.time"})
		tabPane(tab, "fx.stroke", func() { read.fields(d, "appearance", original, "arrow stroke strokeColor radius dash color") })
		tabPane(tab, "fx.shadow", func() { read.fields(d, "appearance", original, "shadow blur glow gradient angle depth parallax") })
		tabPane(tab, "fx.mask", func() {
			read.fields(d, "appearance", original, "mask invert spotlight feather")
			read.point(d, original, "focus", "x y w h")
		})
		tabPane(tab, "fx.time", func() { read.fields(d, "appearance", original, "startMs endMs") })
	})
	m.sync = func() error {
		next := store.Copy(original)
		if !reset.Peek() {
			if e := read.apply(next); e != nil {
				return e
			}
		} else {
			next = O{}
		}
		m.targets = ids()
		if len(m.targets) == 0 && len(next) > 0 {
			return errors.New(d.T("fx.requiresTargets"))
		}
		if reset.Peek() || len(next) > 0 {
			for _, id := range m.targets {
				m.edits[id] = next
			}
		}
		return nil
	}
}
func (m *motionStudio) viewPanel() {
	d := m.editDialog
	var editor *rowEditor
	editor = d.rowsForm("fx.savedViews", m.poses, "", func() O {
		camera := d.stateAt().Camera
		pose := O{}
		for _, k := range []string{"x", "y", "zoom", "tiltX", "tiltY", "roll", "perspective"} {
			if v := camera[k]; v != nil {
				pose[k] = v
			}
		}
		return O{"id": store.Unique("view"), "title": fmt.Sprintf("%s %d", d.T("viewLabel"), len(editor.rows)+1), "camera": pose}
	}, func(_ *rowEditor, row O) rowReader {
		var fields effectInputs
		fields.fields(d, "view", row, "title private padding spacing curve")
		fields.point(d, row, "camera", "x y zoom tiltX tiltY roll perspective")
		fields.point(d, row, "rect", "x y w h")
		fields.path(d, row, "path")
		fields.path(d, row, "lookPath")
		count := 0
		for i := range m.list {
			if actionAt(m.list, i)["viewId"] == recID(row) {
				count++
			}
		}
		d.hint(fmt.Sprintf("%s · %d", d.T("fx.viewUses"), count))
		return func() (O, error) {
			out := store.Copy(row)
			if err := fields.apply(out); err != nil {
				return nil, err
			}
			return out, nil
		}
	})
	editor.mount()
	m.sync = func() error {
		poses, err := editor.collect()
		if err != nil {
			return err
		}
		m.poses = poses
		return nil
	}
}
