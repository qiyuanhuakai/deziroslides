package main

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) slideStep(page string) *inputValue {
	book := d.h.doc.Read().Book
	if p, ok := book.Page(page); ok {
		list := store.List(book.Get("scenes", p.SceneID())["steps"])
		return d.listSelect("ctrlStepTarget", "", list, "base")
	}
	return ui.NewSignal("")
}

func (d *editDialog) controlsForm() {
	sc := d.local()
	rows := store.List(sc["controls"])
	first := recID(recAt(rows, 0))
	for _, v := range rows {
		if id := store.Str(store.Obj(v)["elementId"]); id != "" && id == d.targetID() {
			first = recID(store.Obj(v))
			break
		}
	}
	d.recordForm("controlEditor", first, rows, "ctrlNew", func(original O) editDraft {
		uid := cmp.Or(recID(original), store.Unique("control"))
		variableID, eventID := store.Unique("variable"), store.Unique("event")
		remove := ui.NewSignal(false)
		if original != nil {
			remove = d.flag("semDelete", false)
		}
		kind := d.enum("semType", cmp.Or(store.Str(original["kind"]), "slider"), "button switch slider options handle", "ctrlType.")
		name := d.field("ctrlLabel", cmp.Or(store.Str(original["label"]), d.T("ctrlType."+kind.Peek())))
		var fields func(O, O) error
		ui.Dynamic(func() {
			k := kind.Get()
			fields = d.controlFields(original, k, variableID)
		})
		opts := []desktop.Choice{{ID: "", Label: d.T("semNone")}}
		opts = append(opts, d.choices("ctrlJump", "ctrlReset", "ctrlHome")...)
		for _, raw := range store.List(sc["events"]) {
			item := store.Obj(raw)
			opts = append(opts, desktop.Choice{ID: recID(item), Label: cmp.Or(store.Str(item["title"]), recID(item))})
		}
		event := d.pick("ctrlEvent", store.Str(original["eventId"]), opts)
		var page, step *inputValue
		ui.Dynamic(func() {
			if event.Get() == "ctrlJump" {
				page = d.pick("page", d.page, d.pageChoices())
				ui.Dynamic(func() { step = d.slideStep(page.Get()) })
			}
		})
		d.hint(d.T("ctrlHint"))
		return func() ([]any, O, error) {
			if remove.Peek() {
				return []any{d.setScene(O{"controls": itemList(rows, original, true)})}, nil, nil
			}
			label := strings.TrimSpace(name.Peek())
			if label == "" || kind.Peek() == "button" && event.Peek() == "" {
				return nil, nil, errors.New(d.T("invalid"))
			}
			ctrl := store.With(original, O{"id": uid, "kind": kind.Peek(), "label": label})
			for _, key := range strings.Fields("variableId eventId min max step axis travel options") {
				delete(ctrl, key)
			}
			if original["kind"] == "handle" {
				delete(ctrl, "elementId")
			}
			patch := O{}
			if err := fields(ctrl, patch); err != nil {
				return nil, nil, err
			}
			if id := event.Peek(); id != "" {
				ctrl["eventId"] = id
				if t := map[string]string{"ctrlHome": "home", "ctrlJump": "jump", "ctrlReset": "reset"}[id]; t != "" {
					action := O{"type": t}
					if t == "jump" {
						action["slideId"] = page.Peek()
						optString(action, "stepId", step.Peek())
					}
					ev := O{"id": eventID, "title": label, "on": O{"type": "control"}, "actions": []any{action}}
					patch["events"] = itemList(store.List(sc["events"]), ev, false)
					ctrl["eventId"] = eventID
				}
			}
			patch["controls"] = itemList(rows, ctrl, false)
			return []any{d.setScene(patch)}, nil, nil
		}
	})
}

func (d *editDialog) controlFields(original O, kind, variableID string) func(O, O) error {
	t := map[string]string{"switch": "boolean", "slider": "number", "handle": "number", "options": "enum"}[kind]
	if t == "" {
		return func(O, O) error { return nil }
	}
	sc := d.local()
	var variables []any
	for _, scope := range []O{sc, d.deck()} {
		for _, o := range store.List(scope["variables"]) {
			if store.Obj(o)["type"] == t {
				variables = append(variables, o)
			}
		}
	}
	v := store.Str(original["variableId"])
	if lookup(variables, v) == nil {
		v = ""
	}
	variable := d.listSelect("ctrlVariable", v, variables, "ctrlCreate")
	numbers := numericFields{}
	if t == "number" {
		d.pair(func() { numbers.add(d, "min", "paramMin", store.Num(original["min"], 0), -1e12, 1e12) }, func() { numbers.add(d, "max", "paramMax", store.Num(original["max"], 100), -1e12, 1e12) })
		numbers.add(d, "step", "ctrlStep", store.Num(original["step"], 1), .000001, 1e12)
	}
	var initial, options *inputValue
	var boolean *ui.Signal[bool]
	ui.Dynamic(func() {
		if row := lookup(variables, variable.Get()); row != nil {
			d.hint(d.T("ctrlInitial") + " · " + valText(row["initial"]))
			return
		}
		switch t {
		case "number":
			initial = d.num("ctrlInitial", store.Num(original["min"], 0))
		case "boolean":
			boolean = d.flag("ctrlInitial", false)
		case "enum":
			options = d.area("ctrlChoices", d.T("ctrlOptionA")+"\n"+d.T("ctrlOptionB"), 83, false)
			ui.Dynamic(func() {
				choices := lines(options.Get())
				var list []desktop.Choice
				for _, k := range choices {
					list = append(list, desktop.Choice{ID: k, Label: k})
				}
				start := ""
				if len(choices) > 0 {
					start = choices[0]
				}
				initial = d.pick("ctrlInitial", start, list)
			})
		}
	})
	objects := d.objectChoices()
	var handle, axis *inputValue
	if kind == "handle" {
		nodes := slices.DeleteFunc(slices.Clone(objects), func(raw any) bool { o := store.Obj(raw); return o["type"] == "edge" || o["type"] == "group" })
		handle = d.chooseObject(cmp.Or(store.Str(original["elementId"]), d.targetID()), nodes, "ctrlHandleObject")
		axis = d.enum("ctrlAxis", store.Str(original["axis"]), "right up left down", "ctrlAxis.")
		numbers.add(d, "travel", "ctrlTravel", store.Num(original["travel"], 240), .01, 1e7)
		d.hint(d.T("ctrlTravelHint"))
	}
	bind := d.flag("ctrlLink", false)
	var target, prop *inputValue
	ui.Dynamic(func() {
		if !bind.Get() {
			return
		}
		targets := objects
		if t == "number" {
			targets = append(slices.Clone(objects), O{"name": d.T("camera"), "id": "camera"})
		}
		target = d.chooseObject(d.targetID(), targets, "semTargetNode")
		ui.Dynamic(func() {
			id := target.Get()
			props := "x y w h opacity scale rotateZ style.fontSize"
			if t == "boolean" {
				props = "visible"
			} else if t == "enum" {
				props = textProperty(lookup(targets, id))
			} else if id == "camera" {
				props = "zoom x y tiltX tiltY roll"
			}
			prop = d.enum("ctrlProperty", "", props, "")
		})
	})
	return func(ctrl, patch O) error {
		if err := numbers.read(ctrl); err != nil {
			return err
		}
		if kind == "handle" {
			if handle.Peek() == "" {
				return errors.New(d.T("semNoSource"))
			}
			ctrl["axis"] = axis.Peek()
			ctrl["elementId"] = handle.Peek()
		}
		def := lookup(variables, variable.Peek())
		if def == nil {
			def = O{"id": variableID, "type": t, "title": ctrl["label"]}
			switch t {
			case "enum":
				items := lines(options.Peek())
				if len(items) < 2 || !slices.Contains(items, initial.Peek()) {
					return errors.New(d.T("invalid"))
				}
				def["options"] = items
				def["initial"] = initial.Peek()
			case "boolean":
				def["initial"] = boolean.Peek()
			case "number":
				n, err := numberField(initial, store.Num(ctrl["min"], 0), store.Num(ctrl["max"], 100))
				if err != nil {
					return err
				}
				def["initial"] = n
			}
			patch["variables"] = itemList(store.List(sc["variables"]), def, false)
		}
		ctrl["variableId"] = recID(def)
		if t == "enum" {
			ctrl["options"] = def["options"]
		}
		if bind.Peek() {
			if target.Peek() == "" {
				return errors.New(d.T("semNoObject"))
			}
			init, ok := def["initial"]
			if !ok {
				init = def["default"]
			}
			binding := O{"targetId": target.Peek(), "property": prop.Peek(), "expr": O{"var": recID(def)}, "fallback": init}
			patch["bindings"] = append(slices.Clone(store.List(sc["bindings"])), binding)
		}
		return nil
	}
}
func lines(s string) []string {
	var out []string
	for _, part := range strings.Split(s, "\n") {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	return out
}
