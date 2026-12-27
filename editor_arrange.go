package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) frameOrder() {
	if !d.requireSelection(1) {
		return
	}
	var order []string
	for _, raw := range store.List(store.Obj(d.local()["base"])["elements"]) {
		order = append(order, recID(store.Obj(raw)))
	}
	for _, id := range d.selection {
		if !slices.Contains(order, id) {
			d.build = func() { d.hint(d.T("baseOrder")) }
			return
		}
	}
	var move *inputValue
	d.build = func() {
		d.hint(d.T("baseOrder"))
		move = d.selectEnum("frameOrder", "moveFront", "moveFront moveUpOne moveDownOne moveBack")
	}
	d.single(func() (O, error) {
		list := reorderSelection(order, d.selection, move.Peek())
		return O{"type": "reorder_elements", "scene_id": d.scene, "element_ids": list}, nil
	})
}
func (d *editDialog) align() {
	if !d.requireSelection(1) {
		return
	}
	var op, ref, key, gap, cols *inputValue
	d.build = func() {
		op = d.selectEnum("alignMode", "snapLeft", alignmentModes)
		d.pair(func() {
			ref = d.selectEnum("arrangeTarget", d.alignRelative(), "relativeSlide relativeSelection relativeKey")
		}, func() {
			options := []desktop.Choice{}
			for _, id := range d.selection {
				options = append(options, desktop.Choice{ID: id, Label: d.objectName(id)})
			}
			key = d.pick("keyObject", cmp.Or(d.keyObject, d.selection[0]), options)
		})
		d.pair(func() { gap = d.num("gapDistance", 16) }, func() { cols = d.num("gridColumns", 2) })
		d.hint(d.T("arrangeNote"))
	}
	d.transaction(func() ([]any, O, error) {
		g, err := numberField(gap, 0, 1e5)
		if err != nil {
			return nil, nil, err
		}
		n, err := d.integer(cols, 1, 1000)
		if err != nil {
			return nil, nil, err
		}
		edits, err := d.arrangement(op.Peek(), ref.Peek(), key.Peek(), float32(g), n)
		if err != nil {
			return nil, nil, err
		}
		var commands []any
		for _, id := range d.selection {
			if fields := edits[id]; len(fields) > 0 {
				fields["id"] = id
				cmd, err := d.editElement(fields, true)
				if err != nil {
					return nil, nil, err
				}
				commands = append(commands, cmd)
			}
		}
		return commands, O{"select": d.selection}, nil
	})
}
func (d *editDialog) container() {
	if !d.requireSelection(1) {
		return
	}
	if d.cv.Index != 0 {
		d.build = func() { d.hint(d.T("selectBase")) }
		return
	}
	state := d.stateAt()
	id := store.Str(state.Elements[d.targetID()]["x-containerId"])
	initial := store.Find(d.local(), "containers", id)
	ids := slices.Clone(d.selection)
	if initial != nil {
		ids = vals(store.List(initial["children"]))
	}
	x, y, r, b := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	options := O{}
	for _, key := range ids {
		obj := state.Elements[key]
		if obj == nil || obj["type"] == "group" || obj["type"] == "edge" || obj["x-locked"] == true {
			d.build = func() { d.hint(d.T("needSelection")) }
			return
		}
		xx, yy := store.Num(obj["x"], 0), store.Num(obj["y"], 0)
		x = min(x, xx)
		y = min(y, yy)
		r = max(r, xx+store.Num(obj["w"], 0))
		b = max(b, yy+store.Num(obj["h"], 0))
		v := store.Obj(obj["x-layout"])
		if v == nil {
			v = O{}
		}
		options[key] = v
	}
	if id == "" {
		id = store.Unique("container")
	}
	var mode, align, justify, childOpts, children *inputValue
	fields := map[string]*inputValue{}
	wrap, dissolve, unlock := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	d.build = func() {
		mode = d.selectEnum("containerMode", cmp.Or(store.Str(initial["mode"]), "row"), "row=autoRow column=autoColumn grid=autoGrid")
		field := func(key, label string, def float64) func() {
			return func() { fields[key] = d.num(label, store.Num(initial[key], def)) }
		}
		d.pair(field("x", "x", x), field("y", "y", y))
		d.pair(field("w", "width", r-x), field("h", "height", b-y))
		d.pair(field("padding", "containerPad", 0), field("gap", "gap", 12))
		d.pair(field("columns", "columns", min(3, float64(len(ids)))), field("rows", "boxRows", 0))
		positions := "start=autoStart center=autoCenter end=autoEnd"
		d.pair(func() { align = d.selectEnum("boxAlign", cmp.Or(store.Str(initial["align"]), "center"), positions) }, func() {
			justify = d.selectEnum("boxJustify", cmp.Or(store.Str(initial["justify"]), "start"), positions+" between=boxBetween")
		})
		wrap = d.flag("boxWrap", initial["wrap"] == true)
		if initial != nil {
			dissolve = d.flag("containerRemove", false)
		}
		unlock = d.flag("unlockLayout", false)
		children = d.field("memberOrder", strings.Join(ids, ", "))
		childOpts = d.jsonArea("containerMember", options, 120)
	}
	d.transaction(func() ([]any, O, error) {
		next := stringsOf(children.Peek())
		var cmds []any
		if dissolve.Peek() {
			next = nil
			cmds = append(cmds, removeRecord(d.scene, "containers", id))
		} else {
			if len(next) == 0 {
				return nil, nil, errors.New(d.T("needSelection"))
			}
			model := O{"id": id, "mode": mode.Peek(), "children": next, "wrap": wrap.Peek(), "align": align.Peek(), "justify": justify.Peek()}
			if initial != nil {
				model = store.With(initial, model)
			}
			for k, v := range fields {
				lo := 0.
				if k == "x" || k == "y" {
					lo = -1e5
				}
				n, err := numberField(v, lo, 1e5)
				if err != nil {
					return nil, nil, err
				}
				model[k] = n
			}
			if model["rows"] == float64(0) {
				delete(model, "rows")
			}
			cmds = append(cmds, sceneRecord(d.scene, "containers", model))
			var perItem O
			if err := json.Unmarshal([]byte(childOpts.Peek()), &perItem); err != nil {
				return nil, nil, err
			}
			for _, key := range next {
				opt := store.Obj(perItem[key])
				if opt == nil {
					opt = O{}
				}
				if mode.Peek() != "grid" {
					for _, k := range []string{"row", "column", "rowSpan", "colSpan"} {
						delete(opt, k)
					}
				}
				if opt["w"] == "fit" || opt["h"] == "fit" {
					if d.frame != nil {
						for _, n := range d.frame.Nodes {
							if n.ID == key && n.Text != "" {
								measured := d.renderer.Metrics(n)
								opt["naturalWidth"], opt["naturalHeight"] = measured.Width, measured.Height
							}
						}
					}
				}
				if prev := state.Elements[key]["x-layout"]; prev != nil {
					unset := patchObject(d.scene, key, O{})
					unset["unset"] = []string{"layout"}
					cmds = append(cmds, unset)
				}
				patch := O{"layout": opt}
				if unlock.Peek() {
					patch["meta"] = O{"lockedLayout": false}
				}
				cmds = append(cmds, patchObject(d.scene, key, patch))
			}
		}
		for _, key := range ids {
			if !slices.Contains(next, key) {
				o := state.Elements[key]
				cmd := patchObject(d.scene, key, O{"x": o["x"], "y": o["y"], "w": o["w"], "h": o["h"]})
				cmd["unset"] = []string{"layout"}
				cmds = append(cmds, cmd)
			}
		}
		return cmds, nil, nil
	})
}

func reorderSelection(order, ids []string, move string) []string {
	selected := func(id string) bool { return slices.Contains(ids, id) }
	list := slices.Clone(order)
	up := move == "moveFront" || move == "moveUpOne"
	if !up {
		slices.Reverse(list)
	}
	if move == "moveFront" || move == "moveBack" {
		slices.SortStableFunc(list, func(a, b string) int {
			if selected(a) == selected(b) {
				return 0
			}
			if selected(a) {
				return 1
			}
			return -1
		})
	} else {
		for i := len(list) - 2; i >= 0; i-- {
			if selected(list[i]) && !selected(list[i+1]) {
				list[i], list[i+1] = list[i+1], list[i]
			}
		}
	}
	if !up {
		slices.Reverse(list)
	}

	return list
}
