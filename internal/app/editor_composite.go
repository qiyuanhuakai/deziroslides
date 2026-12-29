package app

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// A layer is an ordered set of passes over the original objects. Editing it
// must never group, rename or change the drawing order of those objects.
func (d *editDialog) compositeForm() {
	layers := store.List(d.local()["composites"])
	owner := map[string]string{}
	for _, raw := range layers {
		m := store.Obj(raw)
		for _, target := range vals(store.List(m["targets"])) {
			owner[target] = recID(m)
		}
	}
	which := owner[d.targetID()]
	if d.targetID() == "" {
		which = recID(recAt(layers, 0))
	}
	all := d.objectChoices()
	d.recordForm("compLayer", which, layers, "compNew", func(m O) editDraft {
		id := cmp.Or(recID(m), store.Unique("layer"))
		title := d.field("compName", cmp.Or(store.Str(m["name"]), recID(m), fmt.Sprintf("%s %d", d.T("compLayer"), len(layers)+1)))
		targets := vals(store.List(m["targets"]))
		var available, masks []desktop.Choice
		for _, item := range all {
			o := store.Obj(item)
			if o["type"] == "group" {
				continue
			}
			choice := desktop.Choice{ID: recID(o), Label: d.elementTitle(o)}
			if o["type"] == "shape" {
				masks = append(masks, choice)
			}
			if layer := owner[choice.ID]; layer != "" && layer != id {
				continue
			}
			available = append(available, choice)
			if m == nil && slices.Contains(d.selection, choice.ID) {
				targets = append(targets, choice.ID)
			}
		}
		if m == nil && len(targets) == 0 && len(available) > 0 {
			targets = append(targets, available[0].ID)
		}
		members := ui.NewSignalFunc(targets, slices.Equal[[]string])
		d.layerMembers(members, available)
		effects := store.List(m["effects"])
		if m == nil {
			effects = []any{O{"kind": "glow"}}
		}
		stack := d.rowsForm("compStack", effects, "", nil, func(v *rowEditor, op O) rowReader {
			return d.effectSettings(op, members, available, masks)
		})
		d.layerStack(stack)
		remove := ui.NewSignal(false)
		if m != nil {
			remove = d.flag("compRemove", false)
		}
		return func() ([]any, O, error) {
			if remove.Peek() {
				return []any{O{"type": "delete_scene_item", "scene_id": d.scene, "collection": "composites", "id": id}}, nil, nil
			}
			rows, err := stack.collect()
			if err != nil {
				return nil, nil, err
			}
			if len(rows) == 0 || len(members.Peek()) == 0 {
				return nil, nil, errors.New(d.T("compMissing"))
			}
			var ids []any
			for _, member := range members.Peek() {
				ids = append(ids, member)
			}
			rec := store.With(m, O{"id": id, "version": 1., "targets": ids, "effects": rows})
			optString(rec, "name", strings.TrimSpace(title.Peek()))
			return []any{O{"type": "upsert_scene_item", "scene_id": d.scene, "collection": "composites", "record": rec}}, nil, nil
		}
	})
}

// A large field may have hundreds of targets. Keep precisely two controls
// mounted rather than a corresponding number of toggles or text entries.
func (d *editDialog) layerMembers(members *ui.Signal[[]string], available []desktop.Choice) {
	ui.Dynamic(func() {
		targets := members.Get()
		var include, exclude []desktop.Choice
		for _, choice := range available {
			if slices.Contains(targets, choice.ID) {
				exclude = append(exclude, choice)
			} else {
				include = append(include, choice)
			}
		}
		d.pair(func() {
			d.header("compMembers")
			if len(exclude) == 0 {
				d.hint(d.T("compEmpty"))
				return
			}
			selected := ui.NewSignal(exclude[0].ID)
			ui.Row().Style(centeredRow).Children(func() {
				d.Select(d.T("compMembers"), exclude[0].ID, exclude, selected.Set).Style(fillRest)
				d.PanelIcon("closeWindow", d.T("compDrop"), false, false, func() {
					members.Set(slices.DeleteFunc(slices.Clone(targets), func(t string) bool { return t == selected.Peek() }))
				})
			})
		}, func() {
			ui.Text(fmt.Sprintf(d.T("compCount"), len(targets))).Style(s.FontSize(14), s.FontWeight(s.Bold))
			if len(include) == 0 {
				d.hint(d.T("compAll"))
				return
			}
			d.Select(d.T("compAdd"), "", append([]desktop.Choice{{Label: d.T("compAdd")}}, include...), func(id string) {
				if id != "" {
					members.Set(append(slices.Clone(targets), id))
				}
			}).Style(s.Width(s.Fill))
		})
	})
}

func (d *editDialog) layerStack(v *rowEditor) {
	d.header("compStack")
	ui.Dynamic(func() {
		v.revision.Get()
		for i, raw := range v.rows {
			op := store.Obj(raw)
			label := fmt.Sprintf("%02d    %s", i+1, d.T("comp."+store.Str(op["kind"])))
			if op["scope"] == "effect" {
				label += "   ·   " + d.T("compOnly")
			}
			if op["enabled"] == false {
				label += "   ·   " + d.T("compOff")
			}
			ui.Row().Style(centeredRow).Children(func() {
				d.Button(label, i == v.index, false, func() {
					if i != v.index {
						v.mutate(true, func() { v.index = i })
					}
				}).Style(fillRest, s.Justify(s.Start), s.SingleLine(true))
				d.PanelIcon("up", d.T("moveUpOne")+"  ·  "+label, false, i == 0, func() { v.mutate(true, func() { v.rows[i], v.rows[i-1] = v.rows[i-1], v.rows[i]; v.index = i - 1 }) })
				d.PanelIcon("down", d.T("moveDownOne")+"  ·  "+label, false, i == len(v.rows)-1, func() { v.mutate(true, func() { v.rows[i], v.rows[i+1] = v.rows[i+1], v.rows[i]; v.index = i + 1 }) })
				d.PanelIcon("delete", d.T("remove")+"  ·  "+label, false, false, func() {
					v.mutate(i != v.index, func() {
						v.rows = slices.Delete(v.rows, i, i+1)
						if v.index > i {
							v.index--
						}
					})
				})
			})
		}
		opts := []desktop.Choice{{Label: d.T("compAppend")}}
		for _, k := range []string{"glow", "mask", "blur", "motionBlur", "texture", "blend"} {
			opts = append(opts, desktop.Choice{ID: k, Label: d.T("comp." + k)})
		}
		if len(v.rows) < 12 {
			d.Select(d.T("compAppend"), "", opts, func(k string) {
				if k != "" {
					v.mutate(true, func() {
						j := len(v.rows)
						if k != "blend" && j > 0 && store.Obj(v.rows[j-1])["kind"] == "blend" {
							j--
						}
						v.rows = slices.Insert(v.rows, j, any(O{"kind": k}))
						v.index = j
					})
				}
			}).Style(s.Width(s.Fill))
		}
		if row := recAt(v.rows, v.index); row != nil {
			v.read = v.controls(v, row)
		}
	})
}

func (d *editDialog) effectSettings(op O, members *ui.Signal[[]string], available, masks []desktop.Choice) rowReader {
	kind := store.Str(op["kind"])
	enable := d.flag("compEnabled", op["enabled"] != false)
	var scope *inputValue
	if kind != "glow" && kind != "blend" {
		scope = d.enum("compScope", cmp.Or(store.Str(op["scope"]), "layer"), "layer effect", "comp.")
	}
	d.hint(d.T("compTip." + kind))
	type input struct {
		path, key string
		field     *inputValue
		lo, hi    float64
	}
	var nums []input
	fields := map[string]*inputValue{}
	number := func(path, k string, defaultV, lo, hi float64) func() {
		obj := op
		if path != "" {
			obj = store.Obj(op[path])
		}
		return func() { nums = append(nums, input{path, k, d.num("comp."+k, store.Num(obj[k], defaultV)), lo, hi}) }
	}
	num := func(k string, def, lo, hi float64) func() { return number("", k, def, lo, hi) }
	ink := func(fallback string) func() {
		return func() {
			fields["color"] = d.draftColor("compColor", cmp.Or(store.Str(op["color"]), fallback), fallback)
		}
	}
	switch kind {
	case "glow":
		d.pair(num("radius", 8, 0, 32), num("strength", 1.45, 0, 6))
		ink("#65E6F4")()
	case "blur":
		num("radius", 8, 0, 32)()
	case "texture":
		d.pair(func() {
			fields["pattern"] = d.enum("compPattern", cmp.Or(store.Str(op["pattern"]), "stripes"), "stripes checks grain", "comp.")
		}, ink("#FFFFFF"))
		d.pair(num("period", 10, 2, 512), num("opacity", .4, 0, 1))
		num("seed", 1, 0, 65535)()
	case "blend":
		d.pair(func() {
			fields["mode"] = d.enum("compMode", cmp.Or(store.Str(op["mode"]), "normal"), "normal screen multiply overlay", "comp.")
		}, num("opacity", 1, 0, 1))
	case "motionBlur":
		d.pair(num("shutterMs", 50, 1, 200), num("samples", 8, 2, 16))
		ui.Dynamic(func() {
			targets := members.Get()
			options := []desktop.Choice{{Label: d.T("compFirst")}}
			for _, c := range available {
				if slices.Contains(targets, c.ID) {
					options = append(options, c)
				}
			}
			id := store.Str(op["driverId"])
			if prev := fields["driverId"]; prev != nil {
				id = prev.Peek()
			}
			if !slices.Contains(targets, id) {
				id = ""
			}
			fields["driverId"] = d.pick("compDriver", id, options)
		})
	case "mask":
		ui.Dynamic(func() {
			targets := members.Get()
			options := []desktop.Choice{{Label: d.T("compRegion")}}
			for _, c := range masks {
				if !slices.Contains(targets, c.ID) {
					options = append(options, c)
				}
			}
			id := store.Str(op["maskId"])
			if prev := fields["maskId"]; prev != nil {
				id = prev.Peek()
			}
			if slices.Contains(targets, id) {
				id = ""
			}
			fields["maskId"] = d.pick("compMask", id, options)
		})
		fields["shape"] = d.enum("compShape", cmp.Or(store.Str(op["shape"]), "rect"), "rect ellipse", "comp.")
		d.pair(number("region", "x", 0, -4, 4), number("region", "y", 0, -4, 4))
		d.pair(number("region", "w", 1, .001, 8), number("region", "h", 1, .001, 8))
		num("feather", 0, 0, 32)()
	}
	var invert *ui.Signal[bool]
	if kind == "mask" {
		invert = d.flag("compInvert", op["invert"] == true)
	}
	return func() (O, error) {
		rec := O{"kind": kind}
		if !enable.Peek() {
			rec["enabled"] = false
		}
		if scope != nil && scope.Peek() == "effect" {
			rec["scope"] = "effect"
		}
		if invert != nil && invert.Peek() {
			rec["invert"] = true
		}
		for k, f := range fields {
			optString(rec, k, strings.TrimSpace(f.Peek()))
		}
		for _, n := range nums {
			v, err := numberField(n.field, n.lo, n.hi)
			if err != nil {
				return nil, fmt.Errorf("%s · %w", d.T("comp."+n.key), err)
			}
			if n.path != "" {
				store.Ensure(rec, n.path)[n.key] = v
			} else {
				rec[n.key] = v
			}
		}
		return rec, nil
	}
}
