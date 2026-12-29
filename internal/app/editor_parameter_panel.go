package app

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Slot ownership is independent of transforms and of the instantaneous
// particle positions. Returning from a component never seeks its timeline.
func (e *nativeEditor) componentMembers(inst, def O, first string) []string {
	slots := store.Obj(inst["slots"])
	state := e.stateAt()
	var ids []string
	add := func(id string) {
		if id != "" && state.Elements[id] != nil && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	add(first)
	for _, slot := range store.List(def["slots"]) {
		add(store.Str(slots[store.Str(slot)]))
	}
	return ids
}

type componentOwner struct {
	instance, definition O
}

func (e *nativeEditor) componentOwners() map[string]*componentOwner {
	if e.owners != nil {
		return e.owners
	}
	if e.cv == nil || e.h == nil || e.h.doc == nil {
		return nil
	}
	book := e.h.doc.Visible().Book
	if book == nil {
		return nil
	}
	e.owners = map[string]*componentOwner{}
	for _, raw := range store.List(book.Get("scenes", e.cv.Navigator.Scene)["instances"]) {
		inst := store.Obj(raw)
		def := book.Get("components", store.Str(inst["componentId"]))
		if def["atomic"] != true {
			continue
		}
		owner := &componentOwner{inst, def}
		for _, v := range store.Obj(inst["slots"]) {
			key := store.Str(v)
			if _, exists := e.owners[key]; exists {
				e.owners[key] = nil
			} else {
				e.owners[key] = owner
			}
		}
	}
	return e.owners
}
func (e *nativeEditor) selectedComponent(ids []string) *componentOwner {
	if len(ids) == 0 || e.componentScope == nil || e.componentScope.Peek() != "" {
		return nil
	}
	index := e.componentOwners()
	owner := index[ids[0]]
	if owner == nil || slices.ContainsFunc(ids, func(id string) bool { return index[id] != owner }) {
		return nil
	}
	return owner
}
func (e *nativeEditor) selectComponent(id string, enter bool) bool {
	if e.cv == nil || e.part != nil || e.seq.isNextPose() {
		return false
	}
	owner := e.selectedComponent([]string{id})
	if owner == nil {
		return false
	}
	if enter {
		e.componentScope.Set(recID(owner.instance))
		e.choose([]string{id})
		e.plane.Focus()
	} else {
		e.choose(e.componentMembers(owner.instance, owner.definition, id))
	}
	return true
}
func (e *nativeEditor) openSelectedComponent() bool {
	if len(e.selection) == 0 || e.componentScope.Peek() != "" {
		return false
	}
	if t := e.targetTools(); t != nil && t.definition["atomic"] == true {
		return e.selectComponent(t.id, true)
	}
	return false
}
func (e *nativeEditor) scopedComponent() (O, O) {
	book := e.h.doc.Visible().Book
	inst := store.Find(book.Get("scenes", e.cv.Navigator.Scene), "instances", e.componentScope.Peek())
	return inst, book.Get("components", store.Str(inst["componentId"]))
}
func (e *nativeEditor) leaveComponent() {
	inst, def := e.scopedComponent()
	e.componentScope.Set("")
	e.choose(e.componentMembers(inst, def, ""))
	e.plane.Focus()
}
func (e *nativeEditor) componentBar() {
	e.state.Get()
	inst, def := e.scopedComponent()
	if inst == nil {
		return
	}
	p := e.h.prefs
	ui.Row().Style(centeredRow, s.Position(s.Absolute), s.Top(20), s.Left(20), s.MaxWidth(s.Percent(90)), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(4), s.Radius(9), p.Chrome()).Children(func() {
		p.Button(p.T("wholePage"), false, false, e.leaveComponent)
		ui.Text("›").Style(s.TextColor(s.Palette.TextMuted))
		ui.Text(componentName(def)).Style(s.SingleLine(true), s.MaxWidth(220))
		p.Icon("closeWindow", p.T("componentAll"), false, false, e.leaveComponent)
	})
}

func (t *contextTarget) parameterCommand(p O, value any, reset bool) O {
	c := O{"type": "set_parameter", "scene_id": t.cv.Navigator.Scene, "instance_id": recID(t.instance), "parameter_id": recID(p)}
	if reset {
		c["reset"] = true
	} else {
		c["value"] = value
	}
	return c
}
func (t *contextTarget) changeParameter(p O, value any, reset, preview bool) error {
	if !t.valid() || t.blocked || t.h.doc.Read().Revision != t.revision {
		return errors.New("CONFLICT")
	}
	c := t.parameterCommand(p, value, reset)
	if !preview {
		t.endPreview()
		return t.newDialog("paramEditor", 420).commit(c)
	}
	candidate, err := store.PreviewCommands(t.h.doc.Read().Plan, t.cv.Navigator.Scene, normalizeData[[]any]([]any{c}))
	if err != nil {
		return err
	}
	runner, err := stage.NewCanvasEvaluator(candidate)
	if err != nil {
		return err
	}
	f, err := runner.Sample(t.cv.Index, t.editPosition(), t.editOptions(t.cv.Index, O{"flat": t.cv.Ortho}))
	if err != nil {
		return err
	}
	t.context.preview = &toolPreview{t, t.frame, &stage.Delta{Frame: *f}}
	t.repaint()
	return nil
}
func (t *contextTarget) definitionDefaults() {
	d := t.newDialog("componentDefault", 510)
	d.build = func() {
		d.hint(t.T("componentAffected"))
		d.transaction(d.manageComponent("paramVersion", t.instance, t.definition))
	}
	d.show()
}
func (t *contextTarget) parameterPanel() {
	t.state.Get()
	ui.Column().Style(s.Gap(7), s.MinWidth(0), s.NoShrink(true)).Children(func() {
		ui.Text(componentName(t.definition)).Style(s.FontSize(15), s.SingleLine(true))
		t.partHint(t.T("componentScopeInfo"))
		if len(store.List(t.sourceScene()["diagrams"])) > 0 {
			t.ToolAction("equation", t.T("diagramEditor"), t.blocked, func() { t.openDiagram(t.id) })
		}
		ui.Row().Style(centeredRow).Children(func() {
			t.ToolAction("semanticObject", t.T("componentInside"), false, func() { t.openSelectedComponent() })
			t.ToolAction("motionEditor", t.T("componentTracks"), false, t.h.shell.ShowAnimations)
		})
		data := store.ComponentParameters(t.h.doc.Read().Doc, t.cv.Navigator.Scene, recID(t.instance))
		if len(data) == 0 {
			return
		}
		group := ""
		for _, v := range store.List(store.Obj(data[0])["parameters"]) {
			p := store.Obj(v)
			if k := store.Str(p["group"]); k != "" && k != group {
				group = k
				ui.Text(k).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			}
			t.parameterControl(p)
		}
		t.ToolAction("settings", t.T("componentDefault"), t.blocked, t.definitionDefaults)
	})
}

func (t *contextTarget) parameterControl(p O) {
	title := t.paramTitle(p)
	if u := store.Str(p["unit"]); u != "" {
		title += " · " + u
	}
	if p["presenter"] == true {
		title += " · " + t.T("componentPublic")
	}
	note := []string{title}
	if id := store.Str(p["variableId"]); id != "" {
		note = append(note, id)
	}
	for _, raw := range store.List(p["sources"]) {
		b := store.Obj(raw)
		name := t.objectName(store.Str(b["elementId"]))
		if id := store.Str(b["actionId"]); id != "" {
			name += " › " + id
		}
		name += " · " + store.Str(b["property"])
		if b["property"] == "speed" || b["property"] == "durationMs" {
			name += " · " + t.T("componentSpeed")
		}
		if b["property"] == "rate" {
			name += " · " + t.T("componentRate")
		}
		note = append(note, name)
	}
	disabled := t.blocked || p["writable"] != true
	commit := func(v any, reset bool) {
		if disabled {
			return
		}
		if err := t.changeParameter(p, v, reset, false); err != nil {
			t.notify(t.h.fileError(err))
		}
	}
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(fillRest, s.MinWidth(0), s.FontSize(13), s.SingleLine(true)).Tooltip(strings.Join(note, "\n"))
		t.ToolIcon("settings", t.T("componentSource"), false, t.blocked, func() { t.parameterDialog(p) })
		t.ToolIcon("undo", t.T("componentRestore"), false, disabled || p["overridden"] != true, func() { commit(nil, true) })
	})
	if p["writable"] != true {
		t.partHint(t.T("componentMissing"))
		return
	}
	if len(t.overrides(p)) > 0 {
		t.partHint(t.T("instanceBlocked"))
		return
	}
	if p["type"] == "color" && !disabled {
		current := store.Str(p["value"])
		base, err := s.ParseHex(current)
		if err == nil {
			open := ui.NewSignal(false)
			button := t.Button("        "+current, false, false, func() { open.Set(true) }).Style(s.NoShrink(true))
			button.Children(func() {
				ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(10), s.Width(20), s.Height(15), s.Radius(3), s.Background(base))
			})
			ui.Popover(button, open, func(panel ui.Element) {
				panel.Style(s.Padding(10), s.Width(265), s.Gap(8), s.Align(s.Stretch))
				picked := ui.NewSignal(base)
				var stop func()
				ui.OnCleanup(func() {
					if stop != nil {
						stop()
					}
					t.endPreview()
				})
				ui.Watch(picked.Get, func(next, old s.Color) {
					if next == old || stop != nil {
						return
					}
					stop = t.ctx.After(36*time.Millisecond, func() {
						stop = nil
						if open.Peek() && t.valid() {
							if err := t.changeParameter(p, hexColorTool(picked.Peek()), false, true); err != nil {
								t.notify(t.h.fileError(err))
							}
						}
					})
				})
				ui.ColorPicker(picked).Label(title)
				t.Button(t.T("apply"), true, false, func() { open.Set(false); commit(hexColorTool(picked.Peek()), false) })
			})
			return
		}
	}
	if p["type"] != "number" || disabled {
		t.Button(cmp.Or(reviewValue(p["value"]), "…"), false, disabled, func() { t.parameterDialog(p) }).Style(s.MaxWidth(s.Percent(100)), s.NoShrink(true))
		return
	}
	x := store.Num(p["value"], 0)
	lo, hi := store.Num(p["min"], math.Inf(-1)), store.Num(p["max"], math.Inf(1))
	number := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	val := ui.NewSignal(number(x))
	apply := func() {
		n, err := strconv.ParseFloat(strings.TrimSpace(val.Peek()), 64)
		if err != nil || n < lo || n > hi || math.IsNaN(n) || math.IsInf(n, 0) {
			t.notify(fmt.Sprintf("%s · %g – %g", title, lo, hi))
			return
		}
		if n != x {
			commit(n, false)
		} else {
			t.endPreview()
		}
	}
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
		if !math.IsInf(lo, 0) && !math.IsInf(hi, 0) && lo < hi {
			step := store.Num(p["step"], (hi-lo)/100)
			v := ui.NewSignal(x)
			var down, modified bool
			var stop func()
			ui.StepSlider(v, lo, hi, step).Style(fillRest).Label(title).OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					down = true
				case ui.PointerCancel, ui.PointerRelease:
					if stop != nil {
						stop()
						stop = nil
					}
					down = false
					if ev.Kind == ui.PointerCancel {
						val.Set(number(x))
						v.Set(x)
						t.endPreview()
					} else if modified {
						apply()
					}
					modified = false
				}
			}).OnChange(func() {
				if !t.valid() {
					return
				}
				modified = true
				n := v.Peek()
				val.Set(strconv.FormatFloat(n, 'g', 12, 64))
				if !down {
					apply()
					return
				}
				if stop == nil {
					stop = t.ctx.After(32*time.Millisecond, func() {
						stop = nil
						if down && t.valid() {
							if err := t.changeParameter(p, v.Peek(), false, true); err != nil {
								t.endPreview()
								t.notify(t.h.fileError(err))
							}
						}
					})
				}
			})
			t.Field(title, val).OnSubmit(apply).Style(s.Width(76))
		} else {
			t.Field(title, val).OnSubmit(apply).Style(fillRest)
		}
		t.ToolIcon("check", t.T("apply"), false, false, apply)
	})
}
