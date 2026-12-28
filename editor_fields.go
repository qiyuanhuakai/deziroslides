package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) timeForm() {
	id := store.Str(d.extra()["id"])
	original := store.Definition(d.local(), id)
	editing := id != "" && original != nil
	if !editing {
		id = store.Unique("clock")
	}
	initial := "{datetime}"
	if editing {
		initial = store.Str(original["content"])
		if d.inTime() {
			initial = store.Str(d.stateAt().Elements[id]["content"])
		}
	}
	now := time.Now()
	var format *inputValue
	var auto *ui.Signal[bool]
	d.build = func() {
		options := []desktop.Choice{}
		known := false
		for _, fmt := range []string{"{date}", "{datetime}", "{time}", "{time:seconds}"} {
			if fmt == initial {
				known = true
			}
			options = append(options, desktop.Choice{ID: fmt, Label: store.FormatTimeFields(fmt, now)})
		}
		if !known {
			options = append(options, desktop.Choice{ID: initial, Label: store.FormatTimeFields(initial, now)})
		}
		format = d.pick("fieldFormat", initial, options)
		auto = d.flag("fieldUpdate", true)
		ui.Dynamic(func() {
			if auto.Get() {
				d.hint(d.T("clockHint"))
			} else {
				d.hint(d.T("fixedHint"))
			}
		})
		if d.page != "" {
			d.hint(d.T("clockFooter"))
		}
	}
	d.transaction(func() ([]any, O, error) {
		text := format.Peek()
		if !auto.Peek() {
			text = store.FormatTimeFields(text, time.Now())
		}
		o := O{"id": id, "content": text, "x-timeFields": auto.Peek()}
		if !editing {
			w, h := store.Viewport(d.deck())
			k := min(w/1280, h/720)
			o = store.With(o, O{"type": "text", "role": "Caption", "x": w/2 - 154*k, "y": h/2 - 24*k, "w": 308 * k, "h": 48 * k, "style": O{"fontSize": 24 * k, "textAlign": "center", "verticalAlign": "middle"}})
		}
		cmd, err := d.editElement(o, editing)
		return []any{cmd}, O{"select": []any{id}}, err
	})
}

// Authored page labels retain their IDs, style and position. Enabling
// numbering must not put a second number on top of an existing label.
func (d *editDialog) customFields(master O) (bool, func(O) error) {
	var edits []func(O) error
	hasNumber := false
	for _, field := range store.FieldElements(master) {
		initial := store.Str(field["content"])
		number := store.PageTemplate(initial)
		hasNumber = hasNumber || number
		id := recID(field)
		label := "customTimeField"
		if number {
			label = "customNumberField"
		}
		d.header(label)
		d.hint(fmt.Sprintf(d.T("fieldSource"), recID(master), id))
		enabled := d.flag("fieldShown", field["x-fieldHidden"] != true)
		value := d.field("fieldTemplate", initial)
		var x, y, width, height *inputValue
		d.pair(func() { x = d.num("x", store.Num(field["x"], 0)) }, func() { y = d.num("y", store.Num(field["y"], 0)) })
		d.pair(func() { width = d.num("width", store.Num(field["w"], 90)) }, func() { height = d.num("height", store.Num(field["h"], 32)) })
		edits = append(edits, func(record O) error {
			item := lookup(store.List(record["elements"]), id)
			if item == nil {
				return fmt.Errorf("NOT_FOUND")
			}
			if !enabled.Peek() {
				item["x-fieldHidden"] = true
			} else {
				delete(item, "x-fieldHidden")
			}
			if value.Peek() != initial {
				if strings.TrimSpace(value.Peek()) == "" {
					return fmt.Errorf("%s", d.T("emptyTemplate"))
				}
				item["content"] = value.Peek()
				item["x-masterField"] = true
			}
			for k, v := range map[string]*inputValue{"x": x, "y": y, "w": width, "h": height} {
				lo := -1.e6
				if k == "w" || k == "h" {
					lo = 1
				}
				n, err := numberField(v, lo, 1.e6)
				if err != nil {
					return err
				}
				if n != store.Num(field[k], n) {
					item[k] = n
				}
			}
			return nil
		})
	}
	return hasNumber, func(record O) error {
		for _, edit := range edits {
			if err := edit(record); err != nil {
				return err
			}
		}
		return nil
	}
}
