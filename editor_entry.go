package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// An entry choice is tied to the authored step, action and target, never
// to a transient row in the layers panel.
type entryCue struct {
	stepID, actionID, object string
	index, midpoint          int
	start, end               float64
	spec                     O
	name, blocked            string
}

type entryInspector struct {
	d        *editDialog
	plan     *store.Plan
	choices  []entryCue
	pending  map[int]bool
	changes  *ui.Signal[int]
	seek     func(int, int)
	step, ms int
}

func pageEntrances(p *store.Plan) []entryCue {
	if p == nil || !p.OrdinarySlide() {
		return nil
	}
	var cues []entryCue
	// Later entrances following a prior build or exit are not responsible
	// for the entry frame. Independent paragraph and table parts can be.
	type part struct{ target, channel, key string }
	seen := map[part]bool{}
	for i, st := range p.Steps {
		for _, tr := range st.Motion {
			a := tr.Spec
			kind := store.Str(a["kind"])
			lane, key := "visibility", ""
			switch kind {
			case "fade", "float", "wipe", "reveal", "fadeOut", "collapse":
			case "keyframes":
				if a["property"] != "visible" {
					continue
				}
			case "paragraphs", "levels", "rows", "columns", "grow", "line", "trace", "write", "mask":
				lane = kind
				for _, k := range []string{"partKey", "rowId", "columnId", "index"} {
					if store.Has(a, k) {
						key = fmt.Sprint(a[k])
						break
					}
				}
			default:
				continue
			}
			for _, target := range store.List(a["targets"]) {
				id := store.Str(target)
				obj := p.Base.Elements[id]
				k := part{id, lane, key}
				if obj == nil || seen[k] || store.Has(obj, "x-master") {
					continue
				}
				seen[k] = true
				if !store.EntryEffect(a) {
					continue
				}
				lo, hi := targetInterval(a, tr.Start, tr.End, id)
				cue := entryCue{stepID: p.ID(i + 1), actionID: recID(a), object: id, index: i + 1, start: lo, end: hi, midpoint: int((lo+hi)/2 + .5), spec: a, name: desktop.LayerName(obj)}
				if a["locked"] == true || obj["x-locked"] == true || store.Obj(obj["meta"])["lockedLayout"] == true {
					cue.blocked = "entryLocked"
				} else if obj["visible"] == false {
					cue.blocked = "entryHidden"
				}
				cues = append(cues, cue)
			}
		}
	}
	return cues
}

func (e *nativeEditor) entryTargets() map[string]bool {
	result := map[string]bool{}
	if e.cv != nil {
		for _, a := range pageEntrances(e.cv.Plan) {
			result[a.object] = result[a.object] || store.ShownAtEntry(a.spec, a.object)
		}
	}
	return result
}
func (e *nativeEditor) inspectEntry(object string) {
	if e.cv == nil || !e.cv.Plan.OrdinarySlide() || !e.prepareSeek() {
		return
	}
	p := e.cv.Plan
	if object == "" && len(e.selection) == 1 {
		object = e.selection[0]
	}
	d := e.newDialog("entryView", 1020)
	a := &entryInspector{d: d, plan: p, choices: pageEntrances(p), pending: map[int]bool{}, changes: ui.NewSignal(0)}
	d.entry = a
	d.player = ui.NewSignal(&draftPlayback{p, 0})
	d.previewMS = &a.ms
	d.build = func() { a.controls(object) }
	if !e.h.readonly && len(a.choices) > 0 {
		d.apply = a.commit
	}
	d.show()
}
func (a *entryInspector) enabled(i int) bool {
	if on, found := a.pending[i]; found {
		return on
	}
	c := a.choices[i]
	return store.ShownAtEntry(c.spec, c.object)
}

// Compose only the affected slices of the local plan for the preview.
// The final edit uses the same values with revision-checked commands.
func (a *entryInspector) prepare() (*store.Plan, []any) {
	if len(a.pending) == 0 {
		return a.plan, nil
	}
	plan := *a.plan
	plan.Steps = slices.Clone(plan.Steps)
	type source struct{ step, id string }
	fields := map[source][]any{}
	for i, c := range a.choices {
		on, ok := a.pending[i]
		if !ok {
			continue
		}
		src := source{c.stepID, c.actionID}
		ids, changed := fields[src]
		if !changed {
			ids = slices.Clone(store.List(c.spec[store.EntryVisible]))
		}
		if on {
			ids = append(ids, c.object)
		} else {
			ids = slices.DeleteFunc(ids, func(v any) bool { return store.Str(v) == c.object })
		}
		fields[src] = ids
	}
	var commands []any
	for i, st := range plan.Steps {
		copied := false
		step := plan.ID(i + 1)
		for j, m := range st.Motion {
			action := recID(m.Spec)
			ids, found := fields[source{step, action}]
			if !found {
				continue
			}
			if !copied {
				plan.Steps[i].Motion = slices.Clone(st.Motion)
				copied = true
			}
			spec := maps.Clone(m.Spec)
			cmd := O{"type": "edit_timeline", "operation": "patch", "scene_id": a.d.scene, "step_id": step, "action_id": action}
			if len(ids) > 0 {
				spec[store.EntryVisible] = ids
				cmd["patch"] = O{store.EntryVisible: ids}
			} else {
				delete(spec, store.EntryVisible)
				cmd["unset"] = []any{store.EntryVisible}
			}
			plan.Steps[i].Motion[j].Spec = spec
			commands = append(commands, cmd)
		}
	}
	return &plan, commands
}
func (a *entryInspector) set(i int, on bool) {
	if i < 0 || i >= len(a.choices) || a.d.h.readonly {
		return
	}
	c := a.choices[i]
	if c.blocked != "" {
		return
	}
	if on == store.ShownAtEntry(c.spec, c.object) {
		delete(a.pending, i)
	} else {
		a.pending[i] = on
	}
	a.changes.Set(len(a.pending))
	plan, _ := a.prepare()
	a.d.player.Set(&draftPlayback{plan, a.step})
}
func (a *entryInspector) commit() error {
	d := a.d
	if len(a.pending) == 0 {
		return nil
	}
	if d.h.readonly || d.h.doc.Read().Revision != d.rev || d.h.sceneID != d.scene {
		return errors.New("CONFLICT")
	}
	_, commands := a.prepare()
	if len(commands) == 0 {
		return errors.New("CONFLICT")
	}
	return d.commands(commands, nil)
}
func (a *entryInspector) locate(c entryCue) {
	d := a.d
	if d.h.doc.Read().Revision != d.rev || d.h.sceneID != d.scene {
		d.report(errors.New("CONFLICT"))
		return
	}
	if err := a.commit(); err != nil {
		d.report(err)
		return
	}
	d.dismiss()
	i := d.cv.Plan.Index(c.stepID)
	if i <= 0 {
		d.fail(errors.New("CONFLICT"))
		return
	}
	if err := d.h.act("seek", strconv.Itoa(i)); err != nil {
		d.fail(err)
		return
	}
	d.revealClockAction("m"+c.actionID, c.midpoint)
	d.choose([]string{c.object})
}
func (a *entryInspector) controls(object string) {
	d := a.d
	d.hint(d.T("entryHint"))
	if len(a.choices) == 0 {
		d.hint(d.T("entryEmpty"))
		return
	}
	var rows []desktop.Choice
	first := ""
	for i, c := range a.choices {
		if c.object == object && first == "" {
			first = strconv.Itoa(i)
		}
		label := fmt.Sprintf("%02d   %s   ·   %s", c.index, c.name, d.h.shell.MotionName(c.spec))
		rows = append(rows, desktop.Choice{ID: strconv.Itoa(i), Label: label})
	}
	pick := d.pick("entryObject", cmp.Or(first, "0"), rows)
	ui.Dynamic(func() {
		i, err := strconv.Atoi(pick.Get())
		if err != nil || i < 0 || i >= len(a.choices) {
			return
		}
		c := a.choices[i]
		lo, hi := c.start, c.end
		detail := fmt.Sprintf("%s  %s – %s   ·   %s / %s", d.T("entryAction"), replayTime(lo), replayTime(hi), c.stepID, c.actionID)
		ui.Text(detail).Style(smallLabel, s.SingleLine(true)).Tooltip(detail)
		ui.Row().Style(centeredRow).Children(func() {
			d.Button(d.T("entryView"), false, false, func() {
				if a.seek != nil {
					a.seek(0, 0)
				}
			})
			d.Button(d.T("entryStep"), false, false, func() {
				if a.seek != nil {
					a.seek(c.index, c.midpoint)
				}
			})
		})
		ui.Divider()
		d.Toggle(d.T("entryVisible"), a.enabled(i), func(on bool) { a.set(i, on) }).Disabled(c.blocked != "" || d.h.readonly)
		if c.blocked != "" {
			d.hint(d.T(c.blocked))
		}
		d.hint(d.T("entryExplain"))
		ui.Dynamic(func() {
			key := "entryLocate"
			if n := a.changes.Get(); n > 0 {
				d.hint(fmt.Sprintf(d.T("entryPending"), n))
				key = "entryApplyLocate"
			}
			d.Button(d.T(key), false, false, func() { a.locate(c) }).Style(s.Width(s.Fill))
		})
	})
}
