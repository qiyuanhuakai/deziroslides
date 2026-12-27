package main

import (
	"cmp"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"slices"
	"strings"
)

type motionStudio struct {
	*editDialog
	list, objects, poses []any
	doc                  O
	targets              []string
	index                int
	panel                string
	refresh              *ui.Signal[int]
	trackLabel           *ui.Signal[string]
	sync                 func() error
	preview              func() ([]any, error)
	edits                map[string]O
	original             string
	advanced             bool
	seed                 string
}

func actionAt(rows []any, i int) O { return store.Obj(recAt(rows, i)["action"]) }
func pathAction(a O) bool {
	k := store.Str(a["kind"])
	return k == "keyframes" || k == "path" || strings.HasPrefix(k, "camera.")
}

// An explicit timeline cue wins over an object match. The advanced
// editor prefers that object's editable paths, then the current step.
// The authored order of the actions is never changed by navigation.
func initialMotionRow(rows []any, selection []string, target, step string, advanced bool) int {
	best, score := -1, -1
	for i := range rows {
		action := actionAt(rows, i)
		if target != "" && recID(action) == target {
			return i
		}
		same := slices.ContainsFunc(vals(store.List(action["targets"])), func(id string) bool { return slices.Contains(selection, id) })
		if !same && (len(selection) > 0 || !advanced) {
			continue
		}
		rank := 0
		if advanced && pathAction(action) {
			rank += 2
		}
		if step != "" && recAt(rows, i)["step"] == step {
			rank++
		}
		if rank > score {
			best, score = i, rank
		}
	}
	return best
}

func (d *editDialog) motionEditor() {
	raw := d.local()
	doc := O{"scene": raw, "meta": d.deck()["meta"], "datasets": d.deck()["datasets"]}
	initial, e := stage.AuthorMotion("read", O{"doc": doc})
	if e != nil {
		d.build = func() { d.report(e) }
		return
	}
	m := &motionStudio{editDialog: d, doc: doc, list: store.List(initial["rows"]), poses: slices.Clone(store.List(raw["namedViews"])), refresh: ui.NewSignal(0), targets: slices.Clone(d.selection), panel: "motionAdd", advanced: d.kind == "motionAdvanced", edits: map[string]O{}, seed: store.Unique("effects")}
	m.original = store.Digest(m.list)
	for _, row := range d.objectChoices() {
		o := store.Obj(row)
		if o["type"] == "markdown" || o["type"] == "text" || o["type"] == "shape" {
			text := cmp.Or(store.Str(o["content"]), store.Str(o["text"]))
			if o["type"] == "markdown" {
				text = store.Str(o["source"])
			}
			ids, levels := stage.ParagraphIDs(text, store.Str(o["type"]))
			o = store.With(o, O{"nativeParagraphs": ids, "nativeLevels": levels})
		}
		m.objects = append(m.objects, o)
	}
	stop := recID(recAt(store.List(raw["steps"]), d.h.index-1))
	if i := initialMotionRow(m.list, d.selection, store.Str(d.request["target"]), stop, m.advanced); i >= 0 {
		m.index = i
		m.panel = "motionList"
	}
	if d.kind == "motionArrange" {
		m.panel = "motionArrange"
	} else if m.advanced && len(m.list) > 0 {
		m.panel = "motionList"
	}
	if len(m.targets) == 0 && m.panel == "motionList" {
		m.targets = vals(store.List(actionAt(m.list, m.index)["targets"]))
	}
	d.keyCursor = ui.NewSignal(m.initialCursor())
	if m.advanced || actionAt(m.list, m.index)["kind"] == "keyframes" {
		d.previewStop = ui.NewSignal(store.Str(recAt(m.list, m.index)["step"]))
	}
	d.build = m.studio
	d.transaction(m.compile)
}
func (m *motionStudio) save() error {
	if m.sync != nil {
		return m.sync()
	}
	return nil
}
func (m *motionStudio) switchTo(panel string, save bool, change func()) {
	if save {
		if e := m.save(); e != nil {
			m.report(e)
			return
		}
	}
	if change != nil {
		change()
	}
	m.panel = panel
	m.index = max(0, min(m.index, len(m.list)-1))
	m.report(nil)
	m.msg.Set("")
	m.sync = nil
	m.preview = nil
	m.keyCursor.Set(m.initialCursor())
	if m.previewStop != nil && panel == "motionList" {
		m.previewStop.Set(store.Str(recAt(m.list, m.index)["step"]))
	}
	m.refresh.Set(m.refresh.Peek() + 1)
}
func (m *motionStudio) studio() {
	d := m.editDialog
	ui.Dynamic(func() {
		m.refresh.Get()
		ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
			for _, k := range []string{"motionAdd", "motionList", "motionArrange", "motionAppearance", "fx.savedViews"} {
				d.Button(d.T(k), m.panel == k, false, func() {
					if m.panel != k {
						m.switchTo(k, true, nil)
					}
				})
			}
			if m.advanced {
				d.Button(d.T("kf.addTrack"), false, false, m.addPropertyTrack)
			}
		})
		switch m.panel {
		case "motionAdd":
			m.makeEffect()
		case "motionList":
			m.actionsPanel()
		case "motionAppearance":
			m.appearancePanel()
		case "fx.savedViews":
			m.viewPanel()
		case "motionArrange":
			m.autoPlan()
		}
	})
}
func (m *motionStudio) compile() ([]any, O, error) {
	if err := m.save(); err != nil {
		return nil, nil, err
	}
	list := m.list
	var e error
	if m.preview != nil {
		list, e = m.preview()
		if e != nil {
			return nil, nil, e
		}
	}
	var cmds []any
	if store.Digest(list) != m.original {
		cmd, err := stage.AuthorMotion("write", O{"scene": m.scene, "list": append([]any{}, list...)})
		if err != nil {
			return nil, nil, err
		}
		cmds = append(cmds, cmd)
	}
	if store.Digest(m.poses) != store.Digest(store.List(m.local()["namedViews"])) {
		cmds = append(cmds, m.setScene(O{"namedViews": append([]any{}, m.poses...)}))
	}
	for _, raw := range m.objects {
		id := recID(store.Obj(raw))
		if look, ok := m.edits[id]; ok {
			cmds = append(cmds, O{"type": "update_content", "scene_id": m.scene, "element_id": id, "unset": []string{"appearance"}})
			if len(look) > 0 {
				cmds = append(cmds, patchObject(m.scene, id, O{"appearance": look}))
			}
		}
	}
	index := m.index
	if len(list) > len(m.list) {
		index = len(m.list)
	}
	if len(cmds) == 0 && m.panel == "motionAdd" {
		return nil, nil, errors.New(m.T("fx.noPlan"))
	}
	return cmds, O{"previewAction": recID(actionAt(list, index))}, nil
}
func (m *motionStudio) create(kind, stop string, ids []string, replace, automatic bool) ([]any, error) {
	if len(ids) == 0 && !strings.HasPrefix(kind, "camera.") && kind != "layout" && kind != "keyframes" {
		return nil, errors.New(m.T("fx.requiresTargets"))
	}
	if len(ids) > 0 {
		obj := lookup(m.objects, ids[0])
		valid, e := stage.AuthorMotion("suitable", O{"objects": []any{obj}})
		if e != nil {
			return nil, e
		}
		if !slices.Contains(vals(store.List(valid["ids"])), kind) {
			return nil, errors.New(m.T("fx.unavailable"))
		}
	}
	data, e := stage.AuthorMotion("new", O{"kind": kind, "ids": append([]string{}, ids...), "objects": m.objects, "lang": m.Language, "auto": automatic, "list": m.list, "doc": m.doc, "namespace": m.seed})
	if e != nil {
		return nil, e
	}
	extra := store.List(data["rows"])
	if len(extra) == 0 {
		return nil, errors.New(m.T("fx.empty"))
	}
	result := slices.Clone(m.list)
	if replace && len(result) > 0 {
		prior := actionAt(result, m.index)
		if prior["locked"] == true {
			return nil, errors.New(m.T("motionLock"))
		}
		next := actionAt(extra, 0)
		for _, k := range []string{"id", "trigger", "at", "delayMs"} {
			if store.Has(prior, k) {
				next[k] = prior[k]
			} else {
				delete(next, k)
			}
		}
		extra[0] = store.With(recAt(result, m.index), O{"action": next})
		result = slices.Replace(result, m.index, m.index+1, extra...)
		return result, nil
	}
	if stop != "" {
		used := slices.ContainsFunc(result, func(v any) bool { return store.Obj(v)["step"] == stop })
		row := store.Find(m.local(), "steps", stop)
		for j, raw := range extra {
			item := store.Obj(raw)
			item["step"] = stop
			item["fixed"] = true
			item["name"] = componentName(row)
			if used || j > 0 {
				store.Obj(item["action"])["trigger"] = "after"
			}
		}
	}
	return append(result, extra...), nil
}
func (m *motionStudio) targetsPicker(initial []string) func() []string {
	if len(m.objects) == 0 {
		m.hint(m.T("fx.empty"))
		return func() []string { return []string{} }
	}
	var read func() []string
	ui.Column().Style(s.MaxHeight(164), s.Overflow(s.Scroll), s.Gap(4)).Children(func() { read = m.setOf(m.objects, initial, m.elementTitle) })
	return read
}
func (m *motionStudio) makeEffect() {
	d := m.editDialog
	d.header("fx.targets")
	ids := m.targetsPicker(m.targets)
	group := d.enum("fx.groupList", "all", "all entry emphasis exit data geometry camera layout effects", "fx.")
	kind := ui.NewSignal("fade")
	ui.Dynamic(func() {
		g := group.Get()
		choices := []desktop.Choice{}
		for _, v := range store.List(motionProp("action", "kind")["enum"]) {
			k := store.Str(v)
			entry := store.Obj(effectCatalog[k])
			if g != "all" && entry["group"] != g {
				continue
			}
			choices = append(choices, desktop.Choice{ID: k, Label: m.effectName(k)})
		}
		if len(choices) == 0 {
			return
		}
		if !slices.ContainsFunc(choices, func(x desktop.Choice) bool { return x.ID == kind.Peek() }) {
			kind.Set(choices[0].ID)
		}
		d.Select(d.T("fx.kind"), kind.Peek(), choices, kind.Set)
	})
	var steps []any
	stopID := ""
	for _, v := range store.List(d.local()["steps"]) {
		o := store.Obj(v)
		if o["autoMotion"] == true && len(store.List(o["ops"])) == 0 {
			continue
		}
		steps = append(steps, v)
		if recID(o) == recID(d.currentStep()) {
			stopID = recID(o)
		}
	}
	pin := d.listSelect("fx.step", stopID, steps, "fx.newStep")
	var stagger, replace *ui.Signal[bool]
	replace = ui.NewSignal(false)
	d.pair(func() { stagger = d.flag("motionAuto", false) }, func() {
		if len(m.list) > 0 {
			replace = d.flag("motionReplace", false)
		}
	})
	m.sync = func() error { m.targets = ids(); return nil }
	m.preview = func() ([]any, error) { return m.create(kind.Peek(), pin.Peek(), ids(), replace.Peek(), stagger.Peek()) }
	d.Button(d.T("motionAdd")+"   ＋", false, false, func() { m.addEffects(replace.Peek()) })
	d.hint(d.T("fx.advancedHint"))
}
func (m *motionStudio) addEffects(replace bool) {
	if m.preview == nil {
		return
	}
	list, e := m.preview()
	if e != nil {
		m.report(e)
		return
	}
	m.switchTo("motionList", true, func() {
		if !replace {
			m.index = len(m.list)
		}
		m.list = list
		m.seed = store.Unique("effects")
	})
}
func (m *motionStudio) autoPlan() {
	d := m.editDialog
	if len(m.objects) == 0 {
		d.hint(d.T("fx.empty"))
		return
	}
	scheme := d.selectEnum("fx.plan", "points", "points=fx.pointsPlan visual=fx.visualPlan data=fx.dataPlan flow=fx.flowPlan")
	stagger := d.flag("motionAuto", false)
	d.hint(d.T("fx.conflicts"))
	ui.Dynamic(func() {
		cfg := O{"doc": m.doc, "objects": m.objects, "scheme": scheme.Get(), "auto": stagger.Get(), "lang": m.Language, "namespace": m.seed}
		res, e := stage.AuthorMotion("arrange", cfg)
		if e != nil {
			d.report(e)
			return
		}
		planned := store.List(res["rows"])
		picks := map[string]bool{}
		channel := func(a O) string { return store.Str(store.Obj(effectCatalog[store.Str(a["kind"])])["channel"]) }
		used := map[[2]string]bool{}
		for i := range m.list {
			a := actionAt(m.list, i)
			for _, id := range vals(store.List(a["targets"])) {
				used[[2]string{id, channel(a)}] = true
			}
		}
		ui.Column().Style(s.MaxHeight(230), s.Overflow(s.Scroll), s.Gap(4)).Children(func() {
			for i := range planned {
				a := actionAt(planned, i)
				id := recID(a)
				names := []string{}
				conflict := false
				for _, target := range vals(store.List(a["targets"])) {
					names = append(names, m.elementTitle(lookup(m.objects, target)))
					if used[[2]string{target, channel(a)}] {
						conflict = true
					}
				}
				label := fmt.Sprintf("%02d  %s · %s", i+1, d.effectName(store.Str(a["kind"])), strings.Join(names, ", "))
				if conflict {
					label = "• " + label
				}
				picks[id] = !conflict
				d.Toggle(label, !conflict, func(v bool) { picks[id] = v })
			}
		})
		m.preview = func() ([]any, error) {
			list := slices.Clone(m.list)
			for i, v := range planned {
				if picks[recID(actionAt(planned, i))] {
					list = append(list, v)
				}
			}
			if len(list) == len(m.list) {
				return nil, errors.New(d.T("fx.noChange"))
			}
			return list, nil
		}
	})
	d.Button(d.T("fx.applyOrder"), false, false, func() { m.addEffects(false) })
	d.hint(d.T("fx.planPreview"))
}
