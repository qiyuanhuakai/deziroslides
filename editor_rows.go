package main

import (
	"cmp"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) tabs(active *inputValue, keys []string) {
	ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
		ui.Dynamic(func() {
			cur := active.Get()
			for _, k := range keys {
				d.Button(d.T(k), cur == k, false, func() { active.Set(k) })
			}
		})
	})
}
func tabPane(active *inputValue, key string, build func()) {
	ui.Column().Style(s.Align(s.Stretch), s.Gap(9), s.NoShrink(true)).Hidden(func() bool { return active.Get() != key }).Children(build)
}

type rowReader func() (O, error)
type rowEditor struct {
	d        *editDialog
	label    string
	rows     []any
	index    int
	revision *ui.Signal[int]
	read     rowReader
	create   func() O
	labelRow func(O) string
	controls func(*rowEditor, O) rowReader
}

func (d *editDialog) rowsForm(key string, items []any, initial string, create func() O, fields func(*rowEditor, O) rowReader) *rowEditor {
	v := &rowEditor{d: d, label: key, rows: append([]any{}, items...), revision: ui.NewSignal(0), create: create, controls: fields}
	if initial != "" {
		for i, row := range items {
			if recID(store.Obj(row)) == initial {
				v.index = i
				break
			}
		}
	}
	return v
}
func (v *rowEditor) save() error {
	if v.read == nil || len(v.rows) == 0 {
		return nil
	}
	item, err := v.read()
	if err != nil {
		return err
	}
	v.rows[v.index] = item
	return nil
}
func (v *rowEditor) collect() ([]any, error) { err := v.save(); return slices.Clone(v.rows), err }
func (v *rowEditor) mutate(sync bool, change func()) {
	if sync {
		if err := v.save(); err != nil {
			v.d.report(err)
			return
		}
	}
	change()
	v.d.report(nil)
	v.read = nil
	v.index = max(0, min(v.index, len(v.rows)-1))
	v.revision.Set(v.revision.Peek() + 1)
}
func (v *rowEditor) move(dir int) {
	v.mutate(true, func() {
		i, j := v.index, v.index+dir
		if j >= 0 && j < len(v.rows) {
			v.rows[i], v.rows[j] = v.rows[j], v.rows[i]
			v.index = j
		}
	})
}
func (v *rowEditor) mount() {
	d := v.d
	ui.Dynamic(func() {
		v.revision.Get()
		var choices []desktop.Choice
		for i, raw := range v.rows {
			o := store.Obj(raw)
			label := cmp.Or(store.Str(o["title"]), store.Str(o["name"]), store.Str(o["label"]), recID(o))
			if v.labelRow != nil {
				label = v.labelRow(o)
			}
			choices = append(choices, desktop.Choice{ID: fmt.Sprint(i), Label: fmt.Sprintf("%02d   %s", i+1, label)})
		}
		d.header(v.label)
		ui.Row().Style(centeredRow).Children(func() {
			if len(choices) > 0 {
				d.Select(d.T(v.label), fmt.Sprint(v.index), choices, func(id string) {
					for n, c := range choices {
						if c.ID == id && n != v.index {
							v.mutate(true, func() { v.index = n })
							break
						}
					}
				}).Style(fillRest)
				d.Button("↑", false, v.index == 0, func() { v.move(-1) })
				d.Button("↓", false, v.index >= len(v.rows)-1, func() { v.move(1) })
				d.Button(d.T("remove"), false, false, func() { v.mutate(false, func() { v.rows = slices.Delete(v.rows, v.index, v.index+1) }) })
			}
			if v.create != nil {
				d.Button(d.T("appendRow"), false, false, func() {
					v.mutate(true, func() { v.rows = append(v.rows, v.create()); v.index = len(v.rows) - 1 })
				})
			}
		})
		if row := recAt(v.rows, v.index); row != nil {
			v.read = v.controls(v, row)
		}
	})
}
