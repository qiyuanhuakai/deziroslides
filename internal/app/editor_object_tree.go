package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type navOrigin struct {
	scene, workspace string
	ids              []string
	index, ms        int
	enabled          bool
}

func (e *nativeEditor) openLinks() {
	w := e.h.shell
	if nav := w.Navigation.Peek(); nav != "linksNav" {
		e.linksFrom = nav
		e.linksOrigin = &navOrigin{scene: e.h.sceneID, workspace: e.cv.Navigator.Workspace, ids: slices.Clone(e.selection), index: e.cv.Index, ms: e.clock.ms, enabled: e.inTime()}
	}
	w.FoldLeft.Set(false)
	w.Navigation.Set("linksNav")
}
func (e *nativeEditor) closeLinks() {
	w := e.h.shell
	nav := e.linksFrom
	if nav == "" || nav == "linksNav" {
		nav = "treeNav"
	}
	w.Navigation.Set(nav)
	e.linksFrom = ""
	from := e.linksOrigin
	e.linksOrigin = nil
	if from == nil || from.workspace != e.cv.Navigator.Workspace {
		return
	}
	root := e.h.doc.Visible()
	if root.Book == nil {
		return
	}
	plan := root.Book.Scenes[from.scene]
	if plan == nil || from.index > len(plan.Steps) {
		return
	}
	if from.scene != e.h.sceneID || from.index != e.cv.Index {
		e.do("page.locate", jsonText(O{"scene": from.scene, "step": from.index}))
	}
	if from.scene != e.h.sceneID {
		return
	}
	if from.enabled {
		e.seekMoment(from.ms)
	}
	e.choose(slices.DeleteFunc(from.ids, func(k string) bool { return e.stateAt().Elements[k] == nil }))
}
func (e *nativeEditor) renameObject() {
	if len(e.selection) != 1 || e.h.readonly {
		return
	}
	id := e.selection[0]
	d := e.newDialog("navRename", 380)
	initial := objectName(e.stateAt().Elements[id])
	var name *inputValue
	d.build = func() { d.hint(id); name = d.field("name", initial) }
	d.single(func() (O, error) {
		v := strings.TrimSpace(name.Peek())
		if v == "" {
			return nil, fmt.Errorf("%s", d.T("invalid"))
		}
		return patchObject(d.scene, id, O{"x-name": v}), nil
	})
	d.show()
}

func (e *nativeEditor) objectTreeTools(count int) {
	p := e.h.prefs
	m := p.Metrics()
	ui.Row().Style(centeredRow, s.NoShrink(true), s.Gap(5), s.Padding(0, 1, 0, 4)).Children(func() {
		ui.Text(p.T("treeNav")).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true))
		p.PaneCount(count)
		ui.Spacer()
		p.ToolIcon("relationEditor", p.T("linksNav"), false, false, e.openLinks).Style(s.Width(m.Target(28)))
		ui.Dynamic(func() {
			model := e.h.shell.Model.Get()
			ids := model.Selected
			var items []desktop.Choice
			add := func(keys ...string) {
				for _, k := range keys {
					items = append(items, desktop.Choice{ID: k, Label: p.T(k)})
				}
			}
			if model.PageID != "" && !model.ReadOnly {
				if len(ids) == 1 {
					add("navRename")
				}
				if len(ids) > 0 {
					add("lockObject", "visible", "frameOrder")
					if len(ids) > 1 {
						add("group")
					} else if e.stateAt().Elements[ids[0]]["type"] == "group" {
						add("ungroup")
					}
					add("semanticObject", "guardEditor", "componentEditor", "dataBindings", "eventsEditor")
				}
				if e.cv.Plan.OrdinarySlide() {
					add("navTogglePreview")
				}
			}
			add("linksNav")
			p.ToolGlyphMenu("more", p.T("navLayerTools"), items, func(k string) {
				switch k {
				case "navTogglePreview":
					e.inspectEntry("")
				case "navRename":
					e.renameObject()
				case "linksNav":
					e.openLinks()
				case "lockObject", "visible", "group", "ungroup":
					e.do(k, "")
				default:
					e.tool(k)
				}
			}).Style(s.Width(m.Target(28)))
		})
	})
}

// Only the base and creates introduce new IDs. Scan those once for a page
// query instead of enumerating every accumulated scene at every step.
func (e *nativeEditor) addStepObjects(entries []navEntry) []navEntry {
	p := e.cv.Plan
	step := e.cv.Index
	seen := make(map[string]bool, len(entries))
	t := e.h.prefs.T
	for _, n := range entries {
		seen[n.id] = true
	}
	add := func(o O, i int) {
		id := recID(o)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		n := navEntry{kind: store.Str(o["type"]), id: id, name: e.displayObjectName(o), parent: store.Str(o["parentId"]), detail: t(store.Str(o["type"])) + " · " + id, step: i, locked: o["x-locked"] == true, hidden: o["visible"] == false}
		if step != i {
			n.detail = fmt.Sprintf(t("navSlot"), i) + " · " + n.detail
		}
		entries = append(entries, n)
	}
	if step > 0 {
		src, offset := stepTiming(p, step)
		prev := p.At(step - 1).P
		st := p.At(step)
		for _, id := range slices.Backward(st.S.Order) {
			add(st.S.Elements[id], step)
		}
		for _, id := range slices.Backward(prev.Order) {
			add(prev.Elements[id], step)
		}
		source := p.At(src)
		for _, tr := range source.Tracks {
			if tr.Action == "create" && tr.Start <= offset+st.Duration {
				add(tr.Patch, step)
			}
		}
		spans := objectVisibility(source, offset, st.Duration)
		for k, n := range entries {
			var parts []string
			for _, span := range spans[n.id] {
				if span.hi >= span.lo {
					parts = append(parts, fmt.Sprintf(t("navInTime"), span.lo, span.hi))
				}
			}
			if len(parts) > 0 {
				entries[k].detail = strings.Join(parts, ", ") + " · " + n.detail
			}
		}
	}
	if e.wholeTree.Get() {
		for _, id := range slices.Backward(p.Base.Order) {
			add(p.Base.Elements[id], 0)
		}
		for i, st := range p.Steps {
			for _, tr := range st.Tracks {
				if tr.Action == "create" {
					add(tr.Patch, i+1)
				}
			}
		}
	}
	return entries
}

func (e *nativeEditor) locateObject(n navEntry) {
	if n.step != e.cv.Index {
		e.do("seek", strconv.Itoa(n.step))
	}
	if e.cv.Index != n.step {
		return
	}
	if n.step > 0 {
		e.locateInStep(n.id, e.clock.ms)
		return
	}
	e.choose([]string{n.id})
}

// Component groups are an editor view. Paths and the stacking order of
// children remain authored on the actual scene, not in a synthetic group.
func (e *nativeEditor) groupInstances(entries []navEntry) []navEntry {
	index := e.componentOwners()
	if len(index) == 0 {
		return entries
	}
	made := map[*componentOwner]bool{}
	out := make([]navEntry, 0, len(entries))
	for _, n := range entries {
		owner := index[n.id]
		if owner != nil {
			n.owner = owner
			if index[n.parent] != owner {
				id := recID(owner.instance)
				key := "\x00" + id
				if !made[owner] {
					made[owner] = true
					out = append(out, navEntry{kind: "group", id: key, instance: id, owner: owner, step: n.step, name: componentName(owner.definition), detail: fmt.Sprintf(e.h.prefs.T("componentMembers"), len(store.Obj(owner.instance["slots"]))) + " · " + id})
				}
				n.parent = key
			}
		}
		out = append(out, n)
	}
	return out
}

type objectPeriod struct{ lo, hi int }

// Include entrances and exits on either side of the playhead, including
// staggered targets and clock windows cut out by a teaching pause.
func objectVisibility(source store.Step, offset, duration int) map[string][]objectPeriod {
	type event struct {
		id string
		at int
		on bool
	}
	var events []event
	add := func(id string, at int, on bool) {
		if id != "" {
			events = append(events, event{id, at - offset, on})
		}
	}
	for _, tr := range source.Tracks {
		switch tr.Action {
		case "create":
			if tr.Patch["visible"] != false {
				add(tr.ID, tr.Start, true)
			}
		case "show":
			add(tr.ID, tr.Start, true)
		case "hide", "delete":
			add(tr.ID, tr.End, false)
		case "update":
			if v, ok := tr.Patch["visible"].(bool); ok {
				add(tr.ID, tr.End, v)
			}
		}
	}
	for _, tr := range source.Motion {
		a := tr.Spec
		if a["muted"] == true {
			continue
		}
		ids := vals(store.List(a["targets"]))
		var ratios []float64
		if a["kind"] == "keyframes" && a["property"] == "visible" {
			ratios = nodeRatios(a)
		}
		for i, id := range ids {
			start, end := targetClock(tr, i, len(ids))
			switch a["kind"] {
			case "fade", "float", "wipe", "reveal":
				if !slices.Contains(store.List(a["x-entryVisible"]), any(id)) {
					add(id, int(math.Round(start)), true)
				}
			case "fadeOut", "collapse":
				add(id, int(math.Round(end)), false)
			case "keyframes":
				for j, r := range ratios {
					v := store.Obj(store.List(a["keys"])[j])["value"]
					add(id, int(math.Round(start+(end-start)*r)), v == true)
				}
			}
		}
	}
	slices.SortStableFunc(events, func(a, b event) int { return a.at - b.at })
	open := map[string]int{}
	seen := map[string]bool{}
	spans := map[string][]objectPeriod{}
	for _, ev := range events {
		id := ev.id
		if !seen[id] && !ev.on {
			open[id] = 0
		}
		seen[id] = true
		lo, ok := open[id]
		if ev.on {
			if !ok {
				open[id] = max(0, ev.at)
			}
		} else if ok {
			hi := min(duration, ev.at)
			if hi >= lo {
				spans[id] = append(spans[id], objectPeriod{lo, hi})
			}
			delete(open, id)
		}
	}
	for id, lo := range open {
		if lo <= duration {
			spans[id] = append(spans[id], objectPeriod{lo, duration})
		}
	}
	return spans
}
