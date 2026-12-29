package app

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// The inspector is a second view of the timeline. Its index contains only
// references to authored actions, never sampled frames or motion previews.
type animationBrowser struct {
	scroll   *ui.ScrollState
	picker   *ui.Signal[*effectPicker]
	search   *ui.Signal[string]
	all      *ui.Signal[bool]
	closed   map[int]bool
	expanded map[string]bool
	plan     *store.Plan
	steps    []animationStep
}
type animationStep struct {
	step  int
	title string
	rows  []animationItem
}
type animationItem struct {
	lane               *seqLane
	ordinal            int
	name, label, match string
	targets            []string
}

func newAnimationBrowser() animationBrowser {
	return animationBrowser{scroll: ui.NewScrollState(), picker: ui.NewSignal[*effectPicker](nil), search: ui.NewSignal(""), all: ui.NewSignal(false), closed: map[int]bool{}, expanded: map[string]bool{}}
}
func (b *animationBrowser) reset() {
	b.scroll.ScrollTo(0, 0)
	b.picker.Set(nil)
	b.plan = nil
	b.steps = nil
	clear(b.closed)
	clear(b.expanded)
	b.all.Set(false)
	b.search.Set("")
}

func (t *motionTimeline) pageAnimations() []animationStep {
	b := &t.browser
	p := t.cv.Plan
	if p == b.plan {
		return b.steps
	}
	b.plan = p
	b.steps = nil
	defs := map[string]O{}
	for id, o := range p.Base.Elements {
		defs[id] = o
	}
	for _, st := range p.Steps {
		for _, tr := range st.Tracks {
			if tr.Action == "create" {
				defs[tr.ID] = tr.Patch
			}
		}
	}
	n := 0
	for i, st := range p.Steps {
		if st.Window != nil && st.Window.Ahead != 0 {
			continue
		}
		source := i + 1
		read := motionTimeline{nativeEditor: t.nativeEditor, source: source}
		read.loadLanes(false)
		raw := recAt(store.List(p.Doc["steps"]), i)
		group := animationStep{step: source, title: store.Str(raw["title"])}
		for _, l := range read.lanes {
			n++
			it := animationItem{lane: l, ordinal: n, label: l.visualName(t), targets: slices.Clone(l.targets)}
			name := []string{}
			for _, id := range l.targets {
				name = append(name, cmp.Or(t.displayObjectName(defs[id]), id))
				// A selected group also owns its members' actions.
				for depth := 0; id != "" && depth < 64; depth++ {
					parent := store.Str(defs[id]["parentId"])
					if parent == "" || slices.Contains(it.targets, parent) {
						break
					}
					it.targets = append(it.targets, parent)
					id = parent
				}
			}
			if len(name) == 0 {
				name = append(name, t.msg("camera"))
			}
			for _, k := range []string{"sourceId", "targetId", "fromId", "toId", "pathId", "followId"} {
				if ref := store.Str(l.raw[k]); ref != "" {
					it.targets = append(it.targets, ref)
				}
			}
			it.name = strings.Join(name, " · ")
			it.match = strings.ToLower(strings.Join([]string{group.title, it.name, it.label, l.id, l.kind, strings.Join(it.targets, " ")}, " "))
			group.rows = append(group.rows, it)
		}
		if len(group.rows) > 0 {
			b.steps = append(b.steps, group)
		}
	}
	return b.steps
}
func (t *motionTimeline) visibleAnimations(q string, all bool) []animationStep {
	q = strings.ToLower(strings.TrimSpace(q))
	all = all || len(t.selection) == 0
	if all && q == "" {
		return t.pageAnimations()
	}
	var result []animationStep
	for _, g := range t.pageAnimations() {
		group := animationStep{step: g.step, title: g.title}
		for _, item := range g.rows {
			if !strings.Contains(item.match, q) {
				continue
			}
			if !all && !slices.ContainsFunc(item.targets, func(k string) bool { return slices.Contains(t.selection, k) }) {
				continue
			}
			group.rows = append(group.rows, item)
		}
		if len(group.rows) > 0 {
			result = append(result, group)
		}
	}
	return result
}

// A stop may split a single source action into several windows. Seek to
// the one containing its midpoint, not the last (source) window.
func (t *motionTimeline) focusAnimation(step int, uid string, extend bool) {
	if t.pose != nil || step < 1 || step > len(t.cv.Plan.Steps) {
		return
	}
	read := motionTimeline{nativeEditor: t.nativeEditor, source: step}
	read.loadLanes(false)
	l := read.lookup[uid]
	if l == nil {
		return
	}
	ms := (l.start + l.end) / 2
	dest := step
	for dest > 1 {
		st := t.cv.Plan.At(dest)
		if st.Window == nil || st.Window.Offset <= ms {
			break
		}
		dest--
	}
	if dest != t.idx {
		prior := slices.Clone(t.selected)
		src := t.source
		t.seek(dest)
		if dest != t.idx {
			return
		}
		if extend && src == step {
			t.selected = prior
		}
	}
	if t.lookup == nil {
		t.readLanes()
	}
	l = t.lookup[uid]
	if l == nil {
		return
	}
	t.selectLane(l, extend, false)
	if len(t.selected) == 0 {
		return
	}
	t.sampleAt(ms-t.offset, nil)
	if t.h.shell.MotionOpen() {
		t.reveal(l)
	}
	t.touch()
}

func (t *motionTimeline) animationPane() {
	p := t.h.prefs
	m := p.Metrics()
	ui.Dynamic(func() {
		picker := t.browser.picker.Get()
		if picker != nil && picker.valid() || t.pose != nil {
			ui.ScrollView().ScrollbarStyle(p.Scrollbars()).Style(fillRest, s.Padding(m.Padding, m.PanelInset), s.Gap(m.Gap), s.Align(s.Stretch)).Children(func() {
				if picker != nil && picker.valid() {
					picker.view()
				} else {
					t.inspector()
				}
			})
			return
		}
		t.animationList()
	})
}
func (t *motionTimeline) animationList() {
	p, b := t.h.prefs, &t.browser
	if t.lookup == nil && t.source != 0 {
		t.readLanes()
	}
	m := p.Metrics()
	ui.Column().Style(s.NoShrink(true), s.Padding(m.Padding+2, m.PanelInset, m.Gap, m.PanelInset), s.Gap(m.Gap), s.Align(s.Stretch)).Children(func() {
		ui.Row().Style(centeredRow, s.NoShrink(true), s.Gap(max(4, m.Gap-2))).Children(func() {
			p.PanelAction("addMotion", t.msg("motionEditor"), t.cv.ReadOnly, func() { t.tool("motionEditor") })
			p.PanelIcon("motionBrush", t.msg("motionBrush"), false, t.cv.ReadOnly || len(t.selection) == 0, func() { t.run("motionBrush") })
			p.PanelIcon("timeline", t.msg("animationTime"), t.h.shell.MotionOpen(), t.cv.ReadOnly, func() { t.expandAnimation("") })
			p.PanelIcon("relationEditor", t.msg("linksNav"), false, false, t.openLinks)
		})
		p.PanelSearch("animationSearch", "animationSearchShort", b.search)
		ui.Dynamic(func() {
			p.PanelScope("motionList", "animationAll", "animationSelected", !b.all.Get() && len(t.selection) > 0, len(t.selection) == 0, func(selection bool) { b.all.Set(!selection) })
		})
		ui.Dynamic(func() {
			t.change.Get()
			ui.Row().Style(centeredRow, s.NoShrink(true), s.Gap(5)).Children(func() {
				if t.playIndex != 0 {
					p.PanelAction("stop", t.msg("animationStop"), false, t.stopPlayback)
					return
				}
				p.PanelAction("preview", t.msg("animationPage"), len(t.cv.Plan.Steps) == 0 && !t.interactive(), func() { t.playPane("seqAcross") })
				p.PanelAction("seqLast", t.msg("animationPlayStep"), t.source == 0, func() { t.playPane("seqStep") })
				if t.cv.Plan.OrdinarySlide() && len(t.cv.Plan.Steps) > 0 {
					p.PanelIcon("entryView", t.msg("entryView"), false, false, func() { t.inspectEntry("") })
				}
			})
			if len(t.selected) > 1 {
				t.navHint(fmt.Sprintf(t.msg("animationActive"), len(t.selected)))
			}
		})
		ui.Dynamic(func() {
			if msg := t.notice.Get(); msg != "" {
				t.navHint(msg)
			}
		})
	})
	ui.Divider()
	ui.Column().Style(fillRest, s.Align(s.Stretch), s.Padding(4, max(6, m.PanelInset-5), m.Padding, max(6, m.PanelInset-5))).Children(func() {
		t.animationRows()
	})
}

// Flatten the expanded hierarchy once. A motion-heavy page only mounts
// controls for visible actions; a timing editor may change a row's height.
type animationLine struct {
	id, title       string
	step, count     int
	item            animationItem
	open            bool
	active, current bool
}

func (t *motionTimeline) animationRows() {
	p, b := t.h.prefs, &t.browser
	type lines struct{ items []animationLine }
	data := ui.NewMemo(func() *lines {
		t.change.Get()
		t.componentScope.Get()
		result := &lines{}
		filter := b.search.Get()
		current := t.current()
		for _, group := range t.visibleAnimations(filter, b.all.Get()) {
			step := group.step
			head := strconv.Itoa(step)
			result.items = append(result.items, animationLine{id: head, title: group.title, step: step, count: len(group.rows), open: !b.closed[step]})
			if b.closed[step] {
				continue
			}
			parts := map[*componentOwner][]animationItem{}
			if filter == "" {
				for _, item := range group.rows {
					if owner := t.selectedComponent(item.targets); owner != nil {
						parts[owner] = append(parts[owner], item)
					}
				}
			}
			action := func(item animationItem) {
				active := t.source == step && slices.Contains(t.selected, item.lane.uid)
				result.items = append(result.items, animationLine{id: head + "/action/" + item.lane.uid, step: step, item: item, active: active, current: active && current != nil && current.uid == item.lane.uid})
			}
			for _, item := range group.rows {
				var owner *componentOwner
				if filter == "" {
					owner = t.selectedComponent(item.targets)
				}
				if owner == nil {
					action(item)
					continue
				}
				items := parts[owner]
				if len(items) == 0 {
					continue
				}
				delete(parts, owner)
				key := head + "/component/" + recID(owner.instance)
				open := b.expanded[key] || t.source == step && slices.ContainsFunc(items, func(v animationItem) bool { return slices.Contains(t.selected, v.lane.uid) })
				result.items = append(result.items, animationLine{id: key, title: fmt.Sprintf(t.msg("componentActions"), componentName(owner.definition), len(items)), step: step, open: open})
				if open {
					for _, sub := range items {
						action(sub)
					}
				}
			}
		}
		return result
	})
	watchChange(b.search.Get, func(_, _ string) { b.scroll.ScrollTo(0, 0) })
	watchChange(b.all.Get, func(_, _ bool) { b.scroll.ScrollTo(0, 0) })
	ui.Dynamic(func() {
		if len(data.Get().items) != 0 {
			return
		}
		k := "animationMissing"
		if len(t.pageAnimations()) == 0 {
			k = "animationEmpty"
		}
		t.navHint(t.msg(k))
	})
	list := ui.List(func() []animationLine { return data.Get().items }, func(line animationLine) string { return line.id }, func(line animationLine, _ ui.ListRow) {
		if line.item.lane != nil {
			ui.Column().Style(s.Align(s.Stretch), s.NoShrink(true), s.Gap(4), s.MinWidth(0)).Children(func() {
				t.displayAnimation(line.step, line.item)
			})
			return
		}
		icon := "expandOp"
		if line.open {
			icon = "collapseOp"
		}
		step := line.step
		if line.count == 0 {
			p.ToolAction(icon, line.title, false, func() {
				if line.open && t.source == step {
					t.selected = nil
				}
				b.expanded[line.id] = !line.open
				t.touch()
			}).Style(s.MinWidth(0), s.Width(s.Fill)).Tooltip(line.title)
			return
		}
		label := fmt.Sprintf(t.msg("animationStep"), step)
		ui.Row().Style(centeredRow, s.NoShrink(true), s.Gap(3)).Children(func() {
			p.ToolAction(icon, label, false, func() { b.closed[step] = line.open; t.touch() }).Tooltip(cmp.Or(line.title, label)).Style(s.Padding(0, 4))
			p.PaneCount(line.count)
			ui.Spacer()
			p.ToolValue(t.animationStepTrigger(step), func() { t.seek(step) }).Style(s.TextColor(s.Palette.TextMuted), s.Padding(0, 5), s.FontSize(12), s.MinWidth(0)).Tooltip(fmt.Sprintf(t.msg("animationGo"), step) + " · " + line.title)
		})
	}).EstimatedRowHeight(52).Overscan(3).Style(fillRest, s.Gap(4)).Label(t.msg("motionList"))
	list.Element.TrackScroll(b.scroll).ScrollbarStyle(p.Scrollbars())
	ui.Watch(func() int {
		return slices.IndexFunc(data.Get().items, func(line animationLine) bool { return line.current })
	}, func(i, _ int) {
		if i >= 0 {
			list.ScrollTo(i, 0)
		}
	})
}

func (t *motionTimeline) playPane(scope string) {
	if t.playIndex != 0 {
		t.stopPlayback()
		return
	}
	t.togglePreview(1, scope)
}
func (t *motionTimeline) expandAnimation(cmd string) {
	uid := slices.Clone(t.selected)
	ms := t.head
	if !t.h.shell.MotionOpen() {
		t.h.shell.ShowMotion()
	}
	if !t.h.shell.MotionOpen() {
		return
	}
	t.h.shell.ShowAnimations()
	if len(uid) > 0 && t.lookup[uid[len(uid)-1]] != nil {
		t.selected = uid
		t.mode = "seqAction"
		t.sampleAt(ms, nil)
		t.reveal(t.current())
	}
	if cmd != "" {
		t.run(cmd)
	}
}

func (t *motionTimeline) animationStepTrigger(i int) string {
	st := t.cv.Plan.At(i)
	if st.Enter {
		return t.msg("animationEnter")
	}
	if i > 1 {
		prev := t.cv.Plan.At(i - 1)
		if prev.Join != nil {
			return t.msg("animationJoined")
		}
		if prev.Hold > 0 {
			return fmt.Sprintf(t.msg("animationAuto"), prev.Hold)
		}
	}
	return t.msg("animationClick")
}

func (t *motionTimeline) triggerLabel(l *seqLane) string {
	mode, delay := timeMode(l.timing())
	delay += int(store.Num(l.raw["delayMs"], 0))
	if mode == "at" {
		if delay == 0 {
			return t.msg("animationFirst")
		}
		return fmt.Sprintf("%s %d ms", t.msg("animationAt"), delay)
	}
	if l.order == 0 && delay == 0 {
		return t.msg("animationFirst")
	}
	switch mode {
	case "delayStart":
		mode = "withPrev"
	case "delayAfter":
		mode = "afterPrev"
	case "delayEnd":
		mode = "atEnd"
	}
	if delay > 0 {
		return fmt.Sprintf("%s +%d ms", t.msg(mode), delay)
	}
	return t.msg(mode)
}
func (t *motionTimeline) displayAnimation(step int, it animationItem) {
	l := it.lane
	selected := func() bool { return t.source == step && slices.Contains(t.selected, l.uid) }
	name := fmt.Sprintf("%02d  %s", it.ordinal, it.name)
	status := t.triggerLabel(l)
	if l.disabled {
		status = t.msg("animationOff")
	}
	detail := fmt.Sprintf("%s  ·  %s  ·  %d ms", it.label, status, l.end-l.start)
	p := t.h.prefs
	active := selected()
	box := ui.ButtonBase().Label(name + " · " + it.label).Tooltip(it.name + "\n" + detail).FocusRing(true).AccessSelected(selected)
	box.Style(p.PaneRow(selected), s.Direction(s.Horizontal), s.MinHeight(57), s.Gap(8), s.Padding(8, 9), s.Cursor(s.CursorPointer)).OnClick(func() {
		t.focusAnimation(step, l.uid, t.ctx.Modifiers()&(ui.Shift|ui.Ctrl|ui.Cmd) != 0)
	}).OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != ui.Alt || ev.Key != ui.KeyUp && ev.Key != ui.KeyDown {
			return false
		}
		if !selected() {
			t.focusAnimation(step, l.uid, false)
		}
		if t.current() == nil || t.current().uid != l.uid {
			return true
		}
		return t.reorderKey(ev)
	}).Children(func() {
		p.AnimationOrdinal(it.ordinal, active)
		ui.Column().PassThrough(true).Style(fillRest, s.Align(s.Stretch), s.Gap(4)).Children(func() {
			title := ui.Text(it.name).PassThrough(true).Style(s.FontSize(13), s.FontWeight(550), s.SingleLine(true), s.MinWidth(0))
			if active {
				title.Style(s.FontWeight(650))
			}
			ui.Row().PassThrough(true).Style(centeredRow, s.NoShrink(true), s.Gap(5)).Children(func() {
				ui.Text(it.label+"  ·  "+status).PassThrough(true).Style(fillRest, s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				ui.Text(fmt.Sprintf("%d ms", l.end-l.start)).PassThrough(true).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
			})
			duration := float32(max(1, t.cv.Plan.At(step).Duration))
			p.PanelInterval(float32(l.start)/duration, float32(l.end)/duration, active)
		})
	})
	if cur := t.current(); cur != nil && cur.uid == l.uid && t.source == step {
		ui.Column().Style(s.Padding(3, 7, 6, 7), s.Gap(5), s.Align(s.Stretch), s.NoShrink(true)).Children(func() {
			ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
				if !t.cv.ReadOnly {
					ui.Text(t.msg("animationTiming")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0))
				}
				ui.Spacer()
				p.ToolAction("preview", t.msg("animationPlayItem"), t.playIndex != 0, func() { t.playPane("seqSelected") })
			})
			if !t.cv.ReadOnly {
				t.animationControls(cur)
			}
		})
	}
}
func (t *motionTimeline) animationControls(l *seqLane) {
	p := t.h.prefs
	muted := t.locked(l)
	t.timingInputs(l)
	t.inlineEffectSettings(l, muted)
	row := func(body func()) {
		ui.Row().Style(centeredRow, s.Wrap(true), s.Gap(3), s.NoShrink(true)).Children(body)
	}
	row(func() {
		modes := "seqAbsolute atEnd"
		if l.order > 0 {
			modes += " withPrev afterPrev"
		}
		p.ToolMenu(fmt.Sprintf(t.msg("animationTrigger"), t.triggerLabel(l)), t.choices(modes), t.run).Disabled(muted)
		if !l.legacy {
			ease := cmp.Or(store.Str(l.raw["ease"]), "smooth")
			var choices []desktop.Choice
			for _, k := range []string{"linear", "smooth", "in", "out"} {
				choices = append(choices, desktop.Choice{ID: k, Label: t.msg("animationEase." + k), Selected: ease == k})
			}
			p.ToolMenu(fmt.Sprintf(t.msg("animationEase"), t.msg("animationEase."+ease)), choices, func(k string) { t.commit([]any{l.patch(O{"ease": k})}) }).Disabled(muted)
		}
	})
	row(func() {
		p.ToolIcon("up", t.msg("seqEarlier")+"  Alt+↑", false, muted || l.order == 0, func() { t.run("seqEarlier") })
		p.ToolIcon("down", t.msg("seqLater")+"  Alt+↓", false, muted || !slices.ContainsFunc(t.lanes, func(other *seqLane) bool { return other.legacy == l.legacy && other.order > l.order }), func() { t.run("seqLater") })
		if !l.legacy {
			p.ToolMenu(t.msg("seqActionEdit"), t.specific(l), func(k string) { t.expandAnimation(k) })
			p.ToolIcon("replaceText", t.msg("animationReplace"), false, muted, func() { t.openEffectPicker(true) })
		}
		p.ToolMenu(t.msg("more"), t.laneChoices(l), t.run)
		p.ToolIcon("delete", t.msg("seqRemove"), false, muted, func() { t.run("seqRemove") })
	})
	if t.h.doc.Visible().Book != nil {
		scene := t.h.doc.Visible().Book.Get("scenes", t.scene)
		for _, v := range store.List(scene["relations"]) {
			rel := store.Obj(v)
			if !slices.Contains(l.targets, store.Str(rel["targetId"])) && !slices.ContainsFunc(l.targets, func(id string) bool {
				return rel["sourceId"] == id || slices.Contains(vals(store.List(rel["sourceIds"])), id)
			}) {
				continue
			}
			text := t.msg("semKinds."+store.Str(rel["type"])) + " · " + t.label(store.Str(rel["targetId"]))
			p.ToolAction("relationEditor", fmt.Sprintf(t.msg("animationGroup"), text), false, t.openLinks)
		}
	}
}

func (t *motionTimeline) reorderKey(ev ui.KeyEvent) bool {
	if ev.Mods != ui.Alt || ev.Key != ui.KeyUp && ev.Key != ui.KeyDown {
		return false
	}
	l := t.current()
	if l == nil || t.locked(l) || t.cv.ReadOnly {
		return true
	}
	if ev.Key == ui.KeyUp {
		if l.order > 0 {
			t.run("seqEarlier")
		}
	} else if slices.ContainsFunc(t.lanes, func(next *seqLane) bool { return next.legacy == l.legacy && next.order > l.order }) {
		t.run("seqLater")
	}
	return true
}

func (t *motionTimeline) inlineEffectSettings(l *seqLane, locked bool) {
	p := t.h.prefs
	rev := t.cv.Revision
	mode, offset := timeMode(l.timing())
	if mode != "at" || !l.legacy {
		if mode == "at" {
			offset = 0
		}
		offset += int(store.Num(l.raw["delayMs"], 0))
		v := ui.NewSignal(strconv.Itoa(offset))
		save := func() {
			if locked || t.cv.Revision != rev {
				return
			}
			n, err := strconv.Atoi(strings.TrimSpace(v.Peek()))
			if err != nil || n < 0 || n > 600000 || n-offset+l.end > 600000 {
				t.warn("MOTION_TIME")
				return
			}
			if n == offset {
				return
			}
			patch := O{}
			var unset []string
			if mode == "at" {
				patch["delayMs"] = n
			} else {
				anchor := "delayEnd"
				if mode == "delayAfter" || mode == "afterPrev" {
					anchor = "delayAfter"
				}
				if mode == "delayStart" || mode == "withPrev" {
					anchor = "delayStart"
				}
				applyTiming(anchor, n, patch)
				if !l.legacy {
					unset = []string{"delayMs"}
				}
			}
			t.commit([]any{l.patch(patch, unset...)})
		}
		ui.Row().Style(centeredRow, s.Gap(4), s.NoShrink(true)).Children(func() {
			ui.Text(t.msg("seqDelay")).Style(s.FontSize(12))
			p.Field(t.msg("seqDelay"), v).OnSubmit(save).Style(fillRest)
			p.ToolIcon("check", t.msg("apply"), false, locked, save)
		})
	}
	if l.kind == "shapePath" && len(l.targets) == 1 {
		p.ToolAction("shapeTrack", t.msg("shapeTrack"), locked, func() { t.openShapeTrack(l.targets[0]) })
	}
	kind := l.kind
	raw := l.raw
	if l.legacy {
		raw = store.Obj(l.raw["anim"])
		kind = store.Str(raw["type"])
	}
	if kind == "slide" || kind == "float" || kind == "wipe" || kind == "reveal" {
		fallback := "left"
		if kind == "float" {
			fallback = "up"
		}
		dir := cmp.Or(store.Str(raw["direction"]), fallback)
		var choices []desktop.Choice
		for _, k := range []string{"up", "down", "left", "right"} {
			choices = append(choices, desktop.Choice{ID: k, Label: t.msg("fx." + k), Selected: k == dir})
		}
		p.ToolMenu(t.msg("direction")+" · "+t.msg("fx."+dir), choices, func(k string) {
			if rev != t.cv.Revision || locked {
				return
			}
			patch := O{"direction": k}
			if l.legacy {
				patch = O{"anim": store.With(raw, patch)}
			}
			t.commit([]any{l.patch(patch)})
		}).Disabled(locked)
	}
}
