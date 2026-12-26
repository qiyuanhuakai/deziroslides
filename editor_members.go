package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (d *editDialog) memberLayout() editDraft {
	sc := d.local()
	nodes := store.List(store.Obj(sc["base"])["elements"])
	groups := map[string][]O{}
	var anchors []any
	current := ""
	for _, raw := range store.List(sc["relations"]) {
		r := store.Obj(raw)
		if r["type"] != "arrange" || store.Obj(r["params"])["memberLayout"] != true {
			continue
		}
		key := store.Str(r["sourceId"])
		if len(groups[key]) == 0 {
			anchors = append(anchors, lookup(nodes, key))
		}
		if slices.Contains(d.selection, key) || slices.Contains(d.selection, store.Str(r["targetId"])) {
			current = key
		}
		groups[key] = append(groups[key], r)
	}
	if current == "" && len(d.selection) == 0 {
		current = recID(recAt(anchors, 0))
	}
	group := d.listSelect("membersGroup", current, anchors, "membersNew")
	var draft editDraft
	ui.Dynamic(func() {
		id := group.Get()
		blocked := map[string]bool{}
		for sid, g := range groups {
			if sid == id {
				continue
			}
			blocked[sid] = true
			for _, r := range g {
				blocked[store.Str(r["targetId"])] = true
			}
		}
		var available []any
		for _, raw := range nodes {
			o := store.Obj(raw)
			if !blocked[recID(o)] && o["type"] != "group" && o["type"] != "edge" {
				available = append(available, o)
			}
		}
		rel := groups[id]
		slices.SortStableFunc(rel, func(a, b O) int {
			return cmp.Compare(store.Num(store.Obj(a["params"])["index"], 0), store.Num(store.Obj(b["params"])["index"], 0))
		})
		var start []string
		var args O
		if len(rel) > 0 {
			args = store.Obj(rel[0]["params"])
			start = []string{id}
			for _, r := range rel {
				start = append(start, store.Str(r["targetId"]))
			}
		} else {
			for _, k := range d.selection {
				if lookup(available, k) != nil {
					start = append(start, k)
				}
			}
			if len(start) == 0 {
				for _, raw := range available[:min(2, len(available))] {
					start = append(start, recID(store.Obj(raw)))
				}
			}
		}
		draft = d.editMembers(id, available, start, args)
	})
	return func() ([]any, O, error) { return draft() }
}

func (d *editDialog) editMembers(group string, available []any, start []string, params O) editDraft {
	var rows []any
	for _, id := range start {
		rows = append(rows, O{"id": id})
	}
	d.hint(d.T("membersIntro"))
	rowID := func(row O) string { return cmp.Or(store.Str(row["copy_from"]), recID(row)) }
	changed := ui.NewSignal(0)
	redraw := func() { changed.Set(changed.Peek() + 1) }
	ui.Dynamic(func() {
		changed.Get()
		ui.Column().Style(s.MaxHeight(224), s.NoShrink(true), s.Overflow(s.Scroll), s.Gap(4)).Children(func() {
			for i, item := range rows {
				row := store.Obj(item)
				label := componentName(lookup(available, rowID(row)))
				if row["copy_from"] != nil {
					label = d.T("membersCopy") + " · " + label
				}
				ui.Row().Style(centeredRow).Children(func() {
					ui.Text(fmt.Sprintf("%02d  %s", i+1, label)).Style(fillRest, s.SingleLine(true)).Tooltip(label)
					for _, dir := range []int{-1, 1} {
						to := i + dir
						d.Button(map[bool]string{true: "↑", false: "↓"}[dir < 0], false, to < 0 || to >= len(rows), func() {
							if to >= 0 && to < len(rows) {
								rows[i], rows[to] = rows[to], rows[i]
								redraw()
							}
						})
					}
					d.Icon("duplicate", d.T("membersCopy"), false, len(rows) >= 512, func() {
						rows = slices.Insert(rows, i+1, any(O{"id": store.Unique("member"), "copy_from": rowID(row)}))
						redraw()
					})
					d.Button(d.T("remove"), false, false, func() { rows = slices.Delete(rows, i, i+1); redraw() })
				})
			}
		})
		var choices []any
		anchor := lookup(available, rowID(recAt(rows, 0)))
		for _, raw := range available {
			node := store.Obj(raw)
			if lookup(rows, recID(node)) == nil && (anchor == nil || anchor["parentId"] == node["parentId"]) {
				choices = append(choices, node)
			}
		}
		if len(choices) > 0 {
			pick := d.chooseObject("", choices, "membersExisting")
			d.Button(d.T("membersExisting"), false, len(rows) >= 512, func() { rows = append(rows, O{"id": pick.Peek()}); redraw() })
		}
	})
	cols := d.num("columns", store.Num(params["columns"], 3))
	ui.Row().Style(centeredRow).Children(func() {
		d.Button(d.T("membersRow"), false, false, func() { cols.Set(fmt.Sprint(len(rows))) })
		d.Button(d.T("membersColumn"), false, false, func() { cols.Set("1") })
	})
	fields := numericFields{}
	d.pair(func() { fields.add(d, "gap", "membersX", store.Num(params["gap"], 16), 0, 1e6) }, func() { fields.add(d, "row_gap", "membersY", store.Num(params["rowGap"], 16), 0, 1e6) })
	step := ui.NewSignal("")
	var stagger *inputValue
	if steps := store.List(d.local()["steps"]); len(steps) > 0 {
		step = d.listSelect("membersEntry", "", steps, "membersKeep")
		ui.Dynamic(func() {
			if step.Get() != "" {
				stagger = d.num("fx.staggerMs", 80)
			}
		})
	}
	remove := ui.NewSignal(false)
	if group != "" {
		remove = d.flag("membersDelete", false)
	}
	return func() ([]any, O, error) {
		if len(rows) < 1 || group == "" && len(rows) < 2 {
			return nil, nil, errors.New(d.T("semNoSource"))
		}
		n, err := d.integer(cols, 1, 512)
		if err != nil {
			return nil, nil, err
		}
		cmd := O{"type": "sync_members", "scene_id": d.scene, "columns": n, "members": rows}
		if err = fields.read(cmd); err != nil {
			return nil, nil, err
		}
		if group != "" {
			cmd["anchor_id"] = group
		} else if recAt(rows, 0)["copy_from"] != nil {
			cmd["anchor_id"] = rowID(recAt(rows, 0))
		}
		if step.Peek() != "" {
			delay, err := d.integer(stagger, 0, 1000)
			if err != nil {
				return nil, nil, err
			}
			cmd["step_id"] = step.Peek()
			cmd["stagger_ms"] = delay
		}
		if remove.Peek() {
			cmd["remove_ids"] = slices.DeleteFunc(slices.Clone(start), func(id string) bool { return lookup(rows, id) != nil })
		}
		ids := []string{}
		for _, row := range rows {
			ids = append(ids, recID(store.Obj(row)))
		}
		return []any{cmd}, O{"select": ids}, nil
	}
}
