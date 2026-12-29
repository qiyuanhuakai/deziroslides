package app

import (
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"slices"
	"strings"
)

func (e *nativeEditor) writeMode() string {
	if e.clock.write == "" {
		return "timeSource"
	}
	return e.clock.write
}
func (e *nativeEditor) setWriteMode(k string) {
	if !e.prepareSeek() {
		return
	}
	e.clock.write = k
	e.clock.signal()
}
func (e *nativeEditor) writeMoment(ed store.Edit, id string, patch O) error {
	if e.cv.ReadOnly {
		return errors.New(e.h.prefs.T("readonly"))
	}
	if e.clock.revision != e.cv.Revision || ed.Plan.ID(ed.I) != e.clock.address.step {
		return outputProblem("CONFLICT")
	}
	return e.writeTimedProperties(ed, id, patch)
}

func (e *nativeEditor) clockSource(id, key string) store.TimedField {
	c := &e.clock
	if c.sources == nil {
		c.sources = make(map[string]*store.ObjectSources)
	}
	if c.sources[id] == nil {
		c.sources[id] = e.cv.Plan.ObjectSources(e.cv.Index, id)
	}
	return c.sources[id].At(c.ms, key)
}

// Identify a channel owned by motion before allowing an ordinary operation
// to be rewritten under a path or a property track.
type clockDriver struct {
	*store.MotionTrack
	source    int
	keyMS     int
	keyInfo   *channelPoint
	keyRatios []float64
	fields    []string
	pairs     []transformPair
}

func (e *nativeEditor) driversFor(id string) []*clockDriver {
	if !e.inTime() {
		return nil
	}
	if e.clock.drivers == nil {
		e.clock.drivers = map[string][]*clockDriver{}
	}
	if list, ok := e.clock.drivers[id]; ok {
		return list
	}
	var list []*clockDriver
	src := srcStep(e.cv)
	for i := 1; i <= src; i++ {
		s := e.cv.Plan.At(i)
		if s.Window != nil && s.Window.Ahead > 0 {
			continue
		}
		if s.Transition != nil {
			list = nil
		}
		for j := range s.Motion {
			m := &s.Motion[j]
			if id == "" || m.Spec["targets"] == id || slices.Contains(store.List(m.Spec["targets"]), any(id)) || hasTransformTarget(m.Spec, id) {
				list = append(list, &clockDriver{MotionTrack: m, source: i, fields: store.MotionProperties(m.Spec), pairs: cuePairs(m, id)})
			}
		}
	}
	e.clock.drivers[id] = list
	return list
}
func (e *nativeEditor) timeDriver(id, key string) *clockDriver {
	return e.motionSources(id, key).last()
}

func (e *nativeEditor) fieldExplanation(id, key string) (string, string, int) {
	p := e.h.prefs
	if e.midTransform(id) {
		return p.T("timePair"), "", e.clock.ms
	}
	if d, ok := e.controlFor(id, key); ok {
		return e.driverName(d), "", e.clock.ms
	}
	f := e.clockSource(id, key)
	_, off := stepTiming(e.cv.Plan, e.cv.Index)
	stack := e.motionSources(id, key)
	if stack.mixed() {
		return fmt.Sprintf(p.T("timeLayerCount"), stack.count()), "", e.clock.ms
	}
	if m := stack.last(); m != nil {
		label := p.T("timeDrive")
		if src, _ := stepTiming(e.cv.Plan, e.cv.Index); m.source != src {
			label = fmt.Sprintf("%s %d · %s", p.T("step"), m.source, label)
			off = 0
		}
		if m.Spec["kind"] == "keyframes" {
			q := e.timeChannel(id, m)
			if q.index >= 0 {
				label = p.T("timeKeyPoint") + " " + clockText(max(0, q.from)) + " s"
			} else {
				label = p.T("timeKeys") + " " + clockText(max(0, q.from)) + "–" + clockText(max(0, q.to)) + " s"
			}
			if m.source != srcStep(e.cv) {
				label = fmt.Sprintf("%s %d · %s", p.T("step"), m.source, label)
			}
			return label, "m" + recID(m.Spec), q.local
		}
		return fmt.Sprintf("%s %s s", label, clockText(max(0, m.Start-off))), "m" + recID(m.Spec), max(0, m.Start-off)
	}
	if link, ok := e.instanceField(id, key, f); ok {
		label := link.title(p.T)
		if f.Next >= 0 {
			label += " · " + p.T("timeOverride") + " " + clockText(max(0, f.Next-off)) + " s"
		}
		return label, "", e.clock.ms
	}
	if f.Kind == "base" {
		label := p.T("timeBase")
		if f.Next >= 0 {
			label += " · " + p.T("timeOverride") + " " + clockText(max(0, f.Next-off)) + " s"
		}
		return label, "", e.clock.ms
	}
	kind := "timeUpdate"
	if f.Interpolating {
		kind = "timeBlend"
	} else if f.Kind == "create" {
		kind = "timeCreate"
	}
	label := p.T(kind) + " " + clockText(max(0, f.Start-off))
	if f.End > f.Start && f.Interpolating {
		label += "–" + clockText(max(0, f.End-off))
	}
	label += " s"
	if f.Scope != "" {
		label += " · " + p.T(f.Scope)
	}
	if f.StepID != "" && f.StepID != e.cv.Plan.ID(e.cv.Index) {
		label = p.T("step") + " " + fmt.Sprint(e.cv.Plan.Index(f.StepID)) + " · " + label
	}
	if f.Next >= 0 {
		label += " · " + p.T("timeOverride") + " " + clockText(max(0, f.Next-off)) + " s"
	}
	return label, "o" + f.OpID, max(0, f.Start-off)
}
func (e *nativeEditor) timeInspector() {
	c := &e.clock
	owner := ui.NewMemo(e.navSource)
	ui.Dynamic(func() {
		owner.Get()
		e.h.shell.Model.Get()
		c.changed.Get()
		e.lessonInspector()
		e.controlInspector()
		if !e.inTime() || e.cv.Index == 0 {
			return
		}
		p := e.h.prefs
		t := p.T
		e.transformTools()
		if c.clipHint != "" {
			ui.Text(t(c.clipHint)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
		}
		if len(c.focus) > 0 && len(e.selection) == 0 {
			p.ToolAction("seqFit", t("timeLocate"), false, func() { e.timeCommand("timeLocate") })
			if g := c.ghost; g != nil && g.id == c.focus[0] {
				ui.Text(g.label(p.T)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
			}
			if uid, ms := e.closestSource(c.focus[0]); uid != "" {
				p.ToolAction("seqNextFrame", t("timeLocateSource"), false, func() {
					if e.prepareSeek() {
						e.revealClockAction(uid, ms)
					}
				})
			}
			return
		}
		if len(e.selection) == 0 {
			e.channelChoices("")
			if len(e.driversFor("")) > 0 {
				var options []desktop.Choice
				for _, key := range []string{"x", "y", "zoom", "roll", "tiltX", "tiltY", "perspective"} {
					if e.timeDriver("", key) == nil {
						continue
					}
					label, _, _ := e.fieldExplanation("", key)
					options = append(options, desktop.Choice{ID: key, Label: t(key) + " · " + label})
				}
				if len(options) > 0 {
					p.Select(t("timeRange")+" · "+t("camera"), "", options, func(key string) { e.openTimeField("", key) }).Style(s.Width(s.Fill))
				}
			}
			return
		}
		var modes []desktop.Choice
		offsetOK := false
		for _, id := range e.selection {
			e.timeDriver(id, "")
			for _, m := range c.drivers[id] {
				if m.Spec["kind"] == "keyframes" && m.Spec["blend"] != "add" && len(store.List(m.Spec["targets"])) < 2 && slices.Contains([]string{"number", "vector", "transform"}, store.Str(store.Obj(propertyCatalog[store.Str(m.Spec["property"])])["type"])) {
					offsetOK = true
					break
				}
			}
			if offsetOK {
				break
			}
		}
		mode := e.writeMode()
		for _, key := range []string{"timeSource", "timeFrom", "timeOrigin", "timeTarget", "timeOffset"} {
			if key == "timeOffset" && !offsetOK && mode != key {
				continue
			}
			modes = append(modes, desktop.Choice{ID: key, Label: t(key), Selected: mode == key})
		}
		ui.Row().Style(centeredRow).Children(func() {
			ui.Text(t("timeWrite")).Style(fillRest, s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			p.Select(t("timeWrite"), mode, modes, e.setWriteMode).Style(s.Width(151)).Tooltip(t(mode + "Note")).Disabled(e.cv.ReadOnly)
		})
		ui.Text(t(mode+"Note")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
		if len(e.selection) == 1 {
			id := e.selection[0]
			if !c.playing && !c.dragging {
				if pages := e.scenePageList(); len(pages) > 1 {
					ui.Text(fmt.Sprintf(t("timeImpactPages"), pageReferences(pages))).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
				}
			}
			e.effectChoices(id)
			e.channelChoices(id)
			o := e.stateAt().Elements[id]
			var rows []desktop.Choice
			primary := "content"
			if key, label := contentTimeField(o); key != "" {
				info, _, _ := e.fieldExplanation(id, key)
				rows = append(rows, desktop.Choice{ID: key, Label: t(label) + " · " + info})
				primary = ""
			}
			for _, key := range []string{primary, "text", "x", "y", "w", "h", "style.fontSize", "style.color", "style.bg", "opacity", "visible", "style.strokeWidth"} {
				if key == "" {
					continue
				}
				v := o[key]
				k := strings.TrimPrefix(key, "style.")
				if key != k {
					v = store.Obj(o["style"])[k]
				}
				if v == nil {
					continue
				}
				info, _, _ := e.fieldExplanation(id, key)
				name := t(timeFieldName(key))
				if key != "content" && key != "text" {
					name += "  " + fmt.Sprint(v)
				}
				rows = append(rows, desktop.Choice{ID: key, Label: name + " · " + info})
			}
			if len(rows) != 0 {
				p.Select(t("timeRange")+" · "+clockText(c.ms)+" s", "", rows, func(key string) { e.openTimeField(id, key) }).Style(s.Width(s.Fill))
			}
		}
		ui.Divider()
	})
}
func (e *nativeEditor) openTimeField(id, key string) {
	if !e.inTime() || !e.prepareSeek() {
		return
	}
	if e.midTransform(id) {
		e.editTransformPair(id)
		return
	}
	if d, ok := e.controlFor(id, key); ok {
		e.showDriver(d)
		return
	}
	if field, _ := contentTimeField(e.stateAt().Elements[id]); field != "" && key == field {
		switch key {
		case "source":
			e.fail(e.h.author("editContent", nil))
		case "crop":
			e.fail(e.beginCrop(id))
		case "datasetId":
			if e.frame != nil {
				e.showData(e.frame.ByID(id), gridAnchor{})
			}
		}
		return
	}
	if stack := e.motionSources(id, key); stack.mixed() {
		e.showFieldStack(id, key, stack)
		return
	}
	if e.timeDriver(id, key) == nil {
		if link, ok := e.instanceField(id, key, e.clockSource(id, key)); ok {
			e.showInstanceField(link)
			return
		}
		if e.openFieldImpact(id, key, e.clockSource(id, key)) {
			return
		}
	}
	info, uid, ms := e.fieldExplanation(id, key)
	if uid == "" {
		e.notify(info)
		return
	}
	f := e.clockSource(id, key)
	if strings.HasPrefix(uid, "o") && f.StepID != "" {
		if i := e.cv.Plan.Index(f.StepID); i > 0 && i != e.cv.Index {
			if err := e.h.act("seek", fmt.Sprint(i)); err != nil {
				e.fail(err)
				return
			}
			ms = f.Start
		}
	}

	if m := e.timeDriver(id, key); strings.HasPrefix(uid, "m") && m != nil {
		if src, _ := stepTiming(e.cv.Plan, e.cv.Index); src != m.source {
			if err := e.h.act("seek", fmt.Sprint(m.source)); err != nil {
				e.fail(err)
				return
			}
		}
	}
	e.revealClockAction(uid, ms)
	e.notify(info)
}
func (e *nativeEditor) revealClockAction(uid string, ms int) {
	e.h.shell.SwitchWorkspace(desktop.MotionWorkspace)
	t := e.seq
	if t.lookup == nil {
		t.sync(false, true)
	}
	if l := t.lookup[uid]; l != nil {
		t.selectLane(l, false, false)
		t.reveal(l)
	}
	e.seekMoment(ms)
}

// Decide before the first preview so a gesture cannot appear to work
// and then jump back when an immutable channel rejects the commit.
func (e *nativeEditor) timeDragBlock(d *editGesture) string {
	if e.cv == nil {
		return ""
	}
	var props []string
	switch d.mode {
	case "turn":
		props = []string{"rotateZ"}
	case "size":
		props = []string{"x", "y", "w", "h"}
	case "move":
		props = []string{"x", "y"}
	default:
		return ""
	}
	for _, id := range d.ids {
		if e.midTransform(id) {
			return "timePairGuard"
		}
		for _, k := range props {
			if e.inTime() && e.motionSources(id, k).mixed() {
				return "timeLayerGuide"
			}
			if src, ok := e.controlFor(id, k); ok {
				if !src.Offset {
					return driverReason(src)
				}
				if e.inTime() && e.writeMode() != "timeSource" {
					return "timeOffsetSource"
				}
			}
		}
	}
	if !e.inTime() || e.seq.active() || e.seq != nil && e.seq.auto && e.h.shell.MotionOpen() {
		return ""
	}
	if e.writeMode() == "timeFrom" && e.h.scope == "global" {
		return "TIME_SCOPE"
	}
	for _, id := range d.ids {
		for _, key := range props {
			if _, ok := e.controlFor(id, key); ok {
				continue
			}
			if m := e.timeDriver(id, key); m != nil {
				if _, reason := e.channelIndex(m, id, key); reason != "" {
					return reason
				}
				continue
			}
			if e.writeMode() == "timeOffset" {
				return "seqNotKey"
			}
			f := e.clockSource(id, key)
			if e.writeMode() == "timeFrom" {
				if reason := e.clock.sources[id].OverrideBlock(key, e.h.scope); reason != "" {
					return reason
				}
			}
			if f.Interpolating && (f.Origin == nil || e.writeMode() != "timeOrigin" && e.writeMode() != "timeTarget") {
				return "TIME_INTERPOLATION"
			}
		}
	}
	return ""
}

// Extended content projects into text nodes for rendering, but its
// editable source and the synthesized text may have different owners.
func contentTimeField(o O) (string, string) {
	switch o["x-kind"] {
	case "equation":
		return "source", "equationSource"
	case "code":
		return "source", "sourceCode"
	case "markdown":
		return "source", "editMarkdown"
	case "chart", "table":
		if o["x-datasetId"] != nil {
			return "datasetId", "gridData"
		}
	case "image", "svg":
		if store.Str(store.Obj(o["x-data"])["videoAssetId"]) == "" {
			return "crop", "crop"
		}
	}
	return "", ""
}
