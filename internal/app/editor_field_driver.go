package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (e *nativeEditor) controlled(id string) []store.FieldDriver {
	if e == nil || e.cv == nil || e.cv.Plan == nil {
		return nil
	}
	if e.clock.controls == nil || e.clock.controlPlan != e.cv.Plan || e.clock.controlStep != e.cv.Index {
		e.clock.controlPlan = e.cv.Plan
		e.clock.controlStep = e.cv.Index
		e.clock.controls = e.cv.Plan.FieldDrivers(e.cv.Index)
	}
	return e.clock.controls[id]
}
func (e *nativeEditor) controlFor(id, key string) (store.FieldDriver, bool) {
	list := e.controlled(id)
	// Live evaluation applies expressions first, then the layout program.
	for i := len(list) - 1; i >= 0; i-- {
		if slices.Contains(list[i].Fields, key) {
			return list[i], true
		}
	}
	return store.FieldDriver{}, false
}
func driverReason(d store.FieldDriver) string {
	if d.Kind == "simulation" {
		return "dynDirect"
	}
	if d.Kind == "diagram" {
		return "diagramDirect"
	}
	if d.Binding != nil {
		return "timeBound"
	}
	if d.Offset {
		return "timeRelatedOffset"
	}
	return "timeRelated"
}
func (e *nativeEditor) driverName(d store.FieldDriver) string {
	t := e.h.prefs.T
	if d.Kind == "simulation" {
		return t("dynamicsEditor") + " · " + d.Target
	}
	if d.Kind == "diagram" {
		return t("diagramEditor") + " · " + d.Target
	}
	if d.Binding != nil {
		return t("dataBindings") + " · " + bindingKey(d.Binding)
	}
	if d.Kind == "follow" {
		if rel := e.followRule(d.Target); rel != nil {
			return e.followLabel(rel) + " · " + d.Relation
		}
	}
	return fmt.Sprintf("%s · %s · %s %d–%d", t("semKinds."+d.Kind), d.Relation, t("step"), d.First, d.Last)
}
func (e *nativeEditor) drivenField(key string, ids []string) string {
	switch {
	case strings.HasPrefix(key, "camera."):
		ids = []string{""}
		key = strings.TrimPrefix(key, "camera.")
	case strings.HasPrefix(key, "prop."):
		key = strings.TrimPrefix(key, "prop.")
	case strings.HasPrefix(key, "style."), key == "visible":
	default:
		return ""
	}
	for _, id := range ids {
		if e.midTransform(id) {
			return e.h.prefs.T("timePairGuard")
		}
		if d, ok := e.controlFor(id, key); ok {
			return e.h.prefs.T(driverReason(d)) + "\n" + e.driverName(d)
		}
		if e.inTime() && e.motionSources(id, key).mixed() {
			return e.h.prefs.T("timeLayerGuide")
		}
	}
	return ""
}
func (e *nativeEditor) controlledPatch(id string, patch O) string {
	if e.midTransform(id) {
		return "timePairGuard"
	}
	for _, d := range e.controlled(id) {
		for _, k := range d.Fields {
			if sub, style := strings.CutPrefix(k, "style."); style {
				if store.Has(store.Obj(patch["style"]), sub) {
					return driverReason(d)
				}
			} else if store.Has(patch, k) {
				return driverReason(d)
			}
		}
	}
	return ""
}
func (e *nativeEditor) showDriver(d store.FieldDriver) {
	if e.cv == nil || e.cv.ReadOnly {
		return
	}
	if d.Kind == "simulation" {
		e.fail(e.openAuthor(O{"kind": "dynamicsEditor", "target": d.Target, "extra": O{"simulation": d.Relation}}))
		return
	}
	if d.Kind == "diagram" {
		e.openDiagram(d.Target)
		return
	}
	kind, extra := "relationEditor", O{"relation": d.Relation}
	if d.Binding != nil {
		kind = "dataBindings"
		extra = O{"bindingKey": bindingKey(d.Binding)}
	}
	if e.inTime() && !e.prepareSeek() {
		return
	}
	e.fail(e.openAuthor(O{"kind": kind, "target": d.Target, "extra": extra}))
}
func (e *nativeEditor) controlInspector() {
	if e.cv == nil {
		return
	}
	ids := e.selection
	if len(ids) == 0 {
		if e.inTime() && len(e.clock.focus) > 0 {
			ids = e.clock.focus
		} else {
			ids = []string{""}
		}
	}
	var drivers []store.FieldDriver
	var choices []desktop.Choice
	for _, id := range ids {
		for _, d := range e.controlled(id) {
			label := e.driverName(d)
			if d.Relation != "" {
				label = d.Target + " · " + strings.Join(d.Fields, ", ") + " · " + label
			}
			choices = append(choices, desktop.Choice{ID: strconv.Itoa(len(drivers)), Label: label})
			drivers = append(drivers, d)
		}
	}
	if len(ids) == 1 && ids[0] != "" && e.cv.Navigator.Current != "" {
		e.followTools(ids[0])
	}
	if len(drivers) == 0 {
		return
	}
	p := e.h.prefs
	if len(drivers) == 1 {
		d := drivers[0]
		p.Button(choices[0].Label, false, e.cv.ReadOnly, func() { e.showDriver(d) }).Style(s.Width(s.Fill), s.SingleLine(true), s.Overflow(s.Clip)).Tooltip(choices[0].Label)
	} else {
		p.Select(fmt.Sprintf(p.T("timeControlled"), len(drivers)), "", choices, func(key string) {
			if i, err := strconv.Atoi(key); err == nil && i >= 0 && i < len(drivers) {
				e.showDriver(drivers[i])
			}
		}).Style(s.Width(s.Fill)).Disabled(e.cv.ReadOnly)
	}
	hint := p.T(driverReason(drivers[0]))
	if len(drivers) > 1 {
		hint = p.T("timeControlTip")
	}
	ui.Text(hint).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
}
