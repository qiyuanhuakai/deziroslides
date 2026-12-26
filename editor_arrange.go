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
)

func (d *editDialog) frameOrder() {
	if !d.requireSelection(1) {
		return
	}
	selected := func(x string) bool { return slices.Contains(d.selection, x) }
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
		list := slices.Clone(order)
		up := move.Peek() == "moveFront" || move.Peek() == "moveUpOne"
		if !up {
			slices.Reverse(list)
		}
		if move.Peek() == "moveFront" || move.Peek() == "moveBack" {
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
		return O{"type": "reorder_elements", "scene_id": d.scene, "element_ids": list}, nil
	})
}
func (d *editDialog) align() {
	if !d.requireSelection(1) {
		return
	}
	var op *inputValue
	var page *ui.Signal[bool]
	d.build = func() {
		op = d.selectEnum("alignMode", "snapLeft", "snapLeft centerX snapRight snapTop centerY snapBottom spreadX spreadY")
		page = d.flag("alignToPage", len(d.selection) == 1)
	}
	d.transaction(func() ([]any, O, error) {
		w, h := store.Viewport(d.deck())
		if d.eval == nil {
			return nil, nil, errors.New(d.T("invalid"))
		}
		f, err := d.eval.Sample(d.cv.Index, math.Inf(1), O{"flat": true, "handles": true, "camera": O{"x": w / 2, "y": h / 2, "zoom": 1}})
		if err != nil {
			return nil, nil, err
		}
		mode := op.Peek()
		axis, extent := 0, w
		if strings.HasSuffix(mode, "Y") || mode == "snapTop" || mode == "snapBottom" {
			axis, extent = 1, h
		}
		spread := strings.HasPrefix(mode, "spread")
		state := d.stateAt()
		type coord struct {
			id     string
			lo, hi float64
		}
		var items []coord
		low, high, total := math.Inf(1), math.Inf(-1), 0.
		for _, id := range d.selection {
			o := state.Elements[id]
			if o == nil || o["type"] == "edge" || o["x-master"] == true || o["x-locked"] == true || o["x-plane"] != nil {
				continue
			}
			if o["x-containerId"] != nil && (d.h.scope == "global" || d.cv.Index == 0) {
				return nil, nil, errors.New(d.T("inContainer"))
			}
			a, b := math.Inf(1), math.Inf(-1)
			for _, n := range f.Nodes {
				if !n.Master && (n.ID == id || ownerOf(n.ID, state) == id) {
					a = min(a, float64(n.Box[axis]))
					b = max(b, float64(n.Box[axis]+n.Box[axis+2]))
				}
			}
			if a > b {
				continue
			}
			items = append(items, coord{id, a, b})
			low = min(low, a)
			high = max(high, b)
			total += b - a
		}
		if len(items) == 0 || spread && len(items) < 2 {
			return nil, nil, errors.New(d.T("needSelection"))
		}
		slices.SortStableFunc(items, func(a, b coord) int { return cmp.Compare(a.lo, b.lo) })
		if page.Peek() {
			low, high = 0, extent
		}
		ratio := map[string]float64{"centerX": .5, "centerY": .5, "snapRight": 1, "snapBottom": 1}[mode]
		gap := (high - low - total) / float64(max(1, len(items)-1))
		cursor := low
		var commands []any
		for _, a := range items {
			o := state.Elements[a.id]
			x, y := store.Num(o["x"], 0), store.Num(o["y"], 0)
			v := low + ratio*(high-low-(a.hi-a.lo)) - a.lo
			if spread {
				v = cursor - a.lo
				cursor += a.hi - a.lo + gap
			}
			dx, dy := v, 0.
			if axis == 1 {
				dx, dy = 0, v
			}
			if m, ok := f.DragSpace[a.id]; ok {
				dx, dy = m[0]*dx+m[2]*dy, m[1]*dx+m[3]*dy
			}
			cmd, err := d.editElement(O{"id": a.id, "x": x + dx, "y": y + dy}, true)
			if err != nil {
				return nil, nil, err
			}
			commands = append(commands, cmd)
		}
		return commands, nil, nil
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
