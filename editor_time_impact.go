package main

import (
	"cmp"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Include repeated slides and comparison views, without counting multiple
// paths to the same page twice. This is a reference list, not a prediction
// that the field is visible in every view or at every point in a recording.
func sceneReferences(doc O, scene string) []int {
	if scene == "" {
		return nil
	}
	parents := map[string][]string{}
	for _, v := range store.List(doc["scenes"]) {
		s := store.Obj(v)
		for _, x := range store.List(s["views"]) {
			if child := store.Str(store.Obj(x)["sceneId"]); child != "" {
				parents[child] = append(parents[child], recID(s))
			}
		}
	}
	seen := map[string]bool{scene: true}
	queue := []string{scene}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, parent := range parents[id] {
			if !seen[parent] {
				seen[parent] = true
				queue = append(queue, parent)
			}
		}
	}
	var rows []int
	for i, raw := range store.List(doc["slides"]) {
		if seen[store.Str(store.Obj(raw)["sceneId"])] {
			rows = append(rows, i+1)
		}
	}
	return rows
}
func pageReferences(rows []int) string {
	var out []string
	for at := 0; at < len(rows); {
		i := at
		at++
		for at < len(rows) && rows[at] == rows[at-1]+1 {
			at++
		}
		label := strconv.Itoa(rows[i])
		if at > i+1 {
			label += "–" + strconv.Itoa(rows[at-1])
		}
		out = append(out, label)
	}
	return strings.Join(out, ", ")
}
func (e *nativeEditor) scenePageList() []int {
	c := &e.clock
	if !c.pagesKnown {
		c.pagesKnown = true
		c.references = sceneReferences(e.h.doc.Read().Doc, e.cv.Navigator.Scene)
	}
	return c.references
}

func (d *editDialog) timedPreview() {
	change, err := d.fieldDraft()
	if err != nil {
		d.report(err)
		return
	}
	source := d.h.doc.Read()
	if source.Revision != d.rev {
		d.report(outputProblem("CONFLICT"))
		return
	}
	var preview *draftPlayback
	d.async(func() error {
		p, err := change.Preview(source.Plan, d.scene)
		if err != nil {
			return err
		}
		i := p.Index(change.Step)
		if i <= 0 {
			return outputProblem("CONFLICT")
		}
		preview = &draftPlayback{p, i}
		return nil
	}, func() { d.player.Set(preview) })
}

type impactChoice struct {
	mode, scope string
	owner       store.TimedField
	value       any
	fromHere    bool
}

func (e *nativeEditor) fieldOptions(id, key string, f store.TimedField) []impactChoice {
	source := e.clock.sources[id]
	if source == nil || id == "" {
		return nil
	}
	var list []impactChoice
	add := func(mode string, owner store.TimedField) {
		v, ok := source.SourceValue(owner, key)
		if !ok {
			return
		}
		switch v.(type) {
		case string, float64, int, bool:
		default:
			return
		}
		list = append(list, impactChoice{mode: mode, scope: owner.Scope, owner: owner, value: v})
	}
	if f.Interpolating {
		if f.Origin == nil {
			return nil
		}
		add("timeOrigin", *f.Origin)
		add("timeTarget", f)
		return list
	}
	add("timeSource", f)
	if len(list) == 0 {
		return nil
	}
	if f.Kind == "show" || f.Kind == "hide" || f.Kind == "update" || f.Kind == "create" || f.Kind == "base" {
		for _, scope := range []string{"from-step", "step-only"} {
			if source.OverrideBlock(key, scope) == "" {
				list = append(list, impactChoice{mode: "timeFrom", scope: scope, owner: f, value: list[0].value, fromHere: true})
			}
		}
	}
	return list
}
func (e *nativeEditor) fieldMoment(index, start, end int) string {
	clock := func(ms int) (int, string) {
		i, local := transformMoment(e.cv.Plan, index, ms)
		if i < 1 {
			return index, clockText(ms)
		}
		return i, clockText(local)
	}
	i, a := clock(start)
	label := fmt.Sprintf("%s %d · %s", e.h.prefs.T("step"), i, a)
	if end != start {
		j, b := clock(end)
		if j != i {
			b = fmt.Sprintf("%s %d · %s", e.h.prefs.T("step"), j, b)
		}
		label += "–" + b
	}
	return label + " s"
}
func (e *nativeEditor) openFieldImpact(id, key string, f store.TimedField) bool {
	items := e.fieldOptions(id, key, f)
	if len(items) == 0 {
		return false
	}
	d := e.newDialog("timeImpact", 510)
	addr, head, idx := e.clock.address, e.clock.ms, e.cv.Index
	title := timeFieldName(key)
	_, offset := stepTiming(e.cv.Plan, idx)
	d.previewMS = &head
	pages := e.scenePageList()
	d.build = func() {
		d.header(title)
		d.hint(fmt.Sprintf("%s   ·   %s %d   ·   %s s", id, d.T("step"), idx, clockText(head)))
		if len(pages) > 1 {
			d.hint(fmt.Sprintf(d.T("timeImpactPages"), pageReferences(pages)))
		}
		if f.Next >= 0 {
			d.hint(fmt.Sprintf(d.T("timeImpactNext"), e.fieldMoment(idx, f.Next, f.Next)))
		}
		var choices []desktop.Choice
		selected := "0"
		for i, item := range items {
			k := strconv.Itoa(i)
			label := d.T(item.mode) + " · " + d.T(cmp.Or(item.scope, "global"))
			if e.writeMode() == item.mode && (!item.fromHere || item.scope == e.h.scope) {
				selected = k
			}
			choices = append(choices, desktop.Choice{ID: k, Label: label})
		}
		pick := d.pick("timeWrite", selected, choices)
		var read readField
		ui.Dynamic(func() {
			i, err := strconv.Atoi(pick.Get())
			if err != nil || i < 0 || i >= len(items) {
				return
			}
			item := items[i]
			src := item.owner
			disabled := d.cv.ReadOnly || d.stateAt().Elements[id]["x-locked"] == true
			read = nil
			switch {
			case item.fromHere:
				d.hint(fmt.Sprintf(d.T("timeImpactNew"), clockText(head), d.T(item.scope)))
			case src.Kind == "base":
				d.hint(d.T("timeImpactBase"))
			default:
				owner := d.cv.Plan.Index(src.StepID)
				start, end := src.Start, src.End
				if owner <= 0 {
					d.hint(d.T("readonly"))
					return
				}
				d.hint(src.OpID + "   ·   " + e.fieldMoment(owner, start, end))
				step := store.Find(d.local(), "steps", src.StepID)
				for _, v := range store.List(step["ops"]) {
					if o := store.Obj(v); o["op_id"] == src.OpID && o["locked"] == true {
						disabled = true
					}
				}
				if d.seq != nil && owner == srcStep(d.cv) && d.seq.lock["o"+src.OpID] {
					disabled = true
				}
				if owner < srcStep(d.cv) || owner == srcStep(d.cv) && start < head+offset {
					d.hint(d.T("timeImpactPast"))
				}
				d.Button(d.T("timeLocateSource"), false, false, func() {
					if d.cv.Revision != d.rev || d.clock.address != addr {
						d.report(outputProblem("CONFLICT"))
						return
					}
					d.dismiss()
					d.revealFieldOwner(src)
				})
			}
			if disabled {
				d.hint(d.T("readonly"))
				return
			}
			spec := O{}
			switch item.value.(type) {
			case bool:
				spec["type"] = "boolean"
			case float64, int:
				spec["type"] = "number"
			case string:
				if key == "content" || key == "text" {
					spec["type"] = "richText"
					if strings.Contains(store.Str(item.value), "<") {
						d.hint(d.T("seqValueMarkup"))
					}
				}
			}
			read = d.typedValue("timeSourceValue", spec, item.value)
		})
		d.fieldDraft = func() (store.TimedChange, error) {
			var q store.TimedChange
			if !d.inTime() || d.cv.Revision != d.rev || d.clock.address != addr || d.clock.ms != head || !slices.Equal(d.selection, []string{id}) {
				return q, outputProblem("CONFLICT")
			}
			i, err := strconv.Atoi(pick.Peek())
			if err != nil || i < 0 || i >= len(items) || read == nil {
				return q, errors.New(d.T("readonly"))
			}
			v, err := read()
			if err != nil {
				return q, err
			}
			item := items[i]
			if reflect.DeepEqual(v, item.value) {
				return q, errors.New(d.T("seqUnchanged"))
			}
			return store.TimedChange{Object: id, Step: addr.step, Field: key, Mode: item.mode, Scope: item.scope, MS: head, Value: v}, nil
		}
		if !d.cv.ReadOnly {
			d.apply = func() error {
				change, err := d.fieldDraft()
				if err != nil {
					return err
				}
				_, err = d.h.changeScene(d.rev, d.scene, change.Apply)
				if err == nil {
					d.h.refresh()
				}
				return err
			}
		}
	}
	d.show()
	return true
}
func (e *nativeEditor) revealFieldOwner(src store.TimedField) {
	if !e.prepareSeek() {
		return
	}
	index := e.cv.Plan.Index(src.StepID)
	if index <= 0 {
		return
	}
	i, ms := transformMoment(e.cv.Plan, index, src.Start)
	if i == 0 {
		i, ms = index, src.Start
	}
	if i != e.cv.Index {
		if err := e.h.act("seek", strconv.Itoa(i)); err != nil {
			e.fail(err)
			return
		}
	}
	e.revealClockAction("o"+src.OpID, ms)
}
