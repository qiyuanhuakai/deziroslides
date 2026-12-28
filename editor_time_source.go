package main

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
}

func (e *nativeEditor) timeDriver(id, key string) *clockDriver {
	if !e.inTime() {
		return nil
	}
	src, off := stepTiming(e.cv.Plan, e.cv.Index)
	ms := e.clock.ms + off
	var found *clockDriver
	if e.clock.drivers == nil {
		e.clock.drivers = map[string][]*clockDriver{}
	}
	if _, ok := e.clock.drivers[id]; !ok {
		var list []*clockDriver
		for i := 1; i <= src; i++ {
			s := e.cv.Plan.At(i)
			if s.Window != nil && s.Window.Ahead > 0 {
				continue
			}
			for j := range s.Motion {
				m := &s.Motion[j]
				if id == "" || slices.Contains(store.List(m.Spec["targets"]), any(id)) {
					list = append(list, &clockDriver{MotionTrack: m, source: i})
				}
			}
		}
		e.clock.drivers[id] = list
	}
	for _, m := range e.clock.drivers[id] {
		a := m.Spec
		if m.source == src && m.Start > ms {
			continue
		}
		prop := key
		if id == "" {
			prop = "camera." + key
		}
		switch a["kind"] {
		case "keyframes":
			k := store.Str(a["property"])
			if prop == k || (id == "" && cameraProperty(prop) == k) || slices.Contains(store.List(store.Obj(propertyCatalog[k])["components"]), any(prop)) {
				found = m
			}
		case "path", "follow":
			if id != "" && (key == "x" || key == "y" || key == "z" || key == "w" && recAt(store.List(a["path"]), 0)["w"] != nil || key == "h" && recAt(store.List(a["path"]), 0)["h"] != nil) {
				found = m
			}
		case "camera.path", "camera.move", "camera.fit":
			if id == "" {
				found = m
			}
		case "unfold", "reflow":
			if a["axis"] == key {
				found = m
			}
		case "fade", "float", "fadeOut", "collapse", "wipe", "reveal":
			if key == "visible" {
				found = m
			}
		}
	}
	return found
}

func (e *nativeEditor) fieldExplanation(id, key string) (string, string, int) {
	p := e.h.prefs
	f := e.clockSource(id, key)
	_, off := stepTiming(e.cv.Plan, e.cv.Index)
	if m := e.timeDriver(id, key); m != nil {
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
	ui.Dynamic(func() {
		c.changed.Get()
		if !e.inTime() || e.cv.Index == 0 {
			return
		}
		p := e.h.prefs
		t := p.T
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
			e.channelChoices(id)
			o := e.stateAt().Elements[id]
			var rows []desktop.Choice
			for _, key := range []string{"content", "text", "x", "y", "w", "h", "style.fontSize", "style.color", "style.bg", "opacity", "visible", "style.strokeWidth"} {
				v := o[key]
				k := strings.TrimPrefix(key, "style.")
				if key != k {
					v = store.Obj(o["style"])[k]
				}
				if v == nil {
					continue
				}
				info, _, _ := e.fieldExplanation(id, key)
				name := t(k)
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
	if !e.inTime() || e.seq.active() || e.seq != nil && e.seq.auto && e.h.shell.MotionOpen() {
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
	if e.writeMode() == "timeFrom" && e.h.scope == "global" {
		return "TIME_SCOPE"
	}
	for _, id := range d.ids {
		for _, key := range props {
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
